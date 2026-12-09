# UX-01 — Synthetic scenario corpus

**Status:** Complete for the initial scope: offline corpus and live downstream smoke verified  
**Parent:** [Lean UX foundation](../lean-ux-canvas.md)  
**Initial upstream workflow SHA:** `63b3cd3afe4c0c1d1d28cb7e33a9b5bd220f64ef`

## Purpose

Define deterministic CI histories that exercise the contributor and maintainer decisions in the Lean UX foundation. The corpus must support fast offline development while preserving the production ingestion boundary closely enough to expose evidence, identity, and completeness problems.

## Existing seams

The repository already supports:

- Synthetic `workflow_job` and normalized report replay
- JUnit artifact parsing
- Simulated GitHub API integration
- Fixture-backed offline run views

The corpus should extend those seams rather than create a separate dashboard-only data path.

## Accepted decisions

### Matrix source

Use a pinned snapshot of the upstream `e2e` matrix rather than fetching the latest workflow during normal fixture generation.

The initial snapshot is sourced from upstream workflow content SHA `63b3cd3afe4c0c1d1d28cb7e33a9b5bd220f64ef`. At that revision, the matrix has 39 explicit include entries.

Requirements:

- Preserve the exact lane definitions and qualifiers in the snapshot.
- Record the upstream content or commit SHA with the snapshot.
- Refresh the snapshot only through an explicit command.
- Review snapshot changes as a normal repository diff.
- Keep previously generated scenarios reproducible when upstream changes.
- Allow scenarios to select lanes semantically without copying matrix definitions.

Live upstream fetching is an update operation, not part of normal generation.

### Corpus layers

Maintain three layers with different purposes:

1. **Focused cases:** a few lanes and tests for exact assertions and edge conditions.
2. **Full-matrix cases:** all pinned lanes with realistic test volume for information-density, navigation, matrix-status, and contributor-flow evaluation.
3. **Longitudinal histories:** multiple PRs, target-branch runs, commits, attempts, and weeks of observations for recurrence, ranking, duration trends, issue state, and weekly-report evaluation.

Do not replace these layers with one giant fixture. Focused cases must remain easy to diagnose, while full-matrix and longitudinal cases expose scale and history problems that tiny fixtures cannot.

### Test catalogs

Use two versioned catalogs:

1. **Authored canonical catalog:** a small set of deliberately named synthetic tests for focused cases and the executable downstream harness.
2. **Imported realistic catalog:** a snapshot of real upstream JUnit suite names, full test names, lane exposure, and test volume for full-matrix and longitudinal histories.

The imported catalog records its source run and is refreshed explicitly. The harness generates outcomes and durations from the catalog; it does not reimplement every upstream E2E test. A smaller executable suite validates GitHub Actions, Ginkgo/JUnit reporting, retries, and artifact ingestion.

### Scenario model

Describe each scenario as a clean baseline plus a timeline of deliberate deviations.

Baseline defaults:

- Every selected test passes on its first attempt.
- Default reported test duration is 500 ms.
- Every selected lane completes and publishes its expected artifact.

Timeline deviations may target a test, lane population, revision, run, attempt, or time window and change:

- Attempt outcomes and final outcome
- Test or job duration
- Job conclusion
- Infrastructure symptom
- Artifact availability or arrival time
- Rerun relationships
- Existing issue and remediation state

Scenario intent must remain readable without inspecting generated events or XML. Most observations should inherit the baseline; anomalies should be attributable to explicit rules.

## First build slice

Start with three focused scenarios. Each should fit in a short fixture and be understandable without opening GitHub Actions logs.

| Scenario | Given evidence | What the replay must preserve |
| --- | --- | --- |
| [Green with recovery](../../fixtures/ux-01/green-with-recovery.json) | One spec fails and recovers within a green job; a second spec passes with no retry evidence. | Keep workflow, job, and test outcomes separate. Only the first spec has positive retry evidence. A green run does not erase it. |
| [Late artifact vs no report](../../fixtures/ux-01/late-artifact.json) | Both jobs have finished. The successful job's report becomes visible only before the workflow-completion scan; a cancelled job never produces a report. | The first checkpoint shows both job conclusions but no named results. The completion scan adds only the successful job's report to the same run attempt. Cancellation alone does not establish an infrastructure incident. |
| [Pass on rerun](../../fixtures/ux-01/workflow-rerun.json) | The same synthetic revision has a final failure in workflow attempt 1 and a pass in attempt 2, on the same test and lane. A different PR has a comparable pass with its own provenance. | Keep both workflow attempts and the independent PR visible. Do not turn the workflow rerun into a Ginkgo retry marker or infer a root cause. |

For the first full-matrix fixture, exercise all lanes in the pinned upstream snapshot. Put one long-running suite on the critical path, a retry on another lane, and a missing report on a third. Use the imported catalog for realistic test names and volume. For the first longitudinal fixture, use three synthetic weeks with at least two PRs and one target-branch run per week. Include repeated evidence for a single test, a distinct infrastructure symptom across multiple jobs, and a post-fix window with explicitly countable exposures. Incidents, issue state, ranking, and fix verification are later consumers of these inputs; the generator does not decide them.

### Scenario format and replay

- Author versioned JSON with human-readable aliases for suites, tests, lanes, runs, and revisions. Reuse the initial authored catalog across the focused cases: start with two specs in one suite. Explicitly declare changes from the clean baseline. Put expected observations next to the changes, but do not let them influence generator output.
- Use a fixed UTC epoch and integer offsets from it for events. Evaluate assertions at explicit observation times, not at wall-clock time. Upstream matrix and test catalog snapshots are pinned inputs; ordinary generation requires neither the network nor credentials.
- Materialize aliases to deterministic identifiers in the synthetic fixture namespace. A workflow rerun reuses the run ID and increments its attempt; independent runs use different run IDs. Jobs and artifacts have their own identifiers. Publish the alias map as part of the bundle. This is identifier allocation for fixtures, not a decision about production test identity (UX-02).
- Emit GitHub-shaped job/run metadata, per-invocation JUnit ZIPs, and a replay manifest with source versions, identifiers, and event ordering. Unavailable-at-a-checkpoint artifacts must not appear in the simulated API list yet. Replay through the same worker/parser as production rather than injecting expected conclusions into the database.
- Keep authored specs and small expectation files in the repo; write generated bundles to a scratch directory. Compare canonical JSON and report contents for repeatability, or fix ZIP entry metadata if comparing archive bytes.

### Real-data seed

The [initial post-merge cohort](real-data-seed.md) is a companion to the scenario specs, not another generator input by default. Import a small, versioned catalog from it deliberately. Record exact source attempts and artifact IDs, and label coverage as *observed executions*; the current normalized data omits skipped spec names, and missing artifacts tell us nothing about the tests they would have contained. Do not copy real outcomes into the synthetic baseline.

## Acceptance criteria

- The first focused scenario regenerates offline twice with identical logical IDs, event order, timestamps, and parsed observations. It runs through the production parser and a fixture-backed ingestion test.
- For each focused case, tests assert both what is visible at each checkpoint and what must not be inferred (first-try pass, named outcome with no report, shared cause, or Ginkgo retry from a workflow rerun).
- One full-matrix replay preserves all pinned lane qualifiers and exercises report volume and uneven lane duration. One longitudinal replay preserves PR/target-branch boundaries and distinguishes recurrent evidence from a single run repeated in a view.
- A new checkout can regenerate fixtures from local inputs. Changing the pinned workflow or imported catalog requires an explicit refresh and a reviewable diff.

## Run the first case

The green-with-recovery fixture emits a completed-attempt snapshot plus a timeline in the manifest.

```sh
bundle=$(mktemp -d)
python3 tools/ux01_bundle.py fixtures/ux-01/green-with-recovery.json "$bundle"
go test -run '^TestUX01GreenWithRecovery$' -v
```

Set `TEST_DATABASE_URL` to a scratch PostgreSQL connection to enable the worker replay subtest. It delivers the generated completion webhook and replays against a local simulated GitHub API twice, with a fresh set of temporary tables each time. The test compares the observations and checks that the workflow and job are green, both tests pass, and only the recovered test has a positive retry marker. Without PostgreSQL, the test still checks byte-for-byte regeneration and runs the production JUnit parser.

## Run the late-artifact case

```sh
bundle=$(mktemp -d)
python3 tools/ux01_bundle.py fixtures/ux-01/late-artifact.json "$bundle"
go test -run '^TestUX01LateArtifact$' -v
```

The bundle has `at-60/` and `at-90/` snapshots. At 60 seconds the worker consumes both job-completion deliveries against an empty artifact list. At 90 seconds it consumes workflow completion against the same run attempt, now with one visible artifact. The PostgreSQL replay checks that the run page initially shows job conclusions without named evidence and that the JUnit view later contains exactly one report. It does not exercise uploads that arrive **after** the workflow-completion scan.

## Run the corpus

`TEST_DATABASE_URL` pointing at scratch PostgreSQL plus `go test -run '^TestUX01' -v` replays all five cases. For any individual case, generate a bundle with `python3 tools/ux01_bundle.py fixtures/ux-01/<case>.json "$bundle"` into an empty directory. Ordinary generation does not use GitHub.

- The **workflow rerun** fixture replays two attempts of one run and a separately sourced PR run; it verifies that the original attempt survives and neither pass acquires a Ginkgo retry marker.
- The [full-matrix fixture](../../fixtures/ux-01/full-matrix.json) preserves all 39 pinned matrix entries; reports cover 36 of its jobs. One known reporting lane loses its report, another records a recovery, and another has over an hour of suite time. Two lanes have no report in the source catalog and are not assigned synthetic spec outcomes.
- The [longitudinal fixture](../../fixtures/ux-01/longitudinal.json) replays three weeks of six PR runs and three target-branch runs across three selected lanes. It has three separate recoveries of a probe spec, two jobs with an authored provisioning symptom and no reports, and three post-change executions of the probe. The provisioning symptom is scenario truth in the bundle manifest, not an assertion that the production parser can infer an incident.

### Explicit snapshot refresh

[`upstream-matrix.json`](../../fixtures/ux-01/upstream-matrix.json) contains the exact `jobs.e2e.strategy.matrix.include` array from the pinned workflow blob. [`observed-catalog.json`](../../fixtures/ux-01/observed-catalog.json) carries 1,469 distinct observed spec names across 37 report-bearing lanes from PR #6638, run `47092027830`, attempt 1. Catalog lanes are matched by published index **and** artifact label for this seed selection; this is not a durable cross-run identity rule. Null lanes mean no source report was captured. The catalog stores names, invocation structure, and volume but not real outcomes, logs, or durations.

To refresh, explicitly extract the include array from the chosen blob into a new versioned matrix file, then run `python3 tools/ux01_catalog.py --matrix <matrix-json> --seed <normalized-seed-dir> --run <run-id> --attempt <attempt> --out <new-catalog-json>`. Review exact qualifiers, unmatched indices, lane exposure, and scenario selectors before switching a scenario to those inputs. Keep old inputs for any scenarios that still reference them.

### Live downstream validation

Use a manual, comment-disabled smoke check on an approved downstream fork: one ordinary pass, one Ginkgo recovery in a green job, and one final failure followed by a manual workflow rerun. Capture attempt 1 and verify the exact artifact IDs and normalized results **before** issuing the rerun, then capture attempt 2. This matters: in the [first fork smoke run](https://github.com/dave-tucker/ovn-kubernetes/actions/runs/47157690504), GitHub no longer listed the first attempt’s three artifacts after the all-jobs rerun, and direct requests using their upload IDs returned 404. First-attempt job metadata still existed.

**Verified Dec 3, 2026:** [downstream PR #6](https://github.com/dave-tucker/ovn-kubernetes/pull/6), [run 47158408853](https://github.com/dave-tucker/ovn-kubernetes/actions/runs/47158408853). The development App read both attempts through `reconcile-run`; the production worker downloaded, parsed, and stored all six reports in scratch PostgreSQL. The two attempts had the same Actions head SHA. Attempt 1’s normalized records were unchanged after importing attempt 2.

| Synthetic lane | Attempt 1 (`failure`) | Attempt 2 (`success`) |
| --- | --- | --- |
| Plain | Passed; no marker (`15752331294`) | Passed; no marker (`15750739674`) |
| Recovery | Passed; marker `[1]` (`15753125896`) | Passed; marker `[1]` (`15753180843`) |
| Rerun | Failed; no marker (`15750284360`) | Passed; no marker (`15751518680`) |

Normalized observations, job metadata, and exact attempt links are at `$HOME/.cache/ovn-dashboard-samples/ux-01-fork-smoke-47158408853/`. The draft PR was closed without posting comments; no upstream repo changes were made.

Run again after relevant upstream workflow or parser changes, not on an automatic schedule without agreement from the fork owner. Do not retain credentials or raw logs. Live delivery over a public webhook URL is a separate deployment validation; the offline cases exercise the signed webhook path without exposing a receiver.
