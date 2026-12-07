package repositories

import (
	"backend/internal/models"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

type PolicyRepository struct {
	db    *pgxpool.Pool
	rdb   *redis.Client
	audit *ConfigAuditRepository
	sf    singleflight.Group
}

type UpsertPolicyInput struct {
	RepoName              string
	GitHubRepoID          *int64
	NotificationChannelID *string
	Reviewers             []string
	AutoApproveLowRisk    bool
	AutoMergeLowRisk      bool
	RequireTests          bool
	SensitivePaths        []string
	CustomRules           string
	FreezeFridayEvening   bool
	FreezeUntil           *time.Time
	ActorID               *string
}

func NewPolicyRepository(db *pgxpool.Pool, rdb *redis.Client) *PolicyRepository {
	return &PolicyRepository{
		db:    db,
		rdb:   rdb,
		audit: NewConfigAuditRepository(db),
	}
}

func (r *PolicyRepository) FindByRepoOrDefault(ctx context.Context, repoName string) (*models.RepoPolicy, error) {
	return r.FindByRepoIDOrNameOrDefault(ctx, nil, repoName)
}

func (r *PolicyRepository) FindByRepoIDOrNameOrDefault(ctx context.Context, githubRepoID *int64, repoName string) (*models.RepoPolicy, error) {
	trimmed := strings.TrimSpace(repoName)
	var repoIDVal int64
	if githubRepoID != nil {
		repoIDVal = *githubRepoID
	}

	cacheKey := policyCacheKey(repoIDVal, trimmed)
	if r.rdb != nil {
		if cached, err := r.rdb.Get(ctx, cacheKey).Bytes(); err == nil {
			var p models.RepoPolicy
			if json.Unmarshal(cached, &p) == nil {
				return &p, nil
			}
		}
	}

	v, err, _ := r.sf.Do(cacheKey, func() (any, error) {
		dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()

		var policy models.RepoPolicy
		var reviewersBytes []byte
		isFallback := false

		queryErr := r.db.QueryRow(dbCtx, `
			SELECT id, repo_name, github_repo_id, notification_channel_id::text, reviewers,
			       auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths,
			       custom_rules, freeze_friday_evening, freeze_until, created_at, updated_at
			FROM repo_policies
			WHERE ($1 > 0 AND github_repo_id = $1)
			   OR repo_name IN ($2, 'default')
			ORDER BY
				CASE
					WHEN $1 > 0 AND github_repo_id = $1 THEN 0
					WHEN repo_name = $2 THEN 1
					ELSE 2
				END
			LIMIT 1
		`, repoIDVal, trimmed).Scan(
			&policy.ID,
			&policy.RepoName,
			&policy.GitHubRepoID,
			&policy.NotificationChannelID,
			&reviewersBytes,
			&policy.AutoApproveLowRisk,
			&policy.AutoMergeLowRisk,
			&policy.RequireTests,
			&policy.SensitivePaths,
			&policy.CustomRules,
			&policy.FreezeFridayEvening,
			&policy.FreezeUntil,
			&policy.CreatedAt,
			&policy.UpdatedAt,
		)
		if queryErr != nil {
			if !errors.Is(queryErr, pgx.ErrNoRows) {
				return nil, fmt.Errorf("find policy failed: %w", queryErr)
			}

			isFallback = true
			policy = models.RepoPolicy{
				RepoName:           "default",
				Reviewers:          []string{},
				AutoApproveLowRisk: true,
				RequireTests:       true,
				SensitivePaths:     []string{"migrations/", "auth/", "middlewares/"},
			}
		} else {
			_ = json.Unmarshal(reviewersBytes, &policy.Reviewers)
			if policy.Reviewers == nil {
				policy.Reviewers = []string{}
			}
			matchedExact := (repoIDVal > 0 && policy.GitHubRepoID != nil && *policy.GitHubRepoID == repoIDVal) ||
				(trimmed != "" && policy.RepoName == trimmed)
			if !matchedExact {
				isFallback = true
			}
		}

		if r.rdb != nil {
			if raw, marshalErr := json.Marshal(&policy); marshalErr == nil {
				_ = r.rdb.Set(dbCtx, cacheKey, raw, policyCacheTTL(isFallback)).Err()
			}
		}
		return &policy, nil
	})
	if err != nil {
		return nil, err
	}

	return v.(*models.RepoPolicy), nil
}

func (r *PolicyRepository) ListAll(ctx context.Context) ([]models.RepoPolicy, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, repo_name, github_repo_id, notification_channel_id::text, reviewers,
		       auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths,
		       custom_rules, freeze_friday_evening, freeze_until, created_at, updated_at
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
		var reviewersBytes []byte
		if err := rows.Scan(
			&p.ID, &p.RepoName, &p.GitHubRepoID, &p.NotificationChannelID, &reviewersBytes,
			&p.AutoApproveLowRisk, &p.AutoMergeLowRisk, &p.RequireTests,
			&p.SensitivePaths, &p.CustomRules, &p.FreezeFridayEvening, &p.FreezeUntil, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan policy failed: %w", err)
		}
		_ = json.Unmarshal(reviewersBytes, &p.Reviewers)
		if p.Reviewers == nil {
			p.Reviewers = []string{}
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
	reviewers := input.Reviewers
	if reviewers == nil {
		reviewers = []string{}
	}
	reviewersJSON, err := json.Marshal(reviewers)
	if err != nil {
		reviewersJSON = []byte("[]")
	}

	var channelID *string
	if input.NotificationChannelID != nil && strings.TrimSpace(*input.NotificationChannelID) != "" {
		trimmed := strings.TrimSpace(*input.NotificationChannelID)
		channelID = &trimmed
	}

	// 查询变更前快照用于不可变审计日志
	oldPolicy, _ := r.findExactByRepoName(ctx, repoName)

	var p models.RepoPolicy
	var outReviewersBytes []byte
	err = r.db.QueryRow(ctx, `
		INSERT INTO repo_policies (
			repo_name, github_repo_id, notification_channel_id, reviewers,
			auto_approve_low_risk, auto_merge_low_risk, require_tests,
			sensitive_paths, custom_rules, freeze_friday_evening, freeze_until
		)
		VALUES ($1, $2, $3::uuid, $4::jsonb, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (repo_name)
		DO UPDATE SET
			github_repo_id = COALESCE(EXCLUDED.github_repo_id, repo_policies.github_repo_id),
			notification_channel_id = EXCLUDED.notification_channel_id,
			reviewers = EXCLUDED.reviewers,
			auto_approve_low_risk = EXCLUDED.auto_approve_low_risk,
			auto_merge_low_risk = EXCLUDED.auto_merge_low_risk,
			require_tests = EXCLUDED.require_tests,
			sensitive_paths = EXCLUDED.sensitive_paths,
			custom_rules = EXCLUDED.custom_rules,
			freeze_friday_evening = EXCLUDED.freeze_friday_evening,
			freeze_until = EXCLUDED.freeze_until,
			updated_at = NOW()
		RETURNING id, repo_name, github_repo_id, notification_channel_id::text, reviewers,
		          auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths,
		          custom_rules, freeze_friday_evening, freeze_until, created_at, updated_at
	`, repoName, input.GitHubRepoID, channelID, string(reviewersJSON),
		input.AutoApproveLowRisk, input.AutoMergeLowRisk, input.RequireTests,
		paths, strings.TrimSpace(input.CustomRules), input.FreezeFridayEvening, input.FreezeUntil,
	).Scan(
		&p.ID, &p.RepoName, &p.GitHubRepoID, &p.NotificationChannelID, &outReviewersBytes,
		&p.AutoApproveLowRisk, &p.AutoMergeLowRisk, &p.RequireTests,
		&p.SensitivePaths, &p.CustomRules, &p.FreezeFridayEvening, &p.FreezeUntil, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert policy failed: %w", err)
	}
	_ = json.Unmarshal(outReviewersBytes, &p.Reviewers)
	if p.Reviewers == nil {
		p.Reviewers = []string{}
	}

	action := "created"
	if oldPolicy != nil {
		action = "updated"
	}
	_ = r.audit.Record(ctx, input.ActorID, "repo_policy", p.RepoName, action, oldPolicy, &p)

	if r.rdb != nil {
		r.invalidatePolicyCache(ctx, repoName)
	}
	return &p, nil
}

func (r *PolicyRepository) findExactByRepoName(ctx context.Context, repoName string) (*models.RepoPolicy, error) {
	var p models.RepoPolicy
	var reviewersBytes []byte
	err := r.db.QueryRow(ctx, `
		SELECT id, repo_name, github_repo_id, notification_channel_id::text, reviewers,
		       auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths,
		       custom_rules, freeze_friday_evening, freeze_until, created_at, updated_at
		FROM repo_policies
		WHERE repo_name = $1
		LIMIT 1
	`, repoName).Scan(
		&p.ID, &p.RepoName, &p.GitHubRepoID, &p.NotificationChannelID, &reviewersBytes,
		&p.AutoApproveLowRisk, &p.AutoMergeLowRisk, &p.RequireTests,
		&p.SensitivePaths, &p.CustomRules, &p.FreezeFridayEvening, &p.FreezeUntil, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(reviewersBytes, &p.Reviewers)
	return &p, nil
}

func (r *PolicyRepository) invalidatePolicyCache(ctx context.Context, repoName string) {
	if repoName == "default" {
		var cursor uint64
		for {
			keys, nextCursor, scanErr := r.rdb.Scan(ctx, cursor, "policy:*", 100).Result()
			if scanErr != nil {
				break
			}
			if len(keys) > 0 {
				_ = r.rdb.Del(ctx, keys...).Err()
			}
			if nextCursor == 0 {
				break
			}
			cursor = nextCursor
		}
		return
	}
	var cursor uint64
	for {
		keys, nextCursor, scanErr := r.rdb.Scan(ctx, cursor, "policy:*:"+repoName, 100).Result()
		if scanErr != nil {
			break
		}
		if len(keys) > 0 {
			_ = r.rdb.Del(ctx, keys...).Err()
		}
		if nextCursor == 0 {
			break
		}
		cursor = nextCursor
	}
}

func policyCacheKey(repoID int64, repoName string) string {
	name := strings.TrimSpace(repoName)
	if name == "" {
		name = "default"
	}
	return fmt.Sprintf("policy:%d:%s", repoID, name)
}

func policyCacheTTL(isFallback bool) time.Duration {
	if isFallback {
		return 60*time.Second + time.Duration(rand.IntN(30))*time.Second
	}
	return 10*time.Minute + time.Duration(rand.IntN(120))*time.Second
}
