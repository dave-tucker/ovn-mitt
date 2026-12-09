package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const upstream = "ovn-kubernetes/ovn-kubernetes"

func repository() string {
	if r := os.Getenv("GITHUB_TARGET_REPOSITORY"); r != "" {
		return r
	}
	return upstream
}

var validRepository = regexp.MustCompile(`^[A-Za-z0-9-]+/ovn-kubernetes$`)

const workflowPath = ".github/workflows/test.yml"
const inboxSchema = `CREATE TABLE IF NOT EXISTS github_inbox (
 kind text NOT NULL, run bigint NOT NULL, attempt integer NOT NULL, job bigint NOT NULL,
 delivery text NOT NULL UNIQUE, tries integer NOT NULL DEFAULT 0, state text NOT NULL DEFAULT 'pending',
 available timestamptz NOT NULL DEFAULT now(), last_error text NOT NULL DEFAULT '',
 PRIMARY KEY(kind,run,attempt,job))`

type task struct {
	Kind, Delivery, Action string
	Metadata               *workflowRun
	Run, Job               int64
	Attempt, Tries         int
}
type enqueue func(context.Context, task) error

func databaseInbox(db *sql.DB) enqueue {
	return func(ctx context.Context, t task) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if t.Metadata != nil {
			if err = recordRun(ctx, tx, *t.Metadata, t.Action); err != nil {
				return err
			}
		}
		if t.Action != "completed" {
			return tx.Commit()
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO github_inbox(kind,delivery,run,attempt,job) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, t.Kind, t.Delivery, t.Run, t.Attempt, t.Job)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
}

func webhook(secret []byte, put enqueue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 25<<20))
		if err != nil {
			http.Error(w, "invalid webhook body", 413)
			return
		}
		sig := r.Header.Get("X-Hub-Signature-256")
		tag, err := hex.DecodeString(strings.TrimPrefix(sig, "sha256="))
		mac := hmac.New(sha256.New, secret)
		mac.Write(body)
		if err != nil || !strings.HasPrefix(sig, "sha256=") || !hmac.Equal(tag, mac.Sum(nil)) {
			http.Error(w, "invalid signature", 401)
			return
		}
		kind := r.Header.Get("X-GitHub-Event")
		if kind == "ping" {
			w.WriteHeader(204)
			return
		}
		if kind != "workflow_job" && kind != "workflow_run" {
			w.WriteHeader(204)
			return
		}
		var e struct {
			Action       string
			Installation struct{ ID int64 }
			Repository   struct {
				FullName string `json:"full_name"`
			}
			Job actionJob   `json:"workflow_job"`
			Run workflowRun `json:"workflow_run"`
		}
		if json.Unmarshal(body, &e) != nil {
			http.Error(w, "invalid JSON", 400)
			return
		}
		if !strings.EqualFold(e.Repository.FullName, repository()) || e.Installation.ID <= 0 {
			http.Error(w, "unexpected installation or repository", 403)
			return
		}
		if e.Action != "completed" && !(kind == "workflow_run" && (e.Action == "requested" || e.Action == "in_progress")) {
			w.WriteHeader(204)
			return
		}
		t := task{Kind: kind, Action: e.Action, Delivery: r.Header.Get("X-GitHub-Delivery")}
		if kind == "workflow_job" {
			if !isE2EJob(e.Job.Name) {
				w.WriteHeader(204)
				return
			}
			t.Job = e.Job.ID
			t.Run = e.Job.RunID
			t.Attempt = e.Job.Attempt
		} else {
			if e.Run.Path != workflowPath {
				w.WriteHeader(204)
				return
			}
			t.Metadata = &e.Run
			t.Run = e.Run.ID
			t.Attempt = e.Run.Attempt
		}
		if t.Delivery == "" || len(t.Delivery) > 128 || t.Run <= 0 || t.Attempt <= 0 || (kind == "workflow_job" && t.Job <= 0) {
			http.Error(w, "missing event identity", 400)
			return
		}
		if err := put(r.Context(), t); err != nil {
			http.Error(w, "inbox unavailable", 503)
			return
		}
		w.WriteHeader(202)
	}
}
func positiveID(s string) (int64, error) {
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n <= 0 {
		return 0, errors.New("expected positive numeric ID")
	}
	return n, nil
}
func (t task) attemptPath() string {
	return fmt.Sprintf("/repos/%s/actions/runs/%d/attempts/%d", repository(), t.Run, t.Attempt)
}
