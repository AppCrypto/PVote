#!/usr/bin/env python3
"""Validate and summarize actual aggregation+tally timings; no paper edits."""
import csv
import hashlib
import json
import os
from collections import defaultdict
from pathlib import Path
import statistics
import sys

ROOT = Path(__file__).resolve().parents[1]
directory = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / 'experiments/aggregation-tally-scaling'
meta = json.loads((directory / 'metadata.json').read_text())
assert meta['completed'], 'Benchmark is incomplete'
scores = json.loads((directory / 'scores.json').read_text())
records = [json.loads(s) for s in (directory / 'samples.jsonl').read_text().splitlines()]
assert len(records) == len(meta['voters']) * meta['runs'] * 3
assert all(len(s) == meta['l'] and sum(s) == meta['budget'] for s in scores)
groups = defaultdict(list)
phases = ['aggregation_ms', 'shares_ms', 'reconstruction_ms', 'decoding_ms', 'total_ms']
for record in records:
    m = record['m']
    expected = [sum(row[j] for row in scores[:m]) for j in range(meta['l'])]
    r = record['result']
    assert r['totals'] == record['expected_totals'] == expected
    assert all(r[p] >= 0 for p in phases)
    overhead = r['total_ms'] - sum(r[p] for p in phases[:-1])
    assert overhead >= -0.001, overhead
    groups[m, record['scheme']].append(record)

summary = []
schemes = ['PVote', 'PriScore', '3PVSS-bit']
for m in meta['voters']:
    for scheme in schemes:
        sample = groups[m, scheme]
        assert sorted(r['run'] for r in sample) == list(range(1, meta['runs'] + 1))
        row = dict(m=m, scheme=scheme, runs=len(sample))
        for p in phases:
            values = [r['result'][p] for r in sample]
            row[p + '_mean'] = statistics.mean(values)
            row[p + '_sd'] = statistics.stdev(values) if len(values) > 1 else 0
        summary.append(row)
with (directory / 'summary.csv').open('w') as f:
    writer = csv.DictWriter(f, fieldnames=list(summary[0]))
    writer.writeheader()
    writer.writerows(summary)

sources = ['baselines/tallybench/bench.go', 'baselines/tallybench/bench_test.go',
           'cmd/tally-scaling-bench/main.go', 'baselines/internal/ec/ec.go',
           'baselines/priscore/priscore.go', 'baselines/threepvss/threepvss.go',
           'crypto/RBPVSS/rbpvss.go', 'go.mod', 'scripts/summarize_tally_scaling.py']
hashes = {s: hashlib.sha256((ROOT / s).read_bytes()).hexdigest() for s in sources}
(directory / 'source_hashes.json').write_text(json.dumps(hashes, indent=2) + '\n')

os.environ.setdefault('MPLCONFIGDIR', '/private/tmp/pvote-tally-matplotlib')
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
plt.rcParams.update({'font.family': 'DejaVu Sans', 'font.size': 10})
style = {'PVote': ('#1764df', 'o', 'Ours'), 'PriScore': ('#16a8ca', 's', 'PriScore'),
         '3PVSS-bit': ('#222222', '^', '3PVSS-bit adaptation')}
fig, ax = plt.subplots(figsize=(7.2, 4.6))
for scheme in schemes:
    sample = [r for r in summary if r['scheme'] == scheme]
    color, marker, label = style[scheme]
    ax.errorbar([r['m'] for r in sample], [r['total_ms_mean'] for r in sample],
                yerr=[r['total_ms_sd'] for r in sample], color=color, marker=marker,
                label=label, capsize=3, linewidth=1.5, markersize=5)
ax.set_xscale('log')
ax.set_yscale('log')
ax.set_xlabel('Voters m (all registered voters complete voting)')
ax.set_ylabel('Aggregation + tallying time (ms)')
ax.grid(True, which='major', alpha=0.22)
ax.legend(loc='upper left', frameon=True)
fig.text(0.5, 0.01, 'n=10, l=5, t=7, kappa=4; shared BSGS; mean +/- sample SD, 5 runs',
         ha='center', fontsize=8)
fig.tight_layout(rect=(0, 0.04, 1, 1))
fig.savefig(directory / 'aggregation_tally_scaling.png', dpi=220)
plt.close(fig)

fig, ax = plt.subplots(figsize=(7.2, 4.5))
max_m = max(meta['voters'])
bottom = [0.0] * 3
phase_names = {'aggregation_ms': 'All ballot aggregation', 'shares_ms': 'Share generation + verification',
               'reconstruction_ms': 'Reconstruction / unmasking', 'decoding_ms': 'Bounded DL (BSGS)'}
for phase, color in zip(phases[:-1], ['#548ce8', '#f1b04b', '#846ab3', '#56ad8b']):
    values = [next(r[phase + '_mean'] for r in summary if r['m'] == max_m and r['scheme'] == s) for s in schemes]
    ax.bar(range(3), values, bottom=bottom, color=color, label=phase_names[phase])
    bottom = [a + b for a, b in zip(bottom, values)]
ax.set_xticks(range(3), [style[s][2] for s in schemes])
ax.set_ylabel('Time (ms)')
ax.set_title(f'Cost breakdown at m={max_m:,}')
ax.legend(fontsize=8)
fig.tight_layout()
fig.savefig(directory / 'breakdown_10000.png', dpi=220)
plt.close(fig)

print('m | Ours ms | PriScore ms | 3PVSS-bit ms (mean +/- sample SD)')
for m in meta['voters']:
    cells = []
    for scheme in schemes:
        row = next(r for r in summary if r['m'] == m and r['scheme'] == scheme)
        cells.append(f"{row['total_ms_mean']:.3f} +/- {row['total_ms_sd']:.3f}")
    print(m, '|', ' | '.join(cells))
print('Validated', len(records), 'measured totals, plus', 3 * len(meta['voters']), 'runner-checked warmup totals.')
