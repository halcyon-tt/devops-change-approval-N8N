package routes

import (
	"backend/interbal/http/handlers"
	"backend/interbal/http/middleware"

	"github.com/gofiber/fiber/v3"
)

type RouteDependencies struct {
	AuthHandler            *handlers.AuthHandler
	AuthMiddleware         *middleware.AuthMiddleware
	SubmissionHandler      *handlers.SubmissionHandler
	AdminSubmissionHandler *handlers.AdminSubmissionHandler
	AdminPolicyHandler     *handlers.AdminPolicyHandler
	GitHubWebhookHandler   *handlers.GitHubWebhookHandler
}

func Register(app *fiber.App, deps RouteDependencies) {
	auth := app.Group("/auth")
	auth.Get("/github", deps.AuthHandler.StartGitHubAuth)
	auth.Get("/github/callback", deps.AuthHandler.GitHubCallback)
	auth.Post("/logout", deps.AuthHandler.LogOut)
	auth.Get("/me", deps.AuthMiddleware.RequireAuth(), deps.AuthHandler.GetUserInfo)

	submissions := app.Group("/submissions", deps.AuthMiddleware.RequireAuth())
	submissions.Post("/", deps.SubmissionHandler.Create)
	submissions.Get("/", deps.SubmissionHandler.ListMine)
	submissions.Get("/:id", deps.SubmissionHandler.GetMineByID)

	admin := app.Group("/admin", deps.AuthMiddleware.RequireAuth(), deps.AuthMiddleware.RequiedAdmin())
	admin.Get("/submissions", deps.AdminSubmissionHandler.ListAllSubmissions)
	admin.Get("/me", deps.AuthHandler.GetUserInfo)
	admin.Patch("submissions/:id/status", deps.AdminSubmissionHandler.UpdateStatus)
	admin.Get("/policies", deps.AdminPolicyHandler.ListPolicies)
	admin.Put("/policies", deps.AdminPolicyHandler.UpsertPolicy)

	webhooks := app.Group("/webhooks")
	webhooks.Post("/github", deps.GitHubWebhookHandler.Handle)
}
