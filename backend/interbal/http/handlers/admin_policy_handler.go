package handlers

import (
	"backend/interbal/repositories"
	"context"
	"strings"

	"github.com/gofiber/fiber/v3"
)

type AdminPolicyHandler struct {
	policyRepo *repositories.PolicyRepository
}

type UpsertPolicyRequest struct {
	RepoName           string   `json:"repo_name"`
	AutoApproveLowRisk bool     `json:"auto_approve_low_risk"`
	AutoMergeLowRisk   bool     `json:"auto_merge_low_risk"`
	RequireTests       bool     `json:"require_tests"`
	SensitivePaths     []string `json:"sensitive_paths"`
	CustomRules        string   `json:"custom_rules"`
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

	policy, err := h.policyRepo.Upsert(context.Background(), repositories.UpsertPolicyInput{
		RepoName:           body.RepoName,
		AutoApproveLowRisk: body.AutoApproveLowRisk,
		AutoMergeLowRisk:   body.AutoMergeLowRisk,
		RequireTests:       body.RequireTests,
		SensitivePaths:     cleanedPaths,
		CustomRules:        body.CustomRules,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to save policy",
		})
	}
	return c.JSON(fiber.Map{"policy": policy})
}
