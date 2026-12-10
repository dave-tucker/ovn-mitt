# Production pilot: upstream evidence collection

**Recommendation:** Prepare a read-only production pilot, separate from the fork installation. Ask for a repo-scoped installation once the HTTPS receiver and operational checks are ready. The dashboard is publicly readable; keep outreach to a small research cohort initially. Do not request enterprise-wide access or GitHub write permissions. This is a standard readiness check: the installation is reversible, but the endpoint, data retention, and ownership need to work before upstream CI becomes a dependency.

## App registration and installation request

- Prefer an App owned by the team or organization that will operate it. If the owner and installer are different organizations/accounts, confirm the App’s installability and the installing org’s approval policy first. Do not reuse the existing fork development App, credentials, or database.
- Installation scope: **Only select repositories → `ovn-kubernetes/ovn-kubernetes`**.
- Repository permissions: **Actions: read-only**; **Metadata: read-only** (implicit). No code, checks, pull request, issue, or organization write access. No user OAuth for this pilot.
- Subscribe to **Workflow job** and **Workflow run**. Set the webhook URL to `https://<pilot-host>/webhooks/github`. Use a fresh webhook secret and App key; terminate TLS at a trusted ingress and forward the raw body and GitHub headers unchanged.
- Configure both services with `GITHUB_TARGET_REPOSITORY=ovn-kubernetes/ovn-kubernetes` and explicitly set `POST_PR_COMMENTS=false` on the worker. Keep the webhook secret with the receiver and the App key with the worker. The receiver, worker, and database should use a dedicated pilot environment. Do not expose PostgreSQL.

### Draft request for repository maintainers

> Could we pilot an Actions-read-only GitHub App installed only on `ovn-kubernetes/ovn-kubernetes`? It would receive workflow-job and workflow-run events and store normalized E2E JUnit observations for a CI evidence explorer. It will not modify the repository, trigger or rerun CI, post comments, or open issues. We’d share links with a small group of contributors and maintainers to check whether the evidence helps them investigate CI failures and monitor fixes. We’ll identify the operating owner and the retention policy before enabling ingestion. You can suspend or remove the installation to stop access at any time.

## Readiness and rollout

| Stage | Must pass before advancing | Status |
| --- | --- | --- |
| 0. Prepare the host | Named operator and repo approver; a reproducible release image; public HTTPS webhook and read-only dashboard access; dedicated PostgreSQL with backup/restore and agreed retention; secrets isolated; monitoring and rollback rehearsed. | Not confirmed. This checkout has development overlays, not a production deployment. |
| 1. Exercise the deployed path on the fork | Using the separate **development** App, verify a real GitHub delivery receives a 2xx, the queue reaches `done`, and exact run/attempt evidence appears. Check redelivery, credential failure visibility, and that a late/missing report is shown honestly. No public database or dashboard write routes. | Live worker reconciliation and JUnit ingestion passed on the fork; the publicly reachable webhook path has not been verified. |
| 2. Install upstream and ingest quietly | Repo owner approves only the named repo and read permissions. Observe a small sample of actual upstream jobs and attempts; compare results with Actions, including a missing or late report where available. Confirm no unexpected write behavior. | Pending. |
| 3. Invite a research cohort | Maintainers can open stable links without installation credentials. Pages distinguish job status, report availability, and spec outcomes. Confirm stored/displayed data and retention meet the agreed disclosure policy. | Pending. |

Start collection without comments, recommendations, alerts to public channels, user tracking, or mutations. Process new upstream completions first; backfill a small, explicit list of attempts only after verifying ingestion and expected load. A missed completion may be reconciled with `reconcile-run RUN_ID ATTEMPT`; that command does not reset an existing failed or completed queue row. For redrive procedures see [GitHub App operations](github-app.md). Capture reports promptly: a live fork rerun made earlier artifacts unavailable even though job metadata survived.

## Operations and stop conditions

- For the first two business days, the named operator checks GitHub delivery failures, oldest pending item, terminal failures, repeated attempts, and the time from CI completion to usable observations. Spot-check exact attempt IDs and report readiness against GitHub rather than treating an artifact-count mismatch as a CI failure. Confirm the queue can drain during a busy CI period. Define the alert thresholds with the operator before rollout; there is no production monitoring configured in this repo today.
- Store the normalized observations and source IDs needed for research. Do not retain raw webhook bodies, raw job logs, or original ZIPs for the pilot. Confirm the retention window, backup access, and a deletion procedure before collection. Keep interview notes separate from CI evidence; gather feedback through opt-in sessions, not telemetry by default.
- **Hold** if public delivery has not been verified, evidence is attached to the wrong run or attempt, intended evidence is exposed outside the agreed audience, credentials leak, or there is no owner able to monitor and stop the service. Do not add GitHub write permissions to compensate for an operational gap.
- **Stop:** Suspend or remove the installation and disable the webhook receiver route; stop the worker, which also stops any use of already minted tokens. Retain or delete the pilot database according to the agreed policy. For suspected compromise, revoke/rotate the App key and webhook secret. Rehearse pause, rollback, and restore before upstream installation.

## Research scope

Run the [evidence-explorer walkthrough](ux/evidence-explorer-review.md) with a small group of contributors and maintainers. Give participants one recent upstream run link and one scenario with known outcomes from the offline corpus. Ask them to find the first failed attempt, explain what a missing report permits them to say, and decide what evidence would justify resolving a monitored candidate. Record mistaken cause attributions and what evidence they needed but could not find. Use that to prioritize the first production explorer changes; no policy thresholds or product analytics are required to start.

**Open inputs:** hosting cluster or runtime and HTTPS hostname; pilot operator and upstream installation approver; pilot data retention and viewer-access policy. No production App, deployment, or install request has been created by this document.
