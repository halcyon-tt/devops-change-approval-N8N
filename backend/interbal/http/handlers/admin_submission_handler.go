package handlers

import (
	"backend/interbal/http/middleware"
	"backend/interbal/models"
	"backend/interbal/repositories"
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
)

type AdminSubmissionHandler struct {
	submissionRepo *repositories.SubmissionReposirory
}
type UpdateAdminStatusRequest struct {
	AdminStatus   string `json:"admin_status"`
	ReviewComment string `json:"review_comment"`
}

func NewAdminSubmissionHandler(submissionRepo *repositories.SubmissionReposirory) *AdminSubmissionHandler {
	return &AdminSubmissionHandler{
		submissionRepo: submissionRepo,
	}
}

func (h *AdminSubmissionHandler) ListAllSubmissions(c fiber.Ctx) error {
	submissions, err := h.submissionRepo.ListAll(context.Background())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to load submissions",
		})
	}

	return c.JSON(fiber.Map{"submissions": submissions})
}

func (h *AdminSubmissionHandler) UpdateStatus(c fiber.Ctx) error {
	currentUser, ok := middleware.CurrentUserFromContext(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}

	var body UpdateAdminStatusRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Invalid request body",
		})
	}

	adminStatus := strings.TrimSpace(body.AdminStatus)
	if !isAllowedAdminStatus(adminStatus) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Invalid Admin status",
		})
	}

	submissions, err := h.submissionRepo.UpdateAdminStatusWithOutbox(context.Background(), c.Params("id"), currentUser.ID, adminStatus, body.ReviewComment)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"message": "Submission not found",
			})
		}
		if errors.Is(err, repositories.ErrInvalidStatusTransition) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": "Invalid status transition"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "failed to update submission status",
		})
	}

	return c.JSON(fiber.Map{"submission": submissions})
}

func isAllowedAdminStatus(status string) bool {
	return status == models.AdminStatusPending ||
		status == models.AdminStatusApproved ||
		status == models.AdminStatusRejected
}
