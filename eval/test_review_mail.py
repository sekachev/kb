import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

script = Path(__file__).resolve().parents[1] / 'skill/scripts/review_mail.py'
spec = importlib.util.spec_from_file_location('review_mail', script)
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


class ReviewTest(unittest.TestCase):
    def test_queue(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data = root / 'mail.jsonl'
            log = root / 'coverage.csv'
            entries = [('A1', 'Можно?'), ('A2', 'Да, можно.\nОт: человек\nУточнение'),
                       ('A3', 'Скорректировали задачу'), ('A4', '')]
            data.write_text(''.join(json.dumps(dict(id=k, thread='t', text=t))+'\n'
                                    for k, t in reversed(entries)), encoding='utf-8')
            (root / 'page.md').write_text('A1 A20', encoding='utf-8')
            log.write_text('id,target\nA2,page.md\nA1,page.md\nA3,other.md\nA4,skip\n', encoding='utf-8')
            result = mod.review(data, log, root)
            self.assertEqual(result['cited_on_target'], 1)
            self.assertEqual(result['pending'], 2)
            self.assertIn('bad_target', result['items'][0]['reasons'])
            self.assertEqual(result['items'][1]['prior_in_thread'], 'A1')
            self.assertEqual(result['items'][1]['reasons'], ['decision', 'short_reply'])
            with self.assertRaises(ValueError):
                mod.load_unique([{'id': 'a'}, {'id': 'a'}])
            log.write_text('id,target\nA1,page.md\n', encoding='utf-8')
            with self.assertRaises(ValueError):
                mod.review(data, log, root)
