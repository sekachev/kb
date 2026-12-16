import json
from pathlib import Path
import tempfile
import unittest
from loop import run
from gate import compare

HERE = Path(__file__).parent.resolve()


class LoopTests(unittest.TestCase):
    def test_example_stops_at_plateau_and_keeps_source(self):
        example = HERE / 'example'
        original = (example / 'skill.md').read_text()
        with tempfile.TemporaryDirectory() as tmp:
            summary = run(example / 'skill.md', example / 'baseline.json', str(example / 'propose.py'),
                          str(example / 'evaluate.py'), Path(tmp) / 'run', 5, 2, 10)
            self.assertEqual(summary['rounds'], 3)
            self.assertEqual(summary['stop_reason'], 'plateau')
            self.assertTrue(summary['decisions'][0]['promote'])
            self.assertFalse(summary['decisions'][1]['promote'])
            self.assertTrue(summary['decisions'][-1]['stop'])
            self.assertEqual(json.loads((Path(tmp) / 'run/round-001/feedback.json').read_text()), {'errors': {'MISSING': 1}})
        self.assertEqual((example / 'skill.md').read_text(), original)

    def test_rejected_feedback_does_not_replace_selected_feedback(self):
        from unittest.mock import patch
        example = HERE / 'example'
        def fake_command(args, **kwargs):
            if args[0] == 'propose':
                Path(args[-1]).write_text('candidate')
            else:
                data = json.loads((example / 'baseline.json').read_text())
                data['tasks'][0].update(score=1, errors=[])
                data['tasks'][1].update(score=0, errors=['MISSING'])
                Path(args[-1]).write_text(json.dumps(data))
        with tempfile.TemporaryDirectory() as tmp, patch('loop.subprocess.run', fake_command):
            root = Path(tmp) / 'run'
            result = run(example / 'skill.md', example / 'baseline.json', 'propose', 'evaluate', root, 5, 2, 10)
            self.assertEqual(result['rounds'], 2)
            self.assertEqual(result['selected'], str(root / 'initial-skill.md'))
            self.assertEqual(json.loads((root / 'round-002/feedback.json').read_text()), {'errors': {'MISSING': 1}})

    def test_unsupported_code_blocks(self):
        data = json.loads((HERE / 'example/baseline.json').read_text())
        import copy
        candidate = copy.deepcopy(data)
        candidate['tasks'][0]['score'] = .8
        candidate['tasks'][0]['errors'] = ['UNSUPPORTED']
        decision, _ = compare(data, candidate, 1, 3, 0, 2)
        self.assertFalse(decision['promote'])
        self.assertIn('UNSUPPORTED_FACTS', decision['reasons'])

    def test_artifact_limit(self):
        example = HERE / 'example'
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError):
                run(example / 'skill.md', example / 'baseline.json', str(example / 'propose.py'),
                    str(example / 'evaluate.py'), Path(tmp) / 'run', 5, 2, 10, max_artifact_bytes=1)

if __name__ == '__main__': unittest.main()
