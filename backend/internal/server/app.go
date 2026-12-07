package server

import (
	"backend/internal/config"
	"backend/internal/database"
	"backend/internal/http/handlers"
	"backend/internal/http/middleware"
	"backend/internal/http/routes"
	"backend/internal/repositories"
	services "backend/internal/services"
	"context"
	"log"
	"os"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/logger"
	recovermw "github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(ctx context.Context, cfg config.Config, db *pgxpool.Pool) *fiber.App {
	app := fiber.New()

	rdb := database.NewRedisClient(ctx, cfg)
	app.Use(logger.New())
	app.Use(recovermw.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.FrontendURL},
		AllowCredentials: true,
		AllowMethods:     []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
	}))

	userRepo := repositories.NewUserRepository(db)
	submissionRepo := repositories.NewSubmissionRepository(db)
	fileRepo := repositories.NewSubmissionFileRepository(db)
	policyRepo := repositories.NewPolicyRepository(db, rdb)
	repoRepo := repositories.NewRepositoryRepository(db)
	channelRepo := repositories.NewNotificationChannelRepository(db)
	auditRepo := repositories.NewConfigAuditRepository(db)

	masterKey := cfg.EncryptionMasterKey
	if masterKey == "" {
		// 开发兜底：未单独配置 ENCRYPTION_MASTER_KEY 时基于 JWTSecret 派生，生产环境建议显式配置
		masterKey = cfg.JWTSecret
	}
	cryptoService := services.NewCryptoService(masterKey)

	var ghAppService *services.GitHubAppService
	privateKeyPEM := cfg.GitHubAppPrivateKey
	if privateKeyPEM == "" && cfg.GitHubAppPrivateKeyPath != "" {
		if raw, err := os.ReadFile(cfg.GitHubAppPrivateKeyPath); err == nil {
			privateKeyPEM = string(raw)
		} else {
			log.Printf("read github app private key file failed: %v", err)
		}
	}
	if cfg.GitHubAppID != "" && privateKeyPEM != "" {
		if svc, err := services.NewGitHubAppService(cfg.GitHubAppID, privateKeyPEM, rdb); err == nil {
			ghAppService = svc
			log.Printf("github app service initialized (app_id=%s)", cfg.GitHubAppID)
		} else {
			log.Printf("init github app service failed: %v", err)
		}
	}

	authService := services.NewAuthService(cfg)
	n8nService := services.NewN8NService(cfg)
	ghStatusService := services.NewGitHubStatusService(cfg, services.WithGitHubApp(ghAppService, repoRepo))
	feishuService := services.NewFeishuService(cfg)

	// 初始化并启动后台 Worker（含超时僵尸单 Watchdog）
	jobWorker := services.NewJobWorker(
		db, n8nService, policyRepo, ghStatusService, cfg.FrontendURL, feishuService,
		services.WithWorkerDynamicChannels(channelRepo, cryptoService),
		services.WithWorkerFileRepo(fileRepo),
	)
	go jobWorker.Start(ctx)

	authHandler := handlers.NewAuthHandler(cfg, authService, userRepo)
	submissionHandler := handlers.NewSubmissionHandler(
		submissionRepo, n8nService,
		handlers.WithSubmissionFileRepo(fileRepo),
		handlers.WithSubmissionDiffBackfill(ghStatusService, policyRepo),
	)
	adminSubmissionHandler := handlers.NewAdminSubmissionHandler(submissionRepo)
	adminPolicyHandler := handlers.NewAdminPolicyHandler(policyRepo)
	adminRepositoryHandler := handlers.NewAdminRepositoryHandler(cfg, repoRepo, auditRepo, cryptoService, ghStatusService, ghAppService)
	adminChannelHandler := handlers.NewAdminChannelHandler(cfg, channelRepo, auditRepo, cryptoService, feishuService)
	githubWebhookHandler := handlers.NewGitHubWebhookHandler(
		cfg, db, userRepo, ghStatusService, rdb,
		handlers.WithWebhookRepoStore(repoRepo, cryptoService),
	)

	authMiddleware := middleware.NewAuthMiddleWare(cfg, authService, userRepo)

	routes.Register(app, routes.RouteDependencies{
		AuthHandler:            authHandler,
		AuthMiddleware:         authMiddleware,
		SubmissionHandler:      submissionHandler,
		AdminSubmissionHandler: adminSubmissionHandler,
		AdminPolicyHandler:     adminPolicyHandler,
		AdminRepositoryHandler: adminRepositoryHandler,
		AdminChannelHandler:    adminChannelHandler,
		GitHubWebhookHandler:   githubWebhookHandler,
		RedisClient:            rdb,
	})

	return app
}
