# PVote

RB-PVSS voting implementation in Go, with a Solidity verifier, browser demo,
and native iPhone client.

## Run

Requires Go 1.22+. EVM tests and the browser demo also use Ganache.

```sh
go run . -n 7 -l 2 -m 3 -a 0 -b 5
go test ./...
./scripts/test_evm.sh
```

The integration script starts and stops its own Ganache instance on port 8545.
It uses the public development keys already supplied in `.env`.

## Layout

| Directory | Purpose |
| --- | --- |
| `crypto/RBPVSS` | Setup, sharing, complete ballot verification, decryption, reconstruction |
| `compile/contract` | Solidity verifier and generated ABI, bytecode, Go binding |
| `chain/rbpvss` | Go/Solidity transcript encoding and integration tests |
| `web` | Browser demo and optional stake settlement |
| [`mobile`](mobile/README.md) | SwiftUI client, Go bridge, device measurements |
| `baselines` | PriScore and 3PVSS comparison implementations |
| `cmd`, `scripts` | Benchmark and analysis tools |
| [`experiments`](experiments/README.md) | Recorded measurements and reproduction commands |

A ballot is one atomic `Instance` containing `(V,C,Phi,U,Pi)`.
`AggregateVerified` verifies the complete ballot before updating either aggregate.
The contract follows the same acceptance flow. Decryption proofs bind
`H(g0, pk_i, c_i, sh_i, A, B)` in both implementations.

The standalone `Share`/`DVerify` entry points and Solidity ballot verifier use
the legacy ballot format. Go also provides context-bound entry points;
see [`crypto/RBPVSS/README.md`](crypto/RBPVSS/README.md) for their scope.

## Browser demo

Start Ganache, then run the server in another terminal:

```sh
ganache --mnemonic "PVote" -l 90071992547 -e 1000
go run ./web
```

Open the printed URL (normally `http://localhost:8080`). The demo verifies
ballots and decrypted shares on chain; `StakeManager` handles deposits and rewards.

## Regenerate contracts

Requires Solidity 0.8.25 and `abigen` 1.14.x. Generated artifacts are committed
because Go clients use the embedded bytecode.

```sh
./compile/compile.sh
(cd web/contract && bash compile.sh)
```
