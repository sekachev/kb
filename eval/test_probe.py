import json
from unittest import TestCase
from unittest.mock import patch
from probe import probe


class ProbeTest(TestCase):
    @patch('probe.subprocess.run')
    def test_exact_id_and_budget(self, run):
        tests = [dict(id='a', split='dev', sources=['S1', 'S2'], query='q1'),
                 dict(id='b', split='holdout', sources=['S3'], query='q2')]
        rows = [dict(query='q1', results=[dict(text='S10, S2')]),
                dict(query='q2', results=[dict(text='Письмо (S3).')])]
        output = json.dumps(rows, ensure_ascii=False)
        run.return_value.stdout = output.encode()
        result = probe('kb', '.', tests, 200, 'v1')
        self.assertEqual([t['score'] for t in result['tasks']], [.5, 1])
        self.assertEqual(result['metrics'], dict(commands=1, characters=len(output)))
        self.assertEqual(run.call_count, 1)
        self.assertNotIn('S1', json.dumps(result))
        run.return_value.stdout = b'[]'
        with self.assertRaises(ValueError):
            probe('kb', '.', tests, 200, 'v1')
