# PriScore reproduction

This package implements PriScore using the following interfaces:

`Setup`, `KeyGen`, `KeyDerive`, `Commit`, `VerifyCommit`, `Vote`,
`VerifyVote`, `SelfTally`, `RecoverForAbsent`, `VerifyRecovery`, and
`TallyWithAbort`.

Group operations use BN254 G1. The
one-out-of-`(B+1)` statements are Fiat--Shamir OR proofs, and witnesses are
shared between the commitment and encrypted-ballot equations. The sum proofs,
signed pairwise masks, abort correction values, and correction proofs are all
executed rather than represented by operation counters.

`priscore_test.go` runs the normal and abort tally paths and rejects a modified
ballot. The cross-protocol runner is `cmd/full-comparison-bench`.
