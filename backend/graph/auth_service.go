package graph

// Accounts and sessions: registration, login, tokens, password changes and resets.
// The GraphQL resolvers in schema.resolvers.go call these.

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	pgx "github.com/jackc/pgx/v5"
	zlog "github.com/rs/zerolog/log"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/email"
	"cartly/backend/internal/session"
)

func (r *Resolver) register(ctx context.Context, input model.RegisterInput) (*model.AuthUser, error) {
	input.Email = email.Normalize(input.Email)
	if err := email.ValidAddress(input.Email); err != nil {
		return nil, apperr.New(apperr.BadInput, "please enter a valid email address")
	}
	if err := auth.ValidatePassword(input.Password); err != nil {
		return nil, err
	}
	hashedPassword, err := auth.HashPassword(input.Password)
	if err != nil {
		return nil, err
	}
	var user model.AuthUser
	err = r.DB.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, role, first_name, last_name, mobile_number, country, address)
		 VALUES ($1, $2, 'owner', $3, $4, $5, $6, $7)
		 RETURNING id, email, role, first_name, last_name, mobile_number, country, address`,
		input.Email, hashedPassword, input.FirstName, input.LastName, input.MobileNumber, input.Country, input.Address,
	).Scan(&user.ID, &user.Email, &user.Role, &user.FirstName, &user.LastName, &user.MobileNumber, &user.Country, &user.Address)
	if err != nil {
		return nil, err
	}
	if err := r.startEmailVerification(ctx, r.DB, "owner", user.ID, user.Email); err != nil {
		return nil, err
	}

	r.Mailer.SendAsync(user.Email, r.Mailer.Welcome(input.FirstName, "/login"), "welcome")

	return &user, nil
}

func (r *Resolver) login(ctx context.Context, input model.LoginInput) (*model.AuthPayload, error) {
	input.Email = email.Normalize(input.Email)
	if err := r.checkLoginLock(ctx, "owner", input.Email); err != nil {
		return nil, err
	}
	var user model.AuthUser
	var passwordHash string
	var suspended bool
	err := r.DB.QueryRow(ctx,
		`SELECT id, email, role, password_hash, suspended_at IS NOT NULL FROM users WHERE LOWER(email) = $1`,
		input.Email,
	).Scan(&user.ID, &user.Email, &user.Role, &passwordHash, &suspended)
	if err != nil {
		burnPasswordCheck(input.Password)
		r.recordLoginFailure(ctx, "owner", input.Email)
		return nil, errInvalidLogin
	}
	if !auth.CheckPassword(input.Password, passwordHash) {
		r.recordLoginFailure(ctx, "owner", input.Email)
		return nil, errInvalidLogin
	}
	r.clearLoginFailures(ctx, "owner", input.Email)
	// Said only after a correct password, so it reveals nothing to a guesser.
	if suspended {
		return nil, ErrSuspended
	}
	token, err := auth.GenerateToken(user.ID, user.Role, r.Config.JWTSecret)
	if err != nil {
		return nil, err
	}
	refreshToken, err := auth.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	if err := auth.StoreRefreshToken(ctx, r.DB, refreshToken, user.ID, user.Role); err != nil {
		return nil, err
	}
	return &model.AuthPayload{
		Token:        token,
		RefreshToken: handOverRefreshToken(ctx, user.Role, refreshToken),
		User:         &user,
	}, nil
}

func (r *Resolver) registerCustomer(ctx context.Context, input model.RegisterCustomerInput) (*model.CustomerAuthPayload, error) {
	input.Email = email.Normalize(input.Email)
	if err := email.ValidAddress(input.Email); err != nil {
		return nil, apperr.New(apperr.BadInput, "please enter a valid email address")
	}
	if err := auth.ValidatePassword(input.Password); err != nil {
		return nil, err
	}
	hashedPassword, err := auth.HashPassword(input.Password)
	if err != nil {
		return nil, err
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var customer model.Customer
	err = tx.QueryRow(ctx,
		`INSERT INTO customers (email, password_hash, full_name)
		 VALUES ($1, $2, $3)
		 RETURNING id, email, full_name`,
		input.Email, hashedPassword, input.FullName,
	).Scan(&customer.ID, &customer.Email, &customer.FullName)
	if err != nil {
		return nil, err
	}

	token, err := auth.GenerateToken(customer.ID, "customer", r.Config.JWTSecret)
	if err != nil {
		return nil, err
	}
	refreshToken, err := auth.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	if err := auth.StoreRefreshToken(ctx, tx, refreshToken, customer.ID, "customer"); err != nil {
		return nil, err
	}
	if err := r.startEmailVerification(ctx, tx, "customer", customer.ID, customer.Email); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	r.Mailer.SendAsync(customer.Email, r.Mailer.Welcome(input.FullName, "/login"), "welcome")

	return &model.CustomerAuthPayload{
		Token:        token,
		RefreshToken: handOverRefreshToken(ctx, "customer", refreshToken),
		Customer:     &customer,
	}, nil
}

func (r *Resolver) loginCustomer(ctx context.Context, input model.LoginCustomerInput) (*model.CustomerAuthPayload, error) {
	input.Email = email.Normalize(input.Email)
	if err := r.checkLoginLock(ctx, "customer", input.Email); err != nil {
		return nil, err
	}
	var customer model.Customer
	var passwordHash string
	var suspended bool
	err := r.DB.QueryRow(ctx,
		`SELECT id, email, full_name, password_hash, suspended_at IS NOT NULL FROM customers WHERE LOWER(email) = $1`,
		input.Email,
	).Scan(&customer.ID, &customer.Email, &customer.FullName, &passwordHash, &suspended)
	if err != nil {
		burnPasswordCheck(input.Password)
		r.recordLoginFailure(ctx, "customer", input.Email)
		return nil, errInvalidLogin
	}
	if !auth.CheckPassword(input.Password, passwordHash) {
		r.recordLoginFailure(ctx, "customer", input.Email)
		return nil, errInvalidLogin
	}
	r.clearLoginFailures(ctx, "customer", input.Email)
	if suspended {
		return nil, ErrSuspended
	}
	token, err := auth.GenerateToken(customer.ID, "customer", r.Config.JWTSecret)
	if err != nil {
		return nil, err
	}
	refreshToken, err := auth.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	if err := auth.StoreRefreshToken(ctx, r.DB, refreshToken, customer.ID, "customer"); err != nil {
		return nil, err
	}
	return &model.CustomerAuthPayload{
		Token:        token,
		RefreshToken: handOverRefreshToken(ctx, "customer", refreshToken),
		Customer:     &customer,
	}, nil
}

func (r *Resolver) loginAdmin(ctx context.Context, input model.LoginAdminInput) (*model.AdminAuthPayload, error) {
	input.Email = email.Normalize(input.Email)
	if err := r.checkLoginLock(ctx, "admin", input.Email); err != nil {
		return nil, err
	}
	var admin model.Admin
	var passwordHash string
	err := r.DB.QueryRow(ctx,
		`SELECT id, email, password_hash FROM admins WHERE LOWER(email) = $1`,
		input.Email,
	).Scan(&admin.ID, &admin.Email, &passwordHash)
	if err != nil {
		burnPasswordCheck(input.Password)
		r.recordLoginFailure(ctx, "admin", input.Email)
		return nil, errInvalidLogin
	}
	if !auth.CheckPassword(input.Password, passwordHash) {
		r.recordLoginFailure(ctx, "admin", input.Email)
		return nil, errInvalidLogin
	}
	r.clearLoginFailures(ctx, "admin", input.Email)
	token, err := auth.GenerateToken(admin.ID, "admin", r.Config.JWTSecret)
	if err != nil {
		return nil, err
	}
	refreshToken, err := auth.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	if err := auth.StoreRefreshToken(ctx, r.DB, refreshToken, admin.ID, "admin"); err != nil {
		return nil, err
	}
	return &model.AdminAuthPayload{
		Token:        token,
		RefreshToken: handOverRefreshToken(ctx, "admin", refreshToken),
		Admin:        &admin,
	}, nil
}

func (r *Resolver) refreshToken(ctx context.Context, refreshToken *string, role *string) (*model.RefreshPayload, error) {
	raw, cookieRole, err := refreshTokenFrom(ctx, refreshToken, role)
	if err != nil {
		return nil, err
	}
	subjectID, subjectRole, newRefreshToken, err := auth.RotateRefreshToken(ctx, r.DB, raw)
	if err != nil {
		if errors.Is(err, auth.ErrRefreshTokenReuse) {
			zlog.Warn().Str("subject_id", subjectID).Str("role", subjectRole).Msg("refresh token reuse detected, all sessions revoked")
		}
		if errors.Is(err, auth.ErrInvalidRefreshToken) || errors.Is(err, auth.ErrRefreshTokenReuse) {
			if cookieRole != "" {
				session.ClearRefreshCookie(ctx, cookieRole) // the session is over
			}
			return nil, err
		}
		zlog.Error().Err(err).Msg("refresh token rotation failed")
		return nil, apperr.New(apperr.Unavailable, "could not refresh your session, please log in again")
	}

	// Suspension revokes every refresh token; this also catches a refresh
	// that raced with it.
	if suspended, err := r.isSuspended(ctx, subjectRole, subjectID); err != nil {
		return nil, err
	} else if suspended {
		if err := auth.RevokeAllRefreshTokens(ctx, r.DB, subjectID, subjectRole); err != nil {
			return nil, err
		}
		if cookieRole != "" {
			session.ClearRefreshCookie(ctx, cookieRole)
		}
		return nil, ErrSuspended
	}

	newToken, err := auth.GenerateToken(subjectID, subjectRole, r.Config.JWTSecret)
	if err != nil {
		return nil, err
	}
	if cookieRole != "" && cookieRole != subjectRole {
		session.ClearRefreshCookie(ctx, cookieRole)
	}

	return &model.RefreshPayload{
		Token:        newToken,
		RefreshToken: handOverRefreshToken(ctx, subjectRole, newRefreshToken),
	}, nil
}

func (r *Resolver) logout(ctx context.Context, refreshToken *string, role *string) (bool, error) {
	raw, cookieRole, err := refreshTokenFrom(ctx, refreshToken, role)
	if err != nil {
		return false, err
	}
	if cookieRole != "" {
		session.ClearRefreshCookie(ctx, cookieRole)
	}
	if raw == "" {
		return true, nil // no session on this device
	}
	// Always succeed, so this endpoint can't be used to test whether a token exists.
	if err := auth.RevokeRefreshToken(ctx, r.DB, raw); err != nil {
		zlog.Error().Err(err).Msg("logout: could not revoke refresh token")
		return false, apperr.New(apperr.Unavailable, "could not log out, please try again")
	}
	return true, nil
}

func (r *Resolver) logoutAllDevices(ctx context.Context) (bool, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil {
		return false, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in")
	}
	if err := auth.RevokeAllRefreshTokens(ctx, r.DB, user.UserID, user.Role); err != nil {
		zlog.Error().Err(err).Msg("logoutAllDevices: could not revoke sessions")
		return false, apperr.New(apperr.Unavailable, "could not log out other devices, please try again")
	}
	session.ClearRefreshCookie(ctx, user.Role)
	zlog.Info().Str("subject_id", user.UserID).Str("role", user.Role).Msg("all sessions revoked by user")
	return true, nil
}

func (r *Resolver) requestPasswordReset(ctx context.Context, emailAddress string, role string) (bool, error) {
	var subjectID string
	var tableName string

	switch role {
	case "owner":
		tableName = "users"
	case "customer":
		tableName = "customers"
	case "admin":
		tableName = "admins"
	default:
		return false, apperr.New(apperr.BadInput, "invalid role")
	}

	// Unknown emails get the same "true" answer as real ones, so this form
	// can't be used to find out who has an account.
	// Addresses are matched without regard to case, and the link goes to the
	// address on the account.
	var accountEmail string
	query := fmt.Sprintf(`SELECT id, email FROM %s WHERE LOWER(email) = $1`, tableName)
	err := r.DB.QueryRow(ctx, query, email.Normalize(emailAddress)).Scan(&subjectID, &accountEmail)
	if err != nil {
		return true, nil
	}

	// One email per account per minute, so the form can't flood an inbox.
	recent, err := auth.RecentResetRequested(ctx, r.DB, subjectID, role)
	if err != nil {
		return false, err
	}
	if recent {
		return true, nil
	}

	resetToken, err := auth.GenerateResetToken()
	if err != nil {
		return false, err
	}
	if err := auth.StoreResetToken(ctx, r.DB, resetToken, subjectID, role); err != nil {
		return false, err
	}

	resetLink := fmt.Sprintf("%s/reset-password?token=%s&role=%s",
		r.Config.FrontendURL, url.QueryEscape(resetToken), url.QueryEscape(role))
	r.Mailer.SendAsync(accountEmail, email.PasswordReset(resetLink), "password_reset")

	return true, nil
}

func (r *Resolver) resetPassword(ctx context.Context, token string, newPassword string) (bool, error) {
	// Check the new password before touching the link, so a rejected password
	// doesn't use up the user's reset link.
	if err := auth.ValidatePassword(newPassword); err != nil {
		return false, err
	}
	hashedPassword, err := auth.HashPassword(newPassword)
	if err != nil {
		return false, err
	}

	// Consuming the link, changing the password and ending old sessions happen
	// in one transaction: all of it takes effect, or none of it does.
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	subjectID, role, err := auth.ConsumeResetToken(ctx, tx, token)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidResetToken) {
			return false, err
		}
		zlog.Error().Err(err).Msg("reset password: could not consume token")
		return false, apperr.New(apperr.Unavailable, "could not reset your password, please try again")
	}

	var tableName string
	switch role {
	case "owner":
		tableName = "users"
	case "customer":
		tableName = "customers"
	case "admin":
		tableName = "admins"
	default:
		return false, auth.ErrInvalidResetToken
	}

	// tableName comes from the fixed switch above, never from user input.
	query := fmt.Sprintf(`UPDATE %s SET password_hash = $1 WHERE id = $2 RETURNING email`, tableName)
	var accountEmail string
	err = tx.QueryRow(ctx, query, hashedPassword, subjectID).Scan(&accountEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		// The account was deleted after the link was sent.
		return false, auth.ErrInvalidResetToken
	}
	if err != nil {
		zlog.Error().Err(err).Msg("reset password: could not update password")
		return false, apperr.New(apperr.Unavailable, "could not reset your password, please try again")
	}
	// A reset proves the owner controls the email, so a login lock is lifted.
	if _, err := tx.Exec(ctx, `DELETE FROM login_attempts WHERE role = $1 AND email_hash = $2`, role, loginKey(accountEmail)); err != nil {
		return false, err
	}

	// The old password may be known to someone else, so every existing
	// session of this account is ended.
	if err := auth.RevokeAllRefreshTokens(ctx, tx, subjectID, role); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	zlog.Info().Str("subject_id", subjectID).Str("role", role).Msg("password reset completed, sessions revoked")
	return true, nil
}

func (r *Resolver) me(ctx context.Context) (*model.CurrentUser, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil {
		return nil, nil
	}

	var currentUser model.CurrentUser
	currentUser.ID = user.UserID
	currentUser.Role = user.Role

	var tableName string
	var nameColumn string
	switch user.Role {
	case "owner":
		tableName = "users"
		nameColumn = "NULLIF(TRIM(COALESCE(first_name, '') || ' ' || COALESCE(last_name, '')), '')"
	case "customer":
		tableName = "customers"
		nameColumn = "full_name"
	case "admin":
		tableName = "admins"
		nameColumn = "NULL"
	default:
		return nil, apperr.New(apperr.BadInput, "unknown role")
	}

	query := fmt.Sprintf(`SELECT email, %s FROM %s WHERE id = $1`, nameColumn, tableName)
	err := r.DB.QueryRow(ctx, query, user.UserID).Scan(&currentUser.Email, &currentUser.Name)
	if err != nil {
		return nil, err
	}
	if currentUser.EmailVerified, err = r.emailVerified(ctx, user.Role, user.UserID); err != nil {
		return nil, err
	}

	return &currentUser, nil
}
