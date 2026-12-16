#!/usr/bin/env python3
"""Run trusted proposal and evaluation programs with bounded iterations."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess
import sys

from gate import compare, validate


def load(path):
    with path.open(encoding='utf-8') as f:
        return json.load(f)


def save(path, value):
    with path.open('x', encoding='utf-8') as f:
        json.dump(value, f, ensure_ascii=False, indent=2)
        f.write('\n')


def feedback(data):
    from collections import Counter
    tasks = validate(data)
    return {'errors': dict(sorted(Counter(e for t in tasks.values() if t['split'] == 'dev' for e in t['errors']).items()))}


def run(skill, baseline, propose, evaluate, workdir, max_rounds, plateau_limit, timeout, max_commands=None, max_characters=None, max_artifact_bytes=1000000):
    if min(max_rounds, plateau_limit, timeout, max_artifact_bytes) < 1:
        raise ValueError('invalid limits')
    def check_file(file):
        if not file.is_file() or file.is_symlink() or file.stat().st_size > max_artifact_bytes:
            raise ValueError('missing or oversized artifact')
    check_file(skill)
    check_file(baseline)
    initial = load(baseline)
    compare(initial, initial, 1, max_rounds, 0, plateau_limit, max_commands, max_characters)
    workdir.mkdir()  # Never reuse or overwrite artifacts.
    current_skill = workdir / 'initial-skill.md'
    shutil.copyfile(skill, current_skill)
    current = initial
    current_feedback = feedback(initial)
    plateau = 0
    history = []
    for number in range(1, max_rounds + 1):
        directory = workdir / ('round-%03d' % number)
        directory.mkdir()
        feedback_path = directory / 'feedback.json'
        candidate = directory / 'candidate.md'
        result = directory / 'evaluation.json'
        save(feedback_path, current_feedback)
        for command in ([propose, str(current_skill), str(feedback_path), str(candidate)],
                        [evaluate, str(candidate), str(result)]):
            if Path(command[0]).suffix.lower() == '.py':
                command.insert(0, sys.executable)
            subprocess.run(command, check=True, timeout=timeout, stdin=subprocess.DEVNULL,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            check_file(candidate if command[-1] == str(candidate) else result)
        check_file(candidate)
        check_file(result)
        if not candidate.read_bytes().strip():
            raise ValueError('missing candidate')
        evaluated = load(result)
        decision, next_feedback = compare(current, evaluated, number, max_rounds, plateau, plateau_limit, max_commands, max_characters)
        save(directory / 'decision.json', decision)
        history.append(decision)
        plateau = decision['plateau']
        if decision['promote']:
            current_feedback = next_feedback
            current_skill = candidate
            current = evaluated
        if decision['stop']:
            break
    summary = {'rounds': len(history), 'selected': str(current_skill), 'decisions': history,
               'stop_reason': 'plateau' if plateau >= plateau_limit else 'max_rounds'}
    save(workdir / 'summary.json', summary)
    return summary


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('skill', type=Path); parser.add_argument('baseline', type=Path)
    parser.add_argument('--propose', required=True); parser.add_argument('--evaluate', required=True)
    parser.add_argument('--workdir', required=True, type=Path); parser.add_argument('--max-rounds', default=5, type=int)
    parser.add_argument('--plateau-limit', type=int, default=2); parser.add_argument('--timeout', type=int, default=300)
    parser.add_argument('--max-commands', type=int); parser.add_argument('--max-characters', type=int)
    parser.add_argument('--max-artifact-bytes', type=int, default=1000000)
    args = parser.parse_args()
    try:
        result = run(args.skill.resolve(), args.baseline.resolve(), str(Path(args.propose).resolve()),
                     str(Path(args.evaluate).resolve()), args.workdir.resolve(), args.max_rounds, args.plateau_limit, args.timeout, args.max_commands, args.max_characters, args.max_artifact_bytes)
        print(json.dumps(result))
    except (ValueError, OSError, TypeError, KeyError, subprocess.SubprocessError):
        print('Evaluation loop failed', file=sys.stderr)
        return 2
    return 0

if __name__ == '__main__':
    sys.exit(main())
