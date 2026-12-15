package graph

import (
	"context"
	"testing"

	"cartly/backend/internal/apperr"
)

func TestAIQuota_StopsAtTheHourlyLimit(t *testing.T) {
	f := newOrderFixture(t, "aiquota")
	ctx := context.Background()
	t.Cleanup(func() { f.r.DB.Exec(ctx, `DELETE FROM ai_calls WHERE owner_id = $1`, f.ownerID) })

	for i := 0; i < aiHourlyLimits["audit"]; i++ {
		if err := f.r.useAIQuota(ctx, f.ownerID, "audit"); err != nil {
			t.Fatalf("call %d within the limit refused: %v", i+1, err)
		}
	}
	if err := f.r.useAIQuota(ctx, f.ownerID, "audit"); !isCode(err, apperr.TooManyRequests) {
		t.Fatalf("the call over the limit must be refused, got %v", err)
	}
	if err := f.r.useAIQuota(ctx, f.ownerID, "description"); err != nil {
		t.Errorf("each AI feature has its own limit: %v", err)
	}
	f.r.DB.Exec(ctx, `UPDATE ai_calls SET created_at = NOW() - INTERVAL '2 hours' WHERE owner_id = $1`, f.ownerID)
	if err := f.r.useAIQuota(ctx, f.ownerID, "audit"); err != nil {
		t.Errorf("calls older than an hour must not count: %v", err)
	}
}

func TestGenerateDescription_ChecksInputFirst(t *testing.T) {
	r := setupTestResolver(t)
	r.Config.GroqAPIKey = "test-key"
	mr := &mutationResolver{r}
	ctx := contextAsOwner("1")
	kw := ""
	for len(kw) <= 300 {
		kw += "keyword "
	}
	if _, err := mr.GenerateProductDescription(ctx, "Mug", &kw); !isCode(err, apperr.BadInput) {
		t.Errorf("keywords over the limit must be refused before any AI call, got %v", err)
	}
	if _, err := mr.GenerateProductDescription(ctx, "   ", nil); !isCode(err, apperr.BadInput) {
		t.Errorf("an empty product name must be refused, got %v", err)
	}
}
