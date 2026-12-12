// Package gqlguard rejects GraphQL operations that are too large or that
// repeat expensive fields, before any resolver runs.
//
// The HTTP rate limiter counts requests, but one GraphQL request can hold
// many operations through aliases, e.g.
//
//	mutation { a: login(...) b: login(...) c: login(...) ... }
//
// which turns one "request" into hundreds of password guesses or database
// queries. These checks close that gap.
package gqlguard

import (
	"context"
	"fmt"
	"strings"

	"github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// Limits configures the guard. A zero value disables that check.
type Limits struct {
	// MaxDepth is the deepest allowed field nesting. Introspection
	// (__schema, __type) is not counted; it is disabled in production.
	MaxDepth int
	// MaxRootFields caps top-level fields (aliases included) per operation.
	MaxRootFields int
	// SingleUse lists fields that may appear at most once per operation,
	// such as login and password-reset mutations.
	SingleUse []string
}

// Guard is a gqlgen handler extension that enforces Limits.
type Guard struct {
	limits    Limits
	singleUse map[string]bool
}

var _ interface {
	graphql.HandlerExtension
	graphql.OperationContextMutator
} = &Guard{}

// New returns a Guard for the given limits.
func New(l Limits) *Guard {
	g := &Guard{limits: l, singleUse: map[string]bool{}}
	for _, f := range l.SingleUse {
		g.singleUse[f] = true
	}
	return g
}

func (g *Guard) ExtensionName() string                          { return "QueryGuard" }
func (g *Guard) Validate(schema graphql.ExecutableSchema) error { return nil }

// MutateOperationContext runs after the query is parsed and validated,
// and before any resolver executes.
func (g *Guard) MutateOperationContext(ctx context.Context, rc *graphql.OperationContext) *gqlerror.Error {
	if rc.Operation == nil {
		return nil
	}
	return g.Check(rc.Operation)
}

// Check applies the limits to one operation.
func (g *Guard) Check(op *ast.OperationDefinition) *gqlerror.Error {
	roots := countRootFields(op.SelectionSet)
	if g.limits.MaxRootFields > 0 && roots > g.limits.MaxRootFields {
		return limitError("QUERY_TOO_WIDE",
			fmt.Sprintf("operation has %d top-level fields; the limit is %d", roots, g.limits.MaxRootFields))
	}

	if d := depth(op.SelectionSet); g.limits.MaxDepth > 0 && d > g.limits.MaxDepth {
		return limitError("QUERY_TOO_DEEP",
			fmt.Sprintf("operation is nested %d levels deep; the limit is %d", d, g.limits.MaxDepth))
	}

	if len(g.singleUse) > 0 {
		counts := map[string]int{}
		countFields(op.SelectionSet, counts)
		for name, n := range counts {
			if g.singleUse[name] && n > 1 {
				return limitError("FIELD_REPEATED",
					fmt.Sprintf("%q may be requested only once per operation", name))
			}
		}
	}
	return nil
}

func limitError(code, msg string) *gqlerror.Error {
	return &gqlerror.Error{Message: msg, Extensions: map[string]any{"code": code}}
}

func isIntrospection(name string) bool { return strings.HasPrefix(name, "__") }

// depth is the deepest field nesting. Fragments are followed; validation
// has already rejected fragment cycles, so this terminates.
func depth(set ast.SelectionSet) int {
	max := 0
	for _, sel := range set {
		d := 0
		switch s := sel.(type) {
		case *ast.Field:
			if isIntrospection(s.Name) {
				continue
			}
			d = 1 + depth(s.SelectionSet)
		case *ast.InlineFragment:
			d = depth(s.SelectionSet)
		case *ast.FragmentSpread:
			if s.Definition != nil {
				d = depth(s.Definition.SelectionSet)
			}
		}
		if d > max {
			max = d
		}
	}
	return max
}

// countRootFields counts top-level fields, looking through fragments.
func countRootFields(set ast.SelectionSet) int {
	n := 0
	for _, sel := range set {
		switch s := sel.(type) {
		case *ast.Field:
			if s.Name != "__typename" {
				n++
			}
		case *ast.InlineFragment:
			n += countRootFields(s.SelectionSet)
		case *ast.FragmentSpread:
			if s.Definition != nil {
				n += countRootFields(s.Definition.SelectionSet)
			}
		}
	}
	return n
}

// countFields counts the top-level fields by their schema name (not their
// alias), following fragments. Only top-level fields are counted: mutations
// like login and refreshToken only exist there, and a result field with the
// same name (RefreshPayload.refreshToken) must not count as a second call.
func countFields(set ast.SelectionSet, counts map[string]int) {
	for _, sel := range set {
		switch s := sel.(type) {
		case *ast.Field:
			counts[s.Name]++
		case *ast.InlineFragment:
			countFields(s.SelectionSet, counts)
		case *ast.FragmentSpread:
			if s.Definition != nil {
				countFields(s.Definition.SelectionSet, counts)
			}
		}
	}
}
