#!/bin/sh
# Run from the repository root. The existing Secret is reused after pod recreation.
set -eu
if ! podman secret exists dashboard-dev; then
  password=$(openssl rand -hex 24)
  podman play kube - <<EOF
apiVersion: v1
kind: Secret
metadata:
  name: dashboard-dev
stringData:
  password: "$password"
  database-url: "postgres://postgres:$password@127.0.0.1/postgres?sslmode=disable&connect_timeout=3"
EOF
fi
podman build -t localhost/ovn-test-dashboard:dev .
manifest=$(mktemp)
trap 'rm -f "$manifest"' EXIT
kubectl kustomize deploy/overlays/dev > "$manifest"
podman play kube "$manifest"
