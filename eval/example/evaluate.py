#!/usr/bin/env python3
import json
import pathlib
import sys
skill, output = map(pathlib.Path, sys.argv[1:])
score = min(.8, .5 + .3 * skill.read_text().count('improvement'))
tasks = [dict(id='d', split='dev', score=score, errors=[], unsupported=False, leakage=False),
         dict(id='h', split='holdout', score=.5, errors=[], unsupported=False, leakage=False)]
output.write_text(json.dumps(dict(conditions={'dataset': 'synthetic-v1'}, tasks=tasks)))
