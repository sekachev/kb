#!/usr/bin/env python3
"""Measure source retrieval only. This does not grade the truth of an answer."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

from gate import validate


def probe(kb, root, tasks, limit, snapshot):
    if not tasks or limit < 1 or not snapshot:
        raise ValueError('missing conditions')
    queries = [t['query'] for t in tasks]
    if not all(isinstance(s, str) and s.strip() for s in queries):
        raise ValueError('invalid query')
    cmd = [kb, '--root', str(root), 'context', '--json', '--batch', '-', '--max-chars', str(limit)]
    output = subprocess.run(cmd, input=json.dumps(queries).encode(), check=True,
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=120).stdout
    groups = json.loads(output)
    if [g['query'] for g in groups] != queries:
        raise ValueError('incomplete batch')
    scores = []
    for task, group in zip(tasks, groups):
        expected = task['sources']
        if not isinstance(expected, list) or not expected or any(
                not isinstance(s, str) or not s.strip() for s in expected):
            raise ValueError('invalid sources')
        text = '\n'.join(h['text'] for h in group['results'])
        wanted = set(expected)
        hits = sum(bool(re.search(r'(?<!\w)' + re.escape(s) + r'(?!\w)', text)) for s in wanted)
        errors = [] if hits == len(wanted) else ['INCOMPLETE' if hits else 'MISSING']
        scores.append(dict(id=task['id'], split=task['split'], score=hits / len(wanted),
                           errors=errors, unsupported=False, leakage=False))
    key = [(t['id'], t['split'], sorted(set(t['sources']))) for t in tasks]
    digest = hashlib.sha256(json.dumps(sorted(key)).encode()).hexdigest()
    result = dict(conditions=dict(test='retrieval-v1', snapshot=snapshot, targets=digest,
                                  max_chars=limit, format='json'),
                  tasks=scores, metrics=dict(commands=1, characters=len(output.decode('utf-8'))))
    validate(result)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('tasks', type=Path)
    parser.add_argument('--root', type=Path, required=True)
    parser.add_argument('--snapshot', required=True)
    parser.add_argument('--kb', default='kb')
    parser.add_argument('--max-chars', default=1500, type=int)
    args = parser.parse_args()
    try:
        cases = json.loads(args.tasks.read_text(encoding='utf-8'))
        print(json.dumps(probe(args.kb, args.root, cases, args.max_chars, args.snapshot)))
    except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError):
        print('Invalid test data or kb invocation', file=sys.stderr)
        return 2
    return 0


if __name__ == '__main__':
    sys.exit(main())
