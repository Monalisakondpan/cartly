package ai

import (
	"bytes"
	"context"
	"strings"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type groqRequest struct {
	Model    string        `json:"model"`
	Messages []groqMessage `json:"messages"`
}

type groqMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type groqResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// MaxKeywordChars limits the keywords a seller may send with a description
// request, which go straight into the prompt.
const MaxKeywordChars = 300

// maxResponseBytes caps how much of the AI provider's answer is read.
const maxResponseBytes = 1 << 20

// GenerateProductDescription asks the model for a short listing text. The
// result is trimmed and cut to MaxDescriptionChars at a word boundary, so it
// always fits the product's description field.
func GenerateProductDescription(ctx context.Context, apiKey, productName, keywords string) (string, error) {
	prompt := fmt.Sprintf(
		"Write a short, appealing product description (2-3 sentences) for an online store listing. Product name: %s. Keywords: %s. Do not include any preamble, just the description text.",
		productName, keywords,
	)

	reqBody := groqRequest{
		Model: AgentModel,
		Messages: []groqMessage{
			{Role: "user", Content: prompt},
		},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, GroqChatURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("groq api error (%d)", resp.StatusCode)
	}

	var groqResp groqResponse
	if err := json.Unmarshal(body, &groqResp); err != nil {
		return "", err
	}

	if len(groqResp.Choices) == 0 {
		return "", fmt.Errorf("no description generated")
	}

	text := strings.TrimSpace(groqResp.Choices[0].Message.Content)
	if text == "" {
		return "", fmt.Errorf("empty description generated")
	}
	return fitDescription(text), nil
}

// fitDescription cuts text to MaxDescriptionChars characters, at the last
// space before the limit, so a long answer can still be saved.
func fitDescription(text string) string {
	runes := []rune(text)
	if len(runes) <= MaxDescriptionChars {
		return text
	}
	cut := string(runes[:MaxDescriptionChars-1])
	if i := strings.LastIndex(cut, " "); i > MaxDescriptionChars/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:") + "…"
}