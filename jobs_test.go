package main

import "testing"

func TestExactAttempt(t *testing.T) {
	var s snapshot
	s.Run.ID = 123
	s.Run.Attempt = 2
	s.Run.Path = ".github/workflows/test.yml"
	s.Run.Repository.FullName = "ovn-kubernetes/ovn-kubernetes"
	s.Jobs = []actionJob{
		{ID: 6, RunID: 123, Attempt: 2, Name: "Build-PR"},
		{ID: 7, RunID: 123, Attempt: 2, Name: "e2e (example)"},
		{ID: 8, RunID: 123, Attempt: 2, Name: "e2e-dual-conversion"},
		{ID: 9, RunID: 123, Attempt: 2, Name: "Upgrade OVN from Base to PR branch based image (local)"},
	}
	if jobs, err := s.lanes(123, 2); err != nil || len(jobs) != 3 || jobs[0].ID != 7 || jobs[1].ID != 8 || jobs[2].ID != 9 {
		t.Fatalf("unexpected selection %v %v", jobs, err)
	}
	if _, err := s.lanes(123, 1); err == nil {
		t.Error("accepted wrong attempt")
	}
	s.Jobs[0].RunID = 456
	if _, err := s.lanes(123, 2); err == nil {
		t.Error("accepted job from another run")
	}
	s.Jobs[0].RunID = 123
	s.Run.Repository.FullName = "fork/ovn-kubernetes"
	if _, err := s.lanes(123, 2); err == nil {
		t.Error("accepted fork run")
	}
}
