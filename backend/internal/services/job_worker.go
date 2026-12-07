package services

import (
	"backend/internal/models"
	"backend/internal/repositories"
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type JobWorker struct {
	db          *pgxpool.Pool
	n8nService  *N8NService
	policyRepo  *repositories.PolicyRepository
	channelRepo *repositories.NotificationChannelRepository
	fileRepo    *repositories.SubmissionFileRepository
	crypto      *CryptoService
	ghStatus    *GitHubStatusService
	frontendURL string
	feishu      *FeishuService
}

type queuedJob struct {
	ID           string
	SubmissionID string
	JobType      string
	Attempts     int
	MaxAttempts  int
}

func NewJobWorker(
	db *pgxpool.Pool,
	n8nService *N8NService,
	policyRepo *repositories.PolicyRepository,
	ghStatus *GitHubStatusService,
	frontendURL string,
	feishu *FeishuService,
	opts ...func(*JobWorker),
) *JobWorker {
	w := &JobWorker{
		db:          db,
		n8nService:  n8nService,
		policyRepo:  policyRepo,
		ghStatus:    ghStatus,
		frontendURL: strings.TrimRight(frontendURL, "/"),
		feishu:      feishu,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(w)
		}
	}
	return w
}

func WithWorkerDynamicChannels(channelRepo *repositories.NotificationChannelRepository, crypto *CryptoService) func(*JobWorker) {
	return func(w *JobWorker) {
		w.channelRepo = channelRepo
		w.crypto = crypto
	}
}

func WithWorkerFileRepo(fileRepo *repositories.SubmissionFileRepository) func(*JobWorker) {
	return func(w *JobWorker) {
		w.fileRepo = fileRepo
	}
}

func (w *JobWorker) Start(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	watchdogTicker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	defer watchdogTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("job worker stopped")
			return
		case <-ticker.C:
			w.processBatch(ctx)
		case <-watchdogTicker.C:
			w.sweepStaleAnalyzingSubmissions(ctx)
		}
	}
}

func (w *JobWorker) processBatch(ctx context.Context) {
	jobs, err := w.claimPendingJobs(ctx, 5)
	if err != nil {
		log.Printf("claim jobs error: %v", err)
		return
	}
	for _, job := range jobs {
		w.executeJob(ctx, job)
	}
}

func (w *JobWorker) claimPendingJobs(ctx context.Context, limit int) ([]queuedJob, error) {
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
	 SELECT id, submission_id, job_type, attempts, max_attempts
        FROM n8n_jobs
        WHERE status = 'pending' AND next_run_at <= NOW()
        ORDER BY created_at ASC
        LIMIT $1
        FOR UPDATE SKIP LOCKED
		`, limit)
	if err != nil {
		return nil, err
	}
	var jobs []queuedJob
	var ids []string
	for rows.Next() {
		var j queuedJob
		if err := rows.Scan(&j.ID, &j.SubmissionID, &j.JobType, &j.Attempts, &j.MaxAttempts); err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, j)
		ids = append(ids, j.ID)
	}
	rows.Close()
	if len(ids) == 0 {
		return nil, nil
	}
	if _, err := tx.Exec(ctx, `
        UPDATE n8n_jobs
        SET status = 'processing', updated_at = NOW()
        WHERE id = ANY($1)
    `, ids); err != nil {
		return nil, err
	}

	return jobs, tx.Commit(ctx)
}

var retryBackoffs = []time.Duration{5 * time.Second, 30 * time.Second, 120 * time.Second}

func (w *JobWorker) executeJob(ctx context.Context, job queuedJob) {
	var err error
	switch job.JobType {
	case "compliance_check":
		err = w.handleComplianceCheck(ctx, job.SubmissionID)
	case "post_approval_notify":
		err = w.handlePostApprovalNotify(ctx, job.SubmissionID)
	}

	if err == nil {
		_, _ = w.db.Exec(ctx, `
            UPDATE n8n_jobs SET status = 'succeeded', updated_at = NOW() WHERE id = $1
        `, job.ID)
		return
	}
	//失败处理，指数退避重试
	nextAttempt := job.Attempts + 1
	if nextAttempt >= job.MaxAttempts {
		tx, txErr := w.db.Begin(ctx)
		if txErr == nil {
			_, _ = tx.Exec(ctx, `
                UPDATE n8n_jobs SET status = 'failed', attempts = $2, last_error = $3, updated_at = NOW() WHERE id = $1
            `, job.ID, nextAttempt, err.Error())
			if job.JobType == "compliance_check" {
				_, _ = tx.Exec(ctx, `
                    UPDATE submissions SET readiness_status = 'failed', updated_at = NOW() WHERE id = $1
                `, job.SubmissionID)
			}
			_ = tx.Commit(ctx)
		}
		return
	}
	delay := retryBackoffs[nextAttempt-1]
	_, _ = w.db.Exec(ctx, `
        UPDATE n8n_jobs
        SET status = 'pending', attempts = $2, last_error = $3,
            next_run_at = NOW() + $4::interval, updated_at = NOW()
        WHERE id = $1
    `, job.ID, nextAttempt, err.Error(), delay.String())

}

func (w *JobWorker) handleComplianceCheck(ctx context.Context, submissionID string) error {
	var input N8NReadinessInput
	var githubRepoID *int64
	err := w.db.QueryRow(ctx, `
		SELECT
					client_name, client_email, service_package, project_goal,
					desired_timeline, assets_provided, source, repo_name, github_repo_id,
					branch_name, commit_sha, pr_number, pr_url
				FROM submissions
				WHERE id = $1
		`, submissionID).Scan(
		&input.ClientName, &input.ClientEmail, &input.ServicePackage, &input.ProjectGoal,
		&input.DesiredTimeline, &input.AssetsProvided, &input.Source, &input.RepoName, &githubRepoID,
		&input.BranchName, &input.CommitSHA, &input.PRNumber, &input.PRURL,
	)
	if err != nil {
		return fmt.Errorf("load submission %s: %w", submissionID, err)
	}

	policy, err := w.policyRepo.FindByRepoIDOrNameOrDefault(ctx, githubRepoID, input.RepoName)
	if err != nil {
		return fmt.Errorf("load repo policy: %w", err)
	}
	input.Policy = policy

	// Go 后端主动拉取文件级 Diff 并降噪入库 submission_files 子表（主表不再膨胀）
	var fetchedFiles []models.SubmissionFile
	if input.Source == "github_webhook" && w.ghStatus != nil {
		if files, fetchErr := w.ghStatus.FetchSubmissionFiles(ctx, input.RepoName, input.CommitSHA, input.PRNumber, policy.SensitivePaths); fetchErr != nil {
			log.Printf("fetch submission files failed (%s): %v", submissionID, fetchErr)
		} else if len(files) > 0 {
			fetchedFiles = files
			if w.fileRepo != nil {
				if saveErr := w.fileRepo.ReplaceForSubmission(ctx, submissionID, files); saveErr != nil {
					log.Printf("save submission files failed (%s): %v", submissionID, saveErr)
				}
			}
		}
	}

	res, err := w.n8nService.CheckReadiness(ctx, input)
	if err != nil {
		return err
	}
	riskLevel := res.RiskLevel
	if riskLevel != models.RiskLevelLow && riskLevel != models.RiskLevelMedium && riskLevel != models.RiskLevelHigh {
		riskLevel = models.RiskLevelMedium
	}
	if res.MissingItems == nil {
		res.MissingItems = []string{}
	}
	if res.ChangedFiles == nil {
		res.ChangedFiles = []string{}
	}
	if len(res.ChangedFiles) == 0 && len(fetchedFiles) > 0 {
		for _, f := range fetchedFiles {
			res.ChangedFiles = append(res.ChangedFiles, f.Path)
		}
	}

	// 确定性静态安全门禁（防止 LLM 幻觉漏放敏感目录、密钥或高危 SQL）
	guard := EvaluateStaticGuardrails(policy, res.ChangedFiles, res.DiffSummary)
	if guard.ForceHighRisk {
		riskLevel = models.RiskLevelHigh
	}
	if guard.ForceMissingInfo {
		res.ReadinessStatus = models.ReadinessStatusMissingInfo
	}
	if len(guard.Findings) > 0 {
		res.MissingItems = append(res.MissingItems, guard.Findings...)
	}

	// 动态封网窗口校验
	frozen, freezeReason := IsInFreezeWindow(policy, input.BranchName, time.Now())
	if frozen {
		res.RecommendedNextAction = freezeReason
	}

	// 自动审批分流判断（遵循仓库策略配置 + 封网期禁止自动放行）
	adminStatus := models.AdminStatusPending
	action := "ai_checked"
	if !frozen && policy.AutoApproveLowRisk && res.ReadinessStatus == models.ReadinessStatusReady && riskLevel == models.RiskLevelLow {
		adminStatus = models.AdminStatusAutoApproved
		action = "auto_approved"
	}

	// 同一事务内更新 submissions 并写入 audit_logs
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE submissions
		SET readiness_status = $2,
		    missing_items = $3,
		    ai_summary = $4,
		    recommended_next_action = $5,
		    risk_level = $6,
		    changed_files = $7,
		    admin_status = $8,
		    diff_summary = $9,
		    updated_at = NOW()
		WHERE id = $1
		  AND admin_status NOT IN ('approved', 'rejected', 'auto_approved')
	`, submissionID, res.ReadinessStatus, res.MissingItems, res.AISummary,
		res.RecommendedNextAction, riskLevel, res.ChangedFiles, adminStatus, res.DiffSummary)
	if err != nil {
		return fmt.Errorf("update submission: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// 已被人工审批终态锁定，幂等跳过后续动作
		return tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (submission_id, actor_id, action, detail)
		VALUES ($1, NULL, $2, jsonb_build_object('readiness_status', $3::text, 'risk_level', $4::text))
		`, submissionID, action, res.ReadinessStatus, riskLevel); err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if adminStatus == models.AdminStatusPending {
		tpl := "orange"
		if riskLevel == models.RiskLevelHigh || res.ReadinessStatus == models.ReadinessStatusMissingInfo {
			tpl = "red"
		}
		w.sendFeishuWithPolicy(ctx, policy, FeishuCardInput{
			Title:      "Auto-PR 待人工审批提醒",
			Template:   tpl,
			RepoName:   input.RepoName,
			BranchName: input.BranchName,
			Author:     input.ClientName,
			Reviewers:  policy.Reviewers,
			RiskLevel:  riskLevel,
			StatusText: res.ReadinessStatus,
			Summary:    res.AISummary,
			ActionText: res.RecommendedNextAction,
			AdminURL:   w.frontendURL + "/admin",
			GitHubURL:  input.PRURL,
		})
	}
	// 回写 GitHub Commit Status（决定 PR 是否放行或阻塞）
	if w.ghStatus != nil && input.Source == "github_webhook" {
		targetURL := w.frontendURL + "/submissions"
		switch {
		case adminStatus == models.AdminStatusAutoApproved:
			_ = w.ghStatus.SetCommitStatus(ctx, input.RepoName, input.CommitSHA, "success", "Auto-PR Gate: 低风险合规，已自动放行", targetURL)
			if policy.AutoMergeLowRisk && input.PRNumber > 0 {
				if mergeErr := w.ghStatus.MergePullRequest(ctx, input.RepoName, input.PRNumber, input.ProjectGoal, input.CommitSHA); mergeErr != nil {
					log.Printf("auto merge PR #%d failed: %v", input.PRNumber, mergeErr)
				} else {
					_, _ = w.db.Exec(ctx, `
						INSERT INTO audit_logs (submission_id, actor_id, action, detail)
						VALUES ($1, NULL, 'auto_merged', jsonb_build_object('pr_number', $2::int, 'sha', $3::text))
					`, submissionID, input.PRNumber, input.CommitSHA)
				}
			}
		case res.ReadinessStatus == models.ReadinessStatusMissingInfo:
			_ = w.ghStatus.SetCommitStatus(ctx, input.RepoName, input.CommitSHA, "failure", "Auto-PR Gate: 合规检查未通过，请查看缺失项", targetURL)
			if input.PRNumber > 0 && len(res.MissingItems) > 0 {
				comment := fmt.Sprintf("### ❌ Auto-PR 合规检查未通过\n\n**风险等级**：`%s`\n\n**待补充 / 不合规项**：\n- %s\n\n**AI 建议**：%s",
					riskLevel, strings.Join(res.MissingItems, "\n- "), res.RecommendedNextAction)
				_ = w.ghStatus.CreatePRComment(ctx, input.RepoName, input.PRNumber, comment)
			}
		default:
			_ = w.ghStatus.SetCommitStatus(ctx, input.RepoName, input.CommitSHA, "pending", fmt.Sprintf("Auto-PR Gate: %s风险，等待负责人审批", riskLevel), targetURL)
		}
	}
	return nil
}

func (w *JobWorker) handlePostApprovalNotify(ctx context.Context, submissionID string) error {
	var input N8NApprovalNotifyInput
	var reviewComment string
	var clientName string
	var riskLevel string
	input.SubmissionID = submissionID

	err := w.db.QueryRow(ctx, `
		SELECT repo_name, branch_name, commit_sha, pr_number, pr_url, admin_status, ai_summary, review_comment, client_name, risk_level
				FROM submissions
				WHERE id = $1
		`, submissionID).Scan(&input.RepoName, &input.BranchName, &input.CommitSHA,
		&input.PRNumber, &input.PRURL, &input.AdminStatus, &input.AISummary, &reviewComment, &clientName, &riskLevel)

	if err != nil {
		return fmt.Errorf("load submission for notify: %w", err)
	}

	// 回写 GitHub PR 最终审批状态与评论
	if w.ghStatus != nil && input.RepoName != "" && input.CommitSHA != "" {
		targetURL := w.frontendURL + "/submissions"
		if input.AdminStatus == models.AdminStatusApproved || input.AdminStatus == models.AdminStatusAutoApproved {
			_ = w.ghStatus.SetCommitStatus(ctx, input.RepoName, input.CommitSHA, "success", "Auto-PR Gate: 负责人已审批通过", targetURL)
			if input.PRNumber > 0 {
				msg := "### ✅ Auto-PR 审批已通过\n\n负责人已放行本次变更，可以合并。"
				if reviewComment != "" {
					msg += "\n\n**审批意见**：" + reviewComment
				}
				_ = w.ghStatus.CreatePRComment(ctx, input.RepoName, input.PRNumber, msg)
			}
		} else if input.AdminStatus == models.AdminStatusRejected {
			desc := "Auto-PR Gate: 负责人已打回本次变更"
			if reviewComment != "" {
				desc = "Auto-PR Gate 已打回: " + reviewComment
			}
			_ = w.ghStatus.SetCommitStatus(ctx, input.RepoName, input.CommitSHA, "failure", desc, targetURL)
			if input.PRNumber > 0 {
				msg := "### ❌ Auto-PR 审批被打回\n\n请根据意见修改并重新推送代码。"
				if reviewComment != "" {
					msg += "\n\n**打回原因**：" + reviewComment
				}
				_ = w.ghStatus.CreatePRComment(ctx, input.RepoName, input.PRNumber, msg)
			}
		}
	}

	if w.feishu != nil {
		tpl := "green"
		title := "✅ Auto-PR 审批已通过"
		statusText := "已通过"
		if input.AdminStatus == models.AdminStatusRejected {
			tpl = "red"
			title = "❌ Auto-PR 审批被打回"
			statusText = "已打回"
		}
		summary := input.AISummary
		if reviewComment != "" {
			summary = "审批意见：" + reviewComment
		}
		_ = w.feishu.SendChangeCard(ctx, FeishuCardInput{
			Title:      title,
			Template:   tpl,
			RepoName:   input.RepoName,
			BranchName: input.BranchName,
			Author:     clientName,
			RiskLevel:  riskLevel,
			StatusText: statusText,
			Summary:    summary,
			AdminURL:   w.frontendURL + "/admin",
			GitHubURL:  input.PRURL,
		})
	}

	return w.n8nService.NotifyApproval(ctx, input)
}

func (w *JobWorker) sendFeishuWithPolicy(ctx context.Context, policy *models.RepoPolicy, card FeishuCardInput) {
	if w.feishu == nil {
		return
	}
	if policy != nil && policy.NotificationChannelID != nil && *policy.NotificationChannelID != "" && w.channelRepo != nil {
		ch, err := w.channelRepo.FindByID(ctx, *policy.NotificationChannelID)
		if err == nil && ch != nil && ch.IsEnabled {
			var secret string
			if ch.SecretEnc != "" && w.crypto != nil {
				if dec, decErr := w.crypto.Decrypt(ch.SecretEnc); decErr == nil {
					secret = dec
				}
			}
			if sendErr := w.feishu.SendVerifiedCardTo(ctx, ch.WebhookURL, secret, card); sendErr != nil {
				log.Printf("send feishu to dynamic channel %s failed: %v", ch.ID, sendErr)
			}
			return
		}
	}
	_ = w.feishu.SendChangeCard(ctx, card)
}

// sweepStaleAnalyzingSubmissions 巡检长时间停留在 analyzing 状态的僵尸单，超时自动降级为高风险转人工审批。
func (w *JobWorker) sweepStaleAnalyzingSubmissions(ctx context.Context) {
	rows, err := w.db.Query(ctx, `
		UPDATE submissions
		SET readiness_status = 'missing_info',
		    risk_level = 'high',
		    admin_status = 'pending',
		    ai_summary = CASE WHEN ai_summary = '' THEN 'AI 评估超时或上游不可用，系统已自动降级为高风险并转人工审批。' ELSE ai_summary END,
		    recommended_next_action = '请负责人手动核查代码变更后审批放行',
		    updated_at = NOW()
		WHERE readiness_status = 'analyzing'
		  AND admin_status NOT IN ('approved', 'rejected', 'auto_approved')
		  AND updated_at < NOW() - INTERVAL '5 minutes'
		RETURNING id
	`)
	if err != nil {
		log.Printf("watchdog sweep error: %v", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var subID string
		if scanErr := rows.Scan(&subID); scanErr == nil {
			_, _ = w.db.Exec(ctx, `
				INSERT INTO audit_logs (submission_id, actor_id, action, detail)
				VALUES ($1, NULL, 'ai_timeout', '{"reason":"analyzing_timeout_5m"}'::jsonb)
			`, subID)
			log.Printf("watchdog downgraded stale analyzing submission %s to high/pending", subID)
		}
	}
}
