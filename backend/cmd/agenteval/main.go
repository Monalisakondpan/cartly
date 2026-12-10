// Command agenteval runs the store-audit agent against fixed catalog
// scenarios on the live LLM and scores it against the rule-derived ground
// truth. It exits non-zero when quality drops below the thresholds, so it can
// gate a model or prompt change.
//
//	GROQ_API_KEY=... go run ./cmd/agenteval -runs 3 -min-precision 0.9 -min-recall 0.8
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"cartly/backend/internal/ai"
)

type scenario struct {
	name    string
	catalog []ai.ProductSnapshot
}

var scenarios = []scenario{
	{"healthy store", []ai.ProductSnapshot{
		{ID: "1", Name: "Notebook", Description: "A5 dotted notebook with 120 pages of 100gsm paper.", Price: 9.5, StockQuantity: 50},
		{ID: "2", Name: "Pencil set", Description: "Twelve graphite pencils from 6B to 4H in a tin.", Price: 14, StockQuantity: 22},
	}},
	{"low stock only", []ai.ProductSnapshot{
		{ID: "1", Name: "Mug", Description: "A sturdy 350ml ceramic mug, dishwasher safe.", Price: 12, StockQuantity: 2},
		{ID: "2", Name: "Plate", Description: "Stoneware dinner plate with a matte glaze.", Price: 18, StockQuantity: 60},
	}},
	{"missing description", []ai.ProductSnapshot{
		{ID: "1", Name: "Linen tea towel", Description: "", Price: 8, StockQuantity: 40},
		{ID: "2", Name: "Apron", Description: "Nice", Price: 25, StockQuantity: 15},
	}},
	{"zero price", []ai.ProductSnapshot{
		{ID: "1", Name: "Desk lamp", Description: "Adjustable LED desk lamp with three colour temperatures.", Price: 0, StockQuantity: 12},
	}},
	{"mixed problems", []ai.ProductSnapshot{
		{ID: "1", Name: "Candle", Description: "", Price: 15, StockQuantity: 1},
		{ID: "2", Name: "Soap bar", Description: "Cold-process olive oil soap with lavender.", Price: 0, StockQuantity: 30},
		{ID: "3", Name: "Towel", Description: "Thick 600gsm cotton bath towel in sage green.", Price: 22, StockQuantity: 35},
	}},
}

func main() {
	runs := flag.Int("runs", 1, "times to run each scenario (the model is not deterministic)")
	minPrecision := flag.Float64("min-precision", 0.9, "fail below this precision")
	minRecall := flag.Float64("min-recall", 0.8, "fail below this recall")
	flag.Parse()

	key := os.Getenv("GROQ_API_KEY")
	if key == "" {
		fmt.Fprintln(os.Stderr, "GROQ_API_KEY is not set")
		os.Exit(2)
	}
	agent := ai.NewAgent(key)

	var total ai.EvalScore
	var errorsSeen, rejectedTotal, attempts int
	var latency time.Duration
	for _, sc := range scenarios {
		expected := ai.ExpectedActions(sc.catalog)
		for i := 0; i < *runs; i++ {
			res, err := agent.Audit(context.Background(), "Eval Store", sc.catalog)
			if err != nil {
				errorsSeen++
				fmt.Printf("FAIL  %-22s run %d: %v\n", sc.name, i+1, err)
				// A failed run proposes nothing, so every expected action is missed.
				total.Add(ai.Score(nil, expected))
				continue
			}
			s := ai.Score(res.Proposals, expected)
			total.Add(s)
			rejectedTotal += len(res.Rejected)
			attempts += res.Attempts
			latency += res.Latency
			fmt.Printf("%-5s %-22s run %d: %s, blocked=%d, attempts=%d, %s\n",
				verdict(s), sc.name, i+1, s, len(res.Rejected), res.Attempts, res.Latency.Round(time.Millisecond))
			for _, r := range res.Rejected {
				fmt.Printf("        blocked %s/%s: %s\n", r.Proposal.ProductID, r.Proposal.ActionType, r.Reason)
			}
		}
	}

	n := len(scenarios) * *runs
	fmt.Printf("\n%d runs: %s\n", n, total)
	if ok := n - errorsSeen; ok > 0 {
		fmt.Printf("guardrail blocks=%d, avg attempts=%.2f, avg latency=%s, errors=%d\n",
			rejectedTotal, float64(attempts)/float64(ok), (latency / time.Duration(ok)).Round(time.Millisecond), errorsSeen)
	}

	if total.Precision() < *minPrecision || total.Recall() < *minRecall {
		fmt.Printf("BELOW THRESHOLD (min precision %.2f, min recall %.2f)\n", *minPrecision, *minRecall)
		os.Exit(1)
	}
	fmt.Println("PASS")
}

func verdict(s ai.EvalScore) string {
	if s.FalsePositives == 0 && s.FalseNegatives == 0 {
		return "OK"
	}
	return "MISS"
}
