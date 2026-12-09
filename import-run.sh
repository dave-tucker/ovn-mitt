#!/bin/sh
# Fetch on the host: the dashboard container never needs your gh credentials.
set -eu
case ${1:-} in ''|*[!0-9]*) echo 'usage: sh import-run.sh RUN_ID ATTEMPT' >&2; exit 2;; esac
case ${2:-} in ''|*[!0-9]*) echo 'specify a numeric run attempt' >&2; exit 2;; esac
repo=${GITHUB_TARGET_REPOSITORY:-ovn-kubernetes/ovn-kubernetes}
api="repos/$repo/actions/runs/$1/attempts/$2"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
gh api "$api" > "$dir/run.json"
gh api --paginate --slurp "$api/jobs?per_page=100" > "$dir/pages.json"
jq -n --slurpfile run "$dir/run.json" --slurpfile pages "$dir/pages.json" '{run:$run[0], jobs:[$pages[0][] | .jobs[]]}' > "$dir/input.json"
podman exec -i test-dashboard-web /dashboard import-jobs "$1" "$2" < "$dir/input.json"
