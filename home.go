package main

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"
)

const layout = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>OVN-mitt · OVN-Kubernetes CI health</title><link rel="icon" type="image/svg+xml" href="/favicon.svg"><style>body{font:16px/1.5 system-ui,sans-serif;color:#1b2635;background:#f7f9fb}main{max-width:70rem;margin:2rem auto;padding:0 1rem}h1{margin-bottom:.2em}h2{font-size:1.1rem}small{font-weight:400;color:#485564}article,table{background:white;border:1px solid #d5dce3}article{padding:0 1rem;margin:1rem 0}table{border-collapse:collapse;width:100%}td,th{padding:.5em;text-align:left;border-bottom:1px solid #d5dce3}a{color:#154f89} .brand{display:inline-flex;align-items:center;gap:.45rem;margin-bottom:1rem;color:inherit;font-weight:700;text-decoration:none}</style><main><a class="brand" href="/"><img src="/favicon.svg" alt="" width="32" height="32">OVN-mitt</a>`

type attemptView struct {
	Run                                     int64
	Attempt                                 int
	PR                                      int64
	Event, Conclusion, Queue, Changed       string
	Phase, Artifacts, Jobs, Failures, Tries int
	HasFixture                              bool
}

func (v attemptView) CI() string {
	switch v.Phase {
	case 1:
		return "Queued"
	case 2:
		return "Running"
	case 3:
		switch v.Conclusion {
		case "success":
			return "Passed"
		case "failure":
			return "Failed"
		case "cancelled":
			return "Cancelled"
		case "":
			return "Completed"
		}
		return strings.ReplaceAll(v.Conclusion, "_", " ")
	}
	return "Not recorded"
}
func (v attemptView) Results() string {
	suffix := ""
	if v.Artifacts > 0 {
		suffix = fmt.Sprintf(" · %d ready", v.Artifacts)
	}
	switch {
	case v.Queue == "failed":
		return "Import failed" + suffix
	case v.Queue == "pending" && v.Tries > 0:
		return "Retrying" + suffix
	case v.Queue == "done":
		if v.Artifacts > 0 {
			return "Ready"
		}
		return "No report"
	case v.Artifacts > 0:
		return "Partial" + suffix
	case v.HasFixture:
		return "Fixture replay"
	case v.Queue == "pending":
		return "Processing"
	case v.Phase == 3:
		return "No report observed"
	default:
		return "Not yet available"
	}
}

// Keep attempts visible before any jobs arrive. Manual imports and fixtures
// remain discoverable without inventing a workflow conclusion for them.
const attemptQuery = `WITH ids AS (SELECT run,attempt FROM run_attempts UNION SELECT run,attempt FROM lane_jobs UNION SELECT run,attempt FROM job_reports)
 SELECT ids.run,ids.attempt,coalesce(m.pr,0),coalesce(nullif(m.event,''),j.event,'fixture replay'),coalesce(m.phase,0),coalesce(m.conclusion,''),coalesce(to_char(m.changed AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI "UTC"'),'—'),coalesce(j.n,0),coalesce(j.failed,0),coalesce(a.n,0),coalesce(q.state,''),coalesce(q.tries,0),EXISTS(SELECT 1 FROM job_reports r WHERE r.run=ids.run AND r.attempt=ids.attempt)
 FROM ids LEFT JOIN run_attempts m USING(run,attempt)
 LEFT JOIN (SELECT run,attempt,count(*) n,count(*) FILTER(WHERE conclusion='failure') failed,max(event) event FROM lane_jobs GROUP BY run,attempt) j USING(run,attempt)
 LEFT JOIN (SELECT run,attempt,count(*) n FROM junit_artifacts GROUP BY run,attempt) a USING(run,attempt)
 LEFT JOIN github_inbox q ON q.run=ids.run AND q.attempt=ids.attempt AND q.kind='workflow_run' AND q.job=0`

func attempts(ctx context.Context, db *sql.DB, id int64, at int) ([]attemptView, error) {
	q := attemptQuery
	var args []any
	if id > 0 {
		q += " WHERE ids.run=$1 AND ids.attempt=$2"
		args = []any{id, at}
	}
	return queryAttempts(ctx, db, q, args...)
}

func queryAttempts(ctx context.Context, db *sql.DB, q string, args ...any) ([]attemptView, error) {
	rows, err := db.QueryContext(ctx, q+" ORDER BY ids.run DESC,ids.attempt DESC LIMIT 100", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []attemptView
	for rows.Next() {
		var v attemptView
		if err = rows.Scan(&v.Run, &v.Attempt, &v.PR, &v.Event, &v.Phase, &v.Conclusion, &v.Changed, &v.Jobs, &v.Failures, &v.Artifacts, &v.Queue, &v.Tries, &v.HasFixture); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type runGroup struct {
	Latest  attemptView
	Earlier []attemptView
}

var index = template.Must(template.New("index").Funcs(template.FuncMap{"repository": repository}).Parse(layout + `<h1>OVN-mitt</h1><p>OVN-Kubernetes CI test dashboard</p><article><h2><a href="/lanes">Lane overview →</a></h2><p>Compare lane pass rates over the last 24 or 48 hours.</p></article><article><h2><a href="/inbox">Maintainer inbox →</a></h2><p>Review repeated recoveries and failed jobs without reports.</p></article><p>Latest attempt per PR, from the 100 most recent observed attempts. CI status is independent of test report ingestion.</p>{{if .}}<table><tr><th>Pull request / run</th><th>CI</th><th>Test results</th><th>CI updated</th></tr>{{range .}}{{with .Latest}}<tr><td>{{if .PR}}<a href="/prs/{{.PR}}">PR #{{.PR}}</a>{{else}}{{.Event}}{{end}} · <a href="/runs/{{.Run}}/{{.Attempt}}">{{.Run}} / {{.Attempt}}</a></td><td>{{.CI}}</td><td>{{if .Artifacts}}<a href="/runs/{{.Run}}/{{.Attempt}}/junit/">{{.Results}}</a>{{else}}{{.Results}}{{end}}</td><td>{{.Changed}}</td></tr>{{end}}{{if .Earlier}}<tr><td colspan="4"><details><summary>Earlier runs / attempts ({{len .Earlier}})</summary>{{range .Earlier}}<p><a href="/runs/{{.Run}}/{{.Attempt}}">{{.Run}} / {{.Attempt}}</a> · {{.CI}} · {{.Results}}</p>{{end}}</details></td></tr>{{end}}{{end}}</table>{{else}}<p>No runs observed yet.</p>{{end}}</main>`))

func home(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vs, err := attempts(r.Context(), db, 0, 0)
		if err != nil {
			log.Print(err)
			http.Error(w, "results unavailable", 500)
			return
		}
		var groups []runGroup
		seen := map[string]int{}
		for _, v := range vs {
			k := fmt.Sprintf("run:%d", v.Run)
			if v.PR > 0 {
				k = fmt.Sprintf("pr:%d", v.PR)
			}
			if i, ok := seen[k]; ok {
				groups[i].Earlier = append(groups[i].Earlier, v)
			} else {
				seen[k] = len(groups)
				groups = append(groups, runGroup{Latest: v})
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err = index.Execute(w, groups); err != nil {
			log.Print(err)
		}
	}
}
