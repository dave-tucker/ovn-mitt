# OVN-mitt

<img src="tools/branding/ovn-mitt.png" alt="OVN-mitt logo" width="144">

**MITT** stands for **Matrix Insights & Test Trends**. OVN-mitt is the OVN-Kubernetes CI test dashboard.

See the [contributing guide](CONTRIBUTING.md), [governance](GOVERNANCE.md), and [Code of Conduct](CODE_OF_CONDUCT.md).

First local slice: replay a **synthetic** upstream `workflow_job` completion and a normalized report, persist the result in PostgreSQL, and visit a server-rendered run page. The fixture format is provisional, not an assertion about which fields current CI artifacts expose. Absent attempt evidence stays unknown, even on a final pass.

Product and UX decisions are recorded in the [Lean UX foundation](docs/lean-ux-canvas.md). Its ordered UX work plan starts with the deterministic synthetic scenario corpus. The [technical design draft](docs/test-health-dashboard-design.md) describes the evidence model and deployment direction.

## Try it

Prerequisites: running Podman (including a Podman machine on macOS), `kubectl` with Kustomize, OpenSSL, and port 8080 available. From this repository:

```sh
sh dev-up.sh
podman exec test-dashboard-web /dashboard replay /fixtures/job.json /fixtures/report.json
```

Visit **http://127.0.0.1:8080/runs/101/1**. The first test failed twice before passing; the second has only a final outcome. Replaying the same job replaces its report without adding an execution. The fixture setup only previews the comment and needs no GitHub credentials.

The dev overlay runs web and PostgreSQL in one pod for loopback networking, with a separate persistent volume. Replay is an explicit CLI command, not a live webhook listener or continuous worker. `dev-up.sh` provisions a local-only Podman Secret on first use. To stop and remove the pod, keeping observations and credentials:

```sh
podman pod rm -f test-dashboard
```

Run `sh dev-up.sh` again to resume. For a deliberate full reset, remove the pod, then delete **both** `dashboard-pgdata` (Podman volume) and `dashboard-dev` (Podman secret). This deletes all local results.

## Import real E2E job results

With the dev pod running, `gh` authenticated on the host, and `jq` available:

```sh
sh import-run.sh 44209307943 1
```

This imports the main `e2e (...)` matrix jobs, OVN upgrade jobs, and `e2e-dual-conversion` for an exact upstream `ovn-ci` run ID and attempt, following GitHub job-list pagination. The app validates the repository, workflow path, run ID and attempt before writing. Repeating the import updates job status without duplicating jobs. It does not download artifacts, expose host credentials to containers, post comments, or treat the Actions head SHA as a verified tested revision.

Open **http://127.0.0.1:8080/** for the run index. Each imported job links to the exact Actions job. A job with no imported report has a job conclusion but no named test evidence. Successful jobs without reports are not counted as first-try test passes.

## Reproduce the upstream PR #7349 sample

This read-only snapshot uses Python 3 and the host's authenticated `gh`. It runs independently of the fork worker and its database. While the GitHub artifacts are available:

```sh
out="$HOME/.cache/ovn-dashboard-samples/pr-7349"
python3 tools/pr_sample.py --pr 7349 --run 44516506995 --attempt 1 --out "$out"
python3 -m http.server 8081 --bind 127.0.0.1 --directory "$out"
```

Serve only the dedicated output directory, **not the app repository**. `observations.json` contains the normalized suites, individual spec outcomes, timing, observed retry markers and source artifact IDs. The page is self-contained and also opens directly from disk. Full and compact JUnit files are alternative representations, not separate executions. Missing retry markers do not establish first-try success. This is a historical run from before the PR merged. The adapter also supports the [merged workflow](https://github.com/ovn-kubernetes/ovn-kubernetes/pull/7349): named main-matrix invocations (such as `network-segmentation/` and `cluster-network-connect/`), nested upgrade invocations (such as `nodes-first/shard-conformance/`), and dual-stack conversion artifacts without a matrix index. Matrix indices can repeat across job families in the same run, so the dashboard filters by artifact ID. Conversion artifacts have `"index": null` in normalized JSON.

Run adapter checks with `python3 -m unittest discover -s tools`.

## GitHub App integration

For upstream rollout, start with the [read-only production pilot plan](docs/production-pilot.md), including a draft installation request for maintainers.

For event-driven ingestion, use the opt-in [GitHub App setup guide](docs/github-app.md). The `dev-app` overlay runs a signed webhook receiver and a PostgreSQL-backed worker against the fork with a dedicated read-only installation. Production can optionally post a PR comment; the fixture and fork overlays do not.

## Developer checks

```sh
go test ./...
go vet ./...
kubectl kustomize deploy/overlays/dev
```

Developer checks use Python 3 for deterministic fixture generation and JUnit parsing. Set `TEST_DATABASE_URL` to a scratch PostgreSQL connection when running `go test ./...` to include the webhook → worker → simulated GitHub integration tests, including the [UX-01 offline replay](docs/ux/01-synthetic-scenario-corpus.md#run-the-first-case). The live worker ingests Ginkgo JUnit artifacts and exposes `/runs/{run}/{attempt}/junit/` plus normalized `observations.json` beneath it. Not yet implemented: trends, issue drafts, retention, periodic missed-delivery reconciliation, or cluster production manifests. Validate real reports before extending the evidence model.
