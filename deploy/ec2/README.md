# Single-VM production pilot (us-east-1)

`host.yaml` provisions a dedicated VPC, one ARM64 Ubuntu Server 24.04 LTS `t4g.small` (standard CPU credits), a 25 GiB encrypted gp3 root disk, and an Elastic IP. No load balancer or NAT gateway. SSH uses an IAM-authorized EC2 Instance Connect Endpoint and the dedicated operator key; port 22 is not public. The VM has no AWS instance credentials. Approximate base cost is $18/month before traffic, DNS, backups, and tax (730 hours). The single VM is not highly available. The retained root volume is not a backup; record its ID and delete it separately after approved teardown.

## Preserve the stack from pruning

When deploying this pilot in an account managed by the pruner, pass
`--tags "pruner-preserve=${PRUNER_PRESERVE}"` to `aws cloudformation deploy` so the
**stack itself** carries the tag. Set `PRUNER_PRESERVE` to `<owner-kerberos-id>-never`
or `<team-email>-never` in your local environment. A date in this tag is
informational; it does not automatically resume pruning. Verify the stack tag
after deployment:

```sh
aws cloudformation describe-stacks --region us-east-1 \
  --stack-name ovn-ci-dashboard-pilot \
  --query 'Stacks[0].Tags[?Key==`pruner-preserve`].Value | [0]' --output text
```

## Connect to the host

Read `InstanceId`, `PublicIPv4`, and `ConnectEndpointId` from the `ovn-ci-dashboard-pilot` CloudFormation stack. Verify the SSH host fingerprint against the EC2 console output before trusting it. With the stack's dedicated SSH key, connect using:

```sh
ssh -i ~/.ssh/ovn-ci-dashboard-pilot \
  -o "ProxyCommand=aws ec2-instance-connect open-tunnel --region us-east-1 --instance-id $instance --instance-connect-endpoint-id $endpoint" \
  "ubuntu@$public_ipv4"
```

## Stage and run the pod

Build the `localhost/ovn-test-dashboard:pilot` image for linux/arm64 and load it into **rootful** Podman on the host. Put the deployment files under `/opt/ovn-ci-pilot`. Do not copy the fork development secrets. The production [`pilot.yaml`](pilot.yaml) expects these Kubernetes Secret objects, rendered from root-only local files on the host:

| Secret | Keys |
| --- | --- |
| `ovn-ci-pilot-db` | `password`, `database-url` (use `127.0.0.1` and `sslmode=disable` inside the pod only) |
| `ovn-ci-pilot-webhook` | `webhook-secret` (exact HMAC bytes, no trailing newline) |
| `ovn-ci-pilot-app` | `app-id`, `private-key` (fresh production GitHub App) |

Feed the secret documents plus `pilot.yaml` to `sudo podman kube play -` without logging rendered secrets. Use a pinned image digest or a verified OCI archive for each release and retain the preceding image for rollback. Before reboot testing, set up a systemd-managed kube unit with a root-only manifest and a credential rotation procedure. The worker cannot ingest upstream until the App is installed. Leave PR comments disabled. Use separate fork-targeted manifests and volumes for a webhook rehearsal; do not mix fork and upstream state.

The [Caddyfile](Caddyfile) configures TLS for the selected hostname. After the DNS A record points to the stack's `PublicIPv4`, set `PILOT_HOSTNAME` in `/etc/ovn-ci-pilot/edge.env` (for example, `PILOT_HOSTNAME=dashboard.example.org`), pull a reviewed Caddy image and tag it `localhost/ovn-ci-caddy:pilot`, install `ovn-ci-edge.service` in `/etc/systemd/system`, and run `sudo systemctl daemon-reload && sudo systemctl enable --now ovn-ci-edge.service`. The unit uses host networking for the loopback upstream and named volumes for TLS data. That config exposes only the signed webhook POST and the read-only dashboard pages, favicon, and normalized JSON downloads (GET and HEAD). Other requests return 404. Do not expose ports 5432 or 8080 through the security group.

## Continuous deployment after merge

[CI](../../.github/workflows/ci.yml) runs on PRs and `main`. Only a passing build on `main` publishes an ARM64 commit image to `ghcr.io/dave-tucker/ovn-mitt`, then promotes the current head to `:main`. PRs get no write token, deployment key, or access to the VM. Configure the repository ruleset to require **Lint, test, and build (ARM64)** on PRs before relying on the promotion gate.

One-time operator setup (after the first successful publish and after the pilot pod is configured and healthy):

1. Verify the GHCR package is **Public** in package settings so the VM can pull without credentials. GitHub may create the first package version as private even though the repo is public. Restrict package write access to the trusted release workflow and operators.
2. Create `/etc/ovn-ci-pilot/pod.yaml` as a root-owned `0600` manifest from `pilot.yaml`; keep Secret objects separate in Podman and retain `localhost/ovn-test-dashboard:pilot` as the active local image tag. Confirm the app has an agreed backup and reboot procedure separately.
3. Install `update-pilot.sh` as `/opt/ovn-ci-pilot/update-pilot.sh` (root-owned, mode `0755`) and install `ovn-ci-update.service` and `ovn-ci-update.timer` in `/etc/systemd/system`. Run `sudo systemctl daemon-reload`, then `sudo systemctl start ovn-ci-update.service` and verify `sudo journalctl -u ovn-ci-update.service` before running `sudo systemctl enable --now ovn-ci-update.timer`.

The VM checks the release tag every two minutes, resolves it to a local image ID before replacement, and uses `podman kube play --replace` without removing the PVC. The script checks the dashboard and worker process and attempts an image rollback if readiness fails; this is not a webhook-ingestion check or a database migration rollback. To pause releases, stop the timer. To retry a rejected image after repair, remove `/var/lib/ovn-ci-release/rejected-image` while the timer is stopped. Inspect failures in the unit journal. Never treat an Actions publish as confirmation that the VM has deployed the image.

## Before the upstream install

Follow the [pilot readiness plan](../../docs/production-pilot.md): verify a real fork delivery across the hosted HTTPS endpoint, appoint an operator, configure backup and rehearse restore, and agree retention and audience. Pause by removing the public webhook route and stopping the worker; suspend the installation if applicable. Do not delete the named volume or EC2 stack to pause ingestion.
