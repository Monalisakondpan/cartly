package ai

import (
	"encoding/json"
	"fmt"
	"strings"

	"cartly/backend/internal/money"
)

const (
	ActionRestockAlert      = "RESTOCK_ALERT"
	ActionUpdateDescription = "UPDATE_DESCRIPTION"
	ActionPriceAdjustment   = "PRICE_ADJUSTMENT"
)

// Thresholds the agent's rules are defined by. The guardrails re-check them
// against the real catalog so the model cannot act on conditions it invented.
const (
	LowStockThreshold     = 5
	ShortDescriptionChars = 25
	MaxRestockQuantity    = 1000
	MaxDescriptionChars   = 1000
	MaxPrice              = 1_000_000
	MaxReasoningChars     = 500
)

type restockPayload struct {
	RecommendedAddStock *int `json:"recommended_add_stock"`
}

type descriptionPayload struct {
	Description *string `json:"description"`
}

type pricePayload struct {
	Price *float64 `json:"price"`
}

// ValidateProposals is the guardrail layer between the LLM and the database.
// It keeps a proposal only if it names a product in this store's catalog, uses
// an allowed action whose trigger condition really holds, carries a
// well-formed payload within safe bounds, and is not a duplicate. Everything
// else is returned as a Rejection with a reason, for logging and evaluation.
func ValidateProposals(raw []ProposedAction, catalog []ProductSnapshot) ([]ProposedAction, []Rejection) {
	byID := make(map[string]ProductSnapshot, len(catalog))
	for _, p := range catalog {
		byID[p.ID] = p
	}

	accepted := []ProposedAction{}
	var rejected []Rejection
	seen := map[string]bool{}

	for _, p := range raw {
		reason := checkProposal(&p, byID)
		if reason == "" {
			key := p.ProductID + "|" + p.ActionType
			if seen[key] {
				reason = "duplicate proposal for the same product and action"
			} else if len(accepted) >= MaxProposals {
				reason = fmt.Sprintf("exceeds limit of %d proposals per run", MaxProposals)
			} else {
				seen[key] = true
			}
		}
		if reason != "" {
			rejected = append(rejected, Rejection{Proposal: p, Reason: reason})
			continue
		}
		accepted = append(accepted, p)
	}
	return accepted, rejected
}

// checkProposal returns "" when the proposal is valid, otherwise the reason it
// was rejected. It may normalize the proposal (trimmed text, canonical payload).
func checkProposal(p *ProposedAction, byID map[string]ProductSnapshot) string {
	product, ok := byID[p.ProductID]
	if !ok {
		return "product_id not in this store's catalog (hallucinated or foreign product)"
	}
	if len(p.ProposedPayload) == 0 {
		return "missing proposed_payload"
	}
	p.Reasoning = strings.TrimSpace(p.Reasoning)
	if p.Reasoning == "" {
		return "missing reasoning"
	}
	if len(p.Reasoning) > MaxReasoningChars {
		p.Reasoning = p.Reasoning[:MaxReasoningChars]
	}

	switch p.ActionType {
	case ActionRestockAlert:
		if product.StockQuantity >= LowStockThreshold {
			return fmt.Sprintf("restock proposed but stock is %d (threshold %d)", product.StockQuantity, LowStockThreshold)
		}
		var pl restockPayload
		if err := strictUnmarshal(p.ProposedPayload, &pl); err != nil || pl.RecommendedAddStock == nil {
			return "invalid payload: expected {\"recommended_add_stock\": <int>}"
		}
		n := *pl.RecommendedAddStock
		if n < 1 || n > MaxRestockQuantity {
			return fmt.Sprintf("recommended_add_stock %d out of range 1-%d", n, MaxRestockQuantity)
		}
		p.ProposedPayload = mustJSON(restockPayload{RecommendedAddStock: &n})

	case ActionUpdateDescription:
		if len(strings.TrimSpace(product.Description)) >= ShortDescriptionChars {
			return "description update proposed but current description is already long enough"
		}
		var pl descriptionPayload
		if err := strictUnmarshal(p.ProposedPayload, &pl); err != nil || pl.Description == nil {
			return "invalid payload: expected {\"description\": <string>}"
		}
		d := strings.TrimSpace(*pl.Description)
		if len(d) < ShortDescriptionChars {
			return "proposed description is too short"
		}
		if len(d) > MaxDescriptionChars {
			return fmt.Sprintf("proposed description exceeds %d characters", MaxDescriptionChars)
		}
		p.ProposedPayload = mustJSON(descriptionPayload{Description: &d})

	case ActionPriceAdjustment:
		if product.Price > 0 {
			return fmt.Sprintf("price adjustment proposed but price is already %.2f", product.Price)
		}
		var pl pricePayload
		if err := strictUnmarshal(p.ProposedPayload, &pl); err != nil || pl.Price == nil {
			return "invalid payload: expected {\"price\": <number>}"
		}
		price := *pl.Price
		if price <= 0 || price > MaxPrice {
			return fmt.Sprintf("proposed price %.2f out of range (0, %d]", price, MaxPrice)
		}
		if _, err := money.FromFloat(price); err != nil {
			return fmt.Sprintf("proposed price %v is not a valid amount: %v", price, err)
		}
		p.ProposedPayload = mustJSON(pricePayload{Price: &price})

	default:
		return fmt.Sprintf("action_type %q is not allowed", p.ActionType)
	}
	return ""
}

func strictUnmarshal(data []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// ProductChange is what approving a proposal does to its product.
// Exactly one field is set.
type ProductChange struct {
	AddStock    *int
	Description *string
	Price       *float64
}

// DecodeChange turns a stored, already-validated proposal payload into the
// product change it represents. It re-checks bounds, since the payload
// round-trips through the database before it is applied.
func DecodeChange(actionType string, payload []byte) (*ProductChange, error) {
	switch actionType {
	case ActionRestockAlert:
		var pl restockPayload
		if err := strictUnmarshal(payload, &pl); err != nil || pl.RecommendedAddStock == nil {
			return nil, fmt.Errorf("invalid restock payload")
		}
		if n := *pl.RecommendedAddStock; n < 1 || n > MaxRestockQuantity {
			return nil, fmt.Errorf("restock quantity out of range")
		}
		return &ProductChange{AddStock: pl.RecommendedAddStock}, nil
	case ActionUpdateDescription:
		var pl descriptionPayload
		if err := strictUnmarshal(payload, &pl); err != nil || pl.Description == nil {
			return nil, fmt.Errorf("invalid description payload")
		}
		if len(*pl.Description) > MaxDescriptionChars {
			return nil, fmt.Errorf("description too long")
		}
		return &ProductChange{Description: pl.Description}, nil
	case ActionPriceAdjustment:
		var pl pricePayload
		if err := strictUnmarshal(payload, &pl); err != nil || pl.Price == nil {
			return nil, fmt.Errorf("invalid price payload")
		}
		if p := *pl.Price; p <= 0 || p > MaxPrice {
			return nil, fmt.Errorf("price out of range")
		}
		return &ProductChange{Price: pl.Price}, nil
	}
	return nil, fmt.Errorf("unknown action type %q", actionType)
}
