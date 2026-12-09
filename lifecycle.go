package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const lifecycleSchema = `CREATE TABLE IF NOT EXISTS run_attempts(run bigint NOT NULL,attempt int NOT NULL, phase int NOT NULL,conclusion text NOT NULL,event text NOT NULL,pr bigint,changed timestamptz NOT NULL, PRIMARY KEY(run,attempt))`

type workflowRun struct {
	ID                              int64
	Attempt                         int `json:"run_attempt"`
	Path, Event, Status, Conclusion string
	Updated                         time.Time                `json:"updated_at"`
	PullRequests                    []struct{ Number int64 } `json:"pull_requests"`
	Repository                      struct {
		FullName string `json:"full_name"`
	}
}

func phase(status string) int {
	switch status {
	case "queued", "requested", "waiting", "pending":
		return 1
	case "in_progress":
		return 2
	case "completed":
		return 3
	}
	return 0
}
func recordRun(ctx context.Context, tx *sql.Tx, r workflowRun, status string) error {
	p := phase(status)
	if p == 0 {
		return fmt.Errorf("unexpected CI status %q", status)
	}
	var pr any
	if len(r.PullRequests) == 1 && r.PullRequests[0].Number > 0 {
		pr = r.PullRequests[0].Number
	}
	if r.Updated.IsZero() {
		r.Updated = time.Now()
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO run_attempts AS old(run,attempt,phase,conclusion,event,pr,changed) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(run,attempt) DO UPDATE SET phase=greatest(old.phase,excluded.phase),conclusion=CASE WHEN excluded.phase>=old.phase AND excluded.conclusion<>'' THEN excluded.conclusion ELSE old.conclusion END,event=coalesce(nullif(excluded.event,''),old.event),pr=coalesce(old.pr,excluded.pr),changed=greatest(old.changed,excluded.changed)`, r.ID, r.Attempt, p, r.Conclusion, r.Event, pr, r.Updated)
	return err
}

// Explicitly reconcile one exact attempt: useful after receiver downtime. A
// completed snapshot queues the same logical completion as a real webhook.
func reconcile(ctx context.Context, db *sql.DB, g *githubApp, run int64, attempt int) error {
	token, err := g.access(ctx)
	if err != nil {
		return err
	}
	t := task{Kind: "workflow_run", Run: run, Attempt: attempt, Delivery: fmt.Sprintf("reconcile:%d:%d", run, attempt)}
	var r workflowRun
	if err = g.request(ctx, "GET", t.attemptPath(), token, nil, &r); err != nil {
		return err
	}
	if r.ID != run || r.Attempt != attempt || r.Path != workflowPath || r.Repository.FullName != repository() {
		return errors.New("unexpected GitHub run identity")
	}
	t.Metadata = &r
	t.Action = r.Status
	return databaseInbox(db)(ctx, t)
}
