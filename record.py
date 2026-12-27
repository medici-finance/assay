# Writes the records of the eleven withdrawn checks. The reasons are the lines "- <brief> check <id>: <why>" of one commit of this branch.
import re, subprocess
text = subprocess.run(['git', 'log', '-1', '--format=%B', 'bafd323c53e3d7a4c677358b638d697154d494e4'], check=True, text=True, capture_output=True).stdout
briefs = {}
for brief, check, why in re.findall(r'^- (\S+/\S+) check (\S+): (.+)$', text, re.M):
    briefs.setdefault(brief, []).append(f'--reason={check}={why}')
print(sum(map(len, briefs.values())), 'checks in', len(briefs), 'briefs', flush=True)
for brief, reasons in sorted(briefs.items()):
    subprocess.run(['statusgen', 'check-change', brief, '--base', 'origin/main', *reasons], check=True)
