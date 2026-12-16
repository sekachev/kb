import copy
import unittest
from gate import compare


def sample():
    return {'conditions': {'judge': 'v1', 'dataset': 'v1'}, 'tasks': [
        {'id': 'd', 'split': 'dev', 'score': .5, 'errors': ['MISSING'], 'unsupported': False, 'leakage': False},
        {'id': 'h', 'split': 'holdout', 'score': .5, 'errors': ['INCORRECT'], 'unsupported': False, 'leakage': False}]}


class GateTests(unittest.TestCase):
    def run_gate(self, a, b, plateau=0): return compare(a, b, 1, 3, plateau, 2)
    def test_improvement_and_feedback(self):
        a = sample(); b = copy.deepcopy(a); b['tasks'][0]['score'] = .8
        decision, feedback = self.run_gate(a, b)
        self.assertTrue(decision['promote']); self.assertEqual(feedback, {'errors': {'MISSING': 1}})
    def test_regression_and_safety(self):
        a = sample(); b = copy.deepcopy(a); b['tasks'][0]['score'] = .8; b['tasks'][1].update(score=.4, leakage=True, unsupported=True)
        decision, _ = self.run_gate(a, b)
        self.assertEqual(set(decision['reasons']), {'REGRESSION', 'HOLDOUT_DEGRADATION', 'LEAKAGE', 'UNSUPPORTED_FACTS'})
    def test_mismatch_and_plateau(self):
        a = sample(); b = copy.deepcopy(a); b['conditions']['judge'] = 'v2'
        with self.assertRaises(ValueError): self.run_gate(a, b)
        b = copy.deepcopy(a); b['tasks'][1]['id'] = 'other'
        with self.assertRaises(ValueError): self.run_gate(a, b)
        decision, _ = self.run_gate(a, a, 1)
        self.assertTrue(decision['stop']); self.assertFalse(decision['promote'])

    def test_perfect_suite_for_final_acceptance(self):
        a = sample()
        b = copy.deepcopy(a)
        b['tasks'][0].update(score=1, errors=[])
        self.assertTrue(compare(a, b, 1, 5, 0, 2)[0]['promote'])
        decision, _ = compare(a, b, 1, 5, 0, 2, require_perfect=True)
        self.assertIn('INCOMPLETE_SUITE', decision['reasons'])
        b['tasks'][1].update(score=1, errors=[])
        self.assertTrue(compare(a, b, 1, 5, 0, 2, require_perfect=True)[0]['promote'])

    def test_metrics_and_budgets(self):
        a = sample(); a['metrics'] = {'commands': 10, 'characters': 100}
        b = copy.deepcopy(a); b['metrics']['commands'] = 9
        decision, _ = compare(a, b, 1, 5, 0, 2, 9, 100)
        self.assertTrue(decision['promote'])
        b['metrics']['characters'] = 101
        decision, _ = compare(a, b, 1, 5, 0, 2, 9, 100)
        self.assertIn('CHARACTER_BUDGET', decision['reasons'])
        self.assertIn('NO_DEV_IMPROVEMENT', decision['reasons'])
        b['metrics'] = {'commands': 11, 'characters': 90}
        decision, _ = compare(a, b, 1, 5, 0, 2, 10, None)
        self.assertIn('COMMAND_BUDGET', decision['reasons'])
        b['metrics'] = {'commands': 10, 'characters': 90}
        self.assertTrue(self.run_gate(a, b)[0]['promote'])
        b['tasks'][1]['unsupported'] = True
        self.assertFalse(self.run_gate(a, b)[0]['promote'])
        del b['metrics']
        with self.assertRaises(ValueError): self.run_gate(a, b)
        with self.assertRaises(ValueError): compare(sample(), sample(), 1, 5, 0, 2, 1, None)

    def test_conditions_and_split_are_immutable(self):
        a = sample(); a['conditions']['as_of'] = '2026-01-01'
        b = copy.deepcopy(a); b['conditions']['as_of'] = '2026-01-02'
        with self.assertRaises(ValueError): self.run_gate(a, b)
        b = copy.deepcopy(a); b['tasks'][0]['split'], b['tasks'][1]['split'] = 'holdout', 'dev'
        with self.assertRaises(ValueError): self.run_gate(a, b)

if __name__ == '__main__': unittest.main()
