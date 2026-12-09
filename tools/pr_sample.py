"""Build a local, offline-readable dashboard from an exact upstream PR run attempt.

Uses gh on the host only. Stores normalized observations, not Actions credentials
or raw test logs. This adapter recognizes the OVN CI Ginkgo JUnit artifacts.
"""
import argparse
import base64
import concurrent.futures
import io
import json
import math
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import xml.etree.ElementTree as ET
import zipfile
from datetime import datetime

REPO = 'ovn-kubernetes/ovn-kubernetes'
RETRY = re.compile(r'^Attempt #(\d+) Failed\.\s+Retrying ↺ @ ', re.MULTILINE)


def gh(*args):
    return subprocess.check_output(['gh', *args])


def api(path):
    return json.loads(gh('api', f'repos/{REPO}/{path}'))


def pages(path, field):
    result = json.loads(gh('api', '--paginate', '--slurp', f'repos/{REPO}/{path}?per_page=100'))
    return [v for page in result for v in page[field]]


def seconds(value):
    if value is None:
        return None
    n = float(value)
    if not math.isfinite(n) or n < 0:
        raise ValueError('invalid duration')
    return n


def parse_archive(data):
    """Prefer the full report over its compact sibling per invocation, not per job."""
    groups = {}
    if len(data) > 50 << 20:
        raise ValueError('oversized JUnit archive')
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        if len(archive.infolist()) > 1024 or sum(i.file_size for i in archive.infolist()) > 256 << 20:
            raise ValueError('oversized archive contents')
        for info in archive.infolist():
            path = PurePosixPath(info.filename)
            if path.suffix == '.xml' and path.name.startswith('junit'):
                groups.setdefault(str(path.parent), []).append(info)
        if not groups:
            raise ValueError('empty JUnit artifact')
        runs = []
        for folder, entries in sorted(groups.items()):
            full = [i for i in entries if i.filename.endswith('_report.xml')]
            chosen = full or entries
            if len(chosen) != 1:
                raise ValueError(f'ambiguous reports for {folder}')
            info = chosen[0]
            if info.file_size > 100 << 20:
                raise ValueError('oversized XML report')
            root = ET.fromstring(archive.read(info))
            suites = list(root.iter('testsuite'))
            if not suites:
                raise ValueError('no suites in report')
            for suite in suites:
                run = dict(invocation=folder, suite=suite.get('name'), seconds=seconds(suite.get('time')),
                           report=info.filename, skipped=0, hooks=0, tests=[])
                for case in suite.findall('testcase'):
                    name = case.attrib['name']
                    if not name.startswith('[It] '):
                        run['hooks'] += 1
                        continue
                    state = case.get('status')
                    if state in ('skipped', 'pending') or case.find('skipped') is not None:
                        run['skipped'] += 1
                        continue
                    if case.find('failure') is not None or case.find('error') is not None:
                        state = 'failed'
                    # Only positive retry evidence. A compact/final pass alone
                    # cannot establish first-try success or zero retries.
                    attempts = sorted({int(i) for i in RETRY.findall(case.findtext('system-err', ''))})
                    run['tests'].append(dict(name=name[5:], final=state or 'unknown',
                                             seconds=seconds(case.get('time')), retryMarkers=attempts))
                runs.append(run)
    return runs


def is_e2e_job(name):
    return (name.startswith(('e2e (', 'Upgrade OVN from Base to PR branch based image ('))
            or name == 'e2e-dual-conversion')


def select_artifacts(artifacts, run, attempt):
    indexed = re.compile(rf'junit-(.+)-{run}-{attempt}-([0-9]+)')
    conversion = 'DualStack-conversion-shared'
    for a in artifacts:
        if a['expired']:
            continue
        if a['name'] == f'junit-{conversion}-{run}-{attempt}':
            yield a, conversion, None
        elif match := indexed.fullmatch(a['name']):
            yield a, match[1], int(match[2])


def collect(pr, run, attempt):
    checks = json.loads(gh('pr', 'view', str(pr), '-R', REPO, '--json', 'title,url,statusCheckRollup'))
    link = f'https://github.com/{REPO}/actions/runs/{run}'
    if not any(c.get('detailsUrl', '').startswith(link + '/job/') for c in checks['statusCheckRollup']):
        raise ValueError('PR checks do not link to requested run')
    meta = api(f'actions/runs/{run}/attempts/{attempt}')
    if (meta['repository']['full_name'], meta['path'], meta['id'], meta['run_attempt']) != (REPO, '.github/workflows/test.yml', run, attempt):
        raise ValueError('not the requested upstream ovn-ci attempt')
    jobs = []
    for j in pages(f'actions/runs/{run}/attempts/{attempt}/jobs', 'jobs'):
        if j['run_id'] != run or j['run_attempt'] != attempt:
            raise ValueError('job belongs to another attempt')
        if is_e2e_job(j['name']):
            duration = None
            if j['started_at'] and j['completed_at']:
                duration = (datetime.fromisoformat(j['completed_at'].replace('Z','+00:00')) - datetime.fromisoformat(j['started_at'].replace('Z','+00:00'))).total_seconds()
            jobs.append(dict(id=j['id'], name=j['name'], conclusion=j['conclusion'] or j['status'], seconds=duration))
    selected = list(select_artifacts(pages(f'actions/runs/{run}/artifacts', 'artifacts'), run, attempt))
    if not selected:
        raise ValueError('no matching JUnit artifact for this run attempt')

    def ingest(pair):
        a, lane, index = pair
        if a['size_in_bytes'] > 50 << 20 or a['workflow_run']['id'] != run:
            raise ValueError(f'unavailable or mismatched artifact {a["id"]}')
        suites = parse_archive(gh('api', f'repos/{REPO}/actions/artifacts/{a["id"]}/zip'))
        return dict(lane=lane, index=index, artifact=a['id'], suites=suites)

    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:
        lanes = sorted(pool.map(ingest, selected),
                       key=lambda l: (l['index'] is None, l['index'] or 0, l['lane'], l['artifact']))
    return dict(pr=pr, run=run, attempt=attempt, title=checks['title'], prURL=checks['url'], runURL=link,
                conclusion=meta['conclusion'], jobs=jobs, lanes=lanes)


def publish(data, out):
    out.mkdir(parents=True, exist_ok=True)
    payload = json.dumps(data, separators=(',', ':'), allow_nan=False)
    (out/'observations.json').write_text(payload)
    template = Path(__file__).with_name('pr_sample.html').read_text()
    mark = Path(__file__).with_name('branding') / 'mitt-mark.svg'
    mark_url = 'data:image/svg+xml;base64,' + base64.b64encode(mark.read_bytes()).decode('ascii')
    template = template.replace('%%MARK_URL%%', mark_url)
    # Script data must not be terminable by a test name containing markup.
    (out/'index.html').write_text(template.replace('%%DATA%%', payload.replace('<', '\\u003c')))


if __name__ == '__main__':
    if sys.argv[1:] == ['--parse-stdin']:
        # Untrusted CI output: no extraction, credentials, or raw logs in results.
        import resource
        if sys.platform.startswith('linux'):  # Enforced in the worker container; unsupported on macOS.
            resource.setrlimit(resource.RLIMIT_AS, (768 << 20, 768 << 20))
        resource.setrlimit(resource.RLIMIT_CPU, (25, 25))
        json.dump(parse_archive(sys.stdin.buffer.read((50 << 20) + 1)), sys.stdout, allow_nan=False)
        sys.exit(0)
    p = argparse.ArgumentParser(description=__doc__)
    for arg in ['pr', 'run', 'attempt']:
        p.add_argument('--'+arg, type=int, required=True)
    p.add_argument('--out', type=Path, required=True)
    args = p.parse_args(); data = collect(args.pr,args.run,args.attempt); publish(data,args.out)
    print(f'{len(data["lanes"])} artifacts ingested; open {args.out / "index.html"}')
