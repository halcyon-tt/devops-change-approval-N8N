package services

import (
	"backend/interbal/models"
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type JobWorker struct {
	db         *pgxpool.Pool
	n8nService *N8NService
}

type queuedJob struct {
	ID           string
	SubmissionID string
	JobType      string
	Attempts     int
	MaxAttempts  int
}

func NewJobWorker(db *pgxpool.Pool, n8nService *N8NService) *JobWorker {
	return &JobWorker{db: db, n8nService: n8nService}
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

	//自动审批分流判断
	adminStatus := models.AdminStatusPending
	action := "ai_checked"
	if res.ReadinessStatus == models.ReadinessStatusReady && riskLevel == models.RiskLevelLow {
		adminStatus = models.AdminStatusAutoApproved
		action = "auto_approved"
	}

	//同一事务内更新submissions并写入audit_logs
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
		    updated_at = NOW()
		WHERE id = $1
	`, submissionID, res.ReadinessStatus, res.MissingItems, res.AISummary,
		res.RecommendedNextAction, riskLevel, res.ChangedFiles, adminStatus); err != nil {
		return fmt.Errorf("update submission: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (submission_id, actor_id, action, detail)
		VALUES ($1, NULL, $2, jsonb_build_object('readiness_status', $3::text, 'risk_level', $4::text))
		`, submissionID, action, res.ReadinessStatus, riskLevel); err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return tx.Commit(ctx)
}

func (w *JobWorker) handlePostApprovalNotify(ctx context.Context, submissionID string) error {
	var input N8NApprovalNotifyInput
	input.SubmissionID = submissionID

	err := w.db.QueryRow(ctx, `
		SELECT repo_name, branch_name, commit_sha, pr_number, pr_url, admin_status, ai_summary
				FROM submissions
				WHERE id = $1
		`, submissionID).Scan(&input.RepoName, &input.BranchName, &input.CommitSHA,
		&input.PRNumber, &input.PRURL, &input.AdminStatus, &input.AISummary)

	if err != nil {
		return fmt.Errorf("load submission for notify: %w", err)
	}
	return w.n8nService.NotifyApproval(ctx, input)
}
