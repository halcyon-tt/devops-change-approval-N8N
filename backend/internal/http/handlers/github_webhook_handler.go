package handlers

import (
	"backend/internal/config"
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
	ghStatus *services.GitHubStatusService
	rdb      *redis.Client
}

func NewGitHubWebhookHandler(cfg config.Config, db *pgxpool.Pool, userRepo *repositories.UserRepository, ghStatus *services.GitHubStatusService, rdb *redis.Client) *GitHubWebhookHandler {
	return &GitHubWebhookHandler{
		cfg:      cfg,
		db:       db,
		userRepo: userRepo,
		ghStatus: ghStatus,
		rdb:      rdb,
	}
}

type githubWebhookPayload struct {
	Action     string `json:"action"`
	Deleted    bool   `json:"deleted"`
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Sender struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	} `json:"sender"`
	HeadCommit *struct {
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

func (h *GitHubWebhookHandler) Handle(c fiber.Ctx) error {
	rawBody := c.Body()
	sig := c.Get("X-Hub-Signature-256")
	if !verifyGitHubSignature(h.cfg.GitHubWebhookSecret, rawBody, sig) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "invalid signature"})
	}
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
	// 1. 事件过滤与字段归一化
	var branch, commitSHA, prURL, title string
	var prNumber int

	switch event {
	case "push":
		// 忽略删除分支事件（after 为全 0）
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
	ctx := context.Background()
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
            ai_summary, recommended_next_action, source, repo_name, branch_name,
            commit_sha, pr_number, pr_url, delivery_id
        ) VALUES (
            $1, $2, $3, $4, $5,
            'immediate', $6, 'analyzing', '{}',
            '', '', 'github_webhook', $4, $7,
            $8, $9, $10, $11
        )
        ON CONFLICT (repo_name, commit_sha)
        WHERE source = 'github_webhook' AND commit_sha <> ''
        DO NOTHING
        RETURNING id
		`, user.ID, payload.Sender.Login, user.Email, payload.Repository.FullName,
		title, prURL, branch, commitSHA, prNumber, prURL, deliveryID,
	).Scan(&submissionID)
	if errors.Is(err, pgx.ErrNoRows) {
		// 先 push 后开 PR 的场景：同一 commit_sha 已存在时，补全 pr_number/pr_url 并同步 Commit Status
		if event == "pull_request" && prNumber > 0 {
			var existingID, readinessStatus, adminStatus string
			updErr := tx.QueryRow(ctx, `
				UPDATE submissions
				SET pr_number = $3, pr_url = $4, updated_at = NOW()
				WHERE repo_name = $1 AND commit_sha = $2 AND source = 'github_webhook'
				RETURNING id, readiness_status, admin_status
			`, payload.Repository.FullName, commitSHA, prNumber, prURL).Scan(&existingID, &readinessStatus, &adminStatus)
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
