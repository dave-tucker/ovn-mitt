package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

func (g *githubApp) process(ctx context.Context, db *sql.DB, t task) error {
	token, err := g.access(ctx)
	if err != nil {
		return err
	}
	var s snapshot
	if err = g.request(ctx, "GET", t.attemptPath(), token, nil, &s.Run); err != nil {
		return err
	}
	if s.Run.ID != t.Run || s.Run.Attempt != t.Attempt || !strings.EqualFold(s.Run.Repository.FullName, repository()) {
		return errors.New("GitHub returned a different run attempt")
	}
	if s.Run.Path != workflowPath {
		return nil
	}
	if t.Kind == "workflow_job" {
		var j actionJob
		if err = g.request(ctx, "GET", fmt.Sprintf("/repos/%s/actions/jobs/%d", repository(), t.Job), token, nil, &j); err != nil {
			return err
		}
		if j.ID != t.Job {
			return errors.New("GitHub job ID mismatch")
		}
		s.Jobs = []actionJob{j}
	} else {
		for page := 1; ; page++ {
			var list struct{ Jobs []actionJob }
			if err = g.request(ctx, "GET", fmt.Sprintf("%s/jobs?per_page=100&page=%d", t.attemptPath(), page), token, nil, &list); err != nil {
				return err
			}
			s.Jobs = append(s.Jobs, list.Jobs...)
			if len(list.Jobs) < 100 {
				break
			}
		}
	}
	hasLane := false
	for _, j := range s.Jobs {
		if isE2EJob(j.Name) {
			hasLane = true
			break
		}
	}
	if !hasLane {
		return nil
	}
	lanes, err := s.lanes(t.Run, t.Attempt)
	if err != nil {
		return err
	}
	if err = saveJobs(db, s, lanes); err != nil {
		return err
	}
	if err = g.ingestJUnit(ctx, db, token, t); err != nil {
		return err
	}
	if g.comments && t.Kind == "workflow_run" && s.Run.Event == "pull_request" && len(s.Run.PullRequests) == 1 && s.Run.PullRequests[0].Number > 0 {
		return g.comment(ctx, token, t, s.Run.PullRequests[0].Number)
	}
	return nil
}

// Claim atomically; no row lock is held during a network request. A crashed
// worker's lease expires. tries fences stale workers' acknowledgements.
func workOnce(ctx context.Context, db *sql.DB, g *githubApp) (bool, error) {
	var t task
	err := db.QueryRowContext(ctx, `WITH next AS (SELECT delivery FROM github_inbox WHERE state IN ('pending','running') AND available<=now() ORDER BY available FOR UPDATE SKIP LOCKED LIMIT 1) UPDATE github_inbox q SET tries=q.tries+1,state='running',available=now()+interval '5 minutes' FROM next WHERE q.delivery=next.delivery RETURNING q.delivery,q.kind,q.run,q.attempt,q.job,q.tries`).Scan(&t.Delivery, &t.Kind, &t.Run, &t.Attempt, &t.Job, &t.Tries)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	deadline, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	state, msg := "done", ""
	if err = g.process(deadline, db, t); err != nil {
		state = "pending"
		if t.Tries >= 8 {
			state = "failed"
		}
		msg = err.Error()
		log.Printf("delivery %s attempt %d: %v", t.Delivery, t.Tries, err)
	}
	_, err = db.ExecContext(ctx, `UPDATE github_inbox SET state=$2,last_error=$3,available=now()+($4 * interval '1 second') WHERE delivery=$1 AND tries=$5`, t.Delivery, state, msg, 5*(1<<min(t.Tries, 7)), t.Tries)
	return true, err
}
func runWorker(ctx context.Context, db *sql.DB, g *githubApp) {
	for ctx.Err() == nil {
		worked, err := workOnce(ctx, db, g)
		if err != nil {
			log.Print(err)
		}
		if !worked || err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}
