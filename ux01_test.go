package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func readUX01File(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func generateUX01(t *testing.T, scenario string) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("python3", "tools/ux01_bundle.py", scenario, dir).CombinedOutput(); err != nil {
		t.Fatalf("generate bundle: %v\n%s", err, out)
	}
	return dir
}

func TestUX01GreenWithRecovery(t *testing.T) {
	const scenario = "fixtures/ux-01/green-with-recovery.json"
	first, second := generateUX01(t, scenario), generateUX01(t, scenario)
	for _, name := range []string{"manifest.json", "workflow-run.json", "jobs.json", "artifacts.json", "junit.zip", "delivery.json"} {
		if !bytes.Equal(readUX01File(t, filepath.Join(first, name)), readUX01File(t, filepath.Join(second, name))) {
			t.Fatalf("non-deterministic bundle file: %s", name)
		}
	}

	var spec struct {
		Catalog     struct{ Tests map[string]string }
		Checkpoints []struct {
			Expect struct {
				WorkflowConclusion, JobConclusion string
				Tests                             map[string]ux01Outcome
			}
		}
	}
	if err := json.Unmarshal(readUX01File(t, scenario), &spec); err != nil || len(spec.Checkpoints) != 1 {
		t.Fatalf("invalid focused scenario: %v", err)
	}
	check := spec.Checkpoints[0].Expect
	want := make(map[string]ux01Outcome)
	for id, test := range check.Tests {
		want[spec.Catalog.Tests[id]] = test
	}

	// Exercise the production parser even when a scratch database is unavailable.
	cmd := exec.Command("python3", "-I", "tools/pr_sample.py", "--parse-stdin")
	cmd.Stdin = bytes.NewReader(readUX01File(t, filepath.Join(first, "junit.zip")))
	parsed, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var suites []ux01Suite
	if err := json.Unmarshal(parsed, &suites); err != nil {
		t.Fatal(err)
	}
	assertUX01Outcomes(t, suites, want)

	t.Run("offline worker replay", func(t *testing.T) {
		dsn := os.Getenv("TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("set TEST_DATABASE_URL for PostgreSQL integration")
		}
		if check.WorkflowConclusion != "success" {
			t.Fatal("green scenario must have a successful workflow")
		}
		one := replayUX01(t, dsn, first)
		two := replayUX01(t, dsn, second)
		if !bytes.Equal(one, two) {
			t.Fatal("replays produced different observations")
		}
		var view struct {
			Jobs  []struct{ Conclusion string }
			Lanes []struct{ Suites []ux01Suite }
		}
		if err := json.Unmarshal(one, &view); err != nil {
			t.Fatal(err)
		}
		if len(view.Jobs) != 1 || view.Jobs[0].Conclusion != check.JobConclusion || len(view.Lanes) != 1 {
			t.Fatalf("unexpected job outcome or artifact count: %s", one)
		}
		assertUX01Outcomes(t, view.Lanes[0].Suites, want)
	})
}

func TestUX01LateArtifact(t *testing.T) {
	const scenario = "fixtures/ux-01/late-artifact.json"
	dir := generateUX01(t, scenario)
	var spec struct {
		Catalog     struct{ Tests map[string]string }
		Checkpoints []struct {
			AtSeconds int
			Expect    struct {
				Artifacts  int
				Invocation string
				Jobs       map[string]string
				Tests      map[string]ux01Outcome
			}
		}
	}
	if err := json.Unmarshal(readUX01File(t, scenario), &spec); err != nil || len(spec.Checkpoints) != 2 {
		t.Fatalf("invalid late-artifact scenario: %v", err)
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration")
	}
	r := newUX01Replay(t, dsn)
	var runPath string
	for i, check := range spec.Checkpoints {
		path := r.checkpoint(t, filepath.Join(dir, fmt.Sprintf("at-%d", check.AtSeconds)))
		if i == 0 {
			runPath = path
		} else if runPath != path {
			t.Fatal("the late artifact must attach to the original attempt")
		}
		w := r.get(path + "/junit/observations.json")
		if check.Expect.Artifacts == 0 {
			page := r.get(path)
			if page.Code != 200 || w.Code != 404 {
				t.Fatalf("expected job metadata but no JUnit results, got %d/%d", page.Code, w.Code)
			}
			for name, conclusion := range check.Expect.Jobs {
				if !strings.Contains(page.Body.String(), fmt.Sprintf("<h2>%s</h2><p><strong>%s</strong>", name, conclusion)) {
					t.Errorf("missing job %s with conclusion %s", name, conclusion)
				}
			}
			continue
		}
		var observations struct {
			Lanes []struct{ Suites []ux01Suite }
			Jobs  []struct{ Name, Conclusion string }
		}
		if w.Code != 200 {
			t.Fatalf("missing late JUnit results: %d (%s)", w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &observations); err != nil {
			t.Fatal(err)
		}
		jobs := make(map[string]string)
		for _, job := range observations.Jobs {
			jobs[job.Name] = job.Conclusion
		}
		if !reflect.DeepEqual(jobs, check.Expect.Jobs) || len(observations.Lanes) != check.Expect.Artifacts {
			t.Fatalf("unexpected jobs or artifacts: %s", w.Body.String())
		}
		suites := observations.Lanes[0].Suites
		want := make(map[string]ux01Outcome)
		for alias, outcome := range check.Expect.Tests {
			want[spec.Catalog.Tests[alias]] = outcome
		}
		assertUX01Outcomes(t, suites, want)
		if suites[0].Invocation != check.Expect.Invocation {
			t.Fatalf("unexpected report invocation: %q", suites[0].Invocation)
		}
	}
}

func TestUX01WorkflowRerun(t *testing.T) {
	const scenario = "fixtures/ux-01/workflow-rerun.json"
	dir := generateUX01(t, scenario)
	var spec struct {
		Catalog     struct{ Tests map[string]string }
		Checkpoints []struct {
			AtSeconds int
			Expect    struct {
				JobConclusion string
				Test          ux01Outcome
			}
		}
	}
	if err := json.Unmarshal(readUX01File(t, scenario), &spec); err != nil || len(spec.Checkpoints) != 3 {
		t.Fatalf("invalid rerun scenario: %v", err)
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration")
	}
	r := newUX01Replay(t, dsn)
	paths := make([]string, 0, len(spec.Checkpoints))
	var first []byte
	for i, check := range spec.Checkpoints {
		path := r.checkpoint(t, filepath.Join(dir, fmt.Sprintf("at-%d", check.AtSeconds)))
		paths = append(paths, path)
		w := r.get(path + "/junit/observations.json")
		if w.Code != 200 {
			t.Fatalf("missing rerun evidence: %d (%s)", w.Code, w.Body.String())
		}
		var view struct {
			Jobs  []struct{ Conclusion string }
			Lanes []struct{ Suites []ux01Suite }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		if len(view.Jobs) != 1 || view.Jobs[0].Conclusion != check.Expect.JobConclusion || len(view.Lanes) != 1 {
			t.Fatalf("unexpected job result for checkpoint %d: %s", check.AtSeconds, w.Body.String())
		}
		assertUX01Outcomes(t, view.Lanes[0].Suites, map[string]ux01Outcome{spec.Catalog.Tests["pod-connectivity"]: check.Expect.Test})
		if i == 0 {
			first = w.Body.Bytes()
		}
	}
	runPath, _, _ := strings.Cut(paths[0][len("/runs/"):], "/")
	if paths[0] != "/runs/"+runPath+"/1" || paths[1] != "/runs/"+runPath+"/2" || !strings.HasSuffix(paths[2], "/1") || paths[2] == paths[0] {
		t.Fatalf("wrong attempt or independent run identity: %v", paths)
	}
	w := r.get(paths[0] + "/junit/observations.json")
	if w.Code != 200 || !bytes.Equal(first, w.Body.Bytes()) {
		t.Fatal("later runs changed the original failure evidence")
	}
}

type ux01Outcome struct {
	Final        string
	RetryMarkers []int
}

type ux01Suite struct {
	Invocation string
	Seconds    float64
	Tests      []struct {
		Name string
		ux01Outcome
	}
}

func assertUX01Outcomes(t *testing.T, suites []ux01Suite, want map[string]ux01Outcome) {
	t.Helper()
	if len(suites) != 1 || len(suites[0].Tests) != len(want) {
		t.Fatalf("unexpected suites or test count: %+v", suites)
	}
	got := make(map[string]ux01Outcome)
	for _, test := range suites[0].Tests {
		got[test.Name] = test.ux01Outcome
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outcomes: got %+v, want %+v", got, want)
	}
}

type ux01Snapshot struct {
	Run        int64
	Attempt    int
	Responses  map[string]string
	Deliveries []struct{ Kind, File string }
}

type ux01Replay struct {
	mu        sync.RWMutex
	responses map[string][]byte
	db        *sql.DB
	app       *githubApp
	hook      http.Handler
	site      http.Handler
}

func newUX01Replay(t *testing.T, dsn string) *ux01Replay {
	t.Helper()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	for _, schema := range []string{jobsSchema, inboxSchema, junitSchema, lifecycleSchema,
		`CREATE TABLE IF NOT EXISTS job_reports (run bigint, attempt integer, job bigint, sha text, conclusion text, report jsonb)`} {
		if _, err := db.Exec(strings.Replace(schema, "CREATE TABLE IF NOT EXISTS", "CREATE TEMP TABLE", 1)); err != nil {
			t.Fatal(err)
		}
	}
	replay := &ux01Replay{db: db, hook: webhook([]byte("secret"), databaseInbox(db)), site: server(db)}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ovn-kubernetes/ovn-kubernetes/installation":
			fmt.Fprint(w, `{"id":5}`)
		case "/app/installations/5/access_tokens":
			fmt.Fprint(w, `{"token":"test-token","expires_at":"2099-01-01T00:00:00Z"}`)
		default:
			replay.mu.RLock()
			payload, ok := replay.responses[r.URL.RequestURI()]
			replay.mu.RUnlock()
			if ok {
				w.Write(payload)
			} else {
				t.Errorf("unexpected GitHub route: %s", r.URL)
				http.NotFound(w, r)
			}
		}
	}))
	t.Cleanup(fake.Close)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	replay.app = &githubApp{id: 7, client: fake.Client(), base: fake.URL, key: key}
	return replay
}

func (r *ux01Replay) checkpoint(t *testing.T, dir string) string {
	t.Helper()
	var snapshot ux01Snapshot
	if err := json.Unmarshal(readUX01File(t, filepath.Join(dir, "manifest.json")), &snapshot); err != nil {
		t.Fatal(err)
	}
	responses := make(map[string][]byte)
	for route, file := range snapshot.Responses {
		responses[route] = readUX01File(t, filepath.Join(dir, file))
	}
	r.mu.Lock()
	r.responses = responses
	r.mu.Unlock()
	if len(snapshot.Deliveries) == 0 {
		t.Fatal("checkpoint is missing deliveries")
	}
	for _, event := range snapshot.Deliveries {
		id := filepath.Base(dir) + ":" + event.File
		if status := deliver(r.hook, event.Kind, string(readUX01File(t, filepath.Join(dir, event.File))), "secret", id); status != 202 {
			t.Fatalf("delivery %s status: %d", id, status)
		}
		if ok, err := workOnce(context.Background(), r.db, r.app); !ok || err != nil {
			t.Fatalf("worker did not process delivery: %t %v", ok, err)
		}
	}
	return fmt.Sprintf("/runs/%d/%d", snapshot.Run, snapshot.Attempt)
}

func (r *ux01Replay) get(path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.site.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}

func replayUX01(t *testing.T, dsn, dir string) []byte {
	t.Helper()
	r := newUX01Replay(t, dsn)
	path := r.checkpoint(t, dir)
	home := r.get("/")
	if home.Code != 200 || !strings.Contains(home.Body.String(), "<td>Passed</td>") {
		t.Fatalf("workflow is not shown as passed: %d (%s)", home.Code, home.Body.String())
	}
	w := r.get(path + "/junit/observations.json")
	if w.Code != 200 {
		t.Fatalf("observations status: %d (%s)", w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}
