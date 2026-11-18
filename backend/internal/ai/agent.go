package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type ProductSnapshot struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Price         float64 `json:"price"`
	StockQuantity int     `json:"stock_quantity"`
}

type ProposedAction struct {
	ProductID       string          `json:"product_id"`
	ActionType      string          `json:"action_type"`
	Reasoning       string          `json:"reasoning"`
	ProposedPayload json.RawMessage `json:"proposed_payload"`
}

type agentOutput struct {
	Proposals []ProposedAction `json:"proposals"`
}

var allowedActions = map[string]bool{
	"RESTOCK_ALERT":      true,
	"UPDATE_DESCRIPTION": true,
	"PRICE_ADJUSTMENT":   true,
}

func RunStoreAuditAgent(ctx context.Context, apiKey string, storeName string, products []ProductSnapshot) ([]ProposedAction, error) {
	if len(products) == 0 {
		return nil, nil
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	snapshotJSON, err := json.Marshal(products)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal product snapshot: %w", err)
	}

	systemPrompt := `You are an autonomous e-commerce operations agent. Analyze the store's product catalog and propose high-value operational improvements.
Rules:
1. Only output valid JSON matching: {"proposals": [{"product_id": "...", "action_type": "...", "reasoning": "...", "proposed_payload": {...}}]}.
2. Allowed action_type values:
   - "RESTOCK_ALERT": when stock_quantity < 5. proposed_payload: {"recommended_add_stock": <int>}
   - "UPDATE_DESCRIPTION": when description is empty or under 25 characters. proposed_payload: {"description": "<new 2-sentence description>"}
   - "PRICE_ADJUSTMENT": when price <= 0. proposed_payload: {"price": <float>}
3. Propose at most 5 actions. If everything looks healthy, return {"proposals": []}.`

	userPrompt := fmt.Sprintf("Store: %s\nProducts JSON:\n%s", storeName, string(snapshotJSON))

	reqBody := map[string]any{
		"model": "openai/gpt-oss-20b",
		"messages": []groqMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		"response_format": map[string]string{"type": "json_object"},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", "https://groq.com", bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("agent llm request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("groq agent api error (%d): %s", resp.StatusCode, string(body))
	}

	var groqResp groqResponse
	if err := json.Unmarshal(body, &groqResp); err != nil {
		return nil, fmt.Errorf("invalid groq envelope: %w", err)
	}
	if len(groqResp.Choices) == 0 {
		return nil, fmt.Errorf("agent returned no choices")
	}

	var parsed agentOutput
	if err := json.Unmarshal([]byte(groqResp.Choices[0].Message.Content), &parsed); err != nil {
		return nil, fmt.Errorf("agent returned invalid JSON schema: %w", err)
	}

	var valid []ProposedAction
	for _, p := range parsed.Proposals {
		if allowedActions[p.ActionType] && p.ProductID != "" && len(p.ProposedPayload) > 0 {
			valid = append(valid, p)
		}
	}

	return valid, nil
}
