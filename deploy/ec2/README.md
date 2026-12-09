# Single-VM production pilot (us-east-1)

`host.yaml` provisions a dedicated VPC, one ARM64 Ubuntu Server 24.04 LTS `t4g.small` (standard CPU credits), a 25 GiB encrypted gp3 root disk, and an Elastic IP. No load balancer or NAT gateway. SSH uses an IAM-authorized EC2 Instance Connect Endpoint and the dedicated operator key; port 22 is not public. The VM has no AWS instance credentials. Approximate base cost is $18/month before traffic, DNS, backups, and tax (730 hours). The single VM is not highly available. The retained root volume is not a backup; record its ID and delete it separately after approved teardown.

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

The [Caddyfile](Caddyfile) configures TLS for the selected hostname. After the DNS A record points to the stack's `PublicIPv4`, set `PILOT_HOSTNAME` in `/etc/ovn-ci-pilot/edge.env` (for example, `PILOT_HOSTNAME=dashboard.example.org`), pull a reviewed Caddy image and tag it `localhost/ovn-ci-caddy:pilot`, install `ovn-ci-edge.service` in `/etc/systemd/system`, and run `sudo systemctl daemon-reload && sudo systemctl enable --now ovn-ci-edge.service`. The unit uses host networking for the loopback upstream and named volumes for TLS data. That config exposes only the signed webhook route; other requests return 404. Until a viewer access policy is agreed, inspect the dashboard over an SSH local forward. Do not expose ports 5432 or 8080 through the security group.

## Before the upstream install

Follow the [pilot readiness plan](../../docs/production-pilot.md): verify a real fork delivery across the hosted HTTPS endpoint, appoint an operator, configure backup and rehearse restore, and agree retention and audience. Pause by removing the public webhook route and stopping the worker; suspend the installation if applicable. Do not delete the named volume or EC2 stack to pause ingestion.
