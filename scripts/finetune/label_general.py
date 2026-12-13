#!/usr/bin/env python3
"""Label general.txt with the base S1-mini so fine-tuning keeps its behaviour.

Usage: label_general.py   (paths are fixed; see paths.py)
"""

import json
import subprocess

from paths import DATA as data, LLAMA_COMPLETION as binary, MODELS
from train import prompt

model = MODELS["base"]
with open(data / "general.jsonl", "w") as out:
    for line in (data / "general.txt").read_text().splitlines():
        result = subprocess.run(
            [binary, "-m", model, "-no-cnv", "--no-display-prompt", "--simple-io", "--no-warmup",
             "-fitt", "256", "-c", "2048", "-b", "512", "-ub", "256", "--temp", "0", "-n", "256",
             "-p", prompt(line)],
            capture_output=True, text=True, check=True)
        target = result.stdout.strip().removesuffix("[end of text]").strip()
        out.write(json.dumps({"input": line, "target": target}) + "\n")
        print(target, flush=True)
