package handlers

import (
	"backend/internal/config"
	"backend/internal/http/middleware"
	"backend/internal/models"
	"backend/internal/repositories"
	"backend/internal/services"
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
)

type AdminRepositoryHandler struct {
	cfg       config.Config
	repoRepo  *repositories.RepositoryRepository
	auditRepo *repositories.ConfigAuditRepository
	crypto    *services.CryptoService
	ghStatus  *services.GitHubStatusService
	ghApp     *services.GitHubAppService
}

type BindRepositoryRequest struct {
	GitHubRepoID  int64  `json:"github_repo_id"`
	FullName      string `json:"full_name"`
	WebhookSecret string `json:"webhook_secret"`
}

func NewAdminRepositoryHandler(
	cfg config.Config,
	repoRepo *repositories.RepositoryRepository,
	auditRepo *repositories.ConfigAuditRepository,
	crypto *services.CryptoService,
	ghStatus *services.GitHubStatusService,
	ghApp *services.GitHubAppService,
) *AdminRepositoryHandler {
	return &AdminRepositoryHandler{
		cfg:       cfg,
		repoRepo:  repoRepo,
		auditRepo: auditRepo,
		crypto:    crypto,
		ghStatus:  ghStatus,
		ghApp:     ghApp,
	}
}

func (h *AdminRepositoryHandler) SyncFromGitHubApp(c fiber.Ctx) error {
	if h.ghApp == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "GitHub App 未配置"})
	}
	ctx := context.Background()
	installs, err := h.ghApp.ListInstallationsAndRepos(ctx)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"message": err.Error()})
	}

	var actorID *string
	if user, ok := middleware.CurrentUserFromContext(c); ok {
		actorID = &user.ID
	}

	syncedCount := 0
	for _, inst := range installs {
		if err := h.repoRepo.UpsertInstallation(ctx, models.GitHubInstallation{
			InstallationID:    inst.InstallationID,
			AccountLogin:      inst.AccountLogin,
			AccountType:       inst.AccountType,
			InstalledByUserID: actorID,
		}); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "保存安装记录失败"})
		}
		for _, repo := range inst.Repositories {
			instID := inst.InstallationID
			if _, err := h.repoRepo.UpsertRepository(ctx, models.Repository{
				GitHubRepoID:    repo.ID,
				InstallationID:  &instID,
				FullName:        repo.FullName,
				IsActive:        true,
				CreatedByUserID: actorID,
			}); err == nil {
				syncedCount++
			}
		}
	}

	return c.JSON(fiber.Map{
		"synced_repositories": syncedCount,
		"installations":       len(installs),
	})
}

func (h *AdminRepositoryHandler) ListRepositories(c fiber.Ctx) error {
	repos, err := h.repoRepo.ListAll(context.Background())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to load repositories"})
	}

	user, hasUser := middleware.CurrentUserFromContext(c)
	isAdmin := hasUser && strings.ToLower(user.Role) == "admin"

	installURL := ""
	if strings.TrimSpace(h.cfg.GitHubAppSlug) != "" {
		installURL = fmt.Sprintf("https://github.com/apps/%s/installations/new", strings.TrimSpace(h.cfg.GitHubAppSlug))
	}

	type repoView struct {
		models.Repository
		WebhookURL string `json:"webhook_url"`
	}
	views := make([]repoView, 0, len(repos))
	for _, r := range repos {
		if !isAdmin && hasUser && r.CreatedByUserID != nil && *r.CreatedByUserID != user.ID && r.InstallationID == nil {
			continue
		}
		views = append(views, repoView{
			Repository: r,
			WebhookURL: fmt.Sprintf("%s/webhooks/github/hook/%s", strings.TrimRight(h.cfg.AppBaseURL, "/"), r.HookUUID),
		})
	}

	return c.JSON(fiber.Map{
		"repositories":    views,
		"github_app_slug": h.cfg.GitHubAppSlug,
		"install_url":     installURL,
	})
}

func (h *AdminRepositoryHandler) BindRepository(c fiber.Ctx) error {
	var body BindRepositoryRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid request body"})
	}

	repoID := body.GitHubRepoID
	fullName := strings.TrimSpace(body.FullName)

	// 若未手填数字 github_repo_id，则根据 owner/repo 或 GitHub URL 自动调 GitHub API 解析
	if repoID <= 0 {
		if fullName == "" || h.ghStatus == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"message": "请填写仓库名称（如 owner/repo）或 GitHub 仓库链接",
			})
		}
		resolvedID, resolvedName, lookupErr := h.ghStatus.LookupRepository(context.Background(), fullName)
		if lookupErr != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"message": lookupErr.Error(),
			})
		}
		repoID = resolvedID
		fullName = resolvedName
	} else if !strings.Contains(fullName, "/") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "full_name (owner/repo) is required",
		})
	}

	var secretEnc string
	if strings.TrimSpace(body.WebhookSecret) != "" {
		if h.crypto == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"message": "ENCRYPTION_MASTER_KEY is required to store webhook secret",
			})
		}
		enc, err := h.crypto.Encrypt(strings.TrimSpace(body.WebhookSecret))
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to encrypt webhook secret"})
		}
		secretEnc = enc
	}

	var actorID *string
	if user, ok := middleware.CurrentUserFromContext(c); ok {
		actorID = &user.ID
	}

	saved, err := h.repoRepo.UpsertRepository(context.Background(), models.Repository{
		GitHubRepoID:     repoID,
		FullName:         fullName,
		WebhookSecretEnc: secretEnc,
		IsActive:         true,
		CreatedByUserID:  actorID,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to bind repository"})
	}

	_ = h.auditRepo.Record(context.Background(), actorID, "repository", strconv.FormatInt(saved.GitHubRepoID, 10), "upserted", nil, map[string]any{
		"github_repo_id": saved.GitHubRepoID,
		"full_name":      saved.FullName,
		"is_active":      saved.IsActive,
	})

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"repository":  saved,
		"webhook_url": fmt.Sprintf("%s/webhooks/github/hook/%s", strings.TrimRight(h.cfg.AppBaseURL, "/"), saved.HookUUID),
	})
}

func (h *AdminRepositoryHandler) DeleteRepository(c fiber.Ctx) error {
	idStr := strings.TrimSpace(c.Params("id"))
	repoID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || repoID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid github_repo_id"})
	}

	oldRepo, err := h.repoRepo.FindByGitHubRepoID(context.Background(), repoID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to lookup repository"})
	}
	if oldRepo == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Repository not found"})
	}

	user, hasUser := middleware.CurrentUserFromContext(c)
	isAdmin := hasUser && strings.ToLower(user.Role) == "admin"
	if !isAdmin && (!hasUser || oldRepo.CreatedByUserID == nil || *oldRepo.CreatedByUserID != user.ID) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"message": "无权解绑非本人添加的仓库"})
	}

	if err := h.repoRepo.DeleteByGitHubRepoID(context.Background(), repoID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to delete repository"})
	}

	var actorID *string
	if hasUser {
		actorID = &user.ID
	}
	_ = h.auditRepo.Record(context.Background(), actorID, "repository", idStr, "deleted", oldRepo, nil)

	return c.JSON(fiber.Map{"deleted": true})
}
