package repositories

import (
	"backend/internal/models"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RepositoryRepository struct {
	db *pgxpool.Pool
}

func NewRepositoryRepository(db *pgxpool.Pool) *RepositoryRepository {
	return &RepositoryRepository{db: db}
}

func (r *RepositoryRepository) UpsertInstallation(ctx context.Context, inst models.GitHubInstallation) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO github_installations (installation_id, account_login, account_type, installed_by_user_id, suspended_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (installation_id)
		DO UPDATE SET
			account_login = EXCLUDED.account_login,
			account_type = EXCLUDED.account_type,
			suspended_at = EXCLUDED.suspended_at,
			updated_at = NOW()
	`, inst.InstallationID, strings.TrimSpace(inst.AccountLogin), defaultString(inst.AccountType, "User"), inst.InstalledByUserID, inst.SuspendedAt)
	if err != nil {
		return fmt.Errorf("upsert github installation: %w", err)
	}
	return nil
}

func (r *RepositoryRepository) MarkInstallationSuspended(ctx context.Context, installationID int64, suspended bool) error {
	var query string
	if suspended {
		query = `UPDATE github_installations SET suspended_at = NOW(), updated_at = NOW() WHERE installation_id = $1`
	} else {
		query = `UPDATE github_installations SET suspended_at = NULL, updated_at = NOW() WHERE installation_id = $1`
	}
	_, err := r.db.Exec(ctx, query, installationID)
	if err != nil {
		return fmt.Errorf("update installation suspended: %w", err)
	}
	return nil
}

func (r *RepositoryRepository) DeleteInstallation(ctx context.Context, installationID int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete installation tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE repositories SET is_active = false, installation_id = NULL, updated_at = NOW()
		WHERE installation_id = $1
	`, installationID); err != nil {
		return fmt.Errorf("deactivate installation repos: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM github_installations WHERE installation_id = $1`, installationID); err != nil {
		return fmt.Errorf("delete installation: %w", err)
	}
	return tx.Commit(ctx)
}

func (r *RepositoryRepository) UpsertRepository(ctx context.Context, repo models.Repository) (*models.Repository, error) {
	var out models.Repository
	err := r.db.QueryRow(ctx, `
		INSERT INTO repositories (github_repo_id, installation_id, full_name, webhook_secret_enc, is_active, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (github_repo_id)
		DO UPDATE SET
			installation_id = COALESCE(EXCLUDED.installation_id, repositories.installation_id),
			full_name = EXCLUDED.full_name,
			webhook_secret_enc = CASE WHEN EXCLUDED.webhook_secret_enc <> '' THEN EXCLUDED.webhook_secret_enc ELSE repositories.webhook_secret_enc END,
			is_active = EXCLUDED.is_active,
			updated_at = NOW()
		RETURNING github_repo_id, installation_id, full_name, hook_uuid::text, webhook_secret_enc, is_active, created_by_user_id, created_at, updated_at
	`, repo.GitHubRepoID, repo.InstallationID, strings.TrimSpace(repo.FullName), repo.WebhookSecretEnc, repo.IsActive, repo.CreatedByUserID).Scan(
		&out.GitHubRepoID,
		&out.InstallationID,
		&out.FullName,
		&out.HookUUID,
		&out.WebhookSecretEnc,
		&out.IsActive,
		&out.CreatedByUserID,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert repository: %w", err)
	}
	out.HasWebhookSecret = out.WebhookSecretEnc != ""
	return &out, nil
}

func (r *RepositoryRepository) DeactivateByGitHubRepoIDs(ctx context.Context, repoIDs []int64) error {
	if len(repoIDs) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		UPDATE repositories
		SET is_active = false, updated_at = NOW()
		WHERE github_repo_id = ANY($1)
	`, repoIDs)
	if err != nil {
		return fmt.Errorf("deactivate repositories: %w", err)
	}
	return nil
}

func (r *RepositoryRepository) FindByGitHubRepoID(ctx context.Context, repoID int64) (*models.Repository, error) {
	return r.findOne(ctx, `WHERE github_repo_id = $1`, repoID)
}

func (r *RepositoryRepository) FindByFullName(ctx context.Context, fullName string) (*models.Repository, error) {
	return r.findOne(ctx, `WHERE full_name = $1`, strings.TrimSpace(fullName))
}

func (r *RepositoryRepository) FindByHookUUID(ctx context.Context, hookUUID string) (*models.Repository, error) {
	return r.findOne(ctx, `WHERE hook_uuid::text = $1`, strings.TrimSpace(hookUUID))
}

func (r *RepositoryRepository) findOne(ctx context.Context, whereClause string, arg any) (*models.Repository, error) {
	var out models.Repository
	err := r.db.QueryRow(ctx, `
		SELECT github_repo_id, installation_id, full_name, hook_uuid::text, webhook_secret_enc, is_active, created_by_user_id, created_at, updated_at
		FROM repositories
		`+whereClause+`
		LIMIT 1
	`, arg).Scan(
		&out.GitHubRepoID,
		&out.InstallationID,
		&out.FullName,
		&out.HookUUID,
		&out.WebhookSecretEnc,
		&out.IsActive,
		&out.CreatedByUserID,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("find repository: %w", err)
	}
	out.HasWebhookSecret = out.WebhookSecretEnc != ""
	return &out, nil
}

func (r *RepositoryRepository) ListAll(ctx context.Context) ([]models.Repository, error) {
	rows, err := r.db.Query(ctx, `
		SELECT github_repo_id, installation_id, full_name, hook_uuid::text, webhook_secret_enc, is_active, created_by_user_id, created_at, updated_at
		FROM repositories
		ORDER BY is_active DESC, full_name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list repositories: %w", err)
	}
	defer rows.Close()

	repos := make([]models.Repository, 0)
	for rows.Next() {
		var item models.Repository
		if err := rows.Scan(
			&item.GitHubRepoID,
			&item.InstallationID,
			&item.FullName,
			&item.HookUUID,
			&item.WebhookSecretEnc,
			&item.IsActive,
			&item.CreatedByUserID,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan repository: %w", err)
		}
		item.HasWebhookSecret = item.WebhookSecretEnc != ""
		repos = append(repos, item)
	}
	return repos, rows.Err()
}

func (r *RepositoryRepository) DeleteByGitHubRepoID(ctx context.Context, repoID int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM repositories WHERE github_repo_id = $1`, repoID)
	if err != nil {
		return fmt.Errorf("delete repository: %w", err)
	}
	return nil
}

func defaultString(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return strings.TrimSpace(s)
}
