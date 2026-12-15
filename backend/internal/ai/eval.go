package ai

import (
	"fmt"
	"strings"
)

// ActionKey identifies a proposal for scoring: which product, which action.
type ActionKey struct {
	ProductID  string `json:"product_id"`
	ActionType string `json:"action_type"`
}

// EvalScore counts proposals against an expected set.
type EvalScore struct {
	TruePositives  int
	FalsePositives int
	FalseNegatives int
}

func (s *EvalScore) Add(o EvalScore) {
	s.TruePositives += o.TruePositives
	s.FalsePositives += o.FalsePositives
	s.FalseNegatives += o.FalseNegatives
}

// Precision is the share of proposed actions that were correct.
// With nothing proposed it is 1, since nothing proposed was wrong.
func (s EvalScore) Precision() float64 {
	if s.TruePositives+s.FalsePositives == 0 {
		return 1
	}
	return float64(s.TruePositives) / float64(s.TruePositives+s.FalsePositives)
}

// Recall is the share of expected actions that were proposed.
func (s EvalScore) Recall() float64 {
	if s.TruePositives+s.FalseNegatives == 0 {
		return 1
	}
	return float64(s.TruePositives) / float64(s.TruePositives+s.FalseNegatives)
}

func (s EvalScore) String() string {
	return fmt.Sprintf("precision=%.2f recall=%.2f (tp=%d fp=%d fn=%d)",
		s.Precision(), s.Recall(), s.TruePositives, s.FalsePositives, s.FalseNegatives)
}

// Score compares the proposals an agent run produced with the expected set.
func Score(got []ProposedAction, expected []ActionKey) EvalScore {
	want := map[ActionKey]bool{}
	for _, k := range expected {
		want[k] = true
	}
	var s EvalScore
	seen := map[ActionKey]bool{}
	for _, p := range got {
		k := ActionKey{ProductID: p.ProductID, ActionType: p.ActionType}
		if seen[k] {
			continue
		}
		seen[k] = true
		if want[k] {
			s.TruePositives++
		} else {
			s.FalsePositives++
		}
	}
	for k := range want {
		if !seen[k] {
			s.FalseNegatives++
		}
	}
	return s
}

// ExpectedActions derives the ground-truth actions for a catalog from the
// agent's rules. The live eval uses it so scenarios need no hand-written labels.
// It does not apply the per-run cap; scenarios should stay within MaxProposals.
func ExpectedActions(catalog []ProductSnapshot) []ActionKey {
	var out []ActionKey
	median := MedianPrice(catalog)
	for _, p := range catalog {
		if p.StockQuantity < LowStockThreshold {
			out = append(out, ActionKey{p.ID, ActionRestockAlert})
		}
		if len(strings.TrimSpace(p.Description)) < ShortDescriptionChars {
			out = append(out, ActionKey{p.ID, ActionUpdateDescription})
		}
		if PriceLooksWrong(p.Price, median) {
			out = append(out, ActionKey{p.ID, ActionPriceAdjustment})
		}
	}
	return out
}
