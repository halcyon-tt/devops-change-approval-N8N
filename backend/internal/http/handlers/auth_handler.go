package handlers

import (
	"backend/internal/config"
	"backend/internal/http/middleware"
	"backend/internal/models"
	"backend/internal/repositories"
	sercices "backend/internal/services"
	"context"

	"github.com/gofiber/fiber/v3"
)

type AuthHandler struct {
	config config.Config

	//authservice
	authservice *sercices.AuthService

	userRepo *repositories.UserRepository
}

func NewAuthHandler(cfg config.Config, authService *sercices.AuthService, userRepo *repositories.UserRepository) *AuthHandler {
	return &AuthHandler{
		config:      cfg,
		authservice: authService,
		userRepo:    userRepo,
	}
}

func (h *AuthHandler) StartGitHubAuth(c fiber.Ctx) error {
	if !h.authservice.IsGitHubOAuthEnabled() {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"message": "GitHub login is not configured",
		})
	}

	state, err := h.authservice.GenerateStateToken()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to generate the state token",
		})
	}
	h.authservice.SetOAuthStateCookie(c, state)
	return c.Redirect().To(h.authservice.BuildGitHubAuthURL(state))
}

func (h *AuthHandler) GitHubCallback(c fiber.Ctx) error {
	stateFromQuery := c.Query("state")

	stateFromCookie := h.authservice.ReadOAuthStateCookie(c)

	if stateFromQuery == "" || stateFromCookie == "" || stateFromQuery != stateFromCookie {
		h.authservice.ClearOAuthStateCookie(c)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Invalid oauth state",
		})
	}
	h.authservice.ClearOAuthStateCookie(c)

	code := c.Query("code")

	if code == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Missing oauth code",
		})
	}

	githubUser, err := h.authservice.ExchangeCodeForGitHubUser(context.Background(), code)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{
			"message": "Failed to fetch GitHub user information",
		})
	}
	user, err := h.userRepo.UpsertByEmail(context.Background(), repositories.UpsertUserInput{
		Email:          githubUser.Email,
		Name:           githubUser.Name,
		AvatarURL:      githubUser.AvatarURL,
		GitHubID:       githubUser.ID,
		GitHubUsername: githubUser.Login,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to save GitHub user",
		})
	}
	token, err := h.authservice.SignJWT(user)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to sign jwt",
		})
	}

	h.authservice.SetAuthCookie(c, token)

	return c.Redirect().To(h.config.FrontendURL + "/")
}

func (h *AuthHandler) GetUserInfo(c fiber.Ctx) error {
	currentUser, ok := c.Locals(middleware.ExtratCurrentUserLocalKey()).(*models.User)

	if !ok || currentUser == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthoriezd",
		})
	}

	return c.JSON(fiber.Map{
		"user": currentUser,
	})
}

func (h *AuthHandler) LogOut(c fiber.Ctx) error {
	h.authservice.ClearAuthCookie(c)
	return c.JSON(fiber.Map{
		"message": "Logged out successfully",
	})
}
