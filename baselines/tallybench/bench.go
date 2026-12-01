// Package tallybench measures aggregation and full normal-case tallying after
// ballot validation. Input generation and ballot proofs are outside this scope.
package tallybench

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/big"
	"math/rand"
	"time"

	"PVote/baselines/internal/ec"
	pri "PVote/baselines/priscore"
	three "PVote/baselines/threepvss"
	rb "PVote/crypto/RBPVSS"
	bn "github.com/ethereum/go-ethereum/crypto/bn256/cloudflare"
)

const N, L, T, Kappa, Budget = 10, 5, 7, 4, 15

// Input contains only components consumed by aggregation/tally, not proofs.
type Input struct{ C, U []*bn.G1 }
type Dataset struct {
	Scores        [][]int
	Ours          []Input
	Three         [][]Input
	RPP           *rb.PublicParameters
	RKeys         []*big.Int
	TPP           *three.Parameters
	PPP           *pri.Parameters
	PKeys         []*pri.VoterKey
	PrefixY       []*bn.G1
	PrefixDerived [][]*bn.G1
}
type Result struct {
	AggregationMS    float64 `json:"aggregation_ms"`
	SharesMS         float64 `json:"shares_ms"`
	ReconstructionMS float64 `json:"reconstruction_ms"`
	DecodingMS       float64 `json:"decoding_ms"`
	TotalMS          float64 `json:"total_ms"`
	Totals           []int   `json:"totals"`
}

func elapsed(t time.Time) float64 { return float64(time.Since(t).Nanoseconds()) / 1e6 }
func neg(p *bn.G1) *bn.G1         { return new(bn.G1).Neg(p) }
func sub(a, b *bn.G1) *bn.G1      { return ec.Add(a, neg(b)) }
func scalar() *big.Int {
	v, e := ec.Scalar()
	if e != nil {
		panic(e)
	}
	return v
}
func integer(v int) *big.Int { return big.NewInt(int64(v)) }

func NewDataset(max int, progress func(string)) (*Dataset, error) {
	d := &Dataset{Scores: make([][]int, max), Ours: make([]Input, max), Three: make([][]Input, Kappa)}
	var err error
	d.RPP, d.RKeys, err = rb.Setup(128, N, T, L, rb.Interval{Min: 0, Max: Budget})
	if err != nil {
		return nil, err
	}
	d.TPP, err = three.Setup(N, T-L, L)
	if err != nil {
		return nil, err
	}
	d.PPP, err = pri.Setup(max, L, Budget)
	if err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewSource(20261201))
	for i := range d.Scores {
		d.Scores[i] = make([]int, L)
		for q := 0; q < Budget; q++ {
			d.Scores[i][rng.Intn(L)]++
		}
	}
	for b := 0; b < Kappa; b++ {
		d.Three[b] = make([]Input, max)
	}
	// A uniform degree-(T-1) polynomial has the same distribution as first
	// sampling its L packed masks and then its remaining free coefficients.
	for i, scores := range d.Scores {
		d.Ours[i] = sharing(d.RPP.PK, d.RPP.PP1.G0, d.RPP.PP1.H0, scores, false)
		for b := 0; b < Kappa; b++ {
			bits := make([]int, L)
			for j, v := range scores {
				bits[j] = (v >> b) & 1
			}
			d.Three[b][i] = sharing(d.TPP.PK, d.TPP.G, d.TPP.G, bits, true)
		}
		if (i+1)%500 == 0 {
			progress(fmt.Sprintf("prepared fresh PVSS tally inputs: %d/%d voters", i+1, max))
		}
	}
	d.PKeys = make([]*pri.VoterKey, max)
	d.PrefixY = make([]*bn.G1, max+1)
	d.PrefixY[0] = ec.Zero()
	d.PrefixDerived = make([][]*bn.G1, L)
	for j := 0; j < L; j++ {
		d.PrefixDerived[j] = make([]*bn.G1, max+1)
		d.PrefixDerived[j][0] = ec.Zero()
	}
	for i := range d.PKeys {
		d.PKeys[i], err = pri.KeyGen(d.PPP)
		if err != nil {
			return nil, err
		}
		d.PrefixY[i+1] = ec.Add(d.PrefixY[i], d.PKeys[i].Y)
		for j := 0; j < L; j++ {
			_, err = pri.KeyDerive(d.PPP, d.PKeys[i], j)
			if err != nil {
				return nil, err
			}
			d.PrefixDerived[j][i+1] = ec.Add(d.PrefixDerived[j][i], d.PKeys[i].DerivedY[j])
		}
		if (i+1)%1000 == 0 {
			progress(fmt.Sprintf("prepared PriScore registered keys: %d/%d", i+1, max))
		}
	}
	return d, nil
}

func sharing(pks []*bn.G1, maskBase, scoreBase *bn.G1, scores []int, sameBase bool) Input {
	p := make([]*big.Int, T)
	for i := range p {
		p[i] = scalar()
	}
	out := Input{C: make([]*bn.G1, N), U: make([]*bn.G1, L)}
	for i, pk := range pks {
		out.C[i] = ec.Mul(pk, eval(p, integer(i+1)))
	}
	for j, score := range scores {
		s := eval(p, integer(j-L+1))
		if sameBase {
			out.U[j] = ec.Mul(scoreBase, ec.AddScalar(s, integer(score)))
		} else {
			out.U[j] = ec.Add(ec.Mul(scoreBase, integer(score)), ec.Mul(maskBase, s))
		}
	}
	return out
}
func eval(p []*big.Int, x *big.Int) *big.Int {
	v := new(big.Int)
	for i := len(p) - 1; i >= 0; i-- {
		v = ec.AddScalar(ec.MulScalar(v, x), p[i])
	}
	return v
}

// PriScoreInput constructs the exact normal-case ciphertext equations for a
// registered m-voter election. Prefix sums compute the original signed public
// key products in O(m*l), without the Go Vote helper's repeated O(m) scans.
// Generation is untimed. Every coordinate uses fresh encryption randomness.
func (d *Dataset) PriScoreInput(m int) []Input {
	inputs := make([]Input, m)
	for i := 0; i < m; i++ {
		key := d.PKeys[i]
		w := sub(ec.Add(ec.Add(d.PrefixY[i], d.PrefixY[i]), key.Y), d.PrefixY[m])
		wx := ec.Mul(w, key.X)
		inputs[i] = Input{C: make([]*bn.G1, L), U: make([]*bn.G1, L)}
		for j := 0; j < L; j++ {
			z := sub(ec.Add(ec.Add(d.PrefixDerived[j][i], d.PrefixDerived[j][i]), key.DerivedY[j]), d.PrefixDerived[j][m])
			r := ec.Mul(d.PPP.G, scalar())
			inputs[i].C[j] = ec.Add(ec.Mul(z, key.DerivedX[j]), r)
			inputs[i].U[j] = ec.Add(ec.Add(ec.Mul(d.PPP.G, integer(d.Scores[i][j])), wx), r)
		}
	}
	return inputs
}

func Expected(scores [][]int) []int {
	out := make([]int, L)
	for _, row := range scores {
		for j, v := range row {
			out[j] += v
		}
	}
	return out
}
func Digest(inputs []Input) string {
	h := sha256.New()
	for _, in := range inputs {
		for _, p := range in.C {
			h.Write(p.Marshal())
		}
		for _, p := range in.U {
			h.Write(p.Marshal())
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Use identical accumulation code for all schemes. This includes m updates
// from identity accumulators, and never invokes ballot verification.
func aggregate(inputs []Input) (c, u []*bn.G1) {
	c = make([]*bn.G1, len(inputs[0].C))
	u = make([]*bn.G1, len(inputs[0].U))
	for i := range c {
		c[i] = ec.Zero()
	}
	for j := range u {
		u[j] = ec.Zero()
	}
	for _, in := range inputs {
		for i := range c {
			c[i] = ec.Add(c[i], in.C[i])
		}
		for j := range u {
			u[j] = ec.Add(u[j], in.U[j])
		}
	}
	return
}

func PriScore(inputs []Input, g *bn.G1) (Result, error) {
	var out Result
	all := time.Now()
	start := time.Now()
	c, u := aggregate(inputs)
	out.AggregationMS = elapsed(start)
	start = time.Now()
	targets := make([]*bn.G1, L)
	for j := range targets {
		targets[j] = sub(u[j], c[j])
	}
	out.ReconstructionMS = elapsed(start)
	start = time.Now()
	out.Totals = make([]int, L)
	for j := range targets {
		v, e := BSGS(g, targets[j], len(inputs)*Budget)
		if e != nil {
			return out, e
		}
		out.Totals[j] = v
	}
	out.DecodingMS = elapsed(start)
	out.TotalMS = elapsed(all)
	return out, nil
}

func Ours(d *Dataset, m int) (Result, error) {
	var out Result
	all := time.Now()
	start := time.Now()
	c, u := aggregate(d.Ours[:m])
	out.AggregationMS = elapsed(start)
	start = time.Now()
	shares := make([]*bn.G1, T)
	for i := range shares {
		s, p, e := rb.Decrypt(d.RPP, c[i], d.RKeys[i])
		if e != nil {
			return out, e
		}
		if !rb.PVerify(d.RPP, i+1, s, c[i], p) {
			return out, fmt.Errorf("RB decrypted-share proof")
		}
		shares[i] = s
	}
	out.SharesMS = elapsed(start)
	start = time.Now()
	targets := unmask(shares, u)
	out.ReconstructionMS = elapsed(start)
	start = time.Now()
	out.Totals = make([]int, L)
	for j := range targets {
		v, e := BSGS(d.RPP.PP1.H0, targets[j], m*Budget)
		if e != nil {
			return out, e
		}
		out.Totals[j] = v
	}
	out.DecodingMS = elapsed(start)
	out.TotalMS = elapsed(all)
	return out, nil
}

func ThreePVSS(d *Dataset, m int) (Result, error) {
	var out Result
	out.Totals = make([]int, L)
	all := time.Now()
	for b := 0; b < Kappa; b++ {
		start := time.Now()
		c, u := aggregate(d.Three[b][:m])
		out.AggregationMS += elapsed(start)
		start = time.Now()
		shares := make([]*bn.G1, T)
		for i := range shares {
			shares[i] = ec.Mul(c[i], ec.Inv(d.TPP.SK[i]))
			// The native DLEQ algorithm, including proof generation and both
			// verification equations. Match threepvss.go's challenge encoding.
			w := scalar()
			a := ec.Mul(d.TPP.G, w)
			bb := ec.Mul(shares[i], w)
			challenge := ec.HashScalar("threepvss/decrypt", ec.PointBytes(d.TPP.PK[i], c[i], shares[i], a, bb))
			z := ec.AddScalar(w, ec.MulScalar(challenge, d.TPP.SK[i]))
			if !ec.Equal(ec.Mul(d.TPP.G, z), ec.Add(a, ec.Mul(d.TPP.PK[i], challenge))) || !ec.Equal(ec.Mul(shares[i], z), ec.Add(bb, ec.Mul(c[i], challenge))) {
				return out, fmt.Errorf("3PVSS decrypted-share proof")
			}
			if challenge.Cmp(ec.HashScalar("threepvss/decrypt", ec.PointBytes(d.TPP.PK[i], c[i], shares[i], a, bb))) != 0 {
				return out, fmt.Errorf("3PVSS challenge")
			}
		}
		out.SharesMS += elapsed(start)
		start = time.Now()
		targets := unmask(shares, u)
		out.ReconstructionMS += elapsed(start)
		start = time.Now()
		for j := range targets {
			v, e := BSGS(d.TPP.G, targets[j], m)
			if e != nil {
				return out, e
			}
			out.Totals[j] += v << b
		}
		out.DecodingMS += elapsed(start)
	}
	out.TotalMS = elapsed(all)
	return out, nil
}

func unmask(shares, u []*bn.G1) []*bn.G1 {
	out := make([]*bn.G1, len(u))
	for d := range u {
		x := integer(d - len(u) + 1)
		mask := ec.Zero()
		for i, share := range shares {
			num := big.NewInt(1)
			den := big.NewInt(1)
			for j := range shares {
				if i != j {
					num = ec.MulScalar(num, ec.SubScalar(x, integer(j+1)))
					den = ec.MulScalar(den, integer(i-j))
				}
			}
			mu := ec.MulScalar(num, ec.Inv(den))
			mask = ec.Add(mask, ec.Mul(share, mu))
		}
		out[d] = sub(u[d], mask)
	}
	return out
}

// BSGS always uses the same algorithm and encoding for all three schemes.
// Build a fresh table per coordinate, without hidden persistent precomputation.
func BSGS(base, target *bn.G1, max int) (int, error) {
	if max < 0 {
		return 0, fmt.Errorf("negative range")
	}
	size := max + 1
	s := 1
	for s*s < size {
		s++
	}
	table := make(map[[64]byte]int, s)
	cur := ec.Zero()
	for j := 0; j < s; j++ {
		var key [64]byte
		copy(key[:], cur.Marshal())
		table[key] = j
		cur = ec.Add(cur, base)
	}
	step := neg(ec.Mul(base, integer(s)))
	giant := target
	for i := 0; i <= max/s; i++ {
		var key [64]byte
		copy(key[:], giant.Marshal())
		if j, ok := table[key]; ok {
			v := i*s + j
			if v <= max {
				return v, nil
			}
		}
		giant = ec.Add(giant, step)
	}
	return 0, fmt.Errorf("bounded DL not found")
}

// ScoreDigest is independent of fresh polynomial/encryption randomness.
func ScoreDigest(scores [][]int) string {
	h := sha256.New()
	var b [8]byte
	for _, row := range scores {
		for _, v := range row {
			binary.BigEndian.PutUint64(b[:], uint64(v))
			h.Write(b[:])
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
