#!/usr/bin/env python3
import json
import pathlib
import sys
skill, feedback, output = map(pathlib.Path, sys.argv[1:])
json.loads(feedback.read_text())
output.write_text(skill.read_text() + 'improvement\n')
