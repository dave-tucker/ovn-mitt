package main

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// The Actions artifacts API identifies the run, but not the producing job.
// Store evidence by immutable artifact ID, not by approximate job name.
const junitSchema = `CREATE TABLE IF NOT EXISTS junit_artifacts (run bigint NOT NULL, attempt integer NOT NULL, artifact bigint NOT NULL, lane text NOT NULL, matrix_index integer, suites jsonb NOT NULL, PRIMARY KEY(run,attempt,artifact))`

//go:embed tools/branding/mitt-mark.svg
var mittMark string

//go:embed tools/pr_sample.html
var junitHTML string

const maxArchive = 50 << 20

func (g *githubApp) archive(ctx context.Context, token string, id int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/repos/%s/actions/artifacts/%d/zip", g.base, repository(), id), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := *g.client
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		next.Header.Del("Authorization")
		if next.URL.Scheme != "https" || len(via) > 3 {
			return errors.New("invalid artifact redirect")
		}
		return nil
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("artifact download failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("artifact %d download: HTTP %d", id, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxArchive+1))
	if err != nil {
		return nil, errors.New("incomplete artifact download")
	}
	if len(data) > maxArchive {
		return nil, errors.New("artifact exceeds download limit")
	}
	return data, nil
}
func (g *githubApp) ingestJUnit(ctx context.Context, db *sql.DB, token string, t task) error {
	pattern := regexp.MustCompile(fmt.Sprintf(`^junit-(.+)-%d-%d-([0-9]+)$`, t.Run, t.Attempt))
	const conversionLane = "DualStack-conversion-shared"
	conversion := fmt.Sprintf("junit-%s-%d-%d", conversionLane, t.Run, t.Attempt)
	for p := 1; ; p++ {
		var list struct {
			Artifacts []struct {
				ID      int64
				Name    string
				Expired bool
				Size    int64              `json:"size_in_bytes"`
				Run     struct{ ID int64 } `json:"workflow_run"`
			}
		}
		path := fmt.Sprintf("/repos/%s/actions/runs/%d/artifacts?per_page=100&page=%d", repository(), t.Run, p)
		if err := g.request(ctx, "GET", path, token, nil, &list); err != nil {
			return err
		}
		for _, a := range list.Artifacts {
			if a.Expired {
				continue
			}
			lane := conversionLane
			var idx sql.NullInt32
			if a.Name != conversion {
				m := pattern.FindStringSubmatch(a.Name)
				if m == nil {
					continue
				}
				n, err := strconv.ParseInt(m[2], 10, 32)
				if err != nil {
					return err
				}
				lane, idx = m[1], sql.NullInt32{Int32: int32(n), Valid: true}
			}
			if a.Run.ID != t.Run || a.ID <= 0 || a.Size > maxArchive {
				return fmt.Errorf("invalid metadata for JUnit artifact %d", a.ID)
			}
			var seen bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM junit_artifacts WHERE run=$1 AND attempt=$2 AND artifact=$3)`, t.Run, t.Attempt, a.ID).Scan(&seen); err != nil {
				return err
			}
			if seen {
				continue
			}
			data, err := g.archive(ctx, token, a.ID)
			if err != nil {
				return err
			}
			cmd := exec.CommandContext(ctx, "python3", "-I", "tools/pr_sample.py", "--parse-stdin")
			cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
			cmd.Stdin = bytes.NewReader(data)
			suites, err := cmd.Output()
			if err != nil {
				return fmt.Errorf("cannot parse JUnit artifact %d: %w", a.ID, err)
			}
			_, err = db.ExecContext(ctx, `INSERT INTO junit_artifacts VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, t.Run, t.Attempt, a.ID, lane, idx, string(suites))
			if err != nil {
				return err
			}
		}
		if len(list.Artifacts) < 100 {
			return nil
		}
	}
}
func junitView(db *sql.DB, download bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, e := positiveID(r.PathValue("run"))
		at, f := positiveID(r.PathValue("attempt"))
		if e != nil || f != nil {
			http.NotFound(w, r)
			return
		}
		fail := func() { http.Error(w, "results unavailable", 500) }
		rows, err := db.QueryContext(r.Context(), `SELECT artifact,lane,matrix_index,suites FROM junit_artifacts WHERE run=$1 AND attempt=$2 ORDER BY matrix_index NULLS LAST, lane, artifact`, run, at)
		if err != nil {
			fail()
			return
		}
		defer rows.Close()
		var lanes []map[string]any
		for rows.Next() {
			var id int64
			var idx *int32
			var label string
			var suites []byte
			if rows.Scan(&id, &label, &idx, &suites) != nil {
				fail()
				return
			}
			lanes = append(lanes, map[string]any{"lane": label, "index": idx, "artifact": id, "suites": json.RawMessage(suites)})
		}
		if rows.Err() != nil {
			fail()
			return
		}
		if len(lanes) == 0 {
			http.NotFound(w, r)
			return
		}
		rows, err = db.QueryContext(r.Context(), `SELECT job,name,coalesce(nullif(conclusion,''),status) FROM lane_jobs WHERE run=$1 AND attempt=$2 ORDER BY job`, run, at)
		if err != nil {
			fail()
			return
		}
		defer rows.Close()
		jobs := []map[string]any{}
		for rows.Next() {
			var id int64
			var name, conclusion string
			if rows.Scan(&id, &name, &conclusion) != nil {
				fail()
				return
			}
			jobs = append(jobs, map[string]any{"id": id, "name": name, "conclusion": conclusion, "seconds": nil})
		}
		if rows.Err() != nil {
			fail()
			return
		}
		data, err := json.Marshal(map[string]any{"run": run, "attempt": at, "title": "E2E test health", "runURL": fmt.Sprintf("https://github.com/%s/actions/runs/%d", repository(), run), "lanes": lanes, "jobs": jobs})
		if err != nil {
			fail()
			return
		}
		if download {
			w.Header().Set("Content-Type", "application/json")
			w.Write(data)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		html := strings.ReplaceAll(junitHTML, "%%MARK_URL%%", "/favicon.svg")
		io.WriteString(w, strings.Replace(html, "%%DATA%%", string(data), 1))
	}
}
