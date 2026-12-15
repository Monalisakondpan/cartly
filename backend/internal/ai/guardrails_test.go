package ai

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

type evalCase struct {
	Name        string            `json:"name"`
	Catalog     []ProductSnapshot `json:"catalog"`
	ModelOutput agentOutput       `json:"model_output"`
	Expected    []ActionKey       `json:"expected"`
}

// TestGuardrailEval replays recorded and adversarial model outputs from
// testdata/eval_cases.json through the guardrails and scores the result.
// Any regression (a bad proposal getting through or a good one dropped)
// fails CI and is reported per case.
func TestGuardrailEval(t *testing.T) {
	data, err := os.ReadFile("testdata/eval_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []evalCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatalf("bad eval file: %v", err)
	}

	var total EvalScore
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			accepted, rejected := ValidateProposals(c.ModelOutput.Proposals, c.Catalog)
			s := Score(accepted, c.Expected)
			total.Add(s)
			if s.FalsePositives > 0 || s.FalseNegatives > 0 {
				for _, r := range rejected {
					t.Logf("rejected %s/%s: %s", r.Proposal.ProductID, r.Proposal.ActionType, r.Reason)
				}
				t.Errorf("guardrail regression: %s", s)
			}
			if len(accepted)+len(rejected) != len(c.ModelOutput.Proposals) {
				t.Errorf("every proposal must be accepted or rejected with a reason")
			}
		})
	}
	t.Logf("guardrail eval over %d cases: %s", len(cases), total)
}

func TestValidateProposals_NormalizesPayload(t *testing.T) {
	raw := []ProposedAction{{
		ProductID: "1", ActionType: ActionUpdateDescription, Reasoning: "  empty  ",
		ProposedPayload: json.RawMessage(`{"description":"   A sturdy mug that keeps coffee hot.  "}`),
	}}
	got, rej := ValidateProposals(raw, []ProductSnapshot{{ID: "1", StockQuantity: 10, Price: 5}})
	if len(got) != 1 {
		t.Fatalf("expected accepted, rejected: %+v", rej)
	}
	if got[0].Reasoning != "empty" {
		t.Errorf("reasoning not trimmed: %q", got[0].Reasoning)
	}
	if string(got[0].ProposedPayload) != `{"description":"A sturdy mug that keeps coffee hot."}` {
		t.Errorf("payload not normalized: %s", got[0].ProposedPayload)
	}
}

func TestValidateProposals_RequiresReasoning(t *testing.T) {
	raw := []ProposedAction{{ProductID: "1", ActionType: ActionRestockAlert, ProposedPayload: json.RawMessage(`{"recommended_add_stock":3}`)}}
	got, rej := ValidateProposals(raw, []ProductSnapshot{{ID: "1", StockQuantity: 0, Price: 1}})
	if len(got) != 0 || len(rej) != 1 {
		t.Fatalf("proposal without reasoning must be rejected")
	}
}

func TestDecodeChange(t *testing.T) {
	tests := []struct {
		action, payload string
		wantErr         bool
	}{
		{ActionRestockAlert, `{"recommended_add_stock":10}`, false},
		{ActionRestockAlert, `{"recommended_add_stock":0}`, true},
		{ActionUpdateDescription, `{"description":"Fine words here for a product."}`, false},
		{ActionPriceAdjustment, `{"price":19.99}`, false},
		{ActionPriceAdjustment, `{"price":-3}`, true},
		{ActionPriceAdjustment, `{"price":5,"extra":1}`, true},
		{"DELETE_PRODUCT", `{}`, true},
	}
	for _, tc := range tests {
		ch, err := DecodeChange(tc.action, []byte(tc.payload))
		if (err != nil) != tc.wantErr {
			t.Errorf("%s %s: wantErr=%v got %v", tc.action, tc.payload, tc.wantErr, err)
		}
		if err == nil && ch.AddStock == nil && ch.Description == nil && ch.Price == nil {
			t.Errorf("%s: change has no field set", tc.action)
		}
	}
}

func TestScore(t *testing.T) {
	got := []ProposedAction{
		{ProductID: "1", ActionType: ActionRestockAlert},
		{ProductID: "2", ActionType: ActionRestockAlert},
	}
	want := []ActionKey{{"1", ActionRestockAlert}, {"3", ActionPriceAdjustment}}
	s := Score(got, want)
	if s.TruePositives != 1 || s.FalsePositives != 1 || s.FalseNegatives != 1 {
		t.Fatalf("unexpected score %s", s)
	}
	if s.Precision() != 0.5 || s.Recall() != 0.5 {
		t.Fatalf("unexpected precision/recall %s", s)
	}
}

func TestExpectedActions(t *testing.T) {
	got := ExpectedActions([]ProductSnapshot{
		{ID: "1", Description: "", Price: 0, StockQuantity: 0},
		{ID: "2", Description: "A long enough description for sure.", Price: 3, StockQuantity: 99},
	})
	if len(got) != 3 {
		t.Fatalf("want 3 expected actions for product 1 only, got %+v", got)
	}
}

func TestFitDescription_CutsLongTextAtAWord(t *testing.T) {
	short := "A sturdy mug."
	if got := fitDescription(short); got != short {
		t.Errorf("short text must be unchanged, got %q", got)
	}
	long := strings.Repeat("word ", 400)
	got := fitDescription(long)
	if n := utf8.RuneCountInString(got); n > MaxDescriptionChars {
		t.Errorf("result has %d characters, limit %d", n, MaxDescriptionChars)
	}
	if !strings.HasSuffix(got, "word…") {
		t.Errorf("must end at a whole word with an ellipsis, got ...%q", got[len(got)-12:])
	}
}

// Products can't be saved at price 0 any more, so the price action now
// catches likely typos: a price 10 times away from the store's median.
func TestPriceAdjustment_CatchesOutliers(t *testing.T) {
	catalog := []ProductSnapshot{
		{ID: "1", Price: 20, StockQuantity: 50, Description: "A long enough description for sure."},
		{ID: "2", Price: 25, StockQuantity: 50, Description: "A long enough description for sure."},
		{ID: "3", Price: 30, StockQuantity: 50, Description: "A long enough description for sure."},
		{ID: "4", Price: 2999, StockQuantity: 50, Description: "A long enough description for sure."},
	}
	propose := func(id, price string) []ProposedAction {
		return []ProposedAction{{ProductID: id, ActionType: ActionPriceAdjustment, Reasoning: "typo", ProposedPayload: []byte(`{"price":` + price + `}`)}}
	}
	if got, rej := ValidateProposals(propose("4", "29.99"), catalog); len(got) != 1 {
		t.Errorf("outlier fix should pass: %v", rej)
	}
	if got, _ := ValidateProposals(propose("2", "26"), catalog); len(got) != 0 {
		t.Error("a normal price must not be changed")
	}
	if got, _ := ValidateProposals(propose("4", "5000"), catalog); len(got) != 0 {
		t.Error("the new price must itself be in line with the store")
	}
	if want := []ActionKey{{"4", ActionPriceAdjustment}}; len(ExpectedActions(catalog)) != 1 || ExpectedActions(catalog)[0] != want[0] {
		t.Errorf("expected actions: %v", ExpectedActions(catalog))
	}
	if MedianPrice(catalog[:2]) != 0 {
		t.Error("two products are too few for a median")
	}
}
