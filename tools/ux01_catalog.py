"""Pin observed suite/spec names for UX-01 from one normalized real-data attempt."""
import argparse
import json
from pathlib import Path


ARTIFACT_KEYS = ('target', 'gateway-mode', 'ipfamily', 'disable-snat-multiple-gws',
                 'second-bridge', 'cni-mode')


def matrix_label(row):
    return '-'.join([str(row[key]) for key in ARTIFACT_KEYS] + [row.get('image_family') or 'fedora'])


def import_catalog(matrix, seed, run_id, attempt):
    manifest = json.loads((seed/'manifest.json').read_text())
    run, = [r for r in manifest['runs'] if (r['run'], r['attempt']) == (run_id, attempt)]
    source = {a['index']: a for a in run['artifacts']
              if a['index'] is not None and not a['lane'].startswith('Upgrade-Tests-')}
    if set(source).difference(range(len(matrix['include']))):
        raise ValueError('source matrix has report indices outside this snapshot')
    names, indices, lanes = [], {}, []
    for i, row in enumerate(matrix['include']):
        artifact = source.get(i)
        if artifact is None:
            lanes.append(None)
            continue
        if artifact['lane'] != matrix_label(row):
            raise ValueError(f'matrix label disagreement at index {i}')
        reports = []
        for suite in json.loads((seed/artifact['file']).read_text()):
            specs = []
            for test in suite['tests']:
                name = test['name']
                if name not in indices:
                    indices[name] = len(names)
                    names.append(name)
                specs.append(indices[name])
            reports.append(dict(invocation=suite['invocation'], suite=suite['suite'], specs=specs))
        lanes.append(dict(artifact=artifact['artifact'], reports=reports))
    return dict(version=1, workflowBlob=matrix['workflowBlob'], repository=manifest['repository'],
                pr=run['pr'], run=run_id, attempt=attempt, names=names, lanes=lanes)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--matrix', type=Path, required=True)
    parser.add_argument('--seed', type=Path, required=True)
    parser.add_argument('--run', type=int, required=True)
    parser.add_argument('--attempt', type=int, required=True)
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    catalog = import_catalog(json.loads(args.matrix.read_text()), args.seed, args.run, args.attempt)
    # One name or lane per line keeps explicit refreshes reviewable.
    names, lanes = catalog.pop('names'), catalog.pop('lanes')
    header = json.dumps(catalog, indent=2).rstrip()[:-2]
    entries = lambda values: ',\n'.join('    ' + json.dumps(v, separators=(',', ':')) for v in values)
    args.out.write_text(header + ',\n  "names": [\n' + entries(names) + '\n  ],\n  "lanes": [\n'
                        + entries(lanes) + '\n  ]\n}\n', encoding='utf-8')
