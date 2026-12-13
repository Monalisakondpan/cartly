package graph

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

// ownerOnly returns the logged-in seller, or an error for anyone else.
func ownerOnly(ctx context.Context) (*auth.UserContext, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}
	return user, nil
}

// updateCategory renames a category of the seller's own open store. A
// category of another store answers "not found", so its existence isn't
// revealed.
func (r *Resolver) updateCategory(ctx context.Context, id string, in model.UpdateCategoryInput) (*model.Category, error) {
	user, err := ownerOnly(ctx)
	if err != nil {
		return nil, err
	}
	if in.Name == nil && in.Slug == nil {
		return nil, apperr.New(apperr.BadInput, "nothing to change: give a name or a slug")
	}
	if in.Name != nil {
		if err := validName("category name", in.Name, 100); err != nil {
			return nil, err
		}
	}
	if in.Slug != nil {
		if err := validSlug(*in.Slug); err != nil {
			return nil, err
		}
	}

	var c model.Category
	err = r.DB.QueryRow(ctx,
		`UPDATE categories c SET name = COALESCE($3, c.name), slug = COALESCE($4, c.slug)
		 FROM stores s
		 WHERE c.id = $1 AND s.id = c.store_id AND s.user_id = $2 AND s.closed_at IS NULL
		 RETURNING c.id, c.store_id, c.name, c.slug`,
		id, user.UserID, in.Name, in.Slug,
	).Scan(&c.ID, &c.StoreID, &c.Name, &c.Slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.New(apperr.NotFound, "category not found")
	}
	if err != nil {
		return nil, err // a duplicate slug is turned into a friendly message by the presenter
	}
	return &c, nil
}

// deleteCategory removes a category of the seller's own open store. Its
// products are kept and simply have no category any more (the foreign key
// sets category_id to NULL).
func (r *Resolver) deleteCategory(ctx context.Context, id string) (bool, error) {
	user, err := ownerOnly(ctx)
	if err != nil {
		return false, err
	}
	tag, err := r.DB.Exec(ctx,
		`DELETE FROM categories c USING stores s
		 WHERE c.id = $1 AND s.id = c.store_id AND s.user_id = $2 AND s.closed_at IS NULL`,
		id, user.UserID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, apperr.New(apperr.NotFound, "category not found")
	}
	return true, nil
}

// likeEscape makes a search term match literally in LIKE/ILIKE: without it
// a search for "%" or "_" matched every product.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}
