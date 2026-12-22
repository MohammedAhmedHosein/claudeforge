#!/usr/bin/env python3
"""Score ClaudeForge's skill suggestions on realistic prompts, through the real prompt hook.

  claudeforge catalog update --apply              # with CLAUDEFORGE_HOME set to a scratch folder
  CLAUDEFORGE_HOME=<that folder> python3 bench/skill-selection/eval.py ./bin/claudeforge [-v]

cases.json tuned the ranking. holdout.json was written before the change; one of its misses then
led to the prompt-gate fix, so it is not fully blind. blind.json was written after all changes
and measured once, with no tuning afterwards.
Each case lists the skills a person would accept. negatives.json holds small talk that should get
no suggestion; traps.json holds real requests whose words are also names of unrelated
one-word skills (go, post, speed), which must not be suggested. Installed skills are excluded (an empty CLAUDE_CONFIG_DIR) so only the catalog counts.
"""
import json, os, re, subprocess, sys, tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
binary = sys.argv[1]
home = os.environ.get("CLAUDEFORGE_HOME") or sys.exit("set CLAUDEFORGE_HOME to a folder with an active catalog")
env = dict(os.environ, CLAUDEFORGE_HOME=home, CLAUDE_CONFIG_DIR=tempfile.mkdtemp())


def suggest(prompt):
    data = json.dumps({"session_id": "eval", "hook_event_name": "UserPromptSubmit", "prompt": prompt, "cwd": HERE})
    out = subprocess.run([binary, "hook", "user-prompt-submit"], input=data.encode(), env=env, capture_output=True).stdout.decode()
    if not out.strip():
        return []
    context = json.loads(out).get("hookSpecificOutput", {}).get("additionalContext", "")
    m = re.search(r"claudeforge catalog show <id>`\): (.*)", context)
    return [part.split(" (")[0].strip() for part in m.group(1).split("; ")] if m else []


negatives = json.load(open(os.path.join(HERE, "negatives.json")))
false_hits = [p for p in negatives if suggest(p)]
for name in ("cases.json", "holdout.json", "blind.json"):
    cases = json.load(open(os.path.join(HERE, name)))
    first = anywhere = empty = 0
    shares, misses = [], []
    for prompt, accepted in cases:
        got = suggest(prompt)
        empty += not got
        first += bool(got) and got[0] in accepted
        hit = any(g in accepted for g in got)
        anywhere += hit
        if got:
            shares.append(sum(g in accepted for g in got) / len(got))
        if not hit:
            misses.append((prompt, got))
    n = len(cases)
    print(f"{name}: best first {first}/{n} ({first * 100 // n}%), an accepted skill suggested {anywhere}/{n} ({anywhere * 100 // n}%), "
          f"no suggestion {empty}/{n}, accepted share of suggestions {sum(shares) / max(len(shares), 1) * 100:.0f}%")
    if "-v" in sys.argv:
        for prompt, got in misses:
            print("  miss:", prompt, "->", got)
print(f"small talk with suggestions: {len(false_hits)}/{len(negatives)}")
# Traps: real requests whose ordinary words are also the names of unrelated one-word skills.
traps = json.load(open(os.path.join(HERE, "traps.json")))
sprung = [(p, [g for g in suggest(p) if g in wrong]) for p, wrong in traps]
sprung = [(p, g) for p, g in sprung if g]
print(f"traps sprung (an unrelated one-word skill suggested): {len(sprung)}/{len(traps)}")
if "-v" in sys.argv:
    for p, g in sprung:
        print("  trap:", p, "->", g)
