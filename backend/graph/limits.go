package graph

import (
	"cartly/backend/internal/apperr"

	"cartly/backend/internal/gqlguard"
)

// Paging limits for the public products list. Without them one request
// could ask for every product in a store, or skip millions of rows.
const (
	DefaultProductLimit = 100
	MaxProductLimit     = 100
	MaxProductOffset    = 10_000
	MaxSearchLength     = 100
)

// MaxQueryComplexity is the cost budget of one operation: each field costs
// 1, and a list costs its children times the number of rows it may return.
// One full page of products with every field costs 1 + 11*100 = 1101.
const MaxQueryComplexity = 1200

// QueryLimits are enforced on every operation before resolvers run.
var QueryLimits = gqlguard.Limits{
	MaxDepth:      6,
	MaxRootFields: 10,
	// Expensive or brute-forceable fields: one per request, so aliases
	// cannot turn one request into many password guesses or LLM calls.
	SingleUse: []string{
		"login", "loginCustomer", "loginAdmin",
		"register", "registerCustomer",
		"requestPasswordReset", "resetPassword", "refreshToken",
		"createOrder", "generateProductDescription", "runStoreAuditAgent",
	},
}

// productPage validates paging arguments and applies the defaults and caps.
func productPage(limit, offset *int32) (int32, int32, error) {
	l, o := int32(DefaultProductLimit), int32(0)
	if limit != nil {
		if *limit < 1 || *limit > MaxProductLimit {
			return 0, 0, apperr.New(apperr.BadInput, "limit must be between 1 and %d", MaxProductLimit)
		}
		l = *limit
	}
	if offset != nil {
		if *offset < 0 || *offset > MaxProductOffset {
			return 0, 0, apperr.New(apperr.BadInput, "offset must be between 0 and %d", MaxProductOffset)
		}
		o = *offset
	}
	return l, o, nil
}

// NewComplexity prices list fields by how many rows they can return.
func NewComplexity() ComplexityRoot {
	var c ComplexityRoot
	c.Query.Products = func(child int, _ string, _, _ *string, limit, _ *int32) int {
		rows := DefaultProductLimit
		if limit != nil && *limit > 0 && *limit <= MaxProductLimit {
			rows = int(*limit)
		}
		return 1 + child*rows
	}
	return c
}
