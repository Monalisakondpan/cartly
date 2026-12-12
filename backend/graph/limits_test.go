package graph

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// post sends one GraphQL request to a server with no database. Every case
// here must be rejected before a resolver (and so the database) is reached.
func post(t *testing.T, production bool, query string) (int, string) {
	t.Helper()
	srv := NewServer(&Resolver{}, production)
	body, _ := json.Marshal(map[string]string{"query": query})
	req := httptest.NewRequest(http.MethodPost, "/query", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestServer_BlocksAliasedLoginBruteForce(t *testing.T) {
	var b strings.Builder
	b.WriteString("mutation {")
	for i := 0; i < 50; i++ {
		b.WriteString(` a` + string(rune('A'+i%26)) + string(rune('a'+i/26)) +
			`: login(input: {email: "victim@example.com", password: "guess"}) { token }`)
	}
	b.WriteString("}")
	_, body := post(t, false, b.String())
	if !strings.Contains(body, "QUERY_TOO_WIDE") && !strings.Contains(body, "FIELD_REPEATED") {
		t.Fatalf("50 logins in one request were not blocked: %s", body)
	}
	_, body = post(t, false, `mutation { a: login(input: {email: "v@x.com", password: "1"}) { token }
	                                     b: login(input: {email: "v@x.com", password: "2"}) { token } }`)
	if !strings.Contains(body, "FIELD_REPEATED") {
		t.Fatalf("2 logins in one request were not blocked: %s", body)
	}
}

func TestServer_IntrospectionOffInProduction(t *testing.T) {
	q := `{ __schema { mutationType { fields { name } } } }`
	if _, body := post(t, true, q); !strings.Contains(body, "introspection disabled") {
		t.Errorf("production must refuse introspection, got %s", body)
	}
	if _, body := post(t, false, q); !strings.Contains(body, `"login"`) {
		t.Errorf("development should allow introspection, got %s", body)
	}
}

func TestServer_PricesProductListsByRows(t *testing.T) {
	q := `{ a: products(storeId: "1", limit: 100) { id name slug description price stockQuantity imageUrl }
	        b: products(storeId: "1", limit: 100) { id name slug description price stockQuantity imageUrl } }`
	if _, body := post(t, false, q); !strings.Contains(body, "COMPLEXITY_LIMIT_EXCEEDED") {
		t.Errorf("two full product pages must exceed the cost budget, got %s", body)
	}
}

func TestServer_RejectsHugeQueryDocument(t *testing.T) {
	q := "{ categories(storeId: \"1\") { id" + strings.Repeat(" name", MaxQueryTokens) + " } }"
	if _, body := post(t, false, q); !strings.Contains(strings.ToLower(body), "token") {
		t.Errorf("oversized query must be rejected by the parser, got %s", body)
	}
}

func TestProductPage(t *testing.T) {
	i := func(v int32) *int32 { return &v }
	if l, o, err := productPage(nil, nil); err != nil || l != DefaultProductLimit || o != 0 {
		t.Errorf("defaults: got %d %d %v", l, o, err)
	}
	if l, o, err := productPage(i(5), i(10)); err != nil || l != 5 || o != 10 {
		t.Errorf("valid page: got %d %d %v", l, o, err)
	}
	for _, c := range []struct{ limit, offset *int32 }{
		{i(0), nil}, {i(-1), nil}, {i(MaxProductLimit + 1), nil}, {i(1000000), nil},
		{nil, i(-5)}, {nil, i(MaxProductOffset + 1)},
	} {
		if _, _, err := productPage(c.limit, c.offset); err == nil {
			t.Errorf("limit=%v offset=%v should be rejected", deref(c.limit), deref(c.offset))
		}
	}
}

func deref(p *int32) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestValidSlug(t *testing.T) {
	for _, ok := range []string{"a", "mug", "summer-sale-2026", "x1-y2"} {
		if err := validSlug(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "My Store", "UPPER", "a/b", "a?b", "a#b", "-lead", "trail-", "dou--ble",
		"..", "café", "a_b", strings.Repeat("a", MaxSlugLength+1), "<script>"} {
		if err := validSlug(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidName(t *testing.T) {
	s := "  Mug  "
	if err := validName("product name", &s, 10); err != nil || s != "Mug" {
		t.Errorf("got %q, %v; want trimmed Mug", s, err)
	}
	blank := "   "
	if err := validName("product name", &blank, 10); err == nil {
		t.Error("blank name accepted")
	}
	long := strings.Repeat("é", 11) // 11 characters, 22 bytes
	if err := validName("product name", &long, 10); err == nil {
		t.Error("11-character name accepted")
	}
	ten := strings.Repeat("é", 10)
	if err := validName("product name", &ten, 10); err != nil {
		t.Errorf("10 multi-byte characters rejected: %v", err)
	}
}
