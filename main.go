package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	_ "github.com/lib/pq"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

type event struct {
	Action     string
	Repository struct {
		FullName string `json:"full_name"`
	}
	WorkflowJob struct {
		ID         int64
		RunID      int64  `json:"run_id"`
		Attempt    int    `json:"run_attempt"`
		SHA        string `json:"head_sha"`
		Conclusion string
	} `json:"workflow_job"`
}
type test struct {
	Suite, Name, Final string
	Attempts           []string
}

func (t test) First() string {
	if len(t.Attempts) == 0 {
		return "unknown"
	}
	return t.Attempts[0]
}
func (t test) Retries() string {
	if len(t.Attempts) == 0 {
		return "unknown"
	}
	return strconv.Itoa(len(t.Attempts) - 1)
}

type report struct {
	Version int
	Lane    string
	Tests   []test
}

func (r report) validate() error {
	if r.Version != 1 || r.Lane == "" {
		return errors.New("unsupported report or missing lane")
	}
	for _, t := range r.Tests {
		if t.Suite == "" || t.Name == "" || (t.Final != "pass" && t.Final != "fail") {
			return errors.New("invalid named test result")
		}
		for _, s := range t.Attempts {
			if s != "pass" && s != "fail" {
				return errors.New("invalid attempt outcome")
			}
		}
		if n := len(t.Attempts); n > 0 && t.Attempts[n-1] != t.Final {
			return errors.New("attempts disagree with final outcome")
		}
	}
	return nil
}
func replay(db *sql.DB, eventPath, reportPath string) error {
	b, err := os.ReadFile(eventPath)
	if err != nil {
		return err
	}
	var e event
	if err = json.Unmarshal(b, &e); err != nil {
		return err
	}
	j := e.WorkflowJob
	if e.Action != "completed" || e.Repository.FullName != "ovn-kubernetes/ovn-kubernetes" || j.RunID <= 0 || j.Attempt <= 0 || j.ID <= 0 || j.SHA == "" {
		return errors.New("expected upstream completed job")
	}
	b, err = os.ReadFile(reportPath)
	if err != nil {
		return err
	}
	var r report
	if err = json.Unmarshal(b, &r); err != nil {
		return err
	}
	if err = r.validate(); err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO job_reports(run,attempt,job,sha,conclusion,report) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(run,attempt,job) DO UPDATE SET report=excluded.report, conclusion=excluded.conclusion`, j.RunID, j.Attempt, j.ID, j.SHA, j.Conclusion, string(b))
	return err
}

type jobView struct {
	ID                  int64
	SHA, Conclusion     string
	Name, Status        string
	Imported, HasReport bool
	Report              report
}

var page = template.Must(template.New("run").Funcs(template.FuncMap{"repository": repository}).Parse(layout + `<nav><a href="/">← All runs</a></nav><h1>Run {{.Run}} <small>attempt {{.Attempt}}</small></h1><p>{{if .PR}}<a href="/prs/{{.PR}}">PR #{{.PR}} attempts</a> · {{end}}<a href="https://github.com/{{repository}}/actions/runs/{{.Run}}/attempts/{{.Attempt}}">GitHub attempt</a> · CI: <strong>{{.CI}}</strong> · Test results: <strong>{{.Results}}</strong> · CI updated {{.Changed}}</p><p><a href="/runs/{{.Run}}/{{.Attempt}}/lanes">Explore lanes on this attempt</a></p>{{if .Artifacts}}<article><h2><a href="/runs/{{.Run}}/{{.Attempt}}/junit/">Explore JUnit test results →</a></h2><p>{{.Artifacts}} artifact(s) · named test outcomes, suite timing and retry evidence</p><h2>Failed and recovered tests</h2>{{if .Findings}}<p>Up to 20 observations from this attempt, failed tests first. Recovered means the test passed after a recorded retry.</p><ul>{{range .Findings}}<li><strong>{{.Outcome}}</strong>: {{.Name}}<br><small>{{.Lane}} · {{.Invocation}} · artifact {{.Artifact}}</small>{{if and .Suite .Invocation .Lane}} · <a href="/runs/{{$.Run}}/{{$.Attempt}}/history?name={{.Name}}&amp;suite={{.Suite}}&amp;lane={{.Lane}}&amp;invocation={{.Invocation}}">Test history</a>{{end}}</li>{{end}}</ul>{{else}}<p>No failed or recovered tests found in the imported reports. Missing reports and missing retry markers are not evidence of a clean pass.</p>{{end}}</article>{{end}}<p>{{len .Jobs}} jobs. Job conclusions alone are not test results.</p>{{range .Jobs}}<article><h2>{{if .Imported}}{{.Name}}{{else}}{{.Report.Lane}}{{end}}</h2><p><strong>{{if .Conclusion}}{{.Conclusion}}{{else}}{{.Status}}{{end}}</strong> · {{if .Imported}}<a href="https://github.com/{{repository}}/actions/runs/{{$.Run}}/job/{{.ID}}">Job {{.ID}} on GitHub</a>{{else}}Fixture job {{.ID}}{{end}}</p>{{if .HasReport}}<table><tr><th>Suite / test</th><th>First</th><th>Retries</th><th>Final</th><th>Recorded attempts</th></tr>{{range .Report.Tests}}<tr><td>{{.Suite}} / {{.Name}}</td><td>{{.First}}</td><td>{{.Retries}}</td><td>{{.Final}}</td><td>{{range .Attempts}}{{.}} {{else}}unknown{{end}}</td></tr>{{end}}</table>{{else if not $.Artifacts}}<p>No test report imported.</p>{{end}}</article>{{end}}<h2>PR comment preview (not posted)</h2><p>CI run {{.Run}}, attempt {{.Attempt}}: <a href="/runs/{{.Run}}/{{.Attempt}}">View test results</a>.</p></main>`))

func server(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	if secret := os.Getenv("GITHUB_WEBHOOK_SECRET"); secret != "" {
		mux.HandleFunc("POST /webhooks/github", webhook([]byte(secret), databaseInbox(db)))
	}
	mux.HandleFunc("GET /{$}", home(db))
	mux.HandleFunc("GET /prs/{pr}", prView(db))
	mux.HandleFunc("GET /lanes", laneOverview(db))
	mux.HandleFunc("GET /inbox", maintainerInbox(db))
	mux.HandleFunc("GET /runs/{run}/{attempt}/lanes", laneExplorer(db))
	mux.HandleFunc("GET /runs/{run}/{attempt}/history", testHistory(db))
	mux.HandleFunc("GET /favicon.svg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write([]byte(mittMark))
	})
	mux.HandleFunc("GET /runs/{run}/{attempt}/junit/{$}", junitView(db, false))
	mux.HandleFunc("GET /runs/{run}/{attempt}/junit/observations.json", junitView(db, true))
	mux.HandleFunc("GET /runs/{run}/{attempt}", func(w http.ResponseWriter, r *http.Request) {
		run, e1 := strconv.ParseInt(r.PathValue("run"), 10, 64)
		at, e2 := strconv.Atoi(r.PathValue("attempt"))
		if e1 != nil || e2 != nil || run <= 0 || at <= 0 {
			http.NotFound(w, r)
			return
		}
		rows, err := db.QueryContext(r.Context(), `SELECT job, coalesce(r.sha,''), coalesce(j.conclusion,r.conclusion,''), r.report, coalesce(j.name,''),coalesce(j.status,''),j.job IS NOT NULL FROM lane_jobs j FULL JOIN job_reports r USING(run,attempt,job) WHERE run=$1 AND attempt=$2 ORDER BY job`, run, at)
		fail := func(err error) { log.Print(err); http.Error(w, "results unavailable", 500) }
		if err != nil {
			fail(err)
			return
		}
		defer rows.Close()
		var jobs []jobView
		for rows.Next() {
			var j jobView
			var b []byte
			if err = rows.Scan(&j.ID, &j.SHA, &j.Conclusion, &b, &j.Name, &j.Status, &j.Imported); err != nil {
				fail(err)
				return
			}
			if b != nil {
				if err = json.Unmarshal(b, &j.Report); err != nil {
					fail(err)
					return
				}
				j.HasReport = true
			}
			jobs = append(jobs, j)
		}
		if err = rows.Err(); err != nil {
			fail(err)
			return
		}
		vs, err := attempts(r.Context(), db, run, at)
		if err != nil {
			fail(err)
			return
		}
		if len(vs) == 0 {
			http.NotFound(w, r)
			return
		}
		var findings []testFinding
		if vs[0].Artifacts > 0 {
			findings, err = attemptFindings(r.Context(), db, run, at)
			if err != nil {
				fail(err)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err = page.Execute(w, struct {
			attemptView
			Jobs     []jobView
			Findings []testFinding
		}{vs[0], jobs, findings}); err != nil {
			log.Print(err)
		}
	})
	return mux
}
func main() {
	if !validRepository.MatchString(repository()) {
		log.Fatal("GITHUB_TARGET_REPOSITORY must name one owner/ovn-kubernetes repository")
	}
	if len(os.Args) < 2 {
		log.Fatal("use serve, replay EVENT REPORT, or import-jobs RUN ATTEMPT")
	}
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	for i := 0; i < 30; i++ {
		if err = db.Ping(); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		log.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SELECT pg_advisory_xact_lock(7349)"); err != nil {
		log.Fatal(err)
	}
	_, err = tx.Exec(`CREATE TABLE IF NOT EXISTS job_reports(run bigint, attempt integer, job bigint, sha text NOT NULL, conclusion text NOT NULL, report jsonb NOT NULL, PRIMARY KEY(run,attempt,job))`)
	if err != nil {
		log.Fatal(err)
	}
	if _, err = tx.Exec(jobsSchema); err != nil {
		log.Fatal(err)
	}
	if _, err = tx.Exec(junitSchema); err != nil {
		log.Fatal(err)
	}
	// Existing databases used a required index when only matrix artifacts existed.
	if _, err = tx.Exec(`ALTER TABLE junit_artifacts ALTER COLUMN matrix_index DROP NOT NULL`); err != nil {
		log.Fatal(err)
	}
	if _, err = tx.Exec(lifecycleSchema); err != nil {
		log.Fatal(err)
	}
	if _, err = tx.Exec(inboxSchema); err != nil {
		log.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		log.Fatal(err)
	}
	switch os.Args[1] {
	case "reconcile-run":
		if len(os.Args) != 4 {
			log.Fatal("reconcile-run RUN ATTEMPT")
		}
		id, e := positiveID(os.Args[2])
		a, f := strconv.Atoi(os.Args[3])
		if e != nil || f != nil || a <= 0 {
			log.Fatal("invalid run or attempt")
		}
		g, e := loadApp()
		if e != nil {
			log.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err = reconcile(ctx, db, g, id, a); err != nil {
			log.Fatal(err)
		}
	case "worker":
		g, err := loadApp()
		if err != nil {
			log.Fatal(err)
		}
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
		defer stop()
		runWorker(ctx, db, g)
	case "import-jobs":
		if len(os.Args) != 4 {
			log.Fatal("import-jobs RUN ATTEMPT < input.json")
		}
		run, e := strconv.ParseInt(os.Args[2], 10, 64)
		at, f := strconv.Atoi(os.Args[3])
		if e != nil || f != nil {
			log.Fatal("invalid run or attempt")
		}
		if err = importJobs(db, os.Stdin, run, at); err != nil {
			log.Fatal(err)
		}
	case "replay":
		if len(os.Args) != 4 {
			log.Fatal("replay EVENT REPORT")
		}
		if err = replay(db, os.Args[2], os.Args[3]); err != nil {
			log.Fatal(err)
		}
	case "serve":
		fmt.Println("listening on :8080")
		log.Fatal((&http.Server{Addr: ":8080", Handler: server(db), ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
	default:
		log.Fatal("unknown command")
	}
}
