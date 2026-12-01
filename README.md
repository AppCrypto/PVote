# PVote

PVote implements bounded score voting in Go, with a Solidity verifier and a
native iPhone client.

## Features

The Go implementation covers parameter setup, ballot generation, proof
verification, ballot aggregation, share decryption, and result reconstruction.
Each ballot contains a score for every option, and each score must fall within
the configured range. Ballots are verified before they enter the aggregate.
A threshold of valid decryption shares is required to recover the final totals.

The Solidity contract verifies ballots and decryption shares, maintains the
aggregate, and reconstructs encoded tally results. The Go implementation
includes the final bounded decoding. The iPhone app generates ballots on the device, signs transactions
locally, submits them to a development chain, and exports benchmark reports.

The repository also includes PriScore and 3PVSS comparison implementations,
performance benchmarks, gas analysis tools, and recorded measurements.

Go supports an additional ballot format that binds proofs to an election and
voter context. On-chain submission uses the standalone ballot format. The
[cryptographic implementation notes](crypto/RBPVSS/README.md) explain this
distinction.

## Requirements

- Go 1.22 or later for the command-line program and Go tests.
- Node.js, npm, Ganache 7.9.2, and netcat (`nc`) for local EVM integration tests.
- Solidity 0.8.25 and `abigen` 1.14.x when regenerating contract artifacts.
- macOS, Xcode with the iOS SDK, Python 3, and an iPhone running iOS 17 or later
  to build and run the mobile app. Device installation requires code signing.
- Python 3 for benchmark analysis; plotting also requires matplotlib.

The shell scripts use a Unix shell. Generated contract artifacts are included,
so running the program and tests does not require Solidity or `abigen`.

## Running

Run the following commands from the repository root.

Download the Go dependencies:

```sh
go mod download
```

Run a complete local voting and tallying example:

```sh
go run . -n 7 -l 2 -m 3 -a 0 -b 5
```

This example uses seven talliers, two voting options, three voters, and scores
from zero to five. The threshold defaults to four. The output lists accepted
ballots and prints the reconstructed totals alongside the expected totals.
Use `go run . -h` to view the available options.

Run the Go tests:

```sh
go test ./...
```

The JSON-RPC integration test runs separately. Install Ganache and ensure that
port 8545 is free, then run:

```sh
npm install -g ganache@7.9.2
./scripts/test_evm.sh
```

The script starts a temporary Ganache instance, deploys the verifier, checks
ballot acceptance and rejection, submits decryption shares, and verifies the
reconstructed result. It stops Ganache when finished and uses the public
development keys included in `.env`.

After changing the Solidity verifier, regenerate its ABI, bytecode, and Go
binding:

```sh
./compile/compile.sh
```

For the iPhone client, open
[the Xcode project](mobile/ios/PVote.xcodeproj) and follow the
[mobile build and usage instructions](mobile/README.md).
[Benchmark instructions](experiments/README.md) describe the measurement and
analysis commands.

## Project structure

- [main.go](main.go): command-line voting and tallying example.
- [crypto/RBPVSS](crypto/RBPVSS): cryptographic implementation and tests.
- [compile/contract](compile/contract): Solidity verifier and generated artifacts.
- [chain/rbpvss](chain/rbpvss): transcript encoding and Go/Solidity integration tests.
- [mobile](mobile): SwiftUI app, native Go bridge, public fixtures, and device tools.
- [baselines](baselines): PriScore, 3PVSS, and tally comparison code.
- [cmd](cmd): benchmark, gas analysis, and mobile setup commands.
- [scripts](scripts): test, benchmark, and result analysis scripts.
- [experiments](experiments): recorded measurements, summaries, and reproduction notes.
