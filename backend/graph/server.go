package graph

import (
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/vektah/gqlparser/v2/ast"

	"cartly/backend/internal/gqlguard"
)

// MaxQueryTokens caps how many tokens the parser reads, so a huge query
// document is rejected before it is parsed into memory. The largest query
// the web app sends is a few hundred tokens.
const MaxQueryTokens = 5000

// NewServer builds the GraphQL handler with all query limits applied.
// In production, introspection (the schema map) is switched off.
func NewServer(resolver *Resolver, production bool) *handler.Server {
	srv := handler.New(NewExecutableSchema(Config{Resolvers: resolver, Complexity: NewComplexity()}))
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})
	srv.SetQueryCache(lru.New[*ast.QueryDocument](1000))
	srv.SetParserTokenLimit(MaxQueryTokens)
	srv.SetErrorPresenter(presentError)
	srv.SetRecoverFunc(recoverPanic)
	// "Did you mean ...?" hints would reveal field names even with
	// introspection off.
	srv.SetDisableSuggestion(production)
	if !production {
		srv.Use(extension.Introspection{})
	}
	srv.Use(extension.AutomaticPersistedQuery{Cache: lru.New[string](100)})
	srv.Use(extension.FixedComplexityLimit(MaxQueryComplexity))
	srv.Use(gqlguard.New(QueryLimits))
	return srv
}
