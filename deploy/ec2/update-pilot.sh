#!/bin/sh
# Run only on the trusted pilot VM. Pull and check the new image before replacing the active pod.
set -eu

release=ghcr.io/dave-tucker/ovn-mitt:master
live=localhost/ovn-test-dashboard:pilot
manifest=/etc/ovn-ci-pilot/pod.yaml
state=/var/lib/ovn-ci-release

# A merge may publish images before the operator provisions production credentials.
[ -s "$manifest" ] || exit 0
install -d -m 0700 "$state"
exec 9>"$state/lock"
flock -n 9 || exit 0

podman pull --quiet "$release"
candidate=$(podman image inspect --format '{{.Id}}' "$release")
previous=$(podman image inspect --format '{{.Id}}' "$live")
[ "$candidate" != "$previous" ] || exit 0
if [ -f "$state/rejected-image" ] && grep -Fxq "$candidate" "$state/rejected-image"; then
  echo "Skipping previously rejected image $candidate. See journalctl -u ovn-ci-update."
  exit 0
fi
podman tag "$previous" localhost/ovn-test-dashboard:rollback

healthy() {
  n=0
  while [ "$n" -lt 30 ]; do
    if curl -fsS --max-time 2 -o /dev/null http://127.0.0.1:8080/ &&
       [ "$(podman inspect --format '{{.State.Running}}' ovn-ci-pilot-worker)" = true ]; then
      return 0
    fi
    n=$((n + 1))
    sleep 2
  done
  return 1
}

# Keep the PVC and existing secrets. Do not remove volumes as part of a release.
apply_image() {
  podman tag "$1" "$live" && podman kube play --replace --pull=never "$manifest"
}

if apply_image "$candidate" && healthy; then
  rm -f "$state/rejected-image"
  printf 'Deployed image %s\n' "$candidate"
  exit 0
fi

printf '%s\n' "$candidate" > "$state/rejected-image"
printf 'Deployment failed for %s. Restoring %s.\n' "$candidate" "$previous" >&2
if ! apply_image "$previous" || ! healthy; then
  echo 'Rollback failed. Operator intervention required.' >&2
fi
exit 1
