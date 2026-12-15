package graph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	zlog "github.com/rs/zerolog/log"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/session"
)

// Privacy rights: a seller or customer can download what Cartly holds about
// them and delete their account.

// exportMyData returns the account's data as a JSON document.
func (r *Resolver) exportMyData(ctx context.Context) (string, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || (user.Role != "owner" && user.Role != "customer") {
		return "", apperr.New(apperr.Unauthenticated, "unauthorized: log in as a seller or customer")
	}
	export := map[string]any{"exportedAt": time.Now().UTC().Format(time.RFC3339), "role": user.Role}

	// Every query below returns JSON built by Postgres, already shaped for
	// the export, so no row is left out by a missing struct field.
	queries := map[string]string{}
	if user.Role == "customer" {
		queries["account"] = `SELECT row_to_json(x) FROM (SELECT id, email, full_name, created_at, email_verified_at FROM customers WHERE id = $1) x`
		queries["orders"] = `SELECT COALESCE(json_agg(x ORDER BY x.id), '[]') FROM (
			SELECT o.id, s.name AS store, o.status, o.total, o.created_at,
			       json_build_object('fullName', o.ship_full_name, 'phone', o.ship_phone, 'line1', o.ship_line1,
			                         'line2', o.ship_line2, 'city', o.ship_city, 'postalCode', o.ship_postal_code,
			                         'country', o.ship_country) AS shipping,
			       (SELECT json_agg(json_build_object('product', p.name, 'quantity', oi.quantity, 'price', oi.price_at_purchase))
			          FROM order_items oi JOIN products p ON p.id = oi.product_id WHERE oi.order_id = o.id) AS items
			FROM orders o JOIN stores s ON s.id = o.store_id WHERE o.customer_id = $1) x`
	} else {
		queries["account"] = `SELECT row_to_json(x) FROM (SELECT id, email, first_name, last_name, mobile_number, country, address, created_at, email_verified_at FROM users WHERE id = $1) x`
		queries["store"] = `SELECT row_to_json(x) FROM (SELECT id, name, slug, description, created_at FROM stores WHERE user_id = $1) x`
		queries["products"] = `SELECT COALESCE(json_agg(x ORDER BY x.id), '[]') FROM (
			SELECT p.id, p.name, p.slug, p.description, p.price, p.stock_quantity, p.image_url
			FROM products p JOIN stores s ON s.id = p.store_id WHERE s.user_id = $1 AND p.archived_at IS NULL) x`
	}
	for key, q := range queries {
		var raw []byte
		err := r.DB.QueryRow(ctx, q, user.UserID).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			export[key] = nil
			continue
		}
		if err != nil {
			return "", err
		}
		export[key] = json.RawMessage(raw)
	}
	out, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		return "", err
	}
	zlog.Info().Str("subject_id", user.UserID).Str("role", user.Role).Msg("account data exported")
	return string(out), nil
}

// deleteMyAccount removes a seller or customer account after checking the
// password.
//
//   - A customer's orders are the sellers' records, so they stay, but the
//     account and the names, phone numbers and street addresses on its
//     orders are wiped. It is refused while an order is still on its way.
//   - A seller's open store is closed first (its unshipped orders are
//     cancelled and those customers emailed), then the account is deleted.
func (r *Resolver) deleteMyAccount(ctx context.Context, password string) (bool, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || (user.Role != "owner" && user.Role != "customer") {
		return false, apperr.New(apperr.Unauthenticated, "unauthorized: log in as a seller or customer")
	}
	table := accountTables[user.Role]

	var addr, hash string
	err := r.DB.QueryRow(ctx, fmt.Sprintf(`SELECT email, password_hash FROM %s WHERE id = $1`, table), user.UserID).Scan(&addr, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, apperr.New(apperr.Unauthenticated, "this account no longer exists")
	}
	if err != nil {
		return false, err
	}
	if err := r.checkLoginLock(ctx, user.Role, addr); err != nil {
		return false, err
	}
	if !auth.CheckPassword(password, hash) {
		r.recordLoginFailure(ctx, user.Role, addr)
		return false, apperr.New(apperr.BadInput, "password is incorrect")
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var cancelled []string
	if user.Role == "customer" {
		var open int
		if err := tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM orders WHERE customer_id = $1 AND status IN ('pending', 'paid', 'shipped')`, user.UserID,
		).Scan(&open); err != nil {
			return false, err
		}
		if open > 0 {
			return false, apperr.New(apperr.Conflict,
				"you have %d order(s) that are not delivered or cancelled yet; cancel them or wait until they arrive, then delete your account", open)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE orders SET ship_full_name = 'Deleted customer', ship_phone = '', ship_line1 = '', ship_line2 = NULL,
			        ship_postal_code = ''
			 WHERE customer_id = $1`, user.UserID); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE customers SET email = 'deleted-' || id || '@deleted.invalid', full_name = 'Deleted customer',
			        password_hash = '!', suspended_at = COALESCE(suspended_at, NOW())
			 WHERE id = $1`, user.UserID); err != nil {
			return false, err
		}
	} else {
		var storeID string
		err := tx.QueryRow(ctx, `SELECT id FROM stores WHERE user_id = $1`, user.UserID).Scan(&storeID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		if storeID != "" {
			if cancelled, err = closeStore(ctx, tx, storeID); err != nil {
				return false, err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, user.UserID); err != nil {
			return false, err
		}
	}
	if err := auth.RevokeAllRefreshTokens(ctx, tx, user.UserID, user.Role); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM login_attempts WHERE role = $1 AND email_hash = $2`, user.Role, loginKey(addr)); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	r.notifyOrderStatus(ctx, "cancelled", cancelled...)
	session.ClearRefreshCookie(ctx, user.Role)
	zlog.Info().Str("subject_id", user.UserID).Str("role", user.Role).Msg("account deleted by its owner")
	return true, nil
}
