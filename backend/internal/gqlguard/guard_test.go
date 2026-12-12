package gqlguard

import (
	"testing"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
)

var schema = gqlparser.MustLoadSchema(&ast.Source{Input: `
type Query { stores: [Store!]! me: User }
type Store { id: ID! owner: User products: [Product!]! }
type Product { id: ID! store: Store }
type User { id: ID! }
type Mutation { login(email: String!, password: String!): String! logout: Boolean! }
`})

var guard = New(Limits{MaxDepth: 4, MaxRootFields: 3, SingleUse: []string{"login"}})

func check(t *testing.T, query string) string {
	t.Helper()
	doc, errs := gqlparser.LoadQuery(schema, query)
	if errs != nil {
		t.Fatalf("test query is invalid: %v", errs)
	}
	if err := guard.Check(doc.Operations[0]); err != nil {
		return err.Extensions["code"].(string)
	}
	return ""
}

func TestGuard_AllowsNormalQueries(t *testing.T) {
	for _, q := range []string{
		`{ stores { id owner { id } products { id } } }`,
		`mutation { login(email: "a", password: "b") }`,
		`{ __schema { types { name fields { name type { name ofType { name ofType { name } } } } } } }`,
	} {
		if code := check(t, q); code != "" {
			t.Errorf("rejected (%s): %s", code, q)
		}
	}
}

func TestGuard_BlocksRepeatedLoginThroughAliases(t *testing.T) {
	q := `mutation { a: login(email: "x", password: "1") b: login(email: "x", password: "2") }`
	if code := check(t, q); code != "FIELD_REPEATED" {
		t.Errorf("two logins in one request: want FIELD_REPEATED, got %q", code)
	}
}

func TestGuard_BlocksRepeatedLoginHiddenInFragments(t *testing.T) {
	q := `mutation { a: login(email: "x", password: "1") ...F }
	      fragment F on Mutation { b: login(email: "x", password: "2") }`
	if code := check(t, q); code != "FIELD_REPEATED" {
		t.Errorf("login hidden in a fragment: want FIELD_REPEATED, got %q", code)
	}
}

func TestGuard_BlocksTooManyRootFields(t *testing.T) {
	q := `{ a: stores { id } b: stores { id } c: stores { id } d: stores { id } }`
	if code := check(t, q); code != "QUERY_TOO_WIDE" {
		t.Errorf("4 aliased roots with limit 3: want QUERY_TOO_WIDE, got %q", code)
	}
}

func TestGuard_BlocksDeepNesting(t *testing.T) {
	q := `{ stores { products { store { products { store { id } } } } } }`
	if code := check(t, q); code != "QUERY_TOO_DEEP" {
		t.Errorf("6 levels with limit 4: want QUERY_TOO_DEEP, got %q", code)
	}
	viaFragment := `{ stores { ...P } } fragment P on Store { products { store { products { id } } } }`
	if code := check(t, viaFragment); code != "QUERY_TOO_DEEP" {
		t.Errorf("depth hidden in a fragment: want QUERY_TOO_DEEP, got %q", code)
	}
}
