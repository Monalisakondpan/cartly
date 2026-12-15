package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/rs/cors"

	"cartly/backend/graph"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/cleanup"
	"cartly/backend/internal/config"
	"cartly/backend/internal/db"
	"cartly/backend/internal/email"
	"cartly/backend/internal/health"
	"cartly/backend/internal/metrics"
	"cartly/backend/internal/logger"
	"cartly/backend/internal/ratelimit"
	"cartly/backend/internal/requestid"
	"cartly/backend/internal/session"
	"cartly/backend/internal/storage"

	zlog "github.com/rs/zerolog/log"
)

const defaultPort = "8080"

// Server timeouts. A client that sends headers or a body very slowly
// (Slowloris) is cut off instead of holding a connection forever. The write
// timeout leaves room for the AI audit, whose own budget is 45 seconds.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 60 * time.Second
	idleTimeout       = 120 * time.Second
	// shutdownTimeout is how long in-flight requests get to finish.
	shutdownTimeout = 30 * time.Second
)

func main() {
	// "server healthcheck" lets a container check itself without curl,
	// which the minimal production image does not have.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	logger.Init()
	if err := run(); err != nil {
		zlog.Fatal().Msg(err.Error())
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		// Refuse to start rather than run with an unsafe configuration.
		return err
	}
	pool := db.Connect(cfg)
	defer pool.Close()
	var blobs storage.Blobs = storage.DiskBlobs{Dir: storage.DefaultUploadDir}
	if cfg.UploadStorage == "postgres" {
		// Shared by every API server, and included in database backups.
		blobs = storage.PGBlobs{DB: pool}
	}
	ledger := &storage.PGLedger{DB: pool, Blobs: blobs}

	checker := health.New(pool)
	mailer := email.NewSender(email.Config{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPEmail,
		Password: cfg.SMTPPassword, FrontendURL: cfg.FrontendURL,
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	reg := metrics.New()
	reg.WatchPool(pool)
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           requestid.Middleware(reg.Middleware(newRouter(cfg, ledger, checker, mailer))),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    64 << 10,
	}

	// Stop on Ctrl+C or on SIGTERM, which Docker and Kubernetes send.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Removes images no product uses any more, once an hour.
	go ledger.RunJanitor(ctx, time.Hour)
	// Deletes expired sessions and reset/verification links, once an hour.
	go cleanup.Run(ctx, pool, time.Hour)

	if cfg.MetricsAddr != "" {
		// Prometheus scrapes this; it is a separate address so it is never
		// reachable through the public API port.
		metricsMux := http.NewServeMux()
		metricsMux.Handle("GET /metrics", reg.Handler())
		metricsServer := &http.Server{Addr: cfg.MetricsAddr, Handler: metricsMux, ReadHeaderTimeout: readHeaderTimeout}
		go func() {
			zlog.Info().Str("addr", cfg.MetricsAddr).Msg("serving metrics at /metrics")
			if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				zlog.Error().Err(err).Msg("metrics server stopped")
			}
		}()
		defer metricsServer.Close()
	}

	serverErr := make(chan error, 1)
	go func() {
		if cfg.IsProduction() {
			zlog.Info().Msgf("Listening on :%s (production: playground and introspection off)", port)
		} else {
			zlog.Info().Msgf("Connect to http://localhost:%s/ for GraphQL playground", port)
		}
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	// Graceful shutdown: report not-ready so the load balancer stops sending
	// traffic, stop accepting connections, and let in-flight requests (an
	// order being placed, say) finish before the database pool closes.
	zlog.Info().Msg("shutdown signal received, draining requests")
	checker.StartDraining()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-serverErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// Requests are done; give queued emails the rest of the time to go out.
	mailer.Drain(shutdownCtx)
	zlog.Info().Msg("server stopped cleanly")
	return nil
}

// newRouter wires every route. It uses its own mux rather than
// http.DefaultServeMux, which any imported package could add routes to.
func newRouter(cfg *config.Config, ledger *storage.PGLedger, checker *health.Checker, mailer *email.Sender) http.Handler {
	pool := ledger.DB
	if !mailer.Enabled() {
		zlog.Warn().Msg("SMTP_EMAIL/SMTP_PASSWORD not set: emails will not be sent")
	}
	resolver := &graph.Resolver{DB: pool, Config: cfg, Mailer: mailer}
	srv := graph.NewServer(resolver, cfg.IsProduction())

	corsHandler := cors.New(cors.Options{
		AllowOriginFunc:  allowOrigins(os.Getenv("CORS_ORIGINS")),
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", session.ClientHeader},
		AllowCredentials: true,
		// Lets the web app read the ID to show in error reports.
		ExposedHeaders: []string{requestid.Header},
	})

	trusted, _ := cfg.TrustedProxyPrefixes() // already validated by config.Load
	local := ratelimit.New(cfg.RequestsPerMinute(), max(20, cfg.RequestsPerMinute()/5), ratelimit.WithTrustedProxies(trusted))
	var limiter interface {
		Middleware(http.Handler) http.Handler
	} = local
	if cfg.RedisURL != "" {
		// One shared limit across every API server; this server's own
		// limiter takes over while Redis is unreachable.
		shared, err := ratelimit.NewShared(cfg.RedisURL, cfg.RequestsPerMinute(), local)
		if err != nil {
			zlog.Fatal().Err(err).Msg("REDIS_URL is not valid") // already checked by config.Load
		}
		limiter = shared
	}
	authn := auth.Middleware(cfg.JWTSecret, resolver.SessionValid)

	mux := http.NewServeMux()
	if !cfg.IsProduction() {
		mux.Handle("/", playground.Handler("GraphQL playground", "/query"))
	}
	// Refresh cookies get the Secure flag whenever the API is served over HTTPS.
	cookies := session.Middleware(strings.HasPrefix(cfg.UploadBaseURL, "https://"))
	mux.Handle("/query", corsHandler.Handler(limiter.Middleware(maxBody(1<<20, cookies(authn(srv))))))
	mux.Handle("/upload", corsHandler.Handler(limiter.Middleware(authn(storage.NewUploadHandler(cfg.UploadBaseURL, ledger, ledger.Blobs)))))
	mux.Handle("/uploads/", storage.NewFileServer(ledger.Blobs))
	mux.HandleFunc("GET /healthz", checker.Live)
	mux.HandleFunc("GET /readyz", checker.Ready)
	return mux
}

// allowOrigins parses CORS_ORIGINS, a comma-separated list of allowed
// browser origins.
func allowOrigins(list string) func(string) bool {
	if list == "" {
		list = "http://localhost:5173"
	}
	allowed := map[string]bool{}
	for _, o := range strings.Split(list, ",") {
		allowed[strings.TrimSpace(o)] = true
	}
	return func(origin string) bool {
		return origin == "" || allowed[origin]
	}
}

// maxBody rejects request bodies larger than n bytes, so one request cannot
// make the server read an unbounded amount of data.
func maxBody(n int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, n)
		next.ServeHTTP(w, r)
	})
}

func healthcheck() int {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
