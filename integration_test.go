package main

import (
	"archive/zip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const completed = `{"action":"completed","repository":{"full_name":"ovn-kubernetes/ovn-kubernetes"},"installation":{"id":5},"workflow_run":{"id":123,"run_attempt":2,"path":".github/workflows/test.yml"}}`

func deliver(h http.Handler, kind, body, key, id string) int {
	r := httptest.NewRequest("POST", "/webhooks/github", strings.NewReader(body))
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(body))
	r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(m.Sum(nil)))
	r.Header.Set("X-GitHub-Event", kind)
	r.Header.Set("X-GitHub-Delivery", id)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}
func TestWebhookFiltering(t *testing.T) {
	calls := 0
	h := webhook([]byte("secret"), func(ctx context.Context, x task) error {
		calls++
		if x.Run != 123 || x.Attempt != 2 {
			t.Fatal(x)
		}
		return nil
	})
	for _, tc := range []struct {
		kind, body, key string
		status          int
	}{{"workflow_run", completed, "wrong", 401}, {"workflow_run", strings.Replace(completed, `"id":5`, `"id":0`, 1), "secret", 403}, {"workflow_run", strings.Replace(completed, "ovn-kubernetes/ovn-kubernetes", "other/upstream", 1), "secret", 403}, {"workflow_run", strings.Replace(completed, "completed", "requested", 1), "secret", 202}, {"workflow_run", completed, "secret", 202}} {
		if n := deliver(h, tc.kind, tc.body, tc.key, "d"); n != tc.status {
			t.Errorf("got %d want %d", n, tc.status)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}

// Opt-in: run against a dedicated scratch PostgreSQL database. Only temp tables
// are used, and a single connection keeps them scoped to this test.
func TestWebhookToRunWithPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, schema := range []string{jobsSchema, inboxSchema, junitSchema, lifecycleSchema} {
		if _, err = db.Exec(strings.Replace(schema, "CREATE TABLE IF NOT EXISTS", "CREATE TEMP TABLE", 1)); err != nil {
			t.Fatal(err)
		}
	}
	const path = "/repos/ovn-kubernetes/ovn-kubernetes/actions/runs/123/attempts/2"
	var posts, downloads int
	var body string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/installations/5/access_tokens" && r.URL.Path != "/repos/ovn-kubernetes/ovn-kubernetes/installation" && r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing installation token")
		}
		switch r.URL.Path {
		case "/repos/ovn-kubernetes/ovn-kubernetes/installation":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer eyJ") {
				t.Error("discovery missing App JWT")
			}
			fmt.Fprint(w, `{"id":5}`)
		case "/app/installations/5/access_tokens":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer eyJ") {
				t.Error("missing JWT")
			}
			fmt.Fprint(w, `{"token":"test-token","expires_at":"2099-01-01T00:00:00Z"}`)
		case path:
			fmt.Fprint(w, `{"id":123,"run_attempt":2,"repository":{"full_name":"ovn-kubernetes/ovn-kubernetes"},"path":".github/workflows/test.yml","event":"pull_request","pull_requests":[{"number":44}]}`)
		case "/repos/ovn-kubernetes/ovn-kubernetes/actions/runs/123/artifacts":
			fmt.Fprint(w, `{"artifacts":[{"id":40,"name":"junit-example-123-1-0","workflow_run":{"id":123}},{"id":41,"name":"junit-network-segmentation-shared-dualstack-noSnatGW-1br-privileged-fedora-123-2-0","workflow_run":{"id":123}},{"id":42,"name":"junit-Upgrade-Tests-local-dualstack-123-2-0","workflow_run":{"id":123}},{"id":43,"name":"junit-DualStack-conversion-shared-123-2","workflow_run":{"id":123}},{"id":44,"name":"junit-DualStack-conversion-shared-123-1","workflow_run":{"id":123}}]}`)
		case "/repos/ovn-kubernetes/ovn-kubernetes/actions/artifacts/41/zip",
			"/repos/ovn-kubernetes/ovn-kubernetes/actions/artifacts/42/zip",
			"/repos/ovn-kubernetes/ovn-kubernetes/actions/artifacts/43/zip":
			downloads++
			folder := "cluster-network-connect"
			if strings.HasSuffix(r.URL.Path, "/42/zip") {
				folder = "nodes-first/network-segmentation"
			} else if strings.HasSuffix(r.URL.Path, "/43/zip") {
				folder = "dual-stack-shard-test"
			}
			z := zip.NewWriter(w)
			file, e := z.Create(folder + "/junit_example_report.xml")
			if e != nil {
				t.Error(e)
				return
			}
			fmt.Fprint(file, `<testsuite name="sample" time="4"><testcase name="[It] live parser" status="passed" time="3"/></testsuite>`)
			if err := z.Close(); err != nil {
				t.Error(err)
			}
		case path + "/jobs":
			fmt.Fprint(w, `{"jobs":[{"id":9,"run_id":123,"run_attempt":2,"status":"completed","conclusion":"success","name":"e2e-dual-conversion"}]}`)
		case "/repos/ovn-kubernetes/ovn-kubernetes/actions/jobs/9":
			fmt.Fprint(w, `{"id":9,"run_id":123,"run_attempt":2,"status":"completed","conclusion":"success","name":"e2e-dual-conversion"}`)
		case "/repos/ovn-kubernetes/ovn-kubernetes/issues/44/comments":
			if r.Method == "POST" {
				var c struct{ Body string }
				json.NewDecoder(r.Body).Decode(&c)
				body = c.Body
				posts++
				w.WriteHeader(201)
			} else if posts > 0 {
				json.NewEncoder(w).Encode([]any{map[string]any{"id": 25, "body": body, "user": map[string]string{"login": "test[bot]"}}})
			} else {
				fmt.Fprint(w, "[]")
			}
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	app := &githubApp{id: 7, client: fake.Client(), base: fake.URL, comments: true, key: key, slug: "test", publicURL: "https://example.invalid"}
	h := webhook([]byte("secret"), databaseInbox(db))
	job := `{"action":"completed","repository":{"full_name":"ovn-kubernetes/ovn-kubernetes"},"installation":{"id":5},"workflow_job":{"id":9,"name":"e2e-dual-conversion","run_id":123,"run_attempt":2}}`
	if deliver(h, "workflow_job", job, "secret", "job") != 202 {
		t.Fatal("job not queued")
	}
	ctx := context.Background()
	if ok, err := workOnce(ctx, db, app); !ok || err != nil || posts != 0 {
		t.Fatalf("job: %t %v comments %d", ok, err, posts)
	}
	for _, id := range []string{"run", "run", "other-delivery"} {
		if deliver(h, "workflow_run", completed, "secret", id) != 202 {
			t.Fatal("run not queued")
		}
	}
	if ok, err := workOnce(ctx, db, app); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := workOnce(ctx, db, app); ok || err != nil {
		t.Fatalf("unexpected redelivery %t %v", ok, err)
	}
	if posts != 1 || !strings.Contains(body, "/runs/123/2") {
		t.Fatal("missing comment", posts, body)
	}
	if err := app.comment(ctx, "test-token", task{Run: 123, Attempt: 2}, 44); err != nil || posts != 1 {
		t.Fatal("duplicate comment", err)
	}
	if downloads != 3 {
		t.Fatalf("artifact fetched %d times", downloads)
	}
	req := httptest.NewRequest("GET", "/runs/123/2/junit/observations.json", nil)
	w := httptest.NewRecorder()
	server(db).ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("missing ingested evidence: %d", w.Code)
	}
	for _, expected := range []string{`"index":null`, "live parser", "cluster-network-connect", "nodes-first/network-segmentation", "dual-stack-shard-test"} {
		if !strings.Contains(w.Body.String(), expected) {
			t.Errorf("missing %q in observations", expected)
		}
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM lane_jobs WHERE conclusion='success'`).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
