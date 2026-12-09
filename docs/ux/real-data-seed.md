# UX-01 companion: first post-merge real-data cohort

This sample is for checking what the upstream workflow reports and seeding a realistic test catalog. The [synthetic corpus](01-synthetic-scenario-corpus.md) is separate: its outcomes and event ordering are known by construction.

## Cohort

Source: `ovn-kubernetes/ovn-kubernetes` / `.github/workflows/test.yml`. Start after [PR #7349](https://github.com/ovn-kubernetes/ovn-kubernetes/pull/7349) merged at `2026-12-02T18:50:41Z`. From the Dec 3 census, take PR runs **started after the merge** whose exact attempt had a terminal success/failure conclusion and at least one live JUnit artifact. Exclude cancelled and in-progress attempts. Keep an earlier completed attempt when a later attempt has no reports; do not merge evidence across attempts.

| PR | Run | Attempt | Expected JUnit artifacts |
| ---: | ---: | ---: | ---: |
| 6473 | 47094515846 | 1 | 42 |
| 7319 | 47092375921 | 1 | 40 |
| 6638 | 47092027830 | 1 | 40 |
| 6965 | 47092022615 | 1 | 39 |
| 7348 | 47091786636 | 1 | 40 |
| 7461 | 47084777869 | 1 | 40 |
| 7460 | 47073391397 | 1 | 40 |
| 7246 | 47061094516 | 1 | 40 |
| 7346 | 47038836178 | 1 | 40 |
| 7245 | 46976566287 | 1 | 40 |
| 7457 | 46971557213 | 1 | 39 |
| **Total** | | **11** | **440** |

One concrete check on the first focused scenario: [run 47094515846](https://github.com/ovn-kubernetes/ovn-kubernetes/actions/runs/47094515846/attempts/1) concluded successfully, and its [EVPN report](https://github.com/ovn-kubernetes/ovn-kubernetes/actions/runs/47094515846/artifacts/15721486878) contains a final pass with a retry marker. This is evidence of an observed recovery, not a historical flake rate or an inferred root cause.

## Storage and use

The capture reconciled all 440 artifact IDs with no errors: 623 suite records and 97,236 reported spec executions, including 86 final passes with positive retry evidence. These are observation counts, not unique specs or a flake-rate estimate.

The local capture root is `$HOME/.cache/ovn-dashboard-samples/ux-01-seed-2026-12-03/`. The manifest identifies each exact PR and Actions attempt, the tracked jobs, and every selected artifact by ID, archive name, normalized file path, and expiry. Normalized files contain Ginkgo suite and test observations from the production parser; ZIPs, raw logs, and credentials are not stored. Compare the manifest with the files and `capture-errors.json` before counting coverage. This folder is not a durable shared archive and is not checked into the repository. In the downstream smoke check, a rerun hid the previous attempt's artifacts before their advertised expiry; capture exact attempts promptly rather than relying on expiry metadata alone.

For a first catalog, extract observed suite/spec names and per-lane volume from sources with recorded IDs. Keep suite invocations distinct, retain the job and test outcomes separately, and do not treat the Actions head SHA as a verified tested revision. This short, artifact-selected cohort is not a reliability baseline: a missing report cannot prove a test passed or did not run, and absence of retry markers is not proof of first-try success.
