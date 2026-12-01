package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"time"

	bench "PVote/baselines/tallybench"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	out := flag.String("out", "experiments/aggregation-tally-scaling", "fresh output directory")
	runs := flag.Int("runs", 5, "measured repetitions per scheme and voter count")
	counts := flag.String("voters", "10,100,500,1000,2500,5000,10000", "voter counts")
	flag.Parse()
	runtime.GOMAXPROCS(1)
	if _, e := os.Stat(filepath.Join(*out, "metadata.json")); e == nil {
		panic("output already exists")
	}
	must(os.MkdirAll(*out, 0755))
	var values []int
	max := 0
	for _, s := range strings.Split(*counts, ",") {
		m, e := strconv.Atoi(s)
		must(e)
		if m < 2 {
			panic("need at least two voters")
		}
		values = append(values, m)
		if m > max {
			max = m
		}
	}
	if *runs < 1 {
		panic("runs")
	}
	meta := map[string]interface{}{"started_utc": time.Now().UTC().Format(time.RFC3339), "completed": false, "n": bench.N, "l": bench.L, "t": bench.T, "kappa": bench.Kappa, "budget": bench.Budget, "voters": values, "runs": *runs, "go_version": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH, "gomaxprocs": 1, "scope": "all ballot aggregation plus normal-case tally; no ballot generation or validation, no network/EVM; native RB decryption/proof verification; native-equivalent 3PVSS proof checks and common interpolation; common fresh-table BSGS per coordinate; 3PVSS retains all four bit planes; PriScore all registered voters complete"}
	writeMeta := func() {
		b, e := json.MarshalIndent(meta, "", "  ")
		must(e)
		must(os.WriteFile(filepath.Join(*out, "metadata.json"), b, 0644))
	}
	writeMeta()
	log := func(s string) { fmt.Println(time.Now().Format("15:04:05"), s) }
	log("preparing fresh tally inputs outside timed sections")
	d, e := bench.NewDataset(max, log)
	must(e)
	b, e := json.Marshal(d.Scores)
	must(e)
	must(os.WriteFile(filepath.Join(*out, "scores.json"), b, 0644))
	meta["scores_sha256"] = bench.ScoreDigest(d.Scores)
	meta["ours_tally_input_sha256"] = bench.Digest(d.Ours)
	for bit := 0; bit < bench.Kappa; bit++ {
		meta[fmt.Sprintf("three_bit_%d_tally_input_sha256", bit)] = bench.Digest(d.Three[bit])
	}
	writeMeta()
	f, e := os.Create(filepath.Join(*out, "samples.jsonl"))
	must(e)
	defer f.Close()
	writer := json.NewEncoder(f)
	for _, m := range values {
		log(fmt.Sprintf("preparing PriScore ciphertexts for a %d-voter election", m))
		prior := d.PriScoreInput(m)
		expected := bench.Expected(d.Scores[:m])
		digest := bench.Digest(prior)
		functions := []func() (bench.Result, error){func() (bench.Result, error) { return bench.Ours(d, m) }, func() (bench.Result, error) { return bench.PriScore(prior, d.PPP.G) }, func() (bench.Result, error) { return bench.ThreePVSS(d, m) }}
		names := []string{"PVote", "PriScore", "3PVSS-bit"}
		// One untimed warmup per scheme; rotate measured order each repetition.
		for i, fn := range functions {
			r, e := fn()
			must(e)
			if !reflect.DeepEqual(r.Totals, expected) {
				panic(fmt.Sprintf("%s warmup totals mismatch", names[i]))
			}
		}
		for run := 0; run < *runs; run++ {
			for order := 0; order < 3; order++ {
				i := (run + order) % 3
				runtime.GC()
				r, e := functions[i]()
				must(e)
				if !reflect.DeepEqual(r.Totals, expected) {
					panic(fmt.Sprintf("%s measured totals mismatch", names[i]))
				}
				must(writer.Encode(map[string]interface{}{"m": m, "scheme": names[i], "run": run + 1, "order": order + 1, "result": r, "expected_totals": expected, "priscore_input_sha256": digest}))
				log(fmt.Sprintf("m=%d %-9s run=%d aggregate=%.3f shares=%.3f reconstruct=%.3f DL=%.3f total=%.3f ms", m, names[i], run+1, r.AggregationMS, r.SharesMS, r.ReconstructionMS, r.DecodingMS, r.TotalMS))
			}
		}
	}
	meta["completed"] = true
	meta["finished_utc"] = time.Now().UTC().Format(time.RFC3339)
	writeMeta()
}
