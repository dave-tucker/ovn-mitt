"""Validate a trusted local OVN Mitt seed and emit a transactional psql import."""
import argparse
import base64
from datetime import datetime
import json
from pathlib import Path
import sys

from pr_sample import REPO, is_e2e_job, select_artifacts


def positive(value):
    return type(value) is int and 0 < value < 2**63


def timestamp(value):
    dt = datetime.fromisoformat(value)
    if dt.utcoffset() is None:
        raise ValueError('timestamp must include its UTC offset')
    return dt


def load_seed(root, allow_capture_errors=False):
    manifest = json.loads((root/'manifest.json').read_text())
    error_file = root/'capture-errors.json'
    failed = {e['artifact'] for e in json.loads(error_file.read_text())} if error_file.exists() else set()
    if failed and not allow_capture_errors:
        raise ValueError('incomplete capture; retry downloads or explicitly pass --allow-capture-errors')
    skipped = set()
    if manifest['repository'] != REPO:
        raise ValueError('unexpected seed repository')
    runs = []
    attempts, artifact_ids = set(), set()
    for entry in manifest['runs']:
        run, attempt, pr = (entry[key] for key in ('run', 'attempt', 'pr'))
        if (not all(positive(n) for n in (run, attempt)) or (pr is not None and not positive(pr))
                or attempt >= 2**31 or (run, attempt) in attempts):
            raise ValueError('invalid or duplicate attempt identity')
        attempts.add((run, attempt))
        if entry['conclusion'] not in ('success', 'failure', 'cancelled'):
            raise ValueError(f'not a terminal workflow attempt: {run}/{attempt}')
        jobs = []
        job_ids = set()
        changed = timestamp(entry['createdAt'])
        for job in entry['jobs']:
            if not positive(job['id']) or job['id'] in job_ids or not is_e2e_job(job['name']):
                raise ValueError(f'invalid or duplicate job identity: {run}/{attempt}')
            job_ids.add(job['id'])
            if job.get('completed_at'):
                changed = max(changed, timestamp(job['completed_at']))
            jobs.append({k: job[k] for k in ('id', 'name', 'status', 'conclusion')})
        artifacts = []
        for art in entry['artifacts']:
            aid = art['artifact']
            matches = list(select_artifacts([dict(name=art['name'], expired=False)], run, attempt))
            if (not positive(aid) or aid in artifact_ids or not matches or
                    matches[0][1:] != (art['lane'], art['index'])):
                raise ValueError(f'invalid or duplicate artifact identity: {run}/{attempt}')
            artifact_ids.add(aid)
            relative = f'{run}-{attempt}/{aid}.json'
            if art['file'] != relative:
                raise ValueError(f'unexpected artifact path: {aid}')
            path = root / relative
            if aid in failed and not path.exists():
                skipped.add(aid)
                continue
            if path.resolve() != root.resolve() / relative or path.stat().st_size > 32 << 20:
                raise ValueError(f'invalid artifact file or size: {aid}')
            suites = json.loads(path.read_text())
            if not isinstance(suites, list) or not suites or not all(
                isinstance(s, dict) and isinstance(s.get('tests'), list) and isinstance(s.get('invocation'), str)
                for s in suites
            ):
                raise ValueError(f'invalid normalized suites: {aid}')
            artifacts.append(dict(id=aid, lane=art['lane'], index=art['index'], suites=suites))
        runs.append(dict(run=run, attempt=attempt, pr=pr, conclusion=entry['conclusion'],
                         changed=changed.isoformat(), jobs=jobs, artifacts=artifacts))
    if not runs:
        raise ValueError('seed contains no attempts')
    if skipped != failed:
        raise ValueError('capture errors do not match missing artifact files')
    return runs, len(skipped)


def write_sql(runs, out):
    # Encode each payload as one base64 line so values cannot change SQL or COPY framing.
    out.write('BEGIN;\nCREATE TEMP TABLE ovn_seed (encoded text) ON COMMIT DROP;\nCOPY ovn_seed FROM STDIN;\n')
    for run in runs:
        payload = json.dumps(run, ensure_ascii=False, allow_nan=False, separators=(',', ':')).encode()
        out.write(base64.b64encode(payload).decode() + '\n')
    out.write(r'''\.
CREATE TEMP VIEW ovn_seed_runs AS
  SELECT r.* FROM ovn_seed CROSS JOIN LATERAL
    jsonb_to_record(convert_from(decode(encoded, 'base64'), 'UTF8')::jsonb)
    AS r(run bigint, attempt integer, pr bigint, conclusion text, changed timestamptz, jobs jsonb, artifacts jsonb);
INSERT INTO run_attempts (run, attempt, phase, conclusion, event, pr, changed)
  SELECT run, attempt, 3, conclusion, 'pull_request', pr, changed FROM ovn_seed_runs
  ON CONFLICT (run, attempt) DO UPDATE SET pr=excluded.pr
  WHERE run_attempts.pr IS NULL;
INSERT INTO lane_jobs (run, attempt, job, name, status, conclusion, event)
  SELECT run, attempt, j.id, j.name, j.status, coalesce(j.conclusion,''), 'pull_request'
  FROM ovn_seed_runs CROSS JOIN LATERAL jsonb_to_recordset(jobs)
    AS j(id bigint, name text, status text, conclusion text)
  ON CONFLICT DO NOTHING;
INSERT INTO junit_artifacts (run, attempt, artifact, lane, matrix_index, suites)
  SELECT run, attempt, a.id, a.lane, a.index, a.suites
  FROM ovn_seed_runs CROSS JOIN LATERAL jsonb_to_recordset(artifacts)
    AS a(id bigint, lane text, index integer, suites jsonb)
  ON CONFLICT DO NOTHING;
DROP VIEW ovn_seed_runs;
COMMIT;
''')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('seed', type=Path)
    parser.add_argument('--allow-capture-errors', action='store_true',
                        help='skip missing artifact files explicitly listed in capture-errors.json')
    args = parser.parse_args()
    runs, skipped = load_seed(args.seed, args.allow_capture_errors)
    # Validate serialization before emitting any SQL.
    for run in runs:
        json.dumps(run, allow_nan=False)
    write_sql(runs, sys.stdout)
    print(f'Prepared {len(runs)} attempts, {sum(len(r["jobs"]) for r in runs)} jobs and '
          f'{sum(len(r["artifacts"]) for r in runs)} artifacts; {skipped} skipped.', file=sys.stderr)
