package main

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestIndependentStatuses(t *testing.T) {
	for _, x := range []struct {
		v           attemptView
		ci, results string
	}{{attemptView{Phase: 1}, "Queued", "Not yet available"}, {attemptView{Phase: 2, Artifacts: 1}, "Running", "Partial · 1 ready"}, {attemptView{Phase: 3, Conclusion: "failure", Queue: "pending"}, "Failed", "Processing"}, {attemptView{Phase: 3, Conclusion: "failure", Queue: "done"}, "Failed", "No report"}, {attemptView{Phase: 3, Conclusion: "success", Queue: "done", Artifacts: 2}, "Passed", "Ready"}, {attemptView{Phase: 3, Conclusion: "success", Queue: "failed", Artifacts: 1}, "Passed", "Import failed · 1 ready"}, {attemptView{Phase: 3, Conclusion: "success", Queue: "pending", Tries: 1}, "Passed", "Retrying"}} {
		if x.v.CI() != x.ci || x.v.Results() != x.results {
			t.Fatal(x)
		}
	}
}
func TestLifecycleBeforeReports(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("scratch Postgres required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, s := range []string{jobsSchema, lifecycleSchema, inboxSchema, junitSchema, `CREATE TABLE IF NOT EXISTS job_reports(run bigint,attempt int,job bigint,sha text,conclusion text,report jsonb)`} {
		if _, err := db.Exec(strings.Replace(s, "CREATE TABLE IF NOT EXISTS", "CREATE TEMP TABLE", 1)); err != nil {
			t.Fatal(err)
		}
	}
	m := workflowRun{ID: 23, Attempt: 1, Event: "pull_request"}
	m.PullRequests = append(m.PullRequests, struct{ Number int64 }{4})
	put := databaseInbox(db)
	send := func(action string) {
		t.Helper()
		if err := put(context.Background(), task{Kind: "workflow_run", Delivery: action, Run: 23, Attempt: 1, Metadata: &m, Action: action}); err != nil {
			t.Fatal(err)
		}
	}
	send("requested")
	send("in_progress")
	for _, path := range []string{"/", "/prs/4", "/runs/23/1"} {
		w := httptest.NewRecorder()
		server(db).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Running") || !strings.Contains(w.Body.String(), "PR #4") {
			t.Fatalf("missing active PR at %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM github_inbox").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	m.Conclusion = "success"
	send("completed")
	m.Conclusion = ""
	send("requested")
	vs, err := attempts(context.Background(), db, 23, 1)
	if err != nil || len(vs) != 1 || vs[0].CI() != "Passed" || vs[0].Results() != "Processing" {
		t.Fatal(vs, err)
	}
	_, err = db.Exec(`INSERT INTO junit_artifacts VALUES (23,1,101,'dual-stack',NULL,'[{"invocation":"upgrade","tests":[{"name":"A","final":"failed"},{"name":"B","final":"passed","retryMarkers":[2]},{"name":"C","final":"passed"}]}]')`)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{"/runs/23/1/lanes": 200, "/runs/23/1/lanes?lane=dual-stack": 200, "/runs/23/1/lanes?lane=unobserved": 404, "/runs/23/2/lanes": 404} {
		w := httptest.NewRecorder()
		server(db).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want || (want == 200 && !strings.Contains(w.Body.String(), "dual-stack")) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	if _, err := db.Exec(`UPDATE run_attempts SET changed=now()-interval '30 hours' WHERE run=23`); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{"/lanes": "0% passed (0 / 1)", "/lanes?hours=24": "No lane reports in the last 24 hours"} {
		w := httptest.NewRecorder()
		server(db).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), text) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	if _, err := db.Exec(`INSERT INTO junit_artifacts SELECT r,a,r*10+a,'lane',NULL,'[{"suite":"suite","invocation":"context","tests":[{"name":"retry example","final":"passed","retryMarkers":[2]}]}]'::jsonb FROM (VALUES(40,1),(40,2),(41,1)) v(r,a); INSERT INTO lane_jobs VALUES(50,1,1,'gap example','completed','failure','pull_request'),(41,1,2,'partial example','completed','failure','pull_request')`); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	server(db).ServeHTTP(w, httptest.NewRequest("GET", "/inbox", nil))
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "Recovered in 2 distinct runs") || !strings.Contains(body, "gap example") || strings.Contains(body, "partial example") {
		t.Fatalf("inbox: %d %s", w.Code, body)
	}
	findings, err := attemptFindings(context.Background(), db, 23, 1)
	if err != nil || len(findings) != 2 || findings[0].Name != "A" || findings[0].Outcome != "Failed" || findings[1].Name != "B" || findings[1].Outcome != "Recovered" {
		t.Fatal(findings, err)
	}
}
