"""Collect a bounded, resumable batch of normalized upstream PR attempts via local gh."""
import argparse
import concurrent.futures
import json
from pathlib import Path
import subprocess
import time

from pr_sample import REPO, is_e2e_job, parse_archive, select_artifacts


TERMINAL = ('success', 'failure', 'cancelled')


def gh_api(path, paginate=False):
    flags = ['--paginate', '--slurp'] if paginate else []
    for i in range(4):
        result = subprocess.run(['gh', 'api', *flags, f'repos/{REPO}/{path}'],
                                capture_output=True, timeout=90)
        if not result.returncode:
            return result.stdout
        error = result.stderr.decode(errors='replace').strip()
        transient = 'error connecting to ' in error or any(
            f'HTTP {code}' in error for code in (500, 502, 503, 504))
        if not transient or i == 3:
            break
        time.sleep(2**i)
    raise RuntimeError(f'{path}: {error}')


def api(path):
    return json.loads(gh_api(path))


def pages(path, key):
    return [v for page in json.loads(gh_api(path, paginate=True)) for v in page[key]]


def write_json(path, payload):
    temporary = path.with_suffix('.tmp')
    temporary.write_text(json.dumps(payload, separators=(',', ':'), allow_nan=False)+'\n')
    temporary.replace(path)


def collect(out, start, end, limit, previous, exclude_incomplete=False):
    out.mkdir(parents=True, exist_ok=True)
    seen = set()
    for seed in previous:
        m = json.loads((seed/'manifest.json').read_text())
        if m['repository'] != REPO:
            raise ValueError('previous seed was not captured from the upstream repository')
        errors = seed/'capture-errors.json'
        if not errors.exists() or (json.loads(errors.read_text()) and not exclude_incomplete):
            raise ValueError(f'finish the incomplete capture at {seed} before excluding it')
        seen.update((r['run'], r['attempt']) for r in m['runs'])
    manifest_path = out/'manifest.json'
    if manifest_path.exists():
        manifest = json.loads(manifest_path.read_text())
        if (manifest['repository'], manifest['start'], manifest['end']) != (REPO, start, end):
            raise ValueError('existing capture does not match requested window')
    else:
        # Process oldest runs first, independently of the API's reverse chronological order.
        runs = pages(f'actions/workflows/test.yml/runs?event=pull_request&created={start}..{end}&per_page=100',
                     'workflow_runs')
        selected = []
        for r in sorted(runs, key=lambda item: (item['created_at'], item['id'])):
            if len(selected) >= limit:
                break
            run = r['id']
            remaining = [a for a in range(1, r['run_attempt']+1) if (run, a) not in seen]
            if not remaining:
                continue
            artifacts = pages(f'actions/runs/{run}/artifacts?per_page=100', 'artifacts')
            for attempt in remaining:
                if len(selected) >= limit:
                    break
                prefix = f'actions/runs/{run}/attempts/{attempt}'
                meta = api(prefix)
                if (meta['id'], meta['run_attempt'], meta['repository']['full_name'], meta['path'], meta['event']) != (
                        run, attempt, REPO, '.github/workflows/test.yml', 'pull_request'):
                    raise ValueError(f'GitHub returned a mismatched attempt: {run}/{attempt}')
                if meta['status'] != 'completed' or meta['conclusion'] not in TERMINAL:
                    continue
                jobs = pages(f'{prefix}/jobs?per_page=100', 'jobs')
                if any((j['run_id'], j['run_attempt']) != (run, attempt) for j in jobs):
                    raise ValueError(f'GitHub returned a mismatched job: {run}/{attempt}')
                jobs = [{k: j[k] for k in ('id', 'name', 'status', 'conclusion', 'started_at', 'completed_at', 'html_url')}
                        for j in jobs if is_e2e_job(j['name'])]
                if not jobs:
                    continue
                prs = {pr['number'] for pr in meta['pull_requests']}
                # Match only the same owner, source branch and SHA against GitHub's commit-associated PRs.
                if not prs and meta.get('head_repository'):
                    head_repo = meta['head_repository']['full_name']
                    for page in json.loads(gh_api(f'commits/{meta["head_sha"]}/pulls?per_page=100', paginate=True)):
                        prs.update(pr['number'] for pr in page
                                   if pr['base']['repo']['full_name'] == REPO and pr['head'].get('repo') and
                                   (pr['head']['repo']['full_name'], pr['head']['ref'], pr['head']['sha']) ==
                                   (head_repo, meta['head_branch'], meta['head_sha']))
                files = []
                (out/f'{run}-{attempt}').mkdir(exist_ok=True)
                for a, lane, index in select_artifacts(artifacts, run, attempt):
                    if a['workflow_run']['id'] != run or not 0 < a['size_in_bytes'] <= 50 << 20:
                        raise ValueError(f'bad metadata for artifact {a["id"]}')
                    files.append(dict(artifact=a['id'], name=a['name'], lane=lane, index=index,
                                      expiresAt=a['expires_at'], file=f'{run}-{attempt}/{a["id"]}.json'))
                selected.append(dict(pr=next(iter(prs)) if len(prs) == 1 else None, run=run, attempt=attempt,
                                     conclusion=meta['conclusion'], createdAt=meta['created_at'], jobs=jobs,
                                     attemptURL=f'https://github.com/{REPO}/actions/runs/{run}/attempts/{attempt}',
                                     artifacts=sorted(files, key=lambda a: a['artifact'])))
        manifest = dict(repository=REPO, start=start, end=end, runs=selected)
        write_json(manifest_path, manifest)

    def capture(artifact):
        path = out/artifact['file']
        try:
            if not path.exists():
                write_json(path, parse_archive(gh_api(f'actions/artifacts/{artifact["artifact"]}/zip')))
        except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired) as err:
            return dict(artifact=artifact['artifact'], error=str(err))
        except Exception as err:
            return dict(artifact=artifact['artifact'], error=type(err).__name__)
        return None

    files = [a for r in manifest['runs'] for a in r['artifacts']]
    with concurrent.futures.ThreadPoolExecutor(max_workers=6) as pool:
        errors = [error for error in pool.map(capture, files) if error is not None]
    write_json(out/'capture-errors.json', errors)
    print(f'{len(manifest["runs"])} attempts; {len(files)-len(errors)}/{len(files)} reports downloaded into {out}')
    if errors:
        raise SystemExit('Capture incomplete; see capture-errors.json and rerun to retry failed downloads.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--start', required=True)
    parser.add_argument('--end', required=True)
    parser.add_argument('--limit', type=int, default=12)
    parser.add_argument('--exclude-seed', type=Path, action='append', default=[])
    parser.add_argument('--exclude-incomplete', action='store_true',
                        help='skip previously reviewed batches with unresolved capture errors')
    args = parser.parse_args()
    if not 1 <= args.limit <= 30:
        parser.error('--limit must be 1–30 attempts')
    collect(args.out, args.start, args.end, args.limit, args.exclude_seed, args.exclude_incomplete)
