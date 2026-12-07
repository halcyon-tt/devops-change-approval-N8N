package handlers

import (
	"backend/internal/http/middleware"
	"backend/internal/models"
	"backend/internal/repositories"
	sercices "backend/internal/services"
	services "backend/internal/services"
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
)

type SubmissionHandler struct {
	submissionRepo *repositories.SubmissionRepository
	fileRepo       *repositories.SubmissionFileRepository
	policyRepo     *repositories.PolicyRepository
	ghStatus       *services.GitHubStatusService
	n8nSercive     *sercices.N8NService
}

type CreateSubmissionRequest struct {
	ClientName      string `json:"client_name"`
	ClientEmail     string `json:"client_email"`
	ServicePackage  string `json:"service_package"`
	ProjectGoal     string `json:"project_goal"`
	DesiredTimeline string `json:"desired_timeline"`
	AssetsProvided  string `json:"assets_provided"`
}

func NewSubmissionHandler(submissionRepo *repositories.SubmissionRepository, n8nService *services.N8NService, opts ...func(*SubmissionHandler)) *SubmissionHandler {
	h := &SubmissionHandler{
		submissionRepo: submissionRepo,
		n8nSercive:     n8nService,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	return h
}

func WithSubmissionFileRepo(fileRepo *repositories.SubmissionFileRepository) func(*SubmissionHandler) {
	return func(h *SubmissionHandler) {
		h.fileRepo = fileRepo
	}
}

func WithSubmissionDiffBackfill(ghStatus *services.GitHubStatusService, policyRepo *repositories.PolicyRepository) func(*SubmissionHandler) {
	return func(h *SubmissionHandler) {
		h.ghStatus = ghStatus
		h.policyRepo = policyRepo
	}
}

func (h *SubmissionHandler) Create(c fiber.Ctx) error {
	currentUser, ok := middleware.CurrentUserFromContext(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthorized",
		})
	}
	var body CreateSubmissionRequest

	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Invalid request body",
		})
	}

	form := normalizeCreateSubmission(body)

	if message := validateCreateSubmissionRequest(form); message != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": message,
		})
	}

	readiness, err := h.n8nSercive.CheckReadiness(context.Background(), form)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{
			"message": "n8n CheckReadiness failed", "error": err.Error(),
		})
	}

	submission, err := h.submissionRepo.Create(context.Background(), sercices.ReadinessToCreateSubmissionInput(currentUser.ID, form, readiness))

	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "failed to create submission", "error:": err.Error(),
		})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"submission": submission,
	})
}

func (h *SubmissionHandler) ListMine(c fiber.Ctx) error {
	currentUser, ok := middleware.CurrentUserFromContext(c)

	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthorized",
		})
	}

	submissions, err := h.submissionRepo.ListByUserID(context.Background(), currentUser.ID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to load submissions",
		})
	}
	return c.JSON(fiber.Map{"submissions": submissions})
}

func (h *SubmissionHandler) GetMineByID(c fiber.Ctx) error {
	currentUser, ok := middleware.CurrentUserFromContext(c)

	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthorized",
		})
	}

	submissions, err := h.submissionRepo.FindByIDForUser(context.Background(), c.Params("id"), currentUser.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"message": "Submission not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "failed to load submission",
		})
	}
	return c.JSON(fiber.Map{"submission": submissions})
}

func (h *SubmissionHandler) ListFiles(c fiber.Ctx) error {
	currentUser, ok := middleware.CurrentUserFromContext(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}
	if h.fileRepo == nil {
		return c.JSON(fiber.Map{"files": []any{}})
	}

	subID := strings.TrimSpace(c.Params("id"))
	if subID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Submission id is required"})
	}

	ctx := context.Background()
	var sub *models.Submission
	var err error
	// 权限校验：管理员可看任意记录，普通用户仅可查看自己的提交文件
	if strings.ToLower(currentUser.Role) == "admin" {
		sub, err = h.submissionRepo.FindByID(ctx, subID)
	} else {
		sub, err = h.submissionRepo.FindByIDForUser(ctx, subID, currentUser.ID)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Submission not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to verify submission access"})
	}

	forceRefresh := c.Query("refresh") == "1"
	files, err := h.fileRepo.ListBySubmissionID(ctx, subID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to load submission files"})
	}

	// 若历史记录尚未落库文件级 Diff（或用户主动点刷新），自动从 GitHub 拉取并回填
	if (len(files) == 0 || forceRefresh) && sub != nil && sub.Source == "github_webhook" && h.ghStatus != nil && sub.RepoName != "" {
		var sensitivePaths []string
		if h.policyRepo != nil {
			if policy, pErr := h.policyRepo.FindByRepoOrDefault(ctx, sub.RepoName); pErr == nil && policy != nil {
				sensitivePaths = policy.SensitivePaths
			}
		}
		fetchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if fetched, fetchErr := h.ghStatus.FetchSubmissionFiles(fetchCtx, sub.RepoName, sub.CommitSHA, sub.PRNumber, sensitivePaths); fetchErr == nil && len(fetched) > 0 {
			if saveErr := h.fileRepo.ReplaceForSubmission(ctx, subID, fetched); saveErr == nil {
				if reloaded, reloadErr := h.fileRepo.ListBySubmissionID(ctx, subID); reloadErr == nil {
					files = reloaded
				} else {
					files = fetched
				}
			}
		}
	}

	return c.JSON(fiber.Map{"files": files})
}

func normalizeCreateSubmission(body CreateSubmissionRequest) sercices.N8NReadinessInput {
	return sercices.N8NReadinessInput{
		ClientName:      strings.TrimSpace(body.ClientName),
		ClientEmail:     strings.TrimSpace(strings.ToLower(body.ClientEmail)),
		ServicePackage:  strings.TrimSpace(body.ServicePackage),
		ProjectGoal:     strings.TrimSpace(body.ProjectGoal),
		DesiredTimeline: strings.TrimSpace(body.DesiredTimeline),
		AssetsProvided:  strings.TrimSpace(body.AssetsProvided),
	}
}

func validateCreateSubmissionRequest(body sercices.N8NReadinessInput) string {
	switch {
	case body.ClientName == "":
		return "client name is required"
	case body.ClientEmail == "":
		return "client email is required"
	case body.ServicePackage == "":
		return "service package is required"
	case body.ProjectGoal == "":
		return "project goal is required"
	case body.DesiredTimeline == "":
		return "desired timeline is required"
	case body.AssetsProvided == "":
		return "asset readiness is required"
	}

	if _, err := mail.ParseAddress(body.ClientEmail); err != nil {
		return "Client email is invalid"
	}

	return ""
}
