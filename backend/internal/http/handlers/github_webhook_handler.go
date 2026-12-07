package handlers

import (
	"backend/internal/config"
	"backend/internal/models"
	"backend/internal/repositories"
	"backend/internal/services"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type GitHubWebhookHandler struct {
	cfg      config.Config
	db       *pgxpool.Pool
	userRepo *repositories.UserRepository
	repoRepo *repositories.RepositoryRepository
	crypto   *services.CryptoService
	ghStatus *services.GitHubStatusService
	rdb      *redis.Client
}

func NewGitHubWebhookHandler(
	cfg config.Config,
	db *pgxpool.Pool,
	userRepo *repositories.UserRepository,
	ghStatus *services.GitHubStatusService,
	rdb *redis.Client,
	opts ...func(*GitHubWebhookHandler),
) *GitHubWebhookHandler {
	h := &GitHubWebhookHandler{
		cfg:      cfg,
		db:       db,
		userRepo: userRepo,
		ghStatus: ghStatus,
		rdb:      rdb,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	return h
}

func WithWebhookRepoStore(repoRepo *repositories.RepositoryRepository, crypto *services.CryptoService) func(*GitHubWebhookHandler) {
	return func(h *GitHubWebhookHandler) {
		h.repoRepo = repoRepo
		h.crypto = crypto
	}
}

type githubRepoRef struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
}

type githubWebhookPayload struct {
	Action     string        `json:"action"`
	Deleted    bool          `json:"deleted"`
	Ref        string        `json:"ref"`
	After      string        `json:"after"`
	Repository githubRepoRef `json:"repository"`
	Sender     struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	} `json:"sender"`
	Installation *struct {
		ID      int64 `json:"id"`
		Account struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"account"`
	} `json:"installation"`
	Repositories        []githubRepoRef `json:"repositories"`
	RepositoriesAdded   []githubRepoRef `json:"repositories_added"`
	RepositoriesRemoved []githubRepoRef `json:"repositories_removed"`
	HeadCommit          *struct {
		Message string `json:"message"`
		URL     string `json:"url"`
	} `json:"head_commit"`
	PullRequest *struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		Head    struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
}

// Handle 处理 GitHub App 统一 Webhook 或全局默认 Webhook。
func (h *GitHubWebhookHandler) Handle(c fiber.Ctx) error {
	rawBody := c.Body()
	sig := c.Get("X-Hub-Signature-256")
	if !verifyGitHubSignature(h.cfg.GitHubWebhookSecret, rawBody, sig) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "invalid signature"})
	}
	return h.processVerifiedWebhook(c, rawBody, nil)
}

// HandleByHookUUID 处理多仓库独立 Webhook（先按路径参数查库并解密 Secret 完成验签，再反序列化 Body）。
func (h *GitHubWebhookHandler) HandleByHookUUID(c fiber.Ctx) error {
	if h.repoRepo == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "repository hook store not enabled"})
	}
	hookUUID := strings.TrimSpace(c.Params("hook_uuid"))
	repo, err := h.repoRepo.FindByHookUUID(context.Background(), hookUUID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "lookup hook failed"})
	}
	if repo == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "hook not found"})
	}

	secret := h.cfg.GitHubWebhookSecret
	if repo.WebhookSecretEnc != "" {
		if h.crypto == nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "crypto service unavailable"})
		}
		decrypted, decErr := h.crypto.Decrypt(repo.WebhookSecretEnc)
		if decErr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "decrypt hook secret failed"})
		}
		secret = decrypted
	}

	rawBody := c.Body()
	sig := c.Get("X-Hub-Signature-256")
	if !verifyGitHubSignature(secret, rawBody, sig) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "invalid signature"})
	}
	return h.processVerifiedWebhook(c, rawBody, repo)
}

func (h *GitHubWebhookHandler) processVerifiedWebhook(c fiber.Ctx, rawBody []byte, boundRepo *models.Repository) error {
	event := c.Get("X-GitHub-Event")
	deliveryID := c.Get("X-GitHub-Delivery")
	if h.rdb != nil && deliveryID != "" {
		ok, err := h.rdb.SetNX(context.Background(), "gh:delivery:"+deliveryID, 1, 5*time.Minute).Result()
		if err == nil && !ok {
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "duplicate_ignored"})
		}
	}

	var payload githubWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "invalid payload"})
	}

	ctx := context.Background()

	switch event {
	case "ping":
		if h.repoRepo != nil && payload.Repository.ID > 0 && payload.Repository.FullName != "" {
			_, _ = h.repoRepo.UpsertRepository(ctx, models.Repository{
				GitHubRepoID: payload.Repository.ID,
				FullName:     payload.Repository.FullName,
				IsActive:     true,
			})
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "pong"})

	case "installation":
		return h.handleInstallationEvent(ctx, c, payload)

	case "installation_repositories":
		return h.handleInstallationReposEvent(ctx, c, payload)
	}

	// 1. 代码变更事件过滤与字段归一化
	var branch, commitSHA, prURL, title string
	var prNumber int

	switch event {
	case "push":
		if payload.Deleted || payload.After == "" || strings.Trim(payload.After, "0") == "" {
			return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ignored_branch_delete"})
		}
		branch = strings.TrimPrefix(payload.Ref, "refs/heads/")
		commitSHA = payload.After
		if payload.HeadCommit != nil {
			title = payload.HeadCommit.Message
			prURL = payload.HeadCommit.URL
		}
	case "pull_request":
		if payload.Action != "opened" && payload.Action != "synchronize" && payload.Action != "reopened" {
			return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ignored_pr_action"})
		}
		if payload.PullRequest != nil {
			branch = payload.PullRequest.Head.Ref
			commitSHA = payload.PullRequest.Head.SHA
			prNumber = payload.PullRequest.Number
			prURL = payload.PullRequest.HTMLURL
			title = payload.PullRequest.Title
		}
	default:
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ignored_event"})
	}

	// 若仓库已绑定 GitHub App / 独立配置，顺手刷新其 full_name（应对仓库改名/转移）
	var githubRepoID *int64
	if payload.Repository.ID > 0 {
		idCopy := payload.Repository.ID
		githubRepoID = &idCopy
		if h.repoRepo != nil && payload.Repository.FullName != "" {
			var instID *int64
			if payload.Installation != nil && payload.Installation.ID > 0 {
				v := payload.Installation.ID
				instID = &v
			}
			_, _ = h.repoRepo.UpsertRepository(ctx, models.Repository{
				GitHubRepoID:   idCopy,
				InstallationID: instID,
				FullName:       payload.Repository.FullName,
				IsActive:       true,
			})
		}
	} else if boundRepo != nil && boundRepo.GitHubRepoID > 0 {
		idCopy := boundRepo.GitHubRepoID
		githubRepoID = &idCopy
	}

	// 2. 绑定平台用户
	user, err := h.userRepo.FindOrCreateByGitHub(ctx, payload.Sender.ID, payload.Sender.Login)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "resolve user failed"})
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "begin tx failed"})
	}
	defer tx.Rollback(ctx)

	var submissionID string
	err = tx.QueryRow(ctx, `
		INSERT INTO submissions (
            user_id, client_name, client_email, service_package, project_goal,
            desired_timeline, assets_provided, readiness_status, missing_items,
            ai_summary, recommended_next_action, source, repo_name, github_repo_id, branch_name,
            commit_sha, pr_number, pr_url, delivery_id
        ) VALUES (
            $1, $2, $3, $4, $5,
            'immediate', $6, 'analyzing', '{}',
            '', '', 'github_webhook', $4, $7, $8,
            $9, $10, $11, $12
        )
        ON CONFLICT (repo_name, commit_sha)
        WHERE source = 'github_webhook' AND commit_sha <> ''
        DO NOTHING
        RETURNING id
		`, user.ID, payload.Sender.Login, user.Email, payload.Repository.FullName,
		title, prURL, githubRepoID, branch, commitSHA, prNumber, prURL, deliveryID,
	).Scan(&submissionID)
	if errors.Is(err, pgx.ErrNoRows) {
		if event == "pull_request" && prNumber > 0 {
			var existingID, readinessStatus, adminStatus string
			updErr := tx.QueryRow(ctx, `
				UPDATE submissions
				SET pr_number = $3, pr_url = $4, github_repo_id = COALESCE(github_repo_id, $5), updated_at = NOW()
				WHERE repo_name = $1 AND commit_sha = $2 AND source = 'github_webhook'
				RETURNING id, readiness_status, admin_status
			`, payload.Repository.FullName, commitSHA, prNumber, prURL, githubRepoID).Scan(&existingID, &readinessStatus, &adminStatus)
			if updErr == nil {
				_ = tx.Commit(ctx)
				if h.ghStatus != nil {
					repoName := payload.Repository.FullName
					sha := commitSHA
					targetURL := h.cfg.FrontendURL + "/submissions"
					state, desc := "pending", "Auto-PR Gate: 等待负责人审批"
					if adminStatus == "approved" || adminStatus == "auto_approved" {
						state, desc = "success", "Auto-PR Gate: 审批已通过"
					} else if adminStatus == "rejected" || readinessStatus == "missing_info" {
						state, desc = "failure", "Auto-PR Gate: 合规未通过或已被打回"
					}
					go func() {
						statusCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						defer cancel()
						_ = h.ghStatus.SetCommitStatus(statusCtx, repoName, sha, state, desc, targetURL)
					}()
				}
				return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
					"status":        "pr_linked",
					"submission_id": existingID,
				})
			}
		}
		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "duplicate_ignored"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "insert submission failed"})
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO n8n_jobs (submission_id, job_type) VALUES ($1, 'compliance_check')
		`, submissionID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "enqueue job failed"})
	}
	if _, err := tx.Exec(ctx, `
        INSERT INTO audit_logs (submission_id, actor_id, action, detail)
        VALUES ($1, $2, 'webhook_received', jsonb_build_object('event', $3::text, 'commit_sha', $4::text))
    `, submissionID, user.ID, event, commitSHA); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "audit log failed"})
	}
	if err := tx.Commit(ctx); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "commit tx failed"})
	}

	if h.ghStatus != nil {
		repoName := payload.Repository.FullName
		sha := commitSHA
		targetURL := h.cfg.FrontendURL + "/submissions"
		go func() {
			statusCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = h.ghStatus.SetCommitStatus(statusCtx, repoName, sha, "pending", "Auto-PR Gate 正在进行 AI 合规检查...", targetURL)
		}()
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"status":        "accepted",
		"submission_id": submissionID,
	})
}

func (h *GitHubWebhookHandler) handleInstallationEvent(ctx context.Context, c fiber.Ctx, payload githubWebhookPayload) error {
	if h.repoRepo == nil || payload.Installation == nil || payload.Installation.ID <= 0 {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "installation_ignored"})
	}
	instID := payload.Installation.ID

	switch payload.Action {
	case "created", "new_permissions_accepted":
		if err := h.repoRepo.UpsertInstallation(ctx, models.GitHubInstallation{
			InstallationID: instID,
			AccountLogin:   payload.Installation.Account.Login,
			AccountType:    payload.Installation.Account.Type,
		}); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "save installation failed"})
		}
		for _, repo := range payload.Repositories {
			if repo.ID <= 0 || repo.FullName == "" {
				continue
			}
			_, _ = h.repoRepo.UpsertRepository(ctx, models.Repository{
				GitHubRepoID:   repo.ID,
				InstallationID: &instID,
				FullName:       repo.FullName,
				IsActive:       true,
			})
		}
	case "deleted":
		if err := h.repoRepo.DeleteInstallation(ctx, instID); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "delete installation failed"})
		}
	case "suspend":
		_ = h.repoRepo.MarkInstallationSuspended(ctx, instID, true)
	case "unsuspend":
		_ = h.repoRepo.MarkInstallationSuspended(ctx, instID, false)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "installation_synced"})
}

func (h *GitHubWebhookHandler) handleInstallationReposEvent(ctx context.Context, c fiber.Ctx, payload githubWebhookPayload) error {
	if h.repoRepo == nil || payload.Installation == nil || payload.Installation.ID <= 0 {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "installation_repos_ignored"})
	}
	instID := payload.Installation.ID
	_ = h.repoRepo.UpsertInstallation(ctx, models.GitHubInstallation{
		InstallationID: instID,
		AccountLogin:   payload.Installation.Account.Login,
		AccountType:    payload.Installation.Account.Type,
	})

	for _, repo := range payload.RepositoriesAdded {
		if repo.ID <= 0 || repo.FullName == "" {
			continue
		}
		_, _ = h.repoRepo.UpsertRepository(ctx, models.Repository{
			GitHubRepoID:   repo.ID,
			InstallationID: &instID,
			FullName:       repo.FullName,
			IsActive:       true,
		})
	}

	if len(payload.RepositoriesRemoved) > 0 {
		ids := make([]int64, 0, len(payload.RepositoriesRemoved))
		for _, repo := range payload.RepositoriesRemoved {
			if repo.ID > 0 {
				ids = append(ids, repo.ID)
			}
		}
		_ = h.repoRepo.DeactivateByGitHubRepoIDs(ctx, ids)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "installation_repos_synced"})
}

func verifyGitHubSignature(secret string, body []byte, sigHeader string) bool {
	if secret == "" || !strings.HasPrefix(sigHeader, "sha256=") {
		return false
	}
	expectedMAC := hmac.New(sha256.New, []byte(secret))
	expectedMAC.Write(body)
	expected := expectedMAC.Sum(nil)

	actual, err := hex.DecodeString(strings.TrimPrefix(sigHeader, "sha256="))
	if err != nil {
		return false
	}
	return hmac.Equal(expected, actual)
}
