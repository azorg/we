import subprocess, sys, re

def hunks_for(path):
    d = subprocess.run(['git', 'diff', '--', path], capture_output=True, text=True).stdout
    if not d:
        return []
    lines = d.split('\n')
    head = []
    hunk_starts = [i for i, l in enumerate(lines) if l.startswith('@@ ')]
    out = []
    for idx, s in enumerate(hunk_starts):
        e = hunk_starts[idx+1] if idx+1 < len(hunk_starts) else len(lines)
        out.append((idx, lines[s:e]))
    return out

for path in sys.argv[1:]:
    print('#' * 20, path)
    for idx, h in hunks_for(path):
        added = [l[1:] for l in h if l.startswith('+') and not l.startswith('+++')]
        removed = [l[1:] for l in h if l.startswith('-') and not l.startswith('---')]
        print(f'--- hunk {idx}: {h[0]} +{len(added)} -{len(removed)}')
        for l in added[:6]:
            print('  +', l[:110])
        if len(added) > 6:
            print('  + ...')
        for l in removed[:4]:
            print('  -', l[:110])
        if len(removed) > 4:
            print('  - ...')
