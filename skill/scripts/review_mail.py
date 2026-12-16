#!/usr/bin/env python3
"""Read-only, optional second pass over mail JSONL and its Markdown coverage."""
import argparse
import csv
import json
from pathlib import Path
import re
import sys
from collections import defaultdict

# Heuristics only prioritize review. They do not decide if a fact is true.
QUOTE = re.compile(r'(?im)^\s*(?:>|(?:from|от|отправлено|sent):|---+\s*(?:original|исходное))')
SIGNATURE = re.compile(r'(?im)^\s*(?:с уважением|с ув\.|best regards|--\s*$)')
SIGNALS = {
    'revision': r'корректир|исправ|уточн|измен|вместо|замен|отмен|обнов|перен[её]|отозв|revis|cancel|instead',
    'decision': r'разреш|запре|соглас|утверд|решил|можно|нельзя|удал|принят|подпис|approved|allowed|delet',
    'task': r'задач|результат|услови|поруч|необходим|обязат|прошу|нужно|требуе|срок|deadline|require',
    'request': r'пожалуйста|предлага|пришли(?:те)?|укажите|подскаж|потребуется|проверь|просим|please|request',
    'condition': r'после этого|в случае|при условии|только если|для этого|без этого|provided that|only if',
    'delivery': r'добав|готов|выполн|сделал|направил|отправил|восстанов|проверил|заверш|подтверж|completed|sent',
    'date': r'\b\d{1,2}(?:[./-]\d{1,2}|\s+(?:янв|фев|мар|апр|мая|июн|июл|авг|сен|окт|ноя|дек))',
}
RULES = {k: re.compile(v, re.I) for k, v in SIGNALS.items()}


def load_unique(rows):
    by_id = {}
    for row in rows:
        key = row['id']
        if not isinstance(key, str) or not key or key in by_id:
            raise ValueError('empty or duplicate id')
        by_id[key] = row
    return by_id


def review(source, coverage, root):
    with source.open(encoding='utf-8-sig') as f:
        mail = load_unique(json.loads(line) for line in f if line.strip())
    with coverage.open(encoding='utf-8-sig', newline='') as f:
        rows = load_unique(csv.DictReader(f))
    if mail.keys() != rows.keys():
        raise ValueError('source and coverage IDs differ')
    # Never open paths supplied by the coverage file.
    docs = {p.relative_to(root).as_posix(): p.read_text(encoding='utf-8-sig')
            for p in root.rglob('*.md') if p.is_file() and not p.is_symlink()
            and not any(part.startswith('.') for part in p.relative_to(root).parts)}
    groups = defaultdict(list)
    for key, message in mail.items():
        groups[message.get('thread') or key].append(key)
    queue = []
    cited = 0
    for chain in groups.values():
        previous = None
        for key in sorted(chain, key=lambda k: (mail[k].get('date') or '', k)):
            target = rows[key]['target']
            text = mail[key].get('text') or ''
            reply = SIGNATURE.split(QUOTE.split(text, 1)[0], 1)[0].strip()
            flags = []
            if target in docs and re.search(r'(?<!\w)' + re.escape(key) + r'(?!\w)', docs[target]):
                cited += 1
            else:
                if target.endswith('.md') and target not in docs:
                    flags.append('bad_target')
                if reply:
                    flags.extend(k for k, pattern in RULES.items() if pattern.search(reply))
                    if previous and len(reply) <= 140:
                        flags.append('short_reply')
                    if not flags:
                        flags.append('other')
                if flags:
                    item = dict(id=key, reasons=flags)
                    if previous:
                        item['prior_in_thread'] = previous
                    if target in docs:
                        item['target'] = target
                    queue.append(item)
            previous = key
    queue.sort(key=lambda i: ('bad_target' not in i['reasons'], 'other' in i['reasons'],
                              -len(i['reasons']), i['id']))
    return dict(total=len(rows), cited_on_target=cited, pending=len(queue), items=queue)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path)
    parser.add_argument('root', type=Path)
    parser.add_argument('--coverage', type=Path)
    parser.add_argument('--limit', type=int)
    args = parser.parse_args()
    if args.limit is not None and args.limit < 1:
        parser.error('expected positive limit')
    try:
        result = review(args.source, args.coverage or args.root / 'coverage.csv', args.root)
        result['items'] = result['items'][:args.limit]
        print(json.dumps(result, ensure_ascii=False))
    except (OSError, ValueError, TypeError, KeyError, AttributeError, csv.Error):
        print('Cannot review input. Check paths, schema and unique IDs.', file=sys.stderr)
        return 2
    return int(any('bad_target' in i['reasons'] for i in result['items']))


if __name__ == '__main__':
    sys.exit(main())
