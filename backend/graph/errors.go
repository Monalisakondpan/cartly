package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/99designs/gqlgen/graphql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/requestid"
)

// uniqueMessages turns a unique-constraint violation into a message for
// the user, without naming the table or constraint.
var uniqueMessages = map[string]string{
	"users_email_key":              "an account with this email already exists",
	"customers_email_key":          "an account with this email already exists",
	"admins_email_key":             "an account with this email already exists",
	"stores_slug_key":              "this store URL is already taken",
	"stores_user_id_key":           "you already have a store",
	"categories_store_id_slug_key": "a category with this slug already exists in your store",
	"products_store_id_slug_key":   "a product with this slug already exists in your store",
	"orders_idempotency_key_key":   "this order has already been placed",
}

// classify maps an error to a user-safe one. ok is false when the error is
// internal and its message must not be shown.
func classify(err error) (*apperr.Error, bool) {
	if ae, ok := apperr.As(err); ok {
		return ae, true
	}
	// Raised by gqlgen when introspection is off. gqlgen wraps it with the
	// field path, so compare the cause, and only exactly.
	cause := err
	var ge *gqlerror.Error
	if errors.As(err, &ge) && ge.Err != nil {
		cause = ge.Err
	}
	if cause.Error() == "introspection disabled" {
		return apperr.New(apperr.Forbidden, "introspection disabled"), true
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.New(apperr.NotFound, "the requested item was not found"), true
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505": // unique_violation
			if msg, ok := uniqueMessages[pg.ConstraintName]; ok {
				return apperr.New(apperr.Conflict, "%s", msg), true
			}
			return apperr.New(apperr.Conflict, "this item already exists"), true
		case "23503": // foreign_key_violation
			return apperr.New(apperr.BadInput, "the request refers to an item that does not exist"), true
		case "22P02", "22003": // invalid text representation, numeric out of range
			return apperr.New(apperr.BadInput, "an ID or number in the request is not valid"), true
		case "23514", "23502": // check_violation, not_null_violation
			return apperr.New(apperr.BadInput, "a value in the request is missing or not allowed"), true
		}
	}
	return nil, false
}

// presentError is the single place where errors become API responses.
// Safe errors keep their message and get a code; everything else is logged
// with the request ID and replaced by a generic message carrying that ID.
func presentError(ctx context.Context, err error) *gqlerror.Error {
	out := graphql.DefaultErrorPresenter(ctx, err)
	id := requestid.FromContext(ctx)
	if out.Extensions == nil {
		out.Extensions = map[string]any{}
	}
	if id != "" {
		out.Extensions["requestId"] = id
	}

	if ae, ok := classify(err); ok {
		out.Message = ae.Message
		out.Extensions["code"] = string(ae.Code)
		return out
	}

	// gqlgen's own errors (e.g. a null for a required field) have no
	// underlying cause and contain no internal details.
	var ge *gqlerror.Error
	if errors.As(err, &ge) && ge.Err == nil {
		return out
	}

	requestid.Logger(ctx).Error().Err(err).Str("path", out.Path.String()).Msg("internal error")
	out.Message = "something went wrong, please try again"
	if id != "" {
		out.Message = fmt.Sprintf("%s (reference %s)", out.Message, id)
	}
	out.Extensions["code"] = string(apperr.Internal)
	out.Err = nil
	return out
}

// recoverPanic logs a resolver panic with its request ID; the presenter
// then turns it into the generic internal error.
func recoverPanic(ctx context.Context, p any) error {
	requestid.Logger(ctx).Error().Interface("panic", p).Stack().Msg("resolver panicked")
	return errors.New("panic in resolver")
}
