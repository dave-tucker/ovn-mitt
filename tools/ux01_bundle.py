"""Generate deterministic UX-01 fixture bundles and API snapshots offline."""
import argparse
from datetime import datetime, timedelta
import hashlib
import io
import json
from pathlib import Path
import xml.etree.ElementTree as ET
import zipfile

from ux01_catalog import ARTIFACT_KEYS, matrix_label


REPO = 'ovn-kubernetes/ovn-kubernetes'
WORKFLOW = '.github/workflows/test.yml'


def timestamp(epoch, offset):
    start = datetime.fromisoformat(epoch.replace('Z', '+00:00'))
    return (start + timedelta(seconds=offset)).isoformat().replace('+00:00', 'Z')


def write_json_files(out, files):
    out.mkdir(parents=True, exist_ok=True)
    for name, payload in files.items():
        (out/name).write_bytes((json.dumps(payload, sort_keys=True, indent=2, allow_nan=False) + '\n').encode('utf-8'))


def report_xml(catalog, tests, duration, at):
    suite = ET.Element('testsuite', name=catalog['suite'], time=str(sum(len(v)*duration for v in tests.values())))
    for alias, outcomes in sorted(tests.items()):
        case = ET.SubElement(suite, 'testcase', name='[It] ' + catalog['tests'][alias],
                             status=outcomes[-1], time=str(len(outcomes)*duration))
        if outcomes[-1] == 'failed':
            ET.SubElement(case, 'failure', message='synthetic assertion failed')
        for index, outcome in enumerate(outcomes[:-1], 1):
            if outcome == 'failed':
                ET.SubElement(case, 'system-err').text = f'Attempt #{index} Failed.  Retrying ↺ @ {at(index)}'
    return ET.tostring(suite, encoding='utf-8', xml_declaration=True)


def archive_reports(reports, at):
    archive = io.BytesIO()
    with zipfile.ZipFile(archive, 'w') as z:
        for invocation, catalog, tests, duration in reports:
            entry = zipfile.ZipInfo(f'{invocation}/junit_fixture_report.xml', (1980, 1, 1, 0, 0, 0))
            entry.create_system = 3
            z.writestr(entry, report_xml(catalog, tests, duration, at))
    return archive.getvalue()


def archive_report(invocation, catalog, tests, duration, at):
    return archive_reports([(invocation, catalog, tests, duration)], at)


def green_with_recovery(spec, out):
    baseline, catalog = spec['baseline'], spec['catalog']

    def at(offset):
        return timestamp(spec['epoch'], offset)

    # Fixed, fixture-only IDs; the scenario cannot contact GitHub or publish events.
    pr_id, run_id, job_id, artifact_id = 800001, 800002, 800003, 800004
    revision = '1' * 40
    attempt = baseline['attempt']
    delays = [baseline[k] for k in ('jobCompletesAtSeconds', 'artifactAvailableAtSeconds', 'workflowCompletesAtSeconds')]
    if not 0 <= delays[0] <= delays[1] <= delays[2]:
        raise ValueError('expected job completion, artifact availability, then workflow completion')

    tests = {alias: ['passed'] for alias in catalog['tests']}
    for deviation in spec['deviations']:
        alias = deviation['test']
        if set(deviation) != {'test', 'attemptOutcomes'} or alias not in tests or deviation['attemptOutcomes'] != ['failed', 'passed']:
            raise ValueError('expected a failed-then-passed deviation targeting a catalog spec')
        tests[alias] = deviation['attemptOutcomes']

    # Expectations in the scenario are used only by tests, not materialization.
    data = archive_report(baseline['invocation'], catalog, tests, baseline['testSeconds'], at)

    repo = {'full_name': REPO}
    run = dict(id=run_id, run_attempt=attempt, event='pull_request', path=WORKFLOW, status='completed',
               conclusion=baseline['workflowConclusion'], repository=repo, pull_requests=[{'number': pr_id}],
               created_at=at(0), updated_at=at(delays[2]), head_sha=revision)
    job = dict(id=job_id, run_id=run_id, run_attempt=attempt, status='completed', name=baseline['lane'],
               conclusion=baseline['jobConclusion'], started_at=at(0), completed_at=at(delays[0]))
    artifact = dict(id=artifact_id, workflow_run={'id': run_id}, expired=False, size_in_bytes=len(data),
                    name=f'junit-fixture-control-plane-{run_id}-{attempt}-0', created_at=at(delays[1]))
    root = f'/repos/{REPO}/actions'
    attempt_path = f'{root}/runs/{run_id}/attempts/{attempt}'
    manifest = dict(version=1, scenario=spec['id'], epoch=spec['epoch'], run=run_id, attempt=attempt,
                    ids=dict(pr={baseline['pr']: pr_id}, run={baseline['run']: run_id},
                             revision={baseline['revision']: revision}, job={baseline['lane']: job_id},
                             artifact={baseline['invocation']: artifact_id}),
                    timeline=[dict(event=event, atSeconds=delay) for event, delay in zip(
                        ('job.completed', 'artifact.available', 'workflow.completed'), delays)],
                    deliveries=[dict(kind='workflow_run', file='delivery.json')],
                    responses={attempt_path: 'workflow-run.json',
                               f'{attempt_path}/jobs?per_page=100&page=1': 'jobs.json',
                               f'{root}/runs/{run_id}/artifacts?per_page=100&page=1': 'artifacts.json',
                               f'{root}/artifacts/{artifact_id}/zip': 'junit.zip'})
    write_json_files(out, {
        'manifest.json': manifest,
        'workflow-run.json': run,
        'jobs.json': {'jobs': [job]},
        'artifacts.json': {'artifacts': [artifact]},
        'delivery.json': dict(action='completed', repository=repo, installation={'id': 5}, workflow_run=run),
    })
    (out/'junit.zip').write_bytes(data)


def late_artifact(spec, out):
    baseline, catalog = spec['baseline'], spec['catalog']
    attempt, finished = baseline['attempt'], baseline['workflowCompletesAtSeconds']
    pr_id, run_id = 800011, 800012
    revision = '2' * 40
    repo = {'full_name': REPO}
    root = f'/repos/{REPO}/actions'
    attempt_path = f'{root}/runs/{run_id}/attempts/{attempt}'

    def at(offset):
        return timestamp(spec['epoch'], offset)

    jobs, uploads = [], []
    for index, entry in enumerate(baseline['jobs']):
        jid, completed = 800013 + index * 2, entry['completesAtSeconds']
        job = dict(id=jid, run_id=run_id, run_attempt=attempt, name=entry['lane'], status='completed',
                   conclusion=entry['conclusion'], started_at=at(0), completed_at=at(completed))
        jobs.append((completed, job))
        if report := entry.get('report'):
            available = report['availableAtSeconds']
            if not 0 <= completed < available <= finished:
                raise ValueError('the report must arrive after its job but by workflow completion')
            invocation = report['invocation']
            data = archive_report(invocation, catalog, {alias: ['passed'] for alias in catalog['tests']},
                                  baseline['testSeconds'], at)
            artifact = dict(id=jid+1, workflow_run={'id': run_id}, expired=False, size_in_bytes=len(data),
                            name=f'junit-fixture-{invocation}-{run_id}-{attempt}-{index}', created_at=at(available))
            uploads.append((available, artifact, data))

    previous = -1
    for checkpoint in spec['checkpoints']:
        now = checkpoint['atSeconds']
        if now <= previous:
            raise ValueError('checkpoints must be in increasing time order')
        complete = now >= finished
        run = dict(id=run_id, run_attempt=attempt, event='pull_request', path=WORKFLOW, repository=repo,
                   pull_requests=[{'number': pr_id}], created_at=at(0), updated_at=at(min(now, finished)),
                   status='completed' if complete else 'in_progress',
                   conclusion=baseline['workflowConclusion'] if complete else None, head_sha=revision)
        visible_jobs = [job for time, job in jobs if time <= now]
        visible_uploads = [(artifact, data) for time, artifact, data in uploads if time <= now]
        responses = {attempt_path: 'workflow-run.json',
                     f'{attempt_path}/jobs?per_page=100&page=1': 'jobs.json',
                     f'{root}/runs/{run_id}/artifacts?per_page=100&page=1': 'artifacts.json'}
        files = {'workflow-run.json': run, 'jobs.json': {'jobs': visible_jobs},
                 'artifacts.json': {'artifacts': [a for a, _ in visible_uploads]}}
        deliveries = []

        def delivery(kind, resource, name):
            files[name] = dict(action='completed', repository=repo, installation={'id': 5}, **{kind: resource})
            deliveries.append(dict(kind=kind, file=name))

        for time, job in sorted(jobs, key=lambda pair: (pair[0], pair[1]['id'])):
            if time <= now:
                name = f'job-{job["id"]}.json'
                files[name] = job
                responses[f'{root}/jobs/{job["id"]}'] = name
                if previous < time:
                    delivery('workflow_job', job, f'delivery-job-{job["id"]}.json')
        if previous < finished <= now:
            delivery('workflow_run', run, 'delivery-run.json')
        checkpoint_dir = out/f'at-{now}'
        checkpoint_dir.mkdir(parents=True, exist_ok=True)
        for artifact, data in visible_uploads:
            aid = artifact['id']
            name = f'artifact-{aid}.zip'
            (checkpoint_dir/name).write_bytes(data)
            responses[f'{root}/artifacts/{aid}/zip'] = name
        files['manifest.json'] = dict(version=1, scenario=spec['id'], epoch=spec['epoch'], atSeconds=now,
                                      run=run_id, attempt=attempt, deliveries=deliveries, responses=responses,
                                      ids=dict(pr={baseline['pr']: pr_id}, run={baseline['run']: run_id},
                                               revision={baseline['revision']: revision},
                                               job={job['name']: job['id'] for _, job in jobs}))
        write_json_files(checkpoint_dir, files)
        previous = now


def completed_snapshot(spec, out, step, run_id, pr_id, lanes):
    """Emit an exact attempt with already-visible reports (not a timeline simulator)."""
    attempt, now = step['attempt'], step['atSeconds']

    def at(offset):
        return timestamp(spec['epoch'], offset)

    repo = {'full_name': REPO}
    # The revision alias is deliberately stable across workflow reruns.
    revision = hashlib.sha1(f'{spec["id"]}:{step["revision"]}'.encode()).hexdigest()
    run = dict(id=run_id, run_attempt=attempt, event=step.get('event', 'pull_request'), path=WORKFLOW,
               status='completed', conclusion=step['conclusion'], repository=repo, head_sha=revision,
               head_branch=step.get('pr', 'master'),
               pull_requests=[{'number': pr_id, 'base': {'ref': 'master'}}] if pr_id is not None else [],
               created_at=at(now-max(lane['seconds'] for lane in lanes)), updated_at=at(now))
    root = f'/repos/{REPO}/actions'
    run_path = f'{root}/runs/{run_id}'
    api = f'{run_path}/attempts/{attempt}'
    responses = {api: 'workflow-run.json', f'{api}/jobs?per_page=100&page=1': 'jobs.json',
                 f'{run_path}/artifacts?per_page=100&page=1': 'artifacts.json'}
    delivery = dict(action='completed', repository=repo, installation={'id': 5}, workflow_run=run)
    manifest = dict(version=1, scenario=spec['id'], epoch=spec['epoch'], atSeconds=now, run=run_id,
                    attempt=attempt, ids=dict(pr={step['pr']: pr_id} if pr_id is not None else {},
                                              run={step['run']: run_id}, revision={step['revision']: revision},
                                              job={}, artifact={}),
                    deliveries=[dict(kind='workflow_run', file='delivery.json')], responses=responses)
    jobs, artifacts = [], []
    out.mkdir(parents=True, exist_ok=True)
    for position, lane in enumerate(lanes):
        index = lane.get('index', position)
        # Each attempt has a distinct block for jobs and artifacts.
        jid = run_id * 10000 + attempt * 100 + index
        jobs.append(dict(id=jid, run_id=run_id, run_attempt=attempt, status='completed', name=lane['name'],
                         conclusion=lane['conclusion'], started_at=at(now-lane['seconds']), completed_at=at(now)))
        manifest['ids']['job'][lane['name']] = jid
        if 'symptom' in lane:
            manifest.setdefault('scenarioSymptoms', []).append(dict(job=jid, symptom=lane['symptom']))
        if not lane['reports']:
            continue
        aid = jid + 5000
        data = archive_reports(lane['reports'], at)
        name = f'artifact-{aid}.zip'
        (out/name).write_bytes(data)
        responses[f'{root}/artifacts/{aid}/zip'] = name
        artifacts.append(dict(id=aid, workflow_run={'id': run_id}, expired=False, size_in_bytes=len(data),
                              name=f'junit-{lane["label"]}-{run_id}-{attempt}-{index}', created_at=at(now)))
        manifest['ids']['artifact'][lane['name']] = aid
    write_json_files(out, {'manifest.json': manifest, 'workflow-run.json': run, 'jobs.json': {'jobs': jobs},
                           'artifacts.json': {'artifacts': artifacts}, 'delivery.json': delivery})


def workflow_rerun(spec, out):
    baseline, catalog = spec['baseline'], spec['catalog']
    run_ids = {key: 800022+i for i, key in enumerate(dict.fromkeys(step['run'] for step in spec['runs']))}
    pr_ids = {key: 800031+i for i, key in enumerate(dict.fromkeys(step['pr'] for step in spec['runs']))}
    for step in spec['runs']:
        final = step['final']
        if final not in ('passed', 'failed'):
            raise ValueError('rerun outcomes must be passed or failed')
        conclusion = 'success' if final == 'passed' else 'failure'
        report = (baseline['invocation'], catalog, {alias: [final] for alias in catalog['tests']}, baseline['testSeconds'])
        lanes = [dict(name=baseline['lane'], label='fixture-control-plane', conclusion=conclusion, seconds=40, reports=[report])]
        completed_snapshot(spec, out/f'at-{step["atSeconds"]}', dict(step, conclusion=conclusion),
                           run_ids[step['run']], pr_ids[step['pr']], lanes)


def matrix_lanes(matrix, observed, selected, deviations):
    result = []
    for index in selected:
        row, source = matrix['include'][index], observed['lanes'][index]
        extras = [f'{key}={json.dumps(row[key]) if not isinstance(row[key], str) else row[key]}'
                  for key in sorted(row) if key not in ARTIFACT_KEYS]
        name = 'e2e (' + ', '.join([str(row[k]) for k in ARTIFACT_KEYS] + extras) + ')'
        options = {k: v for d in deviations if d['lane'] == index and 'spec' not in d
                   for k, v in d.items() if k != 'lane'}
        overrides = {}
        for d in deviations:
            if d['lane'] == index and 'spec' in d:
                key = (d['invocation'], str(d['spec']))
                if key in overrides or d['attemptOutcomes'] != ['failed', 'passed']:
                    raise ValueError(f'invalid recovery deviation for lane {index}: {key}')
                overrides[key] = d['attemptOutcomes']
        reports = []
        duration = options.get('testSeconds', 0.5)
        if source is not None and not options.get('omitReport'):
            for suite in source['reports']:
                names = {str(i): observed['names'][ref] for i, ref in enumerate(suite['specs'])}
                tests = {i: ['passed'] for i in names}
                for alias in names:
                    outcome = overrides.pop((suite['invocation'], alias), None)
                    if outcome is not None:
                        tests[alias] = outcome
                reports.append((suite['invocation'], dict(suite=suite['suite'], tests=names), tests, duration))
        if overrides:
            raise ValueError(f'recovery deviation did not match a report/spec for lane {index}: {list(overrides)}')
        seconds = 60 + sum(len(attempts)*seconds for _, _, tests, seconds in reports for attempts in tests.values())
        lane = dict(index=index, name=name, label=matrix_label(row), conclusion=options.get('conclusion', 'success'),
                    seconds=seconds, reports=reports)
        if 'symptom' in options:
            lane['symptom'] = options['symptom']
        result.append(lane)
    return result


def matrix_history(spec, out, inputs):
    matrix = json.loads((inputs/spec['matrix']).read_text(encoding='utf-8'))
    observed = json.loads((inputs/spec['catalog']).read_text(encoding='utf-8'))
    if (matrix['version'], observed['version']) != (1, 1) or matrix['workflowBlob'] != observed['workflowBlob'] or len(matrix['include']) != len(observed['lanes']):
        raise ValueError('matrix and catalog snapshots do not match')
    selected = spec.get('laneIndices', range(len(matrix['include'])))
    if not selected or len(set(selected)) != len(selected) or any(i < 0 or i >= len(matrix['include']) for i in selected):
        raise ValueError('laneIndices must select distinct rows from the pinned matrix')
    id_base = 800100 if spec['id'] == 'full-matrix' else 800200
    pr_ids = {alias: id_base+50+i for i, alias in enumerate(dict.fromkeys(r['pr'] for r in spec['runs'] if 'pr' in r))}
    for i, step in enumerate(spec['runs']):
        deviations = step.get('deviations', [])
        if any(d['lane'] not in selected for d in deviations):
            raise ValueError('deviation targets an unselected matrix lane')
        lanes = matrix_lanes(matrix, observed, selected, deviations)
        conclusion = 'failure' if any(lane['conclusion'] == 'failure' for lane in lanes) else 'success'
        completed_snapshot(spec, out/f'at-{step["atSeconds"]}', dict(step, conclusion=conclusion),
                           id_base+i, pr_ids.get(step.get('pr')), lanes)


def generate(spec, out, inputs):
    scenarios = {'green-with-recovery': green_with_recovery, 'late-artifact': late_artifact,
                 'workflow-rerun': workflow_rerun}
    if spec['version'] == 1 and spec['id'] in ('full-matrix', 'longitudinal'):
        matrix_history(spec, out, inputs)
    elif spec['version'] == 1 and spec['id'] in scenarios:
        scenarios[spec['id']](spec, out)
    else:
        raise ValueError('unknown UX-01 scenario or format version')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('spec', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    generate(json.loads(args.spec.read_text(encoding='utf-8')), args.output, args.spec.parent)
