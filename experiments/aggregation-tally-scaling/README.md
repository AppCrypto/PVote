# Total ballot aggregation plus normal-case tallying through 10,000 voters

Actual CPU timings, including **all** of RB-PVSS's voting-phase aggregation
work. No extrapolated points and no operation-count-to-time conversion.

## Configuration

- `n=10, l=5, t=7, f=2, kappa=4`, numerical score domain `[0,15]`.
- Voter counts: 10, 100, 500, 1,000, 2,500, 5,000, 10,000.
- PriScore's fixed total budget is 15; every registered voter completes voting.
  All schemes receive identical score vectors, randomly allocating 15 score
  units among five coordinates (score RNG seed 20261201).
- Apple M4, 16 GiB, macOS 26.5.2; Go 1.25.4 **darwin/amd64**, GOMAXPROCS=1.
  This is the installed amd64 Go toolchain, not a native ARM64 timing claim.
- Five measured repetitions per scheme/count, one excluded warmup, rotating
  scheme order. Default GC remains enabled; explicit GC precedes each sample.
- A common BN254 implementation and common BSGS decoder are used. Every
  coordinate rebuilds its own temporary BSGS table, with no persistent cache.

## What was timed

1. All `m` input accumulations, initialized from identity points. PriScore
   accumulates both ciphertext components; RB-PVSS accumulates `n+l` points;
   3PVSS-bit accumulates all four native bit planes, `4(n+l)` points per voter.
2. For RB-PVSS and 3PVSS-bit: generation and verification of seven decrypted
   aggregate shares, once for RB-PVSS and once per bit plane for 3PVSS-bit.
3. Packed-mask interpolation and removal, or PriScore's final ciphertext ratio.
4. Full integer recovery. RB-PVSS and PriScore perform five recoveries over
   `[0,15m]`; 3PVSS-bit performs twenty recoveries over `[0,m]`, then weights
   the recovered bit counts.

This metric is **aggregation plus tallying**, not strictly time spent after
the deadline: it deliberately includes RB-PVSS's earlier aggregation work.
There is no network, EVM, Solidity, or transaction-gas component.

## Input preparation and validation

Ballot creation, ballot-proof generation/verification, public-parameter setup,
and key generation are excluded from the timed scope. Fresh honest
tally-relevant inputs are prepared beforehand; the large fixture does not
generate full ballot proof objects. RB-PVSS and 3PVSS ciphertexts/masked scores
come from fresh random degree-six polynomials and the native public keys.
Uniformly sampling polynomial coefficients is equivalent to sampling packed
masks and the remaining free coefficients. PriScore ciphertexts use its exact
normal-case equations and the public keys of all `m` registered voters;
prefix sums compute its signed key products efficiently outside the timer.
No short fixture is repeated to stand in for 10,000 distinct inputs.

`bench_test.go` cross-checks the timed algorithms against the native PriScore,
3PVSS-bit and RB-PVSS tally interfaces on small instances, including actual
proof-bearing native PVSS ballots. It also tests BSGS interval endpoints and
rejection outside the interval. All 105 measured outputs and 21 warmup outputs
must equal independently summed plaintext score vectors.

RB-PVSS uses the native `Decrypt` and `PVerify` functions. The instrumented
3PVSS share routine executes the same DLEQ generation, challenge hashing and
verification equations as `baselines/threepvss/threepvss.go`. Interpolation and
BSGS are instrumented separately so all schemes use the same decoding policy.
The 3PVSS alternative that weights bit planes before reconstruction is **not**
measured here. PriScore abort recovery is also outside this normal-case scope.

## Reproduce

Use a fresh output directory:

```sh
GOCACHE=/private/tmp/pvote-tally-go-cache go test ./baselines/tallybench
GOCACHE=/private/tmp/pvote-tally-go-cache go run ./cmd/tally-scaling-bench \
  -runs 5 -voters 10,100,500,1000,2500,5000,10000 \
  -out experiments/aggregation-tally-scaling-new
python3 scripts/summarize_tally_scaling.py experiments/aggregation-tally-scaling-new
```

`samples.jsonl` retains every measured phase and decoded result. `summary.csv`
contains means and sample standard deviations. `metadata.json` records scope,
hardware, and input digests; `scores.json` contains the common score vectors.
`source_hashes.json` records SHA256 hashes of all relevant implementations.
The two PNGs show the scaling curve and the 10,000-voter phase breakdown.

## Result at 10,000 voters

| Scheme | Aggregation | Share generation/verification | Reconstruction/unmasking | BSGS | Total |
|---|---:|---:|---:|---:|---:|
| RB-PVSS | 73.123 ms | 16.516 ms | 3.049 ms | 24.221 ms | 116.914 ms |
| PriScore | 48.887 ms | 0 | 0.003 ms | 23.517 ms | 72.409 ms |
| 3PVSS-bit | 292.055 ms | 16.862 ms | 11.660 ms | 29.417 ms | 350.013 ms |

The complete sample supports an advantage over this per-bit 3PVSS adaptation,
but not over PriScore's all-voters-complete self-tallying. PriScore has fewer
aggregate elements and requires no threshold reconstruction in this case.
Different ballot semantics, dropout recovery, bit-plane weighting, optimized
implementations, and other score domains may change the comparison.
