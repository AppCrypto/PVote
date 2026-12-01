package tallybench

import (
	"PVote/baselines/internal/ec"
	"reflect"
	"testing"

	pri "PVote/baselines/priscore"
	three "PVote/baselines/threepvss"
	rb "PVote/crypto/RBPVSS"
)

func TestMeasuredPathsAgainstNativeTallies(t *testing.T) {
	d, e := NewDataset(3, func(string) {})
	if e != nil {
		t.Fatal(e)
	}
	for _, m := range []int{2, 3} {
		inputs := d.PriScoreInput(m)
		ballots := make([]*pri.Ballot, m)
		for i, in := range inputs {
			b := &pri.Ballot{Ciphertexts: make([]pri.Ciphertext, L)}
			for j := 0; j < L; j++ {
				b.Ciphertexts[j] = pri.Ciphertext{Beta: in.C[j], Gamma: in.U[j]}
			}
			ballots[i] = b
		}
		pp := *d.PPP
		pp.Voters = m
		want, e := pri.SelfTally(&pp, ballots)
		if e != nil {
			t.Fatal(e)
		}
		got, e := PriScore(inputs, d.PPP.G)
		if e != nil || !reflect.DeepEqual(got.Totals, want) || !reflect.DeepEqual(want, Expected(d.Scores[:m])) {
			t.Fatalf("PriScore m=%d got=%v want=%v err=%v", m, got.Totals, want, e)
		}
	}
	full := make([]*three.ScoreBallot, 3)
	for i, scores := range d.Scores {
		full[i], e = three.ShareScore(d.TPP, scores, Kappa)
		if e != nil {
			t.Fatal(e)
		}
		for b, plane := range full[i].Planes {
			d.Three[b][i] = Input{C: plane.Encrypted, U: plane.U}
		}
		ss := make([]int64, L)
		for j, v := range scores {
			ss[j] = int64(v)
		}
		instance, e := rb.Share(d.RPP, ss)
		if e != nil || !rb.DVerify(d.RPP, instance) {
			t.Fatal("native RB input", e)
		}
		d.Ours[i] = Input{C: instance.C, U: instance.U}
	}
	want, e := three.Tally(d.TPP, full)
	if e != nil {
		t.Fatal(e)
	}
	got, e := ThreePVSS(d, 3)
	if e != nil || !reflect.DeepEqual(want, got.Totals) {
		t.Fatalf("3PVSS got=%v want=%v err=%v", got.Totals, want, e)
	}
	c, u := aggregate(d.Ours)
	shares := make([]rb.IndexedShare, T)
	for i := range shares {
		s, p, e := rb.Decrypt(d.RPP, c[i], d.RKeys[i])
		if e != nil || !rb.PVerify(d.RPP, i+1, s, c[i], p) {
			t.Fatal("native RB share", e)
		}
		shares[i] = rb.IndexedShare{Index: i + 1, Share: s}
	}
	native, e := rb.Recon(d.RPP, shares, u, rb.Interval{Min: 0, Max: 3 * Budget})
	if e != nil {
		t.Fatal(e)
	}
	r, e := Ours(d, 3)
	if e != nil {
		t.Fatal(e)
	}
	for j, v := range native {
		if r.Totals[j] != int(v) {
			t.Fatal("RB mismatch", r.Totals, native)
		}
	}
	if !reflect.DeepEqual(r.Totals, Expected(d.Scores)) {
		t.Fatal("expected mismatch")
	}
}

func TestCommonBSGSBounds(t *testing.T) {
	d, e := NewDataset(2, func(string) {})
	if e != nil {
		t.Fatal(e)
	}
	for _, max := range []int{0, 1, 15, 10000, 150000} {
		for _, value := range []int{0, max / 2, max} {
			point := d.PPP.G
			target := ec.Mul(point, integer(value))
			got, e := BSGS(point, target, max)
			if e != nil || got != value {
				t.Fatalf("max=%d value=%d got=%d err=%v", max, value, got, e)
			}
		}
	}
	if _, e := BSGS(d.PPP.G, ec.Mul(d.PPP.G, integer(16)), 15); e == nil {
		t.Fatal("out-of-range target accepted")
	}
}
