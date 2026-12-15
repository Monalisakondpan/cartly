package graph

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"cartly/backend/graph/model"
	"cartly/backend/internal/ai"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/money"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

// Proposal lifecycle: the agent only ever writes PENDING rows. A store owner
// must approve one before it changes a product (human in the loop).
const (
	ProposalPending  = "PENDING"
	ProposalApproved = "APPROVED"
	ProposalRejected = "REJECTED"
)

// maxAuditProducts bounds the catalog sent to the LLM in one run.
const maxAuditProducts = 100

// auditFunc runs the LLM agent. Tests replace it with a stub.
var auditFunc = func(ctx context.Context, apiKey, storeName string, products []ai.ProductSnapshot) (*ai.AuditResult, error) {
	return ai.RunStoreAuditAgent(ctx, apiKey, storeName, products)
}

const proposalColumns = `ap.id, ap.store_id, ap.product_id, p.name, ap.action_type, ap.reasoning,
	ap.proposed_payload::text, ap.status, ap.created_at, ap.reviewed_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProposal(row rowScanner) (*model.AgentProposal, error) {
	var p model.AgentProposal
	var createdAt time.Time
	var reviewedAt *time.Time
	if err := row.Scan(&p.ID, &p.StoreID, &p.ProductID, &p.ProductName, &p.ActionType, &p.Reasoning,
		&p.ProposedPayload, &p.Status, &createdAt, &reviewedAt); err != nil {
		return nil, err
	}
	p.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	if reviewedAt != nil {
		s := reviewedAt.UTC().Format(time.RFC3339)
		p.ReviewedAt = &s
	}
	return &p, nil
}

// ownerStore returns the store of the logged-in owner.
func (r *Resolver) ownerStore(ctx context.Context) (user *auth.UserContext, storeID, storeName string, err error) {
	user = auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, "", "", apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}
	err = r.DB.QueryRow(ctx, `SELECT id, name FROM stores WHERE user_id = $1`, user.UserID).Scan(&storeID, &storeName)
	if err != nil {
		return nil, "", "", apperr.New(apperr.Conflict, "you need to create a store first")
	}
	return user, storeID, storeName, nil
}

func newRunID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (r *Resolver) runStoreAudit(ctx context.Context) ([]*model.AgentProposal, error) {
	user, storeID, storeName, err := r.ownerStore(ctx)
	if err != nil {
		return nil, err
	}
	if r.Config.GroqAPIKey == "" {
		return nil, apperr.New(apperr.Unavailable, "AI agent is not configured on this server")
	}
	if err := r.useAIQuota(ctx, user.UserID, "audit"); err != nil {
		return nil, err
	}

	runID := newRunID()
	logger := log.With().Str("component", "store_audit_agent").Str("run_id", runID).Str("store_id", storeID).Logger()

	rows, err := r.DB.Query(ctx,
		`SELECT id, name, COALESCE(description, ''), price, stock_quantity
		 FROM products WHERE store_id = $1 AND archived_at IS NULL ORDER BY id LIMIT $2`, storeID, maxAuditProducts)
	if err != nil {
		return nil, err
	}
	var products []ai.ProductSnapshot
	for rows.Next() {
		var p ai.ProductSnapshot
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.StockQuantity); err != nil {
			rows.Close()
			return nil, err
		}
		products = append(products, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	logger.Info().Int("products", len(products)).Msg("agent run started")
	result, err := auditFunc(ctx, r.Config.GroqAPIKey, storeName, products)
	if err != nil {
		ev := logger.Error().Err(err)
		if result != nil {
			ev = ev.Int("attempts", result.Attempts).Dur("latency", result.Latency)
		}
		ev.Msg("agent run failed")
		return nil, apperr.New(apperr.Unavailable, "the AI agent could not complete the audit, please try again later")
	}
	for _, rej := range result.Rejected {
		logger.Warn().
			Str("product_id", rej.Proposal.ProductID).
			Str("action_type", rej.Proposal.ActionType).
			Str("reason", rej.Reason).
			Msg("guardrail blocked proposal")
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	created := []*model.AgentProposal{}
	skipped := 0
	for _, p := range result.Proposals {
		// One open proposal per product and action: re-running the audit
		// must not pile up duplicates the owner has not reviewed yet.
		var id string
		err := tx.QueryRow(ctx,
			`INSERT INTO agent_proposals (store_id, product_id, action_type, reasoning, proposed_payload)
			 SELECT $1::int, $2::int, $3::varchar, $4::text, $5::jsonb
			 WHERE NOT EXISTS (
			   SELECT 1 FROM agent_proposals
			   WHERE store_id = $1::int AND product_id = $2::int AND action_type = $3::varchar AND status = 'PENDING')
			 RETURNING id`,
			storeID, p.ProductID, p.ActionType, p.Reasoning, []byte(p.ProposedPayload),
		).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			skipped++
			continue
		}
		if err != nil {
			return nil, err
		}
		prop, err := scanProposal(tx.QueryRow(ctx,
			`SELECT `+proposalColumns+` FROM agent_proposals ap
			 LEFT JOIN products p ON p.id = ap.product_id WHERE ap.id = $1`, id))
		if err != nil {
			return nil, err
		}
		created = append(created, prop)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	logger.Info().
		Int("attempts", result.Attempts).
		Dur("latency", result.Latency).
		Int("accepted", len(result.Proposals)).
		Int("blocked", len(result.Rejected)).
		Int("already_pending", skipped).
		Int("created", len(created)).
		Msg("agent run completed")
	return created, nil
}

func (r *Resolver) listProposals(ctx context.Context, status *string) ([]*model.AgentProposal, error) {
	_, storeID, _, err := r.ownerStore(ctx)
	if err != nil {
		return nil, err
	}
	query := `SELECT ` + proposalColumns + ` FROM agent_proposals ap
	          LEFT JOIN products p ON p.id = ap.product_id
	          WHERE ap.store_id = $1`
	args := []any{storeID}
	if status != nil && *status != "" {
		switch *status {
		case ProposalPending, ProposalApproved, ProposalRejected:
		default:
			return nil, apperr.New(apperr.BadInput, "status must be PENDING, APPROVED or REJECTED")
		}
		query += ` AND ap.status = $2`
		args = append(args, *status)
	}
	query += ` ORDER BY ap.created_at DESC, ap.id DESC LIMIT 100`

	rows, err := r.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.AgentProposal{}
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// reviewProposal records the owner's decision. Approving applies the change
// to the product in the same transaction, so a proposal is never marked
// APPROVED without its change taking effect, and never applied twice.
func (r *Resolver) reviewProposal(ctx context.Context, proposalID string, approve bool) (*model.AgentProposal, error) {
	user, storeID, _, err := r.ownerStore(ctx)
	if err != nil {
		return nil, err
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var productID *string
	var actionType, status string
	var payload []byte
	err = tx.QueryRow(ctx,
		`SELECT product_id, action_type, status, proposed_payload::text
		 FROM agent_proposals WHERE id = $1 AND store_id = $2 FOR UPDATE`,
		proposalID, storeID,
	).Scan(&productID, &actionType, &status, &payload)
	if err != nil {
		return nil, apperr.New(apperr.NotFound, "proposal not found or unauthorized")
	}
	if status != ProposalPending {
		return nil, apperr.New(apperr.Conflict, "proposal has already been %s", map[string]string{
			ProposalApproved: "approved", ProposalRejected: "rejected"}[status])
	}

	newStatus := ProposalRejected
	if approve {
		newStatus = ProposalApproved
		if productID == nil {
			return nil, apperr.New(apperr.NotFound, "the product for this proposal no longer exists")
		}
		change, err := ai.DecodeChange(actionType, payload)
		if err != nil {
			return nil, apperr.New(apperr.BadInput, "proposal payload is invalid: %v", err)
		}
		var res interface{ RowsAffected() int64 }
		switch {
		case change.AddStock != nil:
			// A restock alert is a reminder to reorder, not a delivery: the
			// stock count only changes when the goods arrive and the seller
			// updates it. Adding stock here would let the shop sell items
			// it doesn't have. Approving just records that it was seen.
			res, err = tx.Exec(ctx, `SELECT 1 FROM products WHERE id = $1 AND store_id = $2 AND archived_at IS NULL`,
				*productID, storeID)
		case change.Description != nil:
			res, err = tx.Exec(ctx, `UPDATE products SET description = $1 WHERE id = $2 AND store_id = $3 AND archived_at IS NULL`,
				*change.Description, *productID, storeID)
		case change.Price != nil:
			price, perr := money.FromFloat(*change.Price)
			if perr != nil || price == 0 {
				return nil, apperr.New(apperr.BadInput, "proposal has an invalid price")
			}
			res, err = tx.Exec(ctx, `UPDATE products SET price = $1 WHERE id = $2 AND store_id = $3 AND archived_at IS NULL`,
				price.String(), *productID, storeID)
		}
		if err != nil {
			return nil, err
		}
		if res == nil || res.RowsAffected() == 0 {
			return nil, apperr.New(apperr.NotFound, "the product for this proposal no longer exists")
		}
	}

	if _, err := tx.Exec(ctx,
		`UPDATE agent_proposals SET status = $1, reviewed_by = $2, reviewed_at = NOW() WHERE id = $3`,
		newStatus, user.UserID, proposalID); err != nil {
		return nil, err
	}
	prop, err := scanProposal(tx.QueryRow(ctx,
		`SELECT `+proposalColumns+` FROM agent_proposals ap
		 LEFT JOIN products p ON p.id = ap.product_id WHERE ap.id = $1`, proposalID))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	log.Info().
		Str("component", "store_audit_agent").
		Str("store_id", storeID).
		Str("proposal_id", proposalID).
		Str("action_type", actionType).
		Str("decision", newStatus).
		Msg("proposal reviewed")
	return prop, nil
}
