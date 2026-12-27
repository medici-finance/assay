# Posts the approvals of approvals.tsv: each is one comment of the reviewer app on the pull request that delivered the brief.
# Run it in a checkout of this pull request. It first compares every line with what statusgen prints there.
# usage: approve.py <approvals.tsv> [brief that is not approved ...]
import csv, os, subprocess, sys, tempfile
all_rows = list(csv.reader(open(sys.argv[1]), delimiter='\t'))
left_out = set(sys.argv[2:])
if unknown := left_out - {r[0] for r in all_rows}:
    sys.exit(f'not in the list: {sorted(unknown)}; nothing was posted')
rows = [r for r in all_rows if r[0] not in left_out]
print('left out:', ', '.join(sorted(left_out)) or 'none')
for brief, number, line in rows:
    out = subprocess.run(['statusgen', 'check-change', brief, '--base', 'origin/main'], check=True, text=True, capture_output=True).stdout
    if out.strip().splitlines()[-1] != line:
        sys.exit(f'{brief}: statusgen prints another line; nothing was posted\n{out}')
print(len(rows), 'lines agree', flush=True)
with tempfile.TemporaryDirectory() as d:
    for brief, number, line in rows:
        body = os.path.join(d, 'comment.md')
        with open(body, 'w') as f:
            f.write(line + '\n')
        subprocess.run(['deskpost', 'comment', 'medici-finance/assay', number, '--body-file', body], check=True)
