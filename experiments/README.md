# Experiments

Recorded data are historical measurements. Their source hashes, parameters,
platform metadata, and raw inputs remain alongside the summaries. Regenerating
the contract does not update these results; use a fresh output directory for
new runs.

## Data

| Path | Contents |
| --- | --- |
| Root CSVs | Off-chain protocol comparisons and on-chain gas measurements |
| `results/` | Mac tallier timing curves |
| `gas-breakdown/` | Native Geth traces, component accounting, Ganache cross-check |
| `voter-scaling-1000-native/` | 3,000 accepted ballots and receipt reconciliation |
| [`iphone/`](iphone/README.md) | Physical-device generation timings and diagnostic archives |
| [`iphone/comparison-20261121/`](iphone/comparison-20261121/README.md) | Three-protocol iPhone comparison |
| [`mac-generation-20261121/`](mac-generation-20261121/README.md) | Corresponding Mac comparison |
| [`bounded-dlog-20261122/`](bounded-dlog-20261122/README.md) | Aggregate bounded decoding measurements |

## Reproduce

Run from the repository root. Plotting commands require Python, matplotlib,
and any dependencies imported by the selected script.

```sh
# Standard off-chain and Ganache benchmarks (rewrites root CSV outputs).
./scripts/benchmark.sh

# Independent protocol comparison.
go run ./cmd/full-comparison-bench -runs 10

# Native Geth gas decomposition and voter scaling.
go run ./cmd/rbpvss-gas-audit -voters 2 -runs 3 -out experiments/gas-breakdown-new
python3 scripts/summarize_gas_audit.py experiments/gas-breakdown-new --plot
go run ./cmd/rbpvss-gas-audit -voters 1000 -runs 1 -out experiments/voter-scaling-1000-new
python3 scripts/summarize_voter_scaling.py experiments/voter-scaling-1000-new --gas-audit experiments/gas-breakdown-new --plot

# Ganache scaling and cross-client replay.
./scripts/run_voter_scaling_1000.sh experiments/voter-scaling-1000-ganache
go run ./cmd/rbpvss-gas-crosscheck -archive experiments/voter-scaling-1000-ganache/measurements.csv.receipts.jsonl.gz -out experiments/cross-client.csv

# Score generation and bounded decoding.
./scripts/run_score_generation.sh experiments/mac-generation-new
python3 scripts/run_bounded_dlog.py --out experiments/dlog-repeat
```

The gas experiments execute actual signed transactions under the recorded
Geth/Ganache fork rules and permissive local gas limits. They measure the legacy
ballot format. Device runs measure the format recorded in each report;
see the dataset README files for timing boundaries and validation details.
