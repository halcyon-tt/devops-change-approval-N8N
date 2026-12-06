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
) *JobWorker {
	return &JobWorker{
		db:          db,
		n8nService:  n8nService,
		policyRepo:  policyRepo,
		ghStatus:    ghStatus,
		frontendURL: strings.TrimRight(frontendURL, "/"),
		feishu:      feishu,
	}
}

func (w *JobWorker) Start(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("job worker stopped")
			return
		case <-ticker.C:
			w.processBatch(ctx)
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
	err := w.db.QueryRow(ctx, `
		SELECT
					client_name, client_email, service_package, project_goal,
					desired_timeline, assets_provided, source, repo_name,
					branch_name, commit_sha, pr_number, pr_url
				FROM submissions
				WHERE id = $1
		`, submissionID).Scan(
		&input.ClientName, &input.ClientEmail, &input.ServicePackage, &input.ProjectGoal,
		&input.DesiredTimeline, &input.AssetsProvided, &input.Source, &input.RepoName,
		&input.BranchName, &input.CommitSHA, &input.PRNumber, &input.PRURL,
	)
	if err != nil {
		return fmt.Errorf("load submission %s: %w", submissionID, err)
	}

	policy, err := w.policyRepo.FindByRepoOrDefault(ctx, input.RepoName)
	if err != nil {
		return fmt.Errorf("load repo policy: %w", err)
	}
	input.Policy = policy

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

	if _, err := tx.Exec(ctx, `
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
	`, submissionID, res.ReadinessStatus, res.MissingItems, res.AISummary,
		res.RecommendedNextAction, riskLevel, res.ChangedFiles, adminStatus, res.DiffSummary); err != nil {
		return fmt.Errorf("update submission: %w", err)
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
		if w.feishu != nil && adminStatus == models.AdminStatusPending {
			tpl := "orange"
			if riskLevel == models.RiskLevelHigh || res.ReadinessStatus == models.ReadinessStatusMissingInfo {
				tpl = "red"
			}
			_ = w.feishu.SendChangeCard(ctx, FeishuCardInput{
				Title:      "Auto-PR 待人工审批提醒",
				Template:   tpl,
				RepoName:   input.RepoName,
				BranchName: input.BranchName,
				Author:     input.ClientName,
				RiskLevel:  riskLevel,
				StatusText: res.ReadinessStatus,
				Summary:    res.AISummary,
				ActionText: res.RecommendedNextAction,
				AdminURL:   w.frontendURL + "/admin",
				GitHubURL:  input.PRURL,
			})
		}
	}
	// 回写 GitHub Commit Status（决定 PR 是否放行或阻塞）
	if w.ghStatus != nil && input.Source == "github_webhook" {
		targetURL := w.frontendURL + "/submissions"
		switch {
		case adminStatus == models.AdminStatusAutoApproved:
			_ = w.ghStatus.SetCommitStatus(ctx, input.RepoName, input.CommitSHA, "success", "Auto-PR Gate: 低风险合规，已自动放行", targetURL)
			if policy.AutoMergeLowRisk && input.PRNumber > 0 {
				if mergeErr := w.ghStatus.MergePullRequest(ctx, input.RepoName, input.PRNumber, input.ProjectGoal); mergeErr != nil {
					log.Printf("auto merge PR #%d failed: %v", input.PRNumber, mergeErr)
				} else {
					_, _ = w.db.Exec(ctx, `
						INSERT INTO audit_logs (submission_id, actor_id, action, detail)
						VALUES ($1, NULL, 'auto_merged', jsonb_build_object('pr_number', $2::int))
					`, submissionID, input.PRNumber)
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
