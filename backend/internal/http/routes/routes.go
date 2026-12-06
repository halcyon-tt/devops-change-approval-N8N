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

	admin := app.Group("/admin", deps.AuthMiddleware.RequireAuth(), deps.AuthMiddleware.RequireAdmin())
	admin.Get("/submissions", deps.AdminSubmissionHandler.ListAllSubmissions)
	admin.Get("/me", deps.AuthHandler.GetUserInfo)
	admin.Patch("submissions/:id/status", deps.AdminSubmissionHandler.UpdateStatus)
	admin.Get("/policies", deps.AdminPolicyHandler.ListPolicies)
	admin.Put("/policies", deps.AdminPolicyHandler.UpsertPolicy)

	webhooks := app.Group("/webhooks")
	webhooks.Post("/github", middleware.RateLimit(deps.RedisClient, "gh_webhook", 30, time.Minute, func(c fiber.Ctx) string {
		return c.IP()
	}), deps.GitHubWebhookHandler.Handle)
}
