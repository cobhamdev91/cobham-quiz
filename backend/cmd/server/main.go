// Command server runs the Cobham Quiz HTTP/WebSocket backend and operational CLI subcommands.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/admin"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/game"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/media"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/quiz"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/room"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/system"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/logger"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/ratelimit"
	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/storage"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

// NewRouter constructs the HTTP router using a configured MinIO object store when MINIO_ENDPOINT is set.
func NewRouter(
	cfg config.Config,
	log *slog.Logger,
	pool *pgxpool.Pool,
	rdb *goredis.Client,
	clk clock.Clock,
) http.Handler {
	var store storage.ObjectStore
	if strings.TrimSpace(cfg.MinIOEndpoint) != "" {
		minioStore, err := storage.NewMinIOStore(cfg)
		if err != nil {
			if log != nil {
				log.Error("init minio object store failed", "error", err)
			}
		} else {
			store = minioStore
		}
	}
	return NewRouterWithStorage(cfg, log, pool, rdb, clk, store)
}

// NewRouterWithStorage constructs the fully wired HTTP router with an explicit ObjectStore implementation.
func NewRouterWithStorage(
	cfg config.Config,
	log *slog.Logger,
	pool *pgxpool.Pool,
	rdb *goredis.Client,
	clk clock.Clock,
	store storage.ObjectStore,
) http.Handler {
	r, _ := NewRuntimeWithStorage(context.Background(), cfg, log, pool, rdb, clk, store, false)
	return r
}

// NewRuntimeWithStorage builds the HTTP/WS router and optionally launches the room Pub/Sub & deadline loop tied to ctx.
func NewRuntimeWithStorage(
	ctx context.Context,
	cfg config.Config,
	log *slog.Logger,
	pool *pgxpool.Pool,
	rdb *goredis.Client,
	clk clock.Clock,
	store storage.ObjectStore,
	startRoomLoops bool,
) (http.Handler, *room.Service) {
	if clk == nil {
		clk = clock.RealClock{}
	}
	if log == nil {
		log = logger.New(cfg.LogLevel)
	}

	q := database.NewQueries(pool)
	limiter := ratelimit.NewMemoryLimiterWithConfig(clk, cfg.NetworkMode, cfg.ResolvedRateLimit())

	sysSvc := system.NewServiceWithLogger(cfg, q, pool, rdb, nil, log)
	sysHandler := system.NewHandler(sysSvc)

	authSvc := auth.NewService(cfg, clk, q, rdb, sysSvc)
	authMW := auth.NewMiddleware(authSvc)
	authHandler := auth.NewHandler(authSvc, authMW)

	adminSvc := admin.NewService(pool, q, sysSvc, sysSvc, authSvc, clk)
	adminHandler := admin.NewHandler(adminSvc)

	qEngine := question.NewDefaultRegistry()
	quizSvc := quiz.NewService(pool, q, qEngine, clk)
	quizHandler := quiz.NewHandler(quizSvc)

	mediaSvc := media.NewServiceWithLogger(q, store, cfg.MinIOBucket, log)
	mediaHandler := media.NewHandler(mediaSvc)

	quizReader := quiz.NewQuizSourceReader(pool, q)
	gameRepo := game.NewPostgresRepository(pool)
	gameCache := game.NewRedisHotStateCacheWithOptions(rdb, cfg.GameRuntime.HotStateTTL, log)
	gameSvc := game.NewServiceWithQuizReader(
		gameRepo,
		quizReader,
		gameCache,
		game.NewDefaultModeRegistry(),
		game.NewDefaultScoringPipeline(),
		qEngine,
		sysSvc,
		clk,
		log,
	)
	gameHandler := game.NewHandlerWithCookieMode(gameSvc, resolveCookieSecureMode(cfg))

	roomRepo := room.NewPostgresRepository(pool)
	roleReader := auth.NewUserRoleReader(q)
	wsHub := room.NewWSHub(log)
	roomBroker := room.NewRealtimeBroker(rdb, wsHub, log)
	roomSvc := room.NewServiceWithDeps(roomRepo, quizReader, roleReader, qEngine, sysSvc, roomBroker, wsHub, clk, log)
	roomHandler := room.NewHandlerWithContext(
		ctx,
		roomSvc,
		roomBroker,
		wsHub,
		authSvc,
		func(origin string) bool { return isOriginAllowed(origin, cfg) },
		resolveCookieSecureMode(cfg),
	)

	if startRoomLoops {
		roomBroker.StartPubSubLoop(ctx)
		roomBroker.StartEvictionLoop(ctx)
		tickInterval := cfg.RoomRuntime.DeadlineTickInterval
		if tickInterval <= 0 {
			tickInterval = config.DefaultRoomRuntimeConfig().DeadlineTickInterval
		}
		go func() {
			ticker := time.NewTicker(tickInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := roomSvc.TickDeadlines(ctx); err != nil {
						log.Warn("room deadline tick failed", "error", err)
					}
				}
			}
		}()
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(clientNetMiddleware(cfg))
	r.Use(requestLoggerMiddleware(log, clk))
	r.Use(corsMiddleware(cfg))
	r.Use(rateLimitMiddleware(limiter, cfg, authSvc))

	roomHandler.RegisterWS(r)

	r.Route("/api/v1", func(api chi.Router) {
		sysHandler.RegisterRoutes(api)
		authHandler.RegisterRoutes(api)
		adminHandler.RegisterRoutes(api, authMW)
		quizHandler.RegisterRoutes(api, authMW)
		mediaHandler.RegisterRoutes(api, r, authMW)
		gameHandler.RegisterRoutes(api, authMW)
		roomHandler.RegisterRoutes(api, authMW)
	})

	return r, roomSvc
}

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}
	log := logger.New(cfg.LogLevel)

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "migrate":
		direction := "up"
		if len(os.Args) > 2 {
			direction = os.Args[2]
		}
		if err := database.RunMigrations(cfg.DatabaseURL, direction); err != nil {
			log.Error("migration failed", "direction", direction, "error", err)
			os.Exit(1)
		}
		log.Info("migration completed", "direction", direction)
	case "seed":
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pool, err := database.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Error("connect database failed", "error", err)
			os.Exit(1)
		}
		defer pool.Close()

		report, err := seed.RunWithClock(ctx, database.NewQueries(pool), clock.RealClock{})
		if err != nil {
			log.Error("seed failed", "error", err)
			os.Exit(1)
		}
		log.Info("seed completed",
			"categories", report.CategoriesCount,
			"quiz_id", report.QuizID.String(),
			"topics", report.TopicsCount,
			"questions", report.QuestionsCount,
		)
	case "bootstrap-admin":
		if err := config.ValidateBootstrapPassword(cfg.NetworkMode, cfg.BootstrapAdminPassword); err != nil {
			log.Error("bootstrap-admin password check failed", "error", err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pool, err := database.NewPoolWithConfig(ctx, cfg.DatabaseURL, cfg.ResolvedDatabase())
		if err != nil {
			log.Error("connect database failed", "error", err)
			os.Exit(1)
		}
		defer pool.Close()

		if err := auth.EnsureBootstrapAdminWithClock(ctx, database.NewQueries(pool), cfg.BootstrapAdminEmail, cfg.BootstrapAdminUsername, cfg.BootstrapAdminPassword, clock.RealClock{}); err != nil {
			log.Error("bootstrap-admin failed", "error", err)
			os.Exit(1)
		}
		log.Info("bootstrap-admin ensured", "email", cfg.BootstrapAdminEmail)
	case "serve":
		runServe(cfg, log)
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q (expected: migrate, seed, bootstrap-admin, serve)\n", cmd)
		os.Exit(2)
	}
}

func runServe(cfg config.Config, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := database.NewPoolWithConfig(ctx, cfg.DatabaseURL, cfg.ResolvedDatabase())
	if err != nil {
		log.Error("connect database failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	rdb, err := platformredis.NewClient(cfg.RedisURL)
	if err != nil {
		log.Error("connect redis failed", "error", err)
		os.Exit(1)
	}
	defer func() { _ = rdb.Close() }()

	store, err := storage.NewMinIOStore(cfg)
	if err != nil {
		log.Error("init minio object store failed", "error", err)
		os.Exit(1)
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	httpCfg := cfg.ResolvedHTTP()
	router, _ := NewRuntimeWithStorage(sigCtx, cfg, log, pool, rdb, clock.RealClock{}, store, true)
	srv := &http.Server{
		Addr:              cfg.ServerAddr,
		Handler:           router,
		ReadHeaderTimeout: httpCfg.ReadHeaderTimeout,
		IdleTimeout:       httpCfg.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("starting http server", "addr", cfg.ServerAddr, "network_mode", cfg.NetworkMode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		log.Error("http server error", "error", err)
		os.Exit(1)
	case <-sigCtx.Done():
		log.Info("shutting down http server")
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), httpCfg.ShutdownTimeout)
		defer cancelShutdown()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Error("graceful shutdown failed", "error", err)
		}
	}
}

func requestLoggerMiddleware(log *slog.Logger, clk clock.Clock) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				next.ServeHTTP(w, r)
				return
			}
			start := clk.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.Info("http_request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"duration_ms", clk.Now().Sub(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

func corsMiddleware(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimRight(r.Header.Get("Origin"), "/")
			if origin != "" && isOriginAllowed(origin, cfg) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Session-Player-Token, X-Room-Member-Token")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isOriginAllowed(origin string, cfg config.Config) bool {
	if slices.Contains(cfg.AllowedOrigins, origin) {
		return true
	}
	if !cfg.AllowPrivateLANOrigins {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".local") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsPrivate() || ip.IsLoopback()
	}
	return false
}

func rateLimitMiddleware(limiter ratelimit.Limiter, cfg config.Config, authSvc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/healthz" {
				next.ServeHTTP(w, r)
				return
			}
			bucket := "default"
			if strings.HasPrefix(r.URL.Path, "/api/v1/auth/") {
				bucket = "auth"
			}
			ip := resolveClientIP(r, cfg)
			var subjectKey string
			if authSvc != nil {
				subjectKey = authSvc.VerifiedSubjectFromAuthHeader(r.Header.Get("Authorization"))
			}
			allowed, err := limiter.Allow(r.Context(), subjectKey, ip, bucket)
			if err != nil {
				httpx.WriteError(w, apperr.Internal(err))
				return
			}
			if !allowed {
				httpx.WriteError(w, apperr.New(apperr.ErrRateLimited, http.StatusTooManyRequests, nil))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func resolveCookieSecureMode(cfg config.Config) string {
	if cfg.CookieSecureMode != "" {
		return cfg.CookieSecureMode
	}
	if cfg.CookieSecure {
		return httpx.CookieSecureTrue
	}
	return httpx.CookieSecureFalse
}

func resolveTrustedProxies(cfg config.Config) []netip.Prefix {
	if cfg.TrustedProxies != nil {
		return cfg.TrustedProxies
	}
	return httpx.DefaultTrustedProxyPrefixes()
}

func clientNetMiddleware(cfg config.Config) func(http.Handler) http.Handler {
	trusted := resolveTrustedProxies(cfg)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			info := httpx.ResolveClientNetInfo(r, trusted)
			next.ServeHTTP(w, r.WithContext(httpx.ContextWithNetInfo(r.Context(), info)))
		})
	}
}

func resolveClientIP(r *http.Request, cfg config.Config) string {
	if info, ok := httpx.NetInfoFromContext(r.Context()); ok && info.ClientIP != "" {
		return info.ClientIP
	}
	return httpx.ResolveClientNetInfo(r, resolveTrustedProxies(cfg)).ClientIP
}
