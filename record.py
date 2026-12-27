# writes the check-change records: the reasons are the lines "- <brief> check <id>: <why>" of the commits
import re, subprocess
text = subprocess.run(['git', 'log', 'origin/main..HEAD', '--no-merges', '--format=%B'], check=True, text=True, capture_output=True).stdout
briefs = {}
for brief, check, why in re.findall(r'^- (\S+/\S+) check (\S+): (.+)$', text, re.M):
    briefs.setdefault(brief, []).append(f'--reason={check}={why}')
print(sum(map(len, briefs.values())), 'checks in', len(briefs), 'briefs')
for brief, reasons in sorted(briefs.items()):
    subprocess.run(['statusgen', 'check-change', brief, '--base', 'origin/main', *reasons], check=True)
