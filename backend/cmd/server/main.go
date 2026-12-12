package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/rs/cors"

	"cartly/backend/graph"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/config"
	"cartly/backend/internal/db"
	"cartly/backend/internal/logger"
	"cartly/backend/internal/ratelimit"
	"cartly/backend/internal/requestid"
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
	srv := graph.NewServer(resolver, cfg.IsProduction())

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
		// Lets the web app read the ID to show in error reports.
		ExposedHeaders: []string{requestid.Header},
	})

	trusted, _ := cfg.TrustedProxyPrefixes() // already validated by config.Load
	limiter := ratelimit.New(100, 20, ratelimit.WithTrustedProxies(trusted))

	if !cfg.IsProduction() {
		http.Handle("/", playground.Handler("GraphQL playground", "/query"))
	}
	http.Handle("/query", corsHandler.Handler(limiter.Middleware(maxBody(1<<20, auth.Middleware(cfg.JWTSecret)(srv)))))
	http.Handle("/upload", corsHandler.Handler(limiter.Middleware(auth.Middleware(cfg.JWTSecret)(storage.NewUploadHandler(cfg.UploadBaseURL)))))
	http.Handle("/uploads/", storage.NewFileServer())

	if cfg.IsProduction() {
		zlog.Info().Msgf("Listening on :%s (production: playground and introspection off)", port)
	} else {
		zlog.Info().Msgf("Connect to http://localhost:%s/ for GraphQL playground", port)
	}
	// Every request gets an ID (response header, logs, error responses).
	log.Fatal(http.ListenAndServe(":"+port, requestid.Middleware(http.DefaultServeMux)))
}
// maxBody rejects request bodies larger than n bytes, so one request cannot
// make the server read an unbounded amount of data.
func maxBody(n int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, n)
		next.ServeHTTP(w, r)
	})
}
