#!/usr/bin/env python3
# usage: install.py  (key from ANTHROPIC_API_KEY, or gopass entry in GOPASS_PATH)
import os
import subprocess
import sys

key = os.environ.get("ANTHROPIC_API_KEY") or subprocess.run(
    ["gopass", "show", "-o", os.environ["GOPASS_PATH"]],
    capture_output=True, text=True, check=True,
).stdout.strip()
p = subprocess.run(
    [os.environ.get("KAGENT", "kagent"), "install", "--provider", "Anthropic", "--timeout", "9m"],
    env={**os.environ, "ANTHROPIC_API_KEY": key}, capture_output=True, text=True,
)
# never echo the key
print((p.stdout + p.stderr).replace(key, "***")[-3000:])
sys.exit(p.returncode)
