# UX-02 — Evidence model

**Status:** Draft grounded in [UX-01](01-synthetic-scenario-corpus.md) and the [post-merge seed](real-data-seed.md). See the [domain glossary](../../GLOSSARY.md). This is a model for reading the evidence, not an implemented storage migration or a recommendation policy.

## Identity and provenance

| Layer | Exact observation identity | Comparison boundary |
| --- | --- | --- |
| Workflow | GitHub repository + workflow run ID + run attempt | Group by run ID when presenting reruns. Keep attempts separate. Use the workflow and trigger to establish the population. |
| Job | Repository + run/attempt + Actions job ID | Compare lanes only when the job family and relevant matrix qualifiers are known to match. Keep unknown qualifiers visible. |
| Artifact | Repository + run/attempt + Actions artifact ID | Index is an upload qualifier within a job family, not a cross-run key or a producing job ID. Only attach to an exact job when there is positive evidence of that link; otherwise show the report alongside attempt/job metadata. |
| Invocation and execution | Artifact + selected report path + suite occurrence + testcase occurrence | Keep separate invocations apart even if they share a suite name. Use full suite/spec name and compatible invocation and lane as the first comparison scope; leave ambiguous matches unresolved. A rename does not automatically join histories. |
| Source revision | Preserve the identifiers and their source separately | Actions `head_sha`, PR head, and verified tested revision are not interchangeable. Report same-revision claims only where the tested identity is known; label synthetic equality as scenario truth, not proof the live ingestion can verify it. |

An artifact can lack a matrix index. The seed has 11 such conversion artifacts and 132 suite records with nested invocation paths. Preserve the whole report path; compact/full siblings represent the same invocation and must not count twice. Multiple observations of the same source must not inflate counts. A later attempt, a separate branch run, and a separate test retry are different events.

## Completeness and uncertainty

Track these questions separately: did the workflow/jobs finish, was a report expected for the lane, was it visible, was it readable, and did it contain the named spec? In particular:

- **Not available yet** when the scan was early; later visibility can update evidence for the same attempt.
- **Not observed** at the latest scan; this is not proof a report will never exist or that the job never reached a test. Do not mark a lane as expected to report unless its workflow configuration supports that expectation.
- **Unreadable** when a report is known but unusable; retain provenance of the problem separately from its impact on outcome coverage.
- **Observed** when there are usable named outcomes. A report can be partial; the current parser omits individual skipped names. An observed spec pass plus an empty retry-marker list is not a proven first-try pass.

Report availability and local evidence retention are separate. On the first downstream smoke run, GitHub had confirmed the attempt 1 uploads, but after an all-jobs rerun those artifacts were absent from the run listing and their prior IDs returned 404. The earlier job conclusions were still available. Treat a missing historical artifact as unavailable at scan time, preserve any already-ingested observations and artifact IDs, and do not replace them with attempt 2 data. This is an observed fork behavior, not a guarantee that all GitHub reruns remove earlier artifacts.

A cancellation or job failure without a report does not establish any named test outcome. Incident grouping uses separate job-level symptoms and stays provisional. For a fix check, show observed comparable executions after the change and any coverage gaps, not just a count of later green jobs.

## Walkthroughs to keep as acceptance cases

- **Green with recovery:** job success, workflow success, final pass, and positive retry evidence can all be true together. The initial seed contains 86 such final-pass recovery observations across workflows with mixed conclusions; do not turn this cohort into a reliability estimate.
- **Late artifact:** a completed job can be visible before named outcomes. A later scan adds new evidence to the same attempt. A second cancelled job's missing report does not become a failed or skipped spec.
- **Workflow rerun:** a final failure in attempt 1 and a final pass in attempt 2 preserve both observations; neither implies a positive Ginkgo retry marker. A separate PR or target-branch run belongs to a distinct comparison population even when the displayed test and lane match.
- **Post-fix exposure:** three observed comparable executions with zero observed recoveries is a claim about those three executions, not a guarantee of a fix. Keep branch runs separate from PR runs and show their counts.

## Hand-off to decisions

This model deliberately does not choose thresholds for contributor actions, group symptoms by inferred cause, or make recommendations when evidence is incomplete. UX-03 consumes the available evidence and chooses the language and action policy. Live downstream validation remains an independent check on delivery, report shape, and identity assumptions in the offline corpus.
