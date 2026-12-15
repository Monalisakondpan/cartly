package graph

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"cartly/backend/internal/ai"
)

type agentFixture struct {
	r        *Resolver
	ownerID  string
	storeID  string
	lowStock string // product with stock 2, needs restock
	healthy  string // product with stock 50
}

// setupAgentFixture creates an owner, a store and two products, and stubs
// the LLM with a fixed set of proposals so the tests need no API key.
func setupAgentFixture(t *testing.T, slug string, llmProposals func(f *agentFixture) []ai.ProposedAction) *agentFixture {
	t.Helper()
	r := setupTestResolver(t)
	r.Config.GroqAPIKey = "test-key"
	ctx := context.Background()
	f := &agentFixture{r: r}

	if err := r.DB.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, role, first_name, last_name)
		 VALUES ($1, 'x', 'owner', 'Agent', 'Owner') RETURNING id`, slug+"@example.com",
	).Scan(&f.ownerID); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	t.Cleanup(func() {
		// Stores no longer cascade away with their seller: remove the test
		// store's products and the store first, then the seller.
		r.DB.Exec(ctx, `DELETE FROM agent_proposals WHERE store_id IN (SELECT id FROM stores WHERE user_id = $1)`, f.ownerID)
		r.DB.Exec(ctx, `DELETE FROM products WHERE store_id IN (SELECT id FROM stores WHERE user_id = $1)`, f.ownerID)
		r.DB.Exec(ctx, `DELETE FROM stores WHERE user_id = $1`, f.ownerID)
		r.DB.Exec(ctx, `DELETE FROM users WHERE id = $1`, f.ownerID)
	})

	if err := r.DB.QueryRow(ctx,
		`INSERT INTO stores (user_id, name, slug) VALUES ($1, 'Agent Store', $2) RETURNING id`, f.ownerID, slug,
	).Scan(&f.storeID); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	if err := r.DB.QueryRow(ctx,
		`INSERT INTO products (store_id, name, slug, description, price, stock_quantity)
		 VALUES ($1, 'Low Mug', 'low-mug', 'A sturdy ceramic mug for coffee lovers.', 10, 2) RETURNING id`, f.storeID,
	).Scan(&f.lowStock); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	if err := r.DB.QueryRow(ctx,
		`INSERT INTO products (store_id, name, slug, description, price, stock_quantity)
		 VALUES ($1, 'Full Plate', 'full-plate', 'A stoneware dinner plate with matte glaze.', 15, 50) RETURNING id`, f.storeID,
	).Scan(&f.healthy); err != nil {
		t.Fatalf("setup failed: %v", err)
	}

	orig := auditFunc
	auditFunc = func(ctx context.Context, apiKey, storeName string, products []ai.ProductSnapshot) (*ai.AuditResult, error) {
		accepted, rejected := ai.ValidateProposals(llmProposals(f), products)
		return &ai.AuditResult{Proposals: accepted, Rejected: rejected, Attempts: 1}, nil
	}
	t.Cleanup(func() { auditFunc = orig })
	return f
}

func restockFor(f *agentFixture) []ai.ProposedAction {
	return []ai.ProposedAction{
		{ProductID: f.lowStock, ActionType: ai.ActionRestockAlert, Reasoning: "Only 2 left",
			ProposedPayload: json.RawMessage(`{"recommended_add_stock":20}`)},
		// The guardrails must drop these two: stock is healthy, and the id is not in the store.
		{ProductID: f.healthy, ActionType: ai.ActionRestockAlert, Reasoning: "restock anyway",
			ProposedPayload: json.RawMessage(`{"recommended_add_stock":20}`)},
		{ProductID: "99999999", ActionType: ai.ActionRestockAlert, Reasoning: "ghost",
			ProposedPayload: json.RawMessage(`{"recommended_add_stock":20}`)},
	}
}

func stockOf(t *testing.T, r *Resolver, productID string) int {
	t.Helper()
	var n int
	if err := r.DB.QueryRow(context.Background(), `SELECT stock_quantity FROM products WHERE id = $1`, productID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAgent_RunCreatesOnlyGuardedPendingProposals(t *testing.T) {
	f := setupAgentFixture(t, "agent-run-test", restockFor)
	mr := &mutationResolver{f.r}
	ctx := contextAsOwner(f.ownerID)

	created, err := mr.RunStoreAuditAgent(ctx)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if len(created) != 1 || *created[0].ProductID != f.lowStock || created[0].Status != ProposalPending {
		t.Fatalf("want one PENDING proposal for the low-stock product, got %+v", created)
	}
	if created[0].ProductName == nil || *created[0].ProductName != "Low Mug" {
		t.Errorf("product name not joined: %+v", created[0].ProductName)
	}
	if stockOf(t, f.r, f.lowStock) != 2 {
		t.Error("running the agent must not change products before a human approves")
	}

	// Re-running must not duplicate the still-pending proposal.
	again, err := mr.RunStoreAuditAgent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Errorf("re-run created %d duplicate proposals", len(again))
	}
}

func TestAgent_ApproveAppliesChangeOnce(t *testing.T) {
	f := setupAgentFixture(t, "agent-approve-test", restockFor)
	mr := &mutationResolver{f.r}
	ctx := contextAsOwner(f.ownerID)

	created, err := mr.RunStoreAuditAgent(ctx)
	if err != nil || len(created) != 1 {
		t.Fatalf("setup run failed: %v %+v", err, created)
	}
	reviewed, err := mr.ReviewAgentProposal(ctx, created[0].ID, true)
	if err != nil {
		t.Fatalf("approve failed: %v", err)
	}
	if reviewed.Status != ProposalApproved || reviewed.ReviewedAt == nil {
		t.Errorf("want APPROVED with reviewedAt, got %+v", reviewed)
	}
	// A restock alert is a reminder to reorder: approving it must not
	// invent stock the shop doesn't have.
	if got := stockOf(t, f.r, f.lowStock); got != 2 {
		t.Errorf("stock after approving a restock alert = %d, want it unchanged at 2", got)
	}

	if _, err := mr.ReviewAgentProposal(ctx, created[0].ID, true); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("second approve should fail as already reviewed, got %v", err)
	}
	if got := stockOf(t, f.r, f.lowStock); got != 2 {
		t.Errorf("stock changed on second approve: %d", got)
	}
}

func TestAgent_ApproveDescriptionUpdatesTheProduct(t *testing.T) {
	f := setupAgentFixture(t, "agent-approve-desc", func(f *agentFixture) []ai.ProposedAction {
		return []ai.ProposedAction{{ProductID: f.lowStock, ActionType: ai.ActionUpdateDescription, Reasoning: "too short",
			ProposedPayload: json.RawMessage(`{"description":"A hand-glazed ceramic mug that keeps coffee warm."}`)}}
	})
	f.r.DB.Exec(context.Background(), `UPDATE products SET description = 'Mug' WHERE id = $1`, f.lowStock)
	mr := &mutationResolver{f.r}
	ctx := contextAsOwner(f.ownerID)
	created, err := mr.RunStoreAuditAgent(ctx)
	if err != nil || len(created) != 1 {
		t.Fatalf("setup run failed: %v %+v", err, created)
	}
	if _, err := mr.ReviewAgentProposal(ctx, created[0].ID, true); err != nil {
		t.Fatal(err)
	}
	var desc string
	f.r.DB.QueryRow(context.Background(), `SELECT description FROM products WHERE id = $1`, f.lowStock).Scan(&desc)
	if desc != "A hand-glazed ceramic mug that keeps coffee warm." {
		t.Errorf("approved description not applied, got %q", desc)
	}
}

func TestAgent_RejectLeavesProductUnchanged(t *testing.T) {
	f := setupAgentFixture(t, "agent-reject-test", restockFor)
	mr := &mutationResolver{f.r}
	ctx := contextAsOwner(f.ownerID)

	created, err := mr.RunStoreAuditAgent(ctx)
	if err != nil || len(created) != 1 {
		t.Fatalf("setup run failed: %v", err)
	}
	reviewed, err := mr.ReviewAgentProposal(ctx, created[0].ID, false)
	if err != nil || reviewed.Status != ProposalRejected {
		t.Fatalf("reject failed: %v %+v", err, reviewed)
	}
	if stockOf(t, f.r, f.lowStock) != 2 {
		t.Error("rejecting must not change the product")
	}

	qr := &queryResolver{f.r}
	pending := ProposalPending
	list, err := qr.AgentProposals(ctx, &pending)
	if err != nil || len(list) != 0 {
		t.Errorf("want no pending proposals after reject, got %d (%v)", len(list), err)
	}
	all, err := qr.AgentProposals(ctx, nil)
	if err != nil || len(all) != 1 {
		t.Errorf("want 1 proposal in history, got %d (%v)", len(all), err)
	}
}

func TestAgent_OtherOwnerCannotReviewOrList(t *testing.T) {
	// The LLM stub is global and the last fixture's stub wins, so owner A goes last.
	g := setupAgentFixture(t, "agent-owner-b-test", func(*agentFixture) []ai.ProposedAction { return nil })
	f := setupAgentFixture(t, "agent-owner-a-test", restockFor)
	mr := &mutationResolver{f.r}

	created, err := mr.RunStoreAuditAgent(contextAsOwner(f.ownerID))
	if err != nil || len(created) != 1 {
		t.Fatalf("setup run failed: %v", err)
	}

	intruder := contextAsOwner(g.ownerID)
	if _, err := mr.ReviewAgentProposal(intruder, created[0].ID, true); err == nil {
		t.Fatal("another owner must not be able to approve this proposal")
	}
	if stockOf(t, f.r, f.lowStock) != 2 {
		t.Error("product changed by another owner's approve")
	}
	list, err := (&queryResolver{f.r}).AgentProposals(intruder, nil)
	if err != nil || len(list) != 0 {
		t.Errorf("another owner must see none of these proposals, got %d", len(list))
	}
}

func TestAgent_RequiresOwnerRole(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	if _, err := mr.RunStoreAuditAgent(contextAsCustomer("1")); err == nil {
		t.Error("customers must not run the agent")
	}
	if _, err := mr.ReviewAgentProposal(context.Background(), "1", true); err == nil {
		t.Error("anonymous users must not review proposals")
	}
}

func TestAgent_InvalidStatusFilter(t *testing.T) {
	f := setupAgentFixture(t, "agent-status-test", restockFor)
	bad := "DONE"
	if _, err := (&queryResolver{f.r}).AgentProposals(contextAsOwner(f.ownerID), &bad); err == nil {
		t.Error("unknown status filter should be rejected")
	}
}
