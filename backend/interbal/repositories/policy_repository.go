package repositories

import (
	"backend/interbal/models"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PolicyRepository struct {
	db *pgxpool.Pool
}

type UpsertPolicyInput struct {
	RepoName           string
	AutoApproveLowRisk bool
	AutoMergeLowRisk   bool
	RequireTests       bool
	SensitivePaths     []string
	CustomRules        string
}

func NewPolicyRepository(db *pgxpool.Pool) *PolicyRepository {
	return &PolicyRepository{db: db}
}

func (r *PolicyRepository) FindByRepoOrDefault(ctx context.Context, repoName string) (*models.RepoPolicy, error) {
	trimmed := strings.TrimSpace(repoName)
	var policy models.RepoPolicy

	err := r.db.QueryRow(ctx, `
		SELECT id, repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules, created_at, updated_at
		FROM repo_policies
		WHERE repo_name IN ($1, 'default')
		ORDER BY CASE WHEN repo_name = $1 THEN 0 ELSE 1 END
		LIMIT 1
	`, trimmed).Scan(
		&policy.ID,
		&policy.RepoName,
		&policy.AutoApproveLowRisk,
		&policy.AutoMergeLowRisk,
		&policy.RequireTests,
		&policy.SensitivePaths,
		&policy.CustomRules,
		&policy.CreatedAt,
		&policy.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &models.RepoPolicy{
				RepoName:           "default",
				AutoApproveLowRisk: true,
				RequireTests:       true,
				SensitivePaths:     []string{"migrations/", "auth/", "middleware/"},
			}, nil
		}
		return nil, fmt.Errorf("find policy failed: %w", err)
	}
	return &policy, nil
}

func (r *PolicyRepository) ListAll(ctx context.Context) ([]models.RepoPolicy, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules, created_at, updated_at
		FROM repo_policies
		ORDER BY CASE WHEN repo_name = 'default' THEN 0 ELSE 1 END, repo_name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list policies failed: %w", err)
	}
	defer rows.Close()

	policies := make([]models.RepoPolicy, 0)
	for rows.Next() {
		var p models.RepoPolicy
		if err := rows.Scan(
			&p.ID, &p.RepoName, &p.AutoApproveLowRisk, &p.AutoMergeLowRisk, &p.RequireTests,
			&p.SensitivePaths, &p.CustomRules, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan policy failed: %w", err)
		}
		policies = append(policies, p)
	}
	return policies, rows.Err()
}

func (r *PolicyRepository) Upsert(ctx context.Context, input UpsertPolicyInput) (*models.RepoPolicy, error) {
	repoName := strings.TrimSpace(input.RepoName)
	if repoName == "" {
		repoName = "default"
	}
	paths := input.SensitivePaths
	if paths == nil {
		paths = []string{}
	}

	var p models.RepoPolicy
	err := r.db.QueryRow(ctx, `
		INSERT INTO repo_policies (repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (repo_name)
		DO UPDATE SET
			auto_approve_low_risk = EXCLUDED.auto_approve_low_risk,
			auto_merge_low_risk = EXCLUDED.auto_merge_low_risk,
			require_tests = EXCLUDED.require_tests,
			sensitive_paths = EXCLUDED.sensitive_paths,
			custom_rules = EXCLUDED.custom_rules,
			updated_at = NOW()
		RETURNING id, repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules, created_at, updated_at
	`, repoName, input.AutoApproveLowRisk, input.AutoMergeLowRisk, input.RequireTests, paths, strings.TrimSpace(input.CustomRules)).Scan(
		&p.ID, &p.RepoName, &p.AutoApproveLowRisk, &p.AutoMergeLowRisk, &p.RequireTests,
		&p.SensitivePaths, &p.CustomRules, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert policy failed: %w", err)
	}
	return &p, nil
}
