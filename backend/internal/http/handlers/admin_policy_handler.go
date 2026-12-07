package handlers

import (
	"backend/internal/http/middleware"
	"backend/internal/repositories"
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
)

type AdminPolicyHandler struct {
	policyRepo *repositories.PolicyRepository
}

type UpsertPolicyRequest struct {
	RepoName              string     `json:"repo_name"`
	GitHubRepoID          *int64     `json:"github_repo_id"`
	NotificationChannelID *string    `json:"notification_channel_id"`
	Reviewers             []string   `json:"reviewers"`
	AutoApproveLowRisk    bool       `json:"auto_approve_low_risk"`
	AutoMergeLowRisk      bool       `json:"auto_merge_low_risk"`
	RequireTests          bool       `json:"require_tests"`
	SensitivePaths        []string   `json:"sensitive_paths"`
	CustomRules           string     `json:"custom_rules"`
	FreezeFridayEvening   bool       `json:"freeze_friday_evening"`
	FreezeUntil           *time.Time `json:"freeze_until"`
}

func NewAdminPolicyHandler(policyRepo *repositories.PolicyRepository) *AdminPolicyHandler {
	return &AdminPolicyHandler{policyRepo: policyRepo}
}

func (h *AdminPolicyHandler) ListPolicies(c fiber.Ctx) error {
	policies, err := h.policyRepo.ListAll(context.Background())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to load policies",
		})
	}
	return c.JSON(fiber.Map{"policies": policies})
}

func (h *AdminPolicyHandler) UpsertPolicy(c fiber.Ctx) error {
	var body UpsertPolicyRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Invalid request body",
		})
	}

	cleanedPaths := make([]string, 0, len(body.SensitivePaths))
	for _, p := range body.SensitivePaths {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			cleanedPaths = append(cleanedPaths, trimmed)
		}
	}

	cleanedReviewers := make([]string, 0, len(body.Reviewers))
	for _, r := range body.Reviewers {
		if trimmed := strings.TrimSpace(r); trimmed != "" {
			cleanedReviewers = append(cleanedReviewers, trimmed)
		}
	}

	var actorID *string
	if user, ok := middleware.CurrentUserFromContext(c); ok {
		actorID = &user.ID
	}

	policy, err := h.policyRepo.Upsert(context.Background(), repositories.UpsertPolicyInput{
		RepoName:              body.RepoName,
		GitHubRepoID:          body.GitHubRepoID,
		NotificationChannelID: body.NotificationChannelID,
		Reviewers:             cleanedReviewers,
		AutoApproveLowRisk:    body.AutoApproveLowRisk,
		AutoMergeLowRisk:      body.AutoMergeLowRisk,
		RequireTests:          body.RequireTests,
		SensitivePaths:        cleanedPaths,
		CustomRules:           body.CustomRules,
		FreezeFridayEvening:   body.FreezeFridayEvening,
		FreezeUntil:           body.FreezeUntil,
		ActorID:               actorID,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to save policy",
		})
	}
	return c.JSON(fiber.Map{"policy": policy})
}
