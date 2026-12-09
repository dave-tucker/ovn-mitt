import io
import unittest
import zipfile

from pr_sample import parse_archive, select_artifacts


class GinkgoArtifacts(unittest.TestCase):
    def test_select_exact_attempt_with_or_without_matrix_index(self):
        names = [
            'junit-example-123-2-0',
            'junit-Upgrade-Tests-local-dualstack-123-2-0',
            'junit-DualStack-conversion-shared-123-2',
            'junit-DualStack-conversion-shared-123-1',
            'junit-example-123-1-2',
            'junit-example-123-2',
            'junit-example-123-2-7',
        ]
        artifacts = [dict(name=name, expired=i == 6) for i, name in enumerate(names)]
        self.assertEqual(list(select_artifacts(artifacts, 123, 2)), [
            (artifacts[0], 'example', 0),
            (artifacts[1], 'Upgrade-Tests-local-dualstack', 0),
            (artifacts[2], 'DualStack-conversion-shared', None),
        ])

    def test_report_choice_is_per_invocation(self):
        compact = b'''<testsuites><testsuite name="E2E Suite" time="10">
          <testcase name="[BeforeSuite]" status="passed" time="1"/>
          <testcase name="[It] no execution" status="pending"><skipped/></testcase>
          <testcase name="[It] real spec" status="passed" time="8"/>
        </testsuite></testsuites>'''
        full = compact.replace(b'time="8"/>', b'time="8"><system-err>Attempt #1 Failed.  Retrying \xe2\x86\xba @ now\nAttempt #1 Failed.  Retrying \xe2\x86\xba @ now</system-err></testcase>')
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, 'w') as z:
            z.writestr('network-segmentation/junit_01.xml', compact)
            z.writestr('network-segmentation/junit_lane_report.xml', full)
            z.writestr('nodes-first/network-segmentation/junit_01.xml', compact)
        first, second = parse_archive(buf.getvalue())
        self.assertEqual(first['invocation'], 'network-segmentation')
        self.assertEqual(second['invocation'], 'nodes-first/network-segmentation')
        for suite in (first, second):
            self.assertEqual((suite['skipped'], suite['hooks'], len(suite['tests'])), (1, 1, 1))
            self.assertEqual(suite['tests'][0]['seconds'], 8)
        self.assertEqual(first['tests'][0]['retryMarkers'], [1])
        self.assertEqual(second['tests'][0]['retryMarkers'], [])

    def test_ambiguous_reports_are_not_combined(self):
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, 'w') as z:
            for prefix in ['a', 'b']:
                z.writestr(f'1-suite/junit_{prefix}_report.xml', '<testsuites/>')
        with self.assertRaisesRegex(ValueError, 'ambiguous'):
            parse_archive(buf.getvalue())
