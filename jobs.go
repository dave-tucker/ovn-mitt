package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Job metadata is independent of suite evidence. A green or red job alone
// does not establish a named test outcome or an infrastructure failure.
const jobsSchema = `CREATE TABLE IF NOT EXISTS lane_jobs (
 run bigint NOT NULL, attempt integer NOT NULL, job bigint NOT NULL,
 name text NOT NULL, status text NOT NULL, conclusion text NOT NULL,
 event text NOT NULL, PRIMARY KEY (run, attempt, job))`

type actionJob struct {
	ID                       int64
	RunID                    int64 `json:"run_id"`
	Attempt                  int   `json:"run_attempt"`
	Name, Status, Conclusion string
}

func isE2EJob(name string) bool {
	return strings.HasPrefix(name, "e2e (") ||
		name == "e2e-dual-conversion" ||
		strings.HasPrefix(name, "Upgrade OVN from Base to PR branch based image (")
}

type snapshot struct {
	Run  workflowRun
	Jobs []actionJob
}

func (s snapshot) lanes(run int64, attempt int) ([]actionJob, error) {
	if run <= 0 || attempt <= 0 || s.Run.ID != run || s.Run.Attempt != attempt || !strings.EqualFold(s.Run.Repository.FullName, repository()) || s.Run.Path != ".github/workflows/test.yml" {
		return nil, errors.New("not the requested upstream ovn-ci run attempt")
	}
	var jobs []actionJob
	for _, j := range s.Jobs {
		if j.ID <= 0 || j.RunID != run || j.Attempt != attempt {
			return nil, errors.New("job identity does not match requested run attempt")
		}
		if isE2EJob(j.Name) {
			jobs = append(jobs, j)
		}
	}
	if len(jobs) == 0 {
		return nil, errors.New("no tracked E2E jobs found")
	}
	return jobs, nil
}
func importJobs(db *sql.DB, r io.Reader, run int64, attempt int) error {
	var s snapshot
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return err
	}
	jobs, err := s.lanes(run, attempt)
	if err != nil {
		return err
	}
	return saveJobs(db, s, jobs)
}
func saveJobs(db *sql.DB, s snapshot, jobs []actionJob) error {
	run, attempt := s.Run.ID, s.Run.Attempt
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, j := range jobs {
		_, err = tx.Exec(`INSERT INTO lane_jobs (run,attempt,job,name,status,conclusion,event) VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(run,attempt,job) DO UPDATE SET name=excluded.name,status=excluded.status,conclusion=excluded.conclusion WHERE lane_jobs.status <> 'completed' OR excluded.status='completed'`, run, attempt, j.ID, j.Name, j.Status, j.Conclusion, s.Run.Event)
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("Imported %d E2E jobs: /runs/%d/%d\n", len(jobs), run, attempt)
	return nil
}
