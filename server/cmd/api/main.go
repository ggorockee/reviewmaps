package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/ggorockee/reviewmaps/server/docs"
	"github.com/ggorockee/reviewmaps/server/internal/admin"
	"github.com/ggorockee/reviewmaps/server/internal/adminapi"
	"github.com/ggorockee/reviewmaps/server/internal/config"
	"github.com/ggorockee/reviewmaps/server/internal/database"
	"github.com/ggorockee/reviewmaps/server/internal/handlers"
	"github.com/ggorockee/reviewmaps/server/internal/middleware"
	"github.com/ggorockee/reviewmaps/server/internal/telemetry"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/swagger"
	"github.com/joho/godotenv"
	"github.com/prometheus/client_golang/prometheus"
)

// @title ReviewMaps API
// @version 1.0.0
// @description 캠페인 추천 시스템 API
// @host api.review-maps.com
// @BasePath /v1
// @schemes https
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
func main() {
	// Load .env file
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	// Load configuration
	cfg := config.Load()

	// Initialize OpenTelemetry Tracer
	ctx := context.Background()
	tracerShutdown, err := telemetry.InitTracer(ctx, "reviewmaps-api", cfg.SigNozEndpoint)
	if err != nil {
		log.Printf("Failed to initialize tracer: %v", err)
	}
	defer func() {
		if err := tracerShutdown(ctx); err != nil {
			log.Printf("Error shutting down tracer: %v", err)
		}
	}()

	// Initialize OpenTelemetry Metrics
	meterShutdown, err := telemetry.InitMeter(ctx, "reviewmaps-api", cfg.SigNozEndpoint)
	if err != nil {
		log.Printf("Failed to initialize metrics: %v", err)
	}
	defer func() {
		if err := meterShutdown(ctx); err != nil {
			log.Printf("Error shutting down metrics: %v", err)
		}
	}()

	// Initialize database
	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Run migrations (DB_AUTO_MIGRATE=true 일 때만, 기본 비활성)
	// 운영 DB에서 AutoMigrate는 Django 제약 이름 불일치로 실패하고, 실패를 해소하면
	// go-scraper 소유 테이블(geocode_cache, local_search_cache) 등에 NOT NULL 컬럼 추가 같은 위험한 DDL을 실행한다.
	// 스키마 변경은 server/migrations/*.sql 로 관리한다.
	if cfg.DBAutoMigrate {
		if err := database.Migrate(db); err != nil {
			log.Fatalf("Failed to run migrations: %v", err)
		}
	} else {
		log.Println("AutoMigrate skipped (DB_AUTO_MIGRATE != true); schema is managed by server/migrations/*.sql")
	}

	// Start connection pool metrics collector (background goroutine)
	go database.StartConnectionPoolMetricsCollector(ctx, db.DB, 30*time.Second)

	// Initialize Fiber app
	app := fiber.New(fiber.Config{
		AppName:      "ReviewMaps API",
		ErrorHandler: handlers.ErrorHandler,
	})

	// Middleware
	app.Use(recover.New())
	// Prometheus 메트릭 수집 미들웨어
	app.Use(middleware.PrometheusMiddleware())
	// JSON 구조화 로깅 (원본 Django AccessLogMiddleware와 동일 형식)
	app.Use(logger.New(logger.Config{
		Format:     `{"time":"${time}","status":${status},"latency":"${latency}","ip":"${ip}","method":"${method}","path":"${path}","user_agent":"${ua}","error":"${error}"}` + "\n",
		TimeFormat: "2006-01-02T15:04:05Z07:00",
		TimeZone:   "Asia/Seoul",
	}))
	app.Use(telemetry.New(telemetry.Config{
		ServiceName: "reviewmaps-api",
	}))
	// CORS 설정 (원본 Django 설정과 동일)
	// Mobile app (Android/iOS)에서 API 호출을 위해 모든 origin 허용
	app.Use(cors.New(cors.Config{
		// 관리자 API(/admin/v1)는 쿠키를 쓰므로 자체 CORS(관리자 주소만, credentials)를 쓴다
		Next:             func(c *fiber.Ctx) bool { return strings.HasPrefix(c.Path(), adminapi.Prefix) },
		AllowOrigins:     "*",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		AllowHeaders:     "Accept, Accept-Encoding, Authorization, Content-Type, DNT, Origin, User-Agent, X-Requested-With, X-API-Key",
		AllowCredentials: false, // AllowOrigins가 "*"일 때는 false여야 함
		ExposeHeaders:    "Content-Length, Content-Type",
		MaxAge:           86400, // Preflight 캐시 24시간
	}))

	// Setup routes
	setupRoutes(app, db, cfg)

	// 카테고리 매핑 상태 지표 (미매핑 원본 수, 카테고리 없는 캠페인 비율)
	prometheus.MustRegister(adminapi.NewCategoryCollector(db.DB))
	prometheus.MustRegister(adminapi.NewStayOverrideCollector(db.DB))

	// Admin console API (/admin/v1) - ADMIN_ORIGIN이 있을 때만
	mountAdmin(ctx, app, db, cfg)

	// Start server
	port := cfg.ServerPort
	if port == "" {
		port = "3000"
	}

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh

		log.Println("Shutting down server...")
		if err := app.Shutdown(); err != nil {
			log.Printf("Error shutting down server: %v", err)
		}
	}()

	log.Printf("Server starting on port %s", port)
	if err := app.Listen(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
		os.Exit(1)
	}
}

func setupRoutes(app *fiber.App, db *database.DB, cfg *config.Config) {
	// Swagger UI
	app.Get("/v1/docs/*", swagger.HandlerDefault)

	// Prometheus metrics endpoint
	app.Get("/metrics", middleware.PrometheusHandler())

	// Health check endpoints for k8s probes
	app.Get("/healthz", handlers.HealthCheck)
	app.Get("/v1/healthz", handlers.HealthCheck)
	app.Get("/v1/health", handlers.HealthCheck)
	app.Get("/v1/readiness", handlers.ReadinessCheck(db))
	app.Get("/v1/liveness", handlers.LivenessCheck)

	// API v1 group
	v1 := app.Group("/v1")

	// Auth routes (no auth required)
	auth := v1.Group("/auth")
	handlers.SetupAuthRoutes(auth, db, cfg)

	// Users routes (auth required)
	users := v1.Group("/users", middleware.AuthRequired(cfg))
	handlers.SetupUserRoutes(users, db)

	// Campaigns routes (public)
	campaigns := v1.Group("/campaigns")
	handlers.SetupCampaignRoutes(campaigns, db)

	// Categories routes (public)
	categories := v1.Group("/categories")
	handlers.SetupCategoryRoutes(categories, db)

	// Keyword alerts routes (auth required)
	keywordAlerts := v1.Group("/keyword-alerts", middleware.AuthRequired(cfg))
	handlers.SetupKeywordAlertRoutes(keywordAlerts, db, cfg)

	// App config routes (조회는 public, 설정 변경은 Internal API Key 필요)
	appConfig := v1.Group("/app-config")
	handlers.SetupAppConfigRoutes(appConfig, db, cfg)

	// Internal API routes (Scraper 전용 - API Key 인증)
	internal := v1.Group("/internal")
	handlers.SetupInternalRoutes(internal, db, cfg)
}

// mountAdmin registers /admin/v1 when ADMIN_ORIGIN is set (admin.review-maps.com).
func mountAdmin(ctx context.Context, app *fiber.App, db *database.DB, cfg *config.Config) {
	if cfg.AdminOrigin == "" {
		log.Println("Admin API disabled (ADMIN_ORIGIN is empty)")
		return
	}
	allow := admin.ParseAllowlist(cfg.AdminEmails)
	sessions := &admin.Sessions{DB: db.DB, TTL: 12 * time.Hour}
	admin.RegisterActiveSessionsGauge(sessions)
	opt := &adminapi.Options{
		DB:             db,
		Allowlist:      allow,
		Sessions:       sessions,
		Origin:         cfg.AdminOrigin,
		GoogleClientID: cfg.AdminGoogleClientID,
		CookieSecure:   strings.HasPrefix(cfg.AdminOrigin, "https://"),
	}
	if cfg.AdminGoogleClientID != "" {
		v, err := admin.NewGoogleVerifier(ctx, cfg.AdminGoogleClientID)
		if err != nil {
			log.Printf("Admin Google login disabled: %v", err)
		} else {
			opt.Verifier = v
		}
	}
	pw, err := admin.NewPasswordLogin(cfg.AdminLoginID, cfg.AdminPasswordHash)
	if err != nil {
		log.Printf("Admin password login disabled: %v", err)
	}
	opt.Password = pw
	if cfg.ServerEnv == "local" && cfg.AdminDevEmail != "" {
		opt.DevEmail = cfg.AdminDevEmail
	}
	if cfg.PrometheusURL != "" {
		opt.StayRun = &adminapi.PrometheusStayRun{URL: cfg.PrometheusURL}
	}
	adminapi.Mount(app, opt)
	log.Printf("Admin API mounted at %s (origin %s, %d admins, google=%t, password=%t)",
		adminapi.Prefix, cfg.AdminOrigin, len(allow), opt.Verifier != nil, opt.Password != nil)
}
