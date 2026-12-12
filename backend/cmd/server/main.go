package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/rs/cors"
	"github.com/vektah/gqlparser/v2/ast"

	"cartly/backend/graph"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/config"
	"cartly/backend/internal/db"
	"cartly/backend/internal/logger"
	"cartly/backend/internal/ratelimit"
	"cartly/backend/internal/storage"

	zlog "github.com/rs/zerolog/log"
)

const defaultPort = "8080"

func main() {
	logger.Init()
	zlog.Info().Msg("Cartly backend alive")

	cfg, err := config.Load()
	if err != nil {
		// Refuse to start rather than run with an unsafe configuration.
		zlog.Fatal().Msg(err.Error())
	}
	pool := db.Connect(cfg)
	defer pool.Close()

	resolver := &graph.Resolver{DB: pool, Config: cfg}
	srv := handler.New(graph.NewExecutableSchema(graph.Config{Resolvers: resolver}))
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})
	srv.SetQueryCache(lru.New[*ast.QueryDocument](1000))
	srv.Use(extension.Introspection{})
	srv.Use(extension.AutomaticPersistedQuery{
		Cache: lru.New[string](100),
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	// CORS_ORIGINS is a comma-separated list of allowed browser origins.
	allowedOrigins := map[string]bool{}
	originList := os.Getenv("CORS_ORIGINS")
	if originList == "" {
		originList = "http://localhost:5173"
	}
	for _, o := range strings.Split(originList, ",") {
		allowedOrigins[strings.TrimSpace(o)] = true
	}

	corsHandler := cors.New(cors.Options{
		AllowOriginFunc: func(origin string) bool {
			if origin == "" {
				return true
			}
			return allowedOrigins[origin]
		},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization"},
		AllowCredentials: true,
	})

	limiter := ratelimit.New(100, 20)

	http.Handle("/", playground.Handler("GraphQL playground", "/query"))
	http.Handle("/query", corsHandler.Handler(limiter.Middleware(auth.Middleware(cfg.JWTSecret)(srv))))
	http.Handle("/upload", corsHandler.Handler(limiter.Middleware(auth.Middleware(cfg.JWTSecret)(storage.NewUploadHandler(cfg.UploadBaseURL)))))
	http.Handle("/uploads/", storage.NewFileServer())

	zlog.Info().Msgf("Connect to http://localhost:%s/ for GraphQL playground", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}