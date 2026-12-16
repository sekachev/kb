#!/usr/bin/env python3
"""Compare recorded evaluations without accessing task content or a network."""
import argparse
import json
import math
import sys
from collections import Counter


ERROR_CODES = {'MISSING', 'INCORRECT', 'UNSUPPORTED', 'FORMAT', 'INCOMPLETE'}


def validate(data):
    if not isinstance(data, dict) or not isinstance(data.get('conditions'), dict) or not data['conditions']:
        raise ValueError('conditions must be a nonempty object')
    if not isinstance(data.get('tasks'), list) or not data['tasks']:
        raise ValueError('tasks must be a nonempty list')
    if 'metrics' in data:
        metrics = data['metrics']
        if not isinstance(metrics, dict) or set(metrics) != {'commands', 'characters'} or any(type(v) is not int or v < 0 for v in metrics.values()):
            raise ValueError('invalid metrics')
    tasks = {}
    for t in data['tasks']:
        if not isinstance(t, dict) or set(t) != {'id', 'split', 'score', 'errors', 'unsupported', 'leakage'}:
            raise ValueError('invalid task fields')
        if not isinstance(t['id'], str) or not t['id'] or t['id'] in tasks:
            raise ValueError('invalid or duplicate ID')
        if t['split'] not in ('dev', 'holdout') or type(t['score']) not in (int, float) or not math.isfinite(t['score']) or not 0 <= t['score'] <= 1:
            raise ValueError('invalid split or score')
        if type(t['unsupported']) is not bool or type(t['leakage']) is not bool:
            raise ValueError('invalid safety flags')
        if not isinstance(t['errors'], list) or any(not isinstance(e, str) or e not in ERROR_CODES for e in t['errors']):
            raise ValueError('invalid error codes')
        tasks[t['id']] = t
    if {t['split'] for t in tasks.values()} != {'dev', 'holdout'}:
        raise ValueError('both splits required')
    return tasks


def compare(base, candidate, round_number, max_rounds, plateau, plateau_limit, max_commands=None, max_characters=None, require_perfect=False):
    a, b = validate(base), validate(candidate)
    if base['conditions'] != candidate['conditions'] or set(a) != set(b) or any(a[k]['split'] != b[k]['split'] for k in a):
        raise ValueError('conditions or task slice differ')
    if ('metrics' in base) != ('metrics' in candidate):
        raise ValueError('metrics must be present in both runs')
    if any(v is not None and (type(v) is not int or v < 0) for v in (max_commands, max_characters)):
        raise ValueError('invalid budgets')
    if (max_commands is not None or max_characters is not None) and 'metrics' not in candidate:
        raise ValueError('budgets require metrics')
    reasons = []
    if require_perfect and any(t['score'] != 1 or t['errors'] for t in b.values()):
        reasons.append('INCOMPLETE_SUITE')
    if max_commands is not None and candidate['metrics']['commands'] > max_commands: reasons.append('COMMAND_BUDGET')
    if max_characters is not None and candidate['metrics']['characters'] > max_characters: reasons.append('CHARACTER_BUDGET')
    if any(t['unsupported'] or 'UNSUPPORTED' in t['errors'] for t in b.values()): reasons.append('UNSUPPORTED_FACTS')
    if any(t['leakage'] for t in b.values()): reasons.append('LEAKAGE')
    if any(b[k]['score'] < a[k]['score'] for k in a): reasons.append('REGRESSION')
    delta = {s: sum(b[k]['score'] - a[k]['score'] for k in a if a[k]['split'] == s) for s in ('dev', 'holdout')}
    optimized = False
    if 'metrics' in base and all(b[k]['score'] == a[k]['score'] for k in a):
        old, new = base['metrics'], candidate['metrics']
        optimized = (new['commands'] <= old['commands'] and new['characters'] <= old['characters'] and new != old)
    if delta['dev'] <= 0 and not optimized: reasons.append('NO_DEV_IMPROVEMENT')
    if delta['holdout'] < 0: reasons.append('HOLDOUT_DEGRADATION')
    counts = Counter(e for t in b.values() if t['split'] == 'dev' for e in t['errors'])
    next_plateau = plateau + 1 if reasons else 0
    return {'promote': not reasons, 'reasons': reasons, 'stop': round_number >= max_rounds or next_plateau >= plateau_limit, 'plateau': next_plateau}, {'errors': dict(sorted(counts.items()))}


def main():
    p = argparse.ArgumentParser()
    p.add_argument('baseline'); p.add_argument('candidate'); p.add_argument('--round', type=int, required=True)
    p.add_argument('--max-rounds', type=int, required=True); p.add_argument('--plateau', type=int, default=0); p.add_argument('--plateau-limit', type=int, default=2)
    p.add_argument('--feedback', required=True)
    p.add_argument('--max-commands', type=int); p.add_argument('--max-characters', type=int)
    p.add_argument('--require-perfect', action='store_true')
    args = p.parse_args()
    try:
        if min(args.round, args.max_rounds, args.plateau_limit) < 1 or args.plateau < 0 or args.round > args.max_rounds:
            raise ValueError('invalid round limits')
        with open(args.baseline, encoding='utf-8') as f: base = json.load(f)
        with open(args.candidate, encoding='utf-8') as f: candidate = json.load(f)
        decision, feedback = compare(base, candidate, args.round, args.max_rounds, args.plateau, args.plateau_limit, args.max_commands, args.max_characters, args.require_perfect)
        with open(args.feedback, 'x', encoding='utf-8') as f: json.dump(feedback, f, ensure_ascii=False, indent=2); f.write('\n')
        print(json.dumps(decision))
    except (ValueError, OSError, TypeError, KeyError):
        print('Invalid evaluation or file operation', file=sys.stderr); return 2
    return 0

if __name__ == '__main__': sys.exit(main())
