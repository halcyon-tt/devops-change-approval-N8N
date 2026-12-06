package middleware

import (
	"backend/internal/config"
	"backend/internal/models"
	"backend/internal/repositories"
	sercices "backend/internal/services"
	"context"
	"strings"

	"github.com/gofiber/fiber/v3"
)

const currentUserLocalKey = "current_user"

func ExtratCurrentUserLocalKey() string {
	return currentUserLocalKey
}

func CurrentUserFromContext(c fiber.Ctx) (*models.User, bool) {
	currentUser, ok := c.Locals(currentUserLocalKey).(*models.User)

	return currentUser, ok
}

type AuthMiddleware struct {
	config config.Config

	authService *sercices.AuthService

	userRepo *repositories.UserRepository
}

func NewAuthMiddleWare(
	cfg config.Config,
	authService *sercices.AuthService,
	userRepo *repositories.UserRepository,
) *AuthMiddleware {
	return &AuthMiddleware{
		config:      cfg,
		authService: authService,
		userRepo:    userRepo,
	}
}

func (m *AuthMiddleware) RequireAuth() fiber.Handler {
	return func(c fiber.Ctx) error {
		tokenString := c.Cookies(m.config.AuthCookieName, "")

		if tokenString == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "missing auth cookie",
			})
		}
		claims, err := m.authService.ParseJWT(tokenString)

		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "invalid auth token",
			})
		}
		user, err := m.userRepo.FindByID(context.Background(), claims.UserID)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "User not found in DB",
			})
		}
		c.Locals(currentUserLocalKey, user)
		return c.Next()
	}
}

func (m *AuthMiddleware) RequireAdmin() fiber.Handler {
	return func(c fiber.Ctx) error {
		currentUser, ok := CurrentUserFromContext(c)

		if !ok || currentUser == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "Unauthorized",
			})
		}
		if !strings.EqualFold(currentUser.Role, "admin") {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"message": "Admin access required",
			})
		}
		return c.Next()
	}
}
