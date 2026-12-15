package graph

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/gqlguard"
	"cartly/backend/internal/money"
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
	c.Query.CartProducts = func(child int, _ string, ids []string) int { return 1 + child*len(ids) }
	c.Query.CustomerOrders = func(child int, limit, _ *int32) int { return pagedCost(child, limit) }
	paged := func(child int, limit, _ *int32) int { return pagedCost(child, limit) }
	c.Query.MyOrders = paged
	c.Query.Stores = paged
	c.Query.AllStores = paged
	c.Query.AllOwners = paged
	c.Query.AllCustomers = paged
	c.Query.AllOrders = paged
	return c
}

// pagedCost prices a paged list by the most rows it can return.
func pagedCost(child int, limit *int32) int {
	rows := DefaultPageSize
	if limit != nil && *limit > 0 && *limit <= MaxPageSize {
		rows = int(*limit)
	}
	return 1 + child*rows
}

// Order limits. A quantity below 1 used to be accepted: ordering -5 of a
// product added stock and produced a negative total.
const (
	MaxOrderLines   = 50
	MaxLineQuantity = 1000
	MaxStock        = 1_000_000
)

func validOrderItems(items []*model.OrderItemInput) error {
	if len(items) == 0 {
		return apperr.New(apperr.BadInput, "an order needs at least one item")
	}
	if len(items) > MaxOrderLines {
		return apperr.New(apperr.BadInput, "an order can have at most %d items", MaxOrderLines)
	}
	for _, it := range items {
		if it == nil || it.Quantity < 1 || it.Quantity > MaxLineQuantity {
			return apperr.New(apperr.BadInput, "quantity must be between 1 and %d", MaxLineQuantity)
		}
	}
	return nil
}

// sortedByProduct returns the items ordered by product ID without changing
// the caller's slice.
func sortedByProduct(items []*model.OrderItemInput) []*model.OrderItemInput {
	out := slices.Clone(items)
	slices.SortStableFunc(out, func(a, b *model.OrderItemInput) int {
		if len(a.ProductID) != len(b.ProductID) { // numeric IDs: shorter is smaller
			return len(a.ProductID) - len(b.ProductID)
		}
		return strings.Compare(a.ProductID, b.ProductID)
	})
	return out
}

// validPrice converts an API price to exact cents. Prices must be positive
// and have at most two decimals; 19.999 is rejected, not silently rounded.
func validPrice(f float64) (money.Cents, error) {
	c, err := money.FromFloat(f)
	if err != nil {
		return 0, apperr.New(apperr.BadInput, "price: %v", err)
	}
	if c == 0 {
		return 0, apperr.New(apperr.BadInput, "price must be greater than 0")
	}
	return c, nil
}

func validStock(n int32) error {
	if n < 0 || n > MaxStock {
		return apperr.New(apperr.BadInput, "stock quantity must be between 0 and %d", MaxStock)
	}
	return nil
}

// MaxSlugLength keeps slugs short enough for readable URLs.
const MaxSlugLength = 100

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// validSlug checks a URL slug: lowercase letters, digits and single hyphens,
// e.g. "summer-sale-2026". Spaces, slashes, "?" or "#" would break the
// /store/<slug> links, and an empty slug would make the page unreachable.
func validSlug(s string) error {
	if len(s) == 0 || len(s) > MaxSlugLength || !slugPattern.MatchString(s) {
		return apperr.New(apperr.BadInput,
			"slug must be 1-%d characters of lowercase letters, numbers and single hyphens, e.g. summer-sale", MaxSlugLength)
	}
	return nil
}

// validName trims a display name in place and checks it is not blank and
// not longer than max characters (counted as characters, not bytes).
func validName(field string, s *string, max int) error {
	*s = strings.TrimSpace(*s)
	if *s == "" {
		return apperr.New(apperr.BadInput, "%s is required", field)
	}
	if utf8.RuneCountInString(*s) > max {
		return apperr.New(apperr.BadInput, "%s must be %d characters or fewer", field, max)
	}
	return nil
}

// Paging for lists (orders, stores, admin lists). Without a limit one
// request would load every row, which gets slow as the shop grows.
const (
	DefaultPageSize = 50
	MaxPageSize     = 100
	MaxPageOffset   = 100_000
)

// pageArgs checks optional limit/offset arguments and fills in defaults.
func pageArgs(limit, offset *int32) (int32, int32, error) {
	l, o := int32(DefaultPageSize), int32(0)
	if limit != nil {
		l = *limit
	}
	if offset != nil {
		o = *offset
	}
	if l < 1 || l > MaxPageSize {
		return 0, 0, apperr.New(apperr.BadInput, "limit must be between 1 and %d", MaxPageSize)
	}
	if o < 0 || o > MaxPageOffset {
		return 0, 0, apperr.New(apperr.BadInput, "offset must be between 0 and %d", MaxPageOffset)
	}
	return l, o, nil
}
