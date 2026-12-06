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
	policyRepo := repositories.NewPolicyRepository(db, rdb)

	authService := services.NewAuthService(cfg)
	n8nService := services.NewN8NService(cfg)
	ghStatusService := services.NewGitHubStatusService(cfg)
	feishuService := services.NewFeishuService(cfg)

	// 初始化并启动后台 Worker
	jobWorker := services.NewJobWorker(db, n8nService, policyRepo, ghStatusService, cfg.FrontendURL, feishuService)
	go jobWorker.Start(ctx)

	authHandler := handlers.NewAuthHandler(cfg, authService, userRepo)
	submissionHandler := handlers.NewSubmissionHandler(submissionRepo, n8nService)
	adminSubmissionHandler := handlers.NewAdminSubmissionHandler(submissionRepo)
	adminPolicyHandler := handlers.NewAdminPolicyHandler(policyRepo)
	githubWebhookHandler := handlers.NewGitHubWebhookHandler(cfg, db, userRepo, ghStatusService, rdb)

	authMiddleware := middleware.NewAuthMiddleWare(cfg, authService, userRepo)

	routes.Register(app, routes.RouteDependencies{
		AuthHandler:            authHandler,
		AuthMiddleware:         authMiddleware,
		SubmissionHandler:      submissionHandler,
		AdminSubmissionHandler: adminSubmissionHandler,
		AdminPolicyHandler:     adminPolicyHandler,
		GitHubWebhookHandler:   githubWebhookHandler,
		RedisClient:            rdb,
	})

	return app
}
