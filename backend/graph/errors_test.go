package graph

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/requestid"
)

// withRequestID runs presentError inside a real request context.
func present(t *testing.T, err error) *gqlerror.Error {
	t.Helper()
	var out *gqlerror.Error
	h := requestid.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out = presentError(r.Context(), err)
	}))
	req := httptest.NewRequest(http.MethodPost, "/query", nil)
	req.Header.Set(requestid.Header, "test-request-0001")
	h.ServeHTTP(httptest.NewRecorder(), req)
	return out
}

func TestPresentError_HidesDatabaseErrors(t *testing.T) {
	raw := &pgconn.PgError{Code: "42P01", Message: `relation "secret_table" does not exist`}
	for _, err := range []error{
		raw,
		fmt.Errorf("query failed: %w", raw),
		errors.New("dial tcp 10.0.0.5:5432: connection refused"),
		errors.New(`groq api error: {"error":"invalid api key sk-abc"}`),
	} {
		out := present(t, err)
		for _, secret := range []string{"secret_table", "10.0.0.5", "sk-abc", "relation", "dial tcp"} {
			if strings.Contains(out.Message, secret) {
				t.Errorf("internal detail %q leaked: %s", secret, out.Message)
			}
		}
		if out.Extensions["code"] != "INTERNAL_SERVER_ERROR" || out.Extensions["requestId"] != "test-request-0001" {
			t.Errorf("want INTERNAL_SERVER_ERROR with the request ID, got %v", out.Extensions)
		}
		if !strings.Contains(out.Message, "test-request-0001") {
			t.Errorf("message should give the user a reference to report: %s", out.Message)
		}
	}
}

func TestPresentError_FriendlyMessagesForConstraints(t *testing.T) {
	tests := []struct {
		err  error
		code string
		want string
	}{
		{&pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"}, "CONFLICT", "an account with this email already exists"},
		{&pgconn.PgError{Code: "23505", ConstraintName: "stores_slug_key"}, "CONFLICT", "this store URL is already taken"},
		{&pgconn.PgError{Code: "23505", ConstraintName: "something_new_key"}, "CONFLICT", "this item already exists"},
		{&pgconn.PgError{Code: "23503", ConstraintName: "products_category_id_fkey"}, "BAD_USER_INPUT", "does not exist"},
		{&pgconn.PgError{Code: "22P02"}, "BAD_USER_INPUT", "not valid"},
		{fmt.Errorf("lookup: %w", pgx.ErrNoRows), "NOT_FOUND", "not found"},
	}
	for _, tc := range tests {
		out := present(t, tc.err)
		if out.Extensions["code"] != tc.code || !strings.Contains(out.Message, tc.want) {
			t.Errorf("%v: got %q %v, want %s %q", tc.err, out.Message, out.Extensions["code"], tc.code, tc.want)
		}
		if strings.Contains(out.Message, "_key") || strings.Contains(out.Message, "SQLSTATE") {
			t.Errorf("constraint details leaked: %s", out.Message)
		}
	}
}

func TestPresentError_KeepsUserMessages(t *testing.T) {
	out := present(t, apperr.New(apperr.Forbidden, "unauthorized: you do not own this store"))
	if out.Message != "unauthorized: you do not own this store" || out.Extensions["code"] != "FORBIDDEN" {
		t.Errorf("user message changed: %q %v", out.Message, out.Extensions)
	}
	// Wrapping must not hide a user-facing error.
	out = present(t, fmt.Errorf("context: %w", apperr.New(apperr.BadInput, "limit must be between 1 and 100")))
	if out.Message != "limit must be between 1 and 100" || out.Extensions["code"] != "BAD_USER_INPUT" {
		t.Errorf("wrapped user message lost: %q %v", out.Message, out.Extensions)
	}
}

func TestServer_PanicBecomesGenericError(t *testing.T) {
	// A Resolver with no database panics on first use; the client must
	// get the generic error, not a stack trace or Go runtime message.
	_, body := post(t, true, `{ products(storeId: "1") { id } }`)
	if !strings.Contains(body, "INTERNAL_SERVER_ERROR") || strings.Contains(body, "nil pointer") || strings.Contains(body, "goroutine") {
		t.Errorf("panic not masked: %s", body)
	}
}

func TestServer_NoFieldSuggestionsInProduction(t *testing.T) {
	q := `{ products(storeId: "1") { nam } }`
	if _, body := post(t, true, q); strings.Contains(body, "Did you mean") {
		t.Errorf("production must not suggest field names: %s", body)
	}
	if _, body := post(t, false, q); !strings.Contains(body, "Did you mean") {
		t.Errorf("development should keep suggestions: %s", body)
	}
}


func TestPresentError_UnknownErrorWithSameTextIsStillInternal(t *testing.T) {
	// Only the exact gqlgen message is allowlisted, never a wrapped one.
	out := present(t, fmt.Errorf("db: %w", errors.New("introspection disabled")))
	if out.Extensions["code"] != "INTERNAL_SERVER_ERROR" {
		t.Errorf("wrapped error must stay internal, got %v", out.Extensions["code"])
	}
}
