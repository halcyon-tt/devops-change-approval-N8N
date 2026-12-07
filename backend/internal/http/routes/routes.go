package routes

import (
	"backend/internal/http/handlers"
	"backend/internal/http/middleware"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
)

type RouteDependencies struct {
	AuthHandler            *handlers.AuthHandler
	AuthMiddleware         *middleware.AuthMiddleware
	SubmissionHandler      *handlers.SubmissionHandler
	AdminSubmissionHandler *handlers.AdminSubmissionHandler
	AdminPolicyHandler     *handlers.AdminPolicyHandler
	AdminRepositoryHandler *handlers.AdminRepositoryHandler
	AdminChannelHandler    *handlers.AdminChannelHandler
	GitHubWebhookHandler   *handlers.GitHubWebhookHandler
	RedisClient            *redis.Client
}

func Register(app *fiber.App, deps RouteDependencies) {
	auth := app.Group("/auth")
	auth.Get("/github", deps.AuthHandler.StartGitHubAuth)
	auth.Get("/github/callback", deps.AuthHandler.GitHubCallback)
	auth.Post("/logout", deps.AuthHandler.LogOut)
	auth.Get("/me", deps.AuthMiddleware.RequireAuth(), deps.AuthHandler.GetUserInfo)

	submissions := app.Group("/submissions", deps.AuthMiddleware.RequireAuth())
	submissions.Post("/", middleware.RateLimit(deps.RedisClient, "submit", 10, time.Minute, func(c fiber.Ctx) string {
		if u, ok := middleware.CurrentUserFromContext(c); ok {
			return u.ID
		}
		return c.IP()
	}), deps.SubmissionHandler.Create)
	submissions.Get("/", deps.SubmissionHandler.ListMine)
	submissions.Get("/:id", deps.SubmissionHandler.GetMineByID)
	submissions.Get("/:id/files", deps.SubmissionHandler.ListFiles)

	if deps.AdminRepositoryHandler != nil {
		repos := app.Group("/repositories", deps.AuthMiddleware.RequireAuth())
		repos.Get("/", deps.AdminRepositoryHandler.ListRepositories)
		repos.Post("/", deps.AdminRepositoryHandler.BindRepository)
		repos.Post("/sync", deps.AdminRepositoryHandler.SyncFromGitHubApp)
		repos.Delete("/:id", deps.AdminRepositoryHandler.DeleteRepository)
	}

	admin := app.Group("/admin", deps.AuthMiddleware.RequireAuth(), deps.AuthMiddleware.RequireAdmin())
	admin.Get("/submissions", deps.AdminSubmissionHandler.ListAllSubmissions)
	admin.Get("/me", deps.AuthHandler.GetUserInfo)
	admin.Patch("submissions/:id/status", deps.AdminSubmissionHandler.UpdateStatus)
	admin.Get("/policies", deps.AdminPolicyHandler.ListPolicies)
	admin.Put("/policies", deps.AdminPolicyHandler.UpsertPolicy)

	if deps.AdminRepositoryHandler != nil {
		admin.Get("/repositories", deps.AdminRepositoryHandler.ListRepositories)
		admin.Post("/repositories", deps.AdminRepositoryHandler.BindRepository)
		admin.Post("/repositories/sync", deps.AdminRepositoryHandler.SyncFromGitHubApp)
		admin.Delete("/repositories/:id", deps.AdminRepositoryHandler.DeleteRepository)
	}
	if deps.AdminChannelHandler != nil {
		admin.Get("/channels", deps.AdminChannelHandler.ListChannels)
		admin.Post("/channels", deps.AdminChannelHandler.CreateChannel)
		admin.Put("/channels/:id", deps.AdminChannelHandler.UpdateChannel)
		admin.Delete("/channels/:id", deps.AdminChannelHandler.DeleteChannel)
		admin.Post("/channels/:id/test", deps.AdminChannelHandler.TestChannel)
		admin.Get("/audit-logs", deps.AdminChannelHandler.ListAuditLogs)
	}

	webhooks := app.Group("/webhooks")
	webhooks.Post("/github", middleware.RateLimit(deps.RedisClient, "gh_webhook", 30, time.Minute, func(c fiber.Ctx) string {
		return c.IP()
	}), deps.GitHubWebhookHandler.Handle)
	webhooks.Post("/github/hook/:hook_uuid", middleware.RateLimit(deps.RedisClient, "gh_webhook", 30, time.Minute, func(c fiber.Ctx) string {
		return c.IP()
	}), deps.GitHubWebhookHandler.HandleByHookUUID)
}
