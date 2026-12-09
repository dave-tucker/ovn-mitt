# CI test health dashboard — design draft

**Status:** Proposed for review; no dashboard or workflow changes are implemented. The first release covers the `e2e` matrix of [ovn-ci](https://github.com/ovn-kubernetes/ovn-kubernetes/blob/master/.github/workflows/test.yml), not every job in that workflow. The goal is to answer **“Has this happened outside my PR?”** and **“What evidence should go in an issue?”**, not to decide whether a change is safe to merge.

The accepted product framing, users, workflows, access model, and ordered UX work plan are recorded in the [Lean UX foundation](lean-ux-canvas.md). Where this earlier draft describes only a public read-only dashboard, the newer foundation adds authenticated, team-gated mutations for shared remediation state while keeping evidence publicly readable.

## Three ways in

- **Follow a CI-run link from GitHub.** After each completed PR CI run, the app posts a comment on the PR discussion linking directly to that run's dashboard view. No URL-paste step. Start with failures on the selected revision. For each test, show attempts on this PR, then independent evidence excluding the entire PR. Compare the same lane and target branch first. Keep scheduled and PR histories separate; label evidence from other branches. Show lane incidents even if no test ran. Link red jobs outside the tracked matrix as *history not tracked*. Distinguish running, finished awaiting ingestion, and ingested with no test result.
- **Search for a test.** Show counts, recent changes, and the lanes with mixed outcomes out of the lanes that actually ran the test. A test can be flaky in one lane even if twenty others pass. Show the exposure in those other lanes rather than claiming they are unaffected. Group similar failure excerpts for investigation, but don't require matching errors to recognize mixed results.
- **Open a lane.** Show job success (passed / jobs with a pass or fail conclusion) and retry-free runs (jobs with no test retries / jobs with complete attempt reporting and at least one test executed) separately. Report cancellations and missing data alongside them. Rank contributing tests and recurring infrastructure symptoms; link to affected jobs. A disk-full incident counts once for that job, not once per unexecuted test.

Filters for test, lane, branch, PR, commit, workflow run, job attempt and run population recalculate the displayed counts and denominators. Make comparisons outside the selected PR explicit rather than silently expanding a filter.

## What counts as the same observation?

| Entity | Identity and interpretation |
| --- | --- |
| Test | Suite plus full reported name, including named scenario or parameter. Moving source lines preserves history; renaming a test starts new history. |
| Lane | Use `JOB_NAME` with stable qualifiers for colliding configurations, not the matrix position. For example, distinguish the local dual-stack `shard-conformance` route-advertisement variants and the shared dual-stack `network-segmentation` forwarding vs. ARP/ND flooding variants. Preserve the matrix settings with the observation. |
| Revision | Record the **tested SHA** and, for PRs, the head SHA and target branch. Search by either SHA, but don't pair results from different tested merge commits just because the PR head didn't change. |
| Execution | One invocation of a named test within a suite invocation in a CI job attempt. Store its ordered attempts, job/run identifiers, outcome, and evidence links. An in-job retry is another attempt, not another execution. A separate job rerun is inspectable as a new execution. |

**Mixed test result:** at least one pass and one failure of the same test on the same tested revision in the same lane. Distinguish in-job recovery from mixed outcomes across runs; either order counts. Keep failure location and short sanitized excerpts so reviewers can compare symptoms without inferring a common cause.

**Lane incident:** an observed infrastructure failure, e.g. worker provisioning, disk exhaustion, or KinD startup failure. Group by symptom across jobs and lanes. No retry is required. A **mixed lane result** additionally requires a successful job on the same tested SHA and lane. A red job without supporting evidence is not automatically an infrastructure incident. Keep any test results already reported; count setup failures attributed by the runner to a named test against that test. Never manufacture test failures for a job that didn't run them.

## Counts, trends, and confidence

For the selected population show executions started, final passes, final failures, first-try passes, and total in-job retries. Show interrupted or unknown outcomes separately. First-attempt failure rate uses **known first outcomes** (fail / pass-or-fail); final failure rate uses **known final outcomes** on the same basis. A historical final pass alone does not establish a first-try pass. Report coverage when denominators differ. For jobs with complete attempt history, show **average retries to recovery**: retries taken by tests that failed first and eventually passed, divided by the number of such recoveries. Display the recovery count; no recoveries means *not applicable*, not zero retries.

Compare adjacent windows of **recent eligible executions** for each test/lane and population; show counts and date spans. Independent scheduled runs count independently, even on an unchanged SHA. Use the first execution from an original job for the decline trend: an explicit rerun must not overweight a failure that triggered retries. Reruns still contribute to drill-down counts and mixed-result evidence. Missing first-attempt data isn't a pass.

Keep three signals distinct:

1. **Decline:** Is the recent first-attempt failure rate higher than its baseline? Design candidate: compare two windows of 20 using a beta-binomial model and configurable minimum increase and probability threshold. Show uncertainty or insufficient history. Window size, prior and alert defaults need evaluation; a trend flag is not required to surface a mixed pair.
2. **Flake evidence:** Rank tests using an explainable, configurable weight for recurrence on *distinct tested revisions*. Many retries on one revision do not provide the same evidence as independent mixed pairs on several revisions. Show linked observations first, ranking score second. Do not present the score as a probability that a PR is innocent. The weighting formula remains to be calibrated.
3. **Blast radius:** Show lanes with mixed pairs / lanes with observations, plus exposure per lane. Form each pair *within* a lane before aggregating. Explore broadly without manufacturing flake evidence by pairing a pass in IPv4 with a failure in dual-stack.

## Worked example: green job, actionable issue

On PR A, test X on tested SHA S in lane L reports `fail → fail → pass`. This contributes **one execution, one final pass, zero final failures, zero first-try passes, two retries**, and one recovery after two retries. Its first-attempt failure rate in that selection is 1/1; its final failure rate is 0/1. If the job passes, it contributes to lane success but is not retry-free.

The PR view can link this pair even though the job ended green. Suppose the same lane also has mixed pairs on three other revisions from other PRs targeting the same branch. Test search shows that recurrence separately from this PR and groups comparable errors by location and excerpt. A maintainer selects a group and opens an **editable issue draft** with the test, lane, counts, revisions and representative fail/pass links. For an incident, draft from affected jobs and symptoms instead. Never auto-file an issue.

## Externally hosted web application

GitHub runs CI and hosts the PR discussion; the web application receives events, stores test history and serves the dashboard on its own domain. The GitHub App is the integration identity, not the hosting platform. Only the upstream `ovn-kubernetes/ovn-kubernetes` repository is in production scope. Development can target the maintainer's fork instead, using a separate private App, installation and database; each deployment accepts exactly one configured repository. Restrict the installation and ingestion to that repository; no repository picker, onboarding, or cross-repository queries. A PR into upstream is in scope even if its head branch lives in a fork; CI runs in the fork itself are not. The web app, GitHub App integration, database migrations and deployment configuration live in a separate repository. Only CI reporting changes belong in `ovn-kubernetes`. A versioned test-report format is the interface between them: the consumer must distinguish missing evidence in older formats from a reported zero. No coordinated app and CI deployment is required.

Package the HTTP process and background worker as containers from one application codebase. Keep two storage decisions separate: (1) durable delivery of ingestion work, and (2) a query store for normalized observations and dashboard filters. PostgreSQL is a candidate for the query store. Burst requirement: accept concurrent lane completions without waiting for artifact downloads or parsing, and drain the backlog with multiple worker replicas. Distinct runs on the same SHA are distinct work; deduplicate redeliveries, not commits. Bound fetch concurrency across replicas using GitHub rate-limit feedback; scale parsing separately if it is the bottleneck. Measure oldest pending job age and completion-to-query latency during overlapping runs. Target bring-your-own-container hosting; do not assume CNCF credits, managed Kafka, or a particular cloud free tier. The recommended v1 deployment uses PostgreSQL for both the inbox and query store, without a required broker. Acknowledge after committing the work item; workers claim pending items with short transactions and expiring leases, fetch outside the transaction, and write results idempotently before marking work complete. Start with one worker replica and configurable concurrency. Revisit Kafka if a supported broker becomes available or measurements show that queue contention, rather than GitHub throttling or parsing cost, prevents meeting the freshness target.

### Kubernetes-first deployment model

Define the workloads in Kubernetes YAML in the app repository. The reference single-host deployment must run with `podman play kube`; do not require Compose, a Kubernetes control plane, or an ingress operator. Use separate workload boundaries so retrying ETL or upgrading the dashboard does not restart the database:

| Workload | Kubernetes model | Single-host Podman model |
| --- | --- | --- |
| Web/API | Stateless Deployment and Service; HTTPS endpoint for dashboard and GitHub webhooks | Web pod with a host port behind a TLS reverse proxy |
| Ingestion worker | Separate Deployment using the same image with a worker command; configurable replicas, no inbound Service | Worker pod with bounded concurrency; start with one |
| PostgreSQL (proposed) | Single-instance StatefulSet, internal Service and persistent volume claim, or an external database endpoint | Database pod on a private pod network, with a persistent named volume independent of the pod lifecycle |

Use Kustomize in the app repository to render the manifests. Keep environment and runtime as separate choices: `deploy/base/` holds shared resources and defaults; `deploy/targets/{podman,kubernetes}/` adapts workload kinds, networking and storage; `deploy/overlays/{dev,test,prod}/` selects a target and patches environment settings such as image tags, resource limits and worker concurrency. Do not equate Podman with dev: a single-host production deployment is supported. Start with the combinations actually deployed rather than maintaining every possible pairing.

For example, with dev targeting Podman, run `kustomize build deploy/overlays/dev | podman play kube -`. For a cluster-targeted overlay, apply the rendered resources with `kubectl apply -k <overlay-directory>`. Render each supported overlay in CI; rendering alone does not verify runtime compatibility. Share container settings, configuration keys and secret references where practical; do not assume Podman implements Kubernetes Services or reconciliation. Only the web endpoint should be public. If an environment connects to GitHub, give it its own GitHub App registration, webhook endpoint and webhook secret. Keep the app ID, installation ID and private key scoped to that environment; never reuse the production app's key in dev/test. A second key for the same app is not a permissions boundary. Dev/test default to fixture replay with no live credentials. For live integration, grant non-production apps read-only access and render comment previews without posting. Only the production installation may write upstream PR comments. Overlays reference environment-local Secrets provisioned outside version control; manifests contain no credential values. Validate both a clean Podman startup and a stop/recreate cycle that preserves pending work and observations before calling the bundle portable.

### Event flow

1. CI emits small structured per-lane reports where existing reports are insufficient. A completion event is a notification, not the source of test results: use its repository, run, attempt and job identifiers to fetch metadata and reports. Retry artifact lookup when an event arrives before its report is available.
2. The worker records job outcomes and normalized test attempts in the database. The public, read-only dashboard queries that history and serves a stable permalink scoped to repository, run and attempt. Late reports update that view without changing the link.
3. On workflow completion, a GitHub App uses an installation token to post a short summary and the permalink on the associated PR (via GitHub's issue-comment API). Use one comment per run attempt, updating that comment on redelivery or late data. Do not guess a PR or tracking issue for a scheduled run with no associated discussion. Keep comment permission separate from PR test execution.

**Delivery and recovery:** Subscribe to `workflow_job` for lane updates and `workflow_run` for run summaries. Verify the webhook signature and installed repository before accepting work; acknowledge only after durably recording the delivery. Deduplicate deliveries by ID and upsert observations by their logical identities, so backfill, retries and out-of-order events cannot double-count results. Periodically reconcile recent runs against the Actions API to recover missed events. A run page can show pending reports even after GitHub marks the workflow complete.

Collect job conclusions independently of runner-produced artifacts so an unprovisioned worker doesn't disappear. Treat PR reports as untrusted data: keep publication credentials out of PR jobs, validate inputs and sanitize public excerpts. Reporting must not change test pass/fail behavior.

Retain 90 days of searchable observations, not entire raw logs. Backfill up to 90 days on a best-effort basis and distinguish unavailable history from no failures observed. Aim to publish within minutes of **each lane** finishing; show last update and pending results.

Before choosing formats or a publishing schedule:

- Inspect real artifacts for each suite path, including Ginkgo in-job retries, red and green jobs, partial suites, and job reruns. Verify that outputs from successive suites survive. Identify the smallest reporting change needed and map missing fields to *unknown*.
- Sample historical PR and scheduled runs. Measure recoverable coverage for job outcomes, named tests, first attempts and individual retry evidence separately.
- Measure per-lane completion-to-publication delay under concurrent PRs, GitHub API limits, artifact volume and worker backlog. Check idempotent ingestion across job reruns and late artifacts, plus retention and cleanup at 90 days.
- Replay representative histories to assess noisy decline flags, sparse lanes, and recurrence weighting. Verify every displayed claim can be traced to its inputs before choosing statistical defaults.
