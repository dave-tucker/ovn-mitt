package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type ux01MatrixView struct {
	Jobs  []struct{ Name, Conclusion string }
	Lanes []struct {
		Index  int
		Suites []ux01Suite
	}
}

func matrixView(t *testing.T, r *ux01Replay, path string) ux01MatrixView {
	t.Helper()
	w := r.get(path + "/junit/observations.json")
	var view ux01MatrixView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil {
		t.Fatalf("invalid result for %s: HTTP %d", path, w.Code)
	}
	return view
}

func TestUX01FullMatrix(t *testing.T) {
	const scenario = "fixtures/ux-01/full-matrix.json"
	dir := generateUX01(t, scenario)
	var spec struct {
		Runs   []struct{ AtSeconds int }
		Expect struct {
			Jobs, Artifacts, Recoveries, LongerThanHour int
			MissingArtifactIndices                      []int
		}
	}
	if err := json.Unmarshal(readUX01File(t, scenario), &spec); err != nil || len(spec.Runs) != 1 {
		t.Fatalf("invalid full matrix spec: %v", err)
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration")
	}
	r := newUX01Replay(t, dsn)
	path := r.checkpoint(t, filepath.Join(dir, fmt.Sprintf("at-%d", spec.Runs[0].AtSeconds)))
	view := matrixView(t, r, path)
	recovered, overHour := 0, 0
	seen := make(map[int]bool)
	for _, lane := range view.Lanes {
		seen[lane.Index] = true
		var seconds float64
		for _, suite := range lane.Suites {
			seconds += suite.Seconds
			for _, test := range suite.Tests {
				if test.Final == "passed" && len(test.RetryMarkers) > 0 {
					recovered++
				}
			}
		}
		if seconds > 3600 {
			overHour++
		}
	}
	var missing []int
	for i := range spec.Expect.Jobs {
		if !seen[i] {
			missing = append(missing, i)
		}
	}
	e := spec.Expect
	if len(view.Jobs) != e.Jobs || len(view.Lanes) != e.Artifacts || recovered != e.Recoveries || overHour != e.LongerThanHour || !reflect.DeepEqual(missing, e.MissingArtifactIndices) {
		t.Fatalf("jobs=%d, artifacts=%d, recoveries=%d, over-hour=%d, missing indices=%v", len(view.Jobs), len(view.Lanes), recovered, overHour, missing)
	}
}

func TestUX01Longitudinal(t *testing.T) {
	const scenario = "fixtures/ux-01/longitudinal.json"
	dir := generateUX01(t, scenario)
	var spec struct {
		Runs   []struct{ AtSeconds int }
		Expect struct {
			PRRuns, TargetBranchRuns, Recoveries, FixAtSeconds               int
			PostFixExposures, PostFixRecoveries, JobsWithProvisioningSymptom int
			Probe                                                            struct {
				Lane             int
				Invocation, Name string
			}
		}
	}
	if err := json.Unmarshal(readUX01File(t, scenario), &spec); err != nil {
		t.Fatal(err)
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration")
	}
	r := newUX01Replay(t, dsn)
	pr, branch, recoveries, exposed, postRecoveries, symptoms := 0, 0, 0, 0, 0, 0
	paths := make(map[string]bool)
	for _, run := range spec.Runs {
		checkpoint := filepath.Join(dir, fmt.Sprintf("at-%d", run.AtSeconds))
		path := r.checkpoint(t, checkpoint)
		if paths[path] {
			t.Fatalf("history reused an attempt: %s", path)
		}
		paths[path] = true
		page := r.get(path)
		if page.Code != 200 {
			t.Fatalf("run page: %d", page.Code)
		}
		if strings.Contains(page.Body.String(), "PR #") {
			pr++
		} else {
			branch++
		}
		view := matrixView(t, r, path)
		failures := 0
		for _, job := range view.Jobs {
			if job.Conclusion == "failure" {
				failures++
			}
		}
		var manifest struct {
			ScenarioSymptoms []struct {
				Job     int64
				Symptom string
			}
		}
		if err := json.Unmarshal(readUX01File(t, filepath.Join(checkpoint, "manifest.json")), &manifest); err != nil {
			t.Fatal(err)
		}
		if len(manifest.ScenarioSymptoms) > 0 && (failures != len(manifest.ScenarioSymptoms) || len(view.Lanes) != 1) {
			t.Fatal("job-level symptoms should not produce named test evidence for failed jobs")
		}
		symptoms += len(manifest.ScenarioSymptoms)
		for _, lane := range view.Lanes {
			for _, suite := range lane.Suites {
				for _, test := range suite.Tests {
					recovered := test.Final == "passed" && len(test.RetryMarkers) > 0
					if recovered {
						recoveries++
					}
					p := spec.Expect.Probe
					if run.AtSeconds >= spec.Expect.FixAtSeconds && lane.Index == p.Lane && suite.Invocation == p.Invocation && test.Name == p.Name {
						exposed++
						if recovered {
							postRecoveries++
						}
					}
				}
			}
		}
	}
	e := spec.Expect
	if pr != e.PRRuns || branch != e.TargetBranchRuns || recoveries != e.Recoveries || exposed != e.PostFixExposures || postRecoveries != e.PostFixRecoveries || symptoms != e.JobsWithProvisioningSymptom {
		t.Fatalf("PR=%d branch=%d recoveries=%d post-fix exposures=%d post-fix recoveries=%d symptoms=%d", pr, branch, recoveries, exposed, postRecoveries, symptoms)
	}
}
