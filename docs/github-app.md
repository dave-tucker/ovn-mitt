# GitHub App: fork sandbox and production

Use a private, personally owned development App installed only on `dave-tucker/ovn-kubernetes`. A production App should be a **different registration owned by the production organization**, installed only on the upstream `ovn-kubernetes/ovn-kubernetes` repository. Registration owner and installation owner need not be the same organization. Keep separate IDs, PEM keys, webhook secrets, URLs, databases and installation approvals. No OAuth user login, callback URL, PAT or user token is needed by this worker.

## Register the development App

1. Under your personal GitHub **Settings → Developer settings → GitHub Apps**, create a GitHub App. Select **Only on this account**. Supply a homepage and an active webhook URL ending in `/webhooks/github`. GitHub must be able to reach this URL over HTTPS. For local development, forward that path through a trusted HTTPS reverse proxy or development tunnel to `127.0.0.1:8080`; do not expose PostgreSQL. Preserve the raw body and GitHub headers. Don't send live secrets or private payloads through a shared webhook distribution channel.
2. Set a strong random webhook secret. Grant repository **Actions: read-only** (Metadata read is implicit). Subscribe to **Workflow job** and **Workflow run**. Do not grant issue writes to this development registration. Generate/download its App private key, and note the numeric App ID (not the client ID).
3. Install it on **only the fork**. The worker uses the App JWT to discover the installation for the configured repository when refreshing its token. Ensure Actions is enabled on the fork. A PR *from* the fork *into upstream* runs upstream CI and is not a valid test of this installation. For a full test, target a PR at the fork itself, or dispatch a suitable `ovn-ci` run in the fork; these lanes can consume substantial Actions time. Redelivery of a recent signed event is sufficient to exercise delivery deduplication.

## Start a local read-only installation

Start the normal fixture dev setup once (`sh dev-up.sh`) to build the image and create the local PostgreSQL secret, then remove the local pod with `podman pod rm -f test-dashboard`. The opt-in `dev-app` overlay reuses the local port but mounts its **own data volume** for fork results. Never repoint an existing installation's database at another repository. Rebuild the image after source changes.

The repository-root `kustomization.yaml` wraps the fork overlay and reads three ignored inputs under `local/`: `app.pem` (the private key), `webhook-secret` (exact bytes, no trailing newline), and `app.env` (non-secret numeric App ID). Keep file permissions restrictive. Use this format for `local/app.env`, replacing the example value:

```dotenv
GITHUB_APP_ID=12345
```

From the repository root, render **directly** into Podman; the output contains base64-encoded secrets, so do not log or commit it:

```sh
kubectl kustomize . | podman play kube -
```

The `deploy/overlays/dev` fixture path is unchanged and needs no GitHub inputs.

The web container receives the webhook secret, not the PEM; the worker receives the PEM, not the webhook secret. The worker mints short-lived installation tokens restricted to this repository. It never needs the developer's `gh` credentials. In **Advanced → Recent deliveries** on the App, expect 204 for ping or ignored events and 202 for accepted completions. Invalid signatures return 401. Inspect worker logs and the inbox locally:

```sh
podman logs test-dashboard-worker
podman exec test-dashboard-postgres psql -U postgres -c 'select kind,run,attempt,state,tries,last_error from github_inbox order by available desc limit 15'
```

A 202 acknowledges durable enqueue, not completed ingestion. Database leases support restart/retry; a logical job/run completion and a GitHub delivery ID are each unique. After eight processing failures the row is retained as `failed` for operator inspection. Repair the credential/configuration first; a delivery already in the inbox is not reset by GitHub redelivery. For explicit recovery, reset that row's state to `pending`, tries to zero and available to `now()`.

## Production handoff

Start with the [read-only production pilot and installation request](production-pilot.md). Keep the same webhook subscriptions on the organization-owned App. Enable repository **Issues: write** on this App only if maintainers approve PR discussion comments (the issue-comment REST API). Configure the production worker with `GITHUB_TARGET_REPOSITORY=ovn-kubernetes/ovn-kubernetes`, `POST_PR_COMMENTS=true`, its own `GITHUB_APP_SLUG` and public HTTPS `DASHBOARD_URL`. The web process must use the same target repository. The supplied dev overlay cannot post comments. There is no production manifest yet.

A signed `workflow_run.requested` or `workflow_run.in_progress` delivery records the attempt immediately, before jobs or reports exist. Starts never enqueue completion work or regress a completed attempt. The index groups observed attempts by the PR number GitHub supplies; an absent or ambiguous association stays a standalone run. CI phase/conclusion and test result availability are displayed separately. To reconcile a missed start or completion using the installation's read access, run `podman exec test-dashboard-worker /dashboard reconcile-run RUN_ID ATTEMPT`. This does not rerun CI or duplicate completed work.

A `workflow_job.completed` delivery refreshes a single main-matrix, OVN upgrade, or dual-stack conversion E2E job. A `workflow_run.completed` delivery reconciles the E2E jobs for the **exact run attempt** and can publish one link, identified by an App-authored marker, per attempt. No comments for scheduled runs, runs without tracked jobs, or missing/ambiguous PR associations. GitHub sometimes returns an empty `pull_requests` list for fork-origin PRs; the current worker deliberately skips commenting in that case rather than guessing a PR from a SHA. Jobs are still indexed. After saving lane metadata, the worker scans the exact run's artifact pages and selects JUnit names for the delivered attempt, including the dual-stack conversion artifact (which has no matrix index). It downloads each unseen artifact and runs the same bounded Ginkgo parser as the PR snapshot. Parsed suites are keyed by run, attempt and artifact ID, not guessed job ID. Click **Explore JUnit test results** on the run page. A lane delivery can ingest reports available so far; workflow completion scans again. Late uploads after that last scan require explicit reprocessing. Periodic missed-delivery reconciliation and retention remain follow-up work.
