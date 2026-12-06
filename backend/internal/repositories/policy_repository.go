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
	db  *pgxpool.Pool
	rdb *redis.Client
	sf  singleflight.Group
}

type UpsertPolicyInput struct {
	RepoName            string
	AutoApproveLowRisk  bool
	AutoMergeLowRisk    bool
	RequireTests        bool
	SensitivePaths      []string
	CustomRules         string
	FreezeFridayEvening bool
	FreezeUntil         *time.Time
}

func NewPolicyRepository(db *pgxpool.Pool, rdb *redis.Client) *PolicyRepository {
	return &PolicyRepository{db: db, rdb: rdb}
}

func (r *PolicyRepository) FindByRepoOrDefault(ctx context.Context, repoName string) (*models.RepoPolicy, error) {
	trimmed := strings.TrimSpace(repoName)

	cacheKey := policyCacheKey(trimmed)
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
		isFallback := false

		queryErr := r.db.QueryRow(dbCtx, `
					SELECT id, repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules, freeze_friday_evening, freeze_until, created_at, updated_at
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
			&policy.FreezeFridayEvening,
			&policy.FreezeUntil,
			&policy.CreatedAt,
			&policy.UpdatedAt)
		if queryErr != nil {
			if !errors.Is(queryErr, pgx.ErrNoRows) {
				return nil, fmt.Errorf("find policy failed: %w", queryErr)
			}

			isFallback = true
			policy = models.RepoPolicy{
				RepoName:           "default",
				AutoApproveLowRisk: true,
				RequireTests:       true,
				SensitivePaths:     []string{"migrations/", "auth/", "middlewares/"},
			}
		} else if trimmed != "" && policy.RepoName != trimmed {
			// 查到的是回退的 default 策略，用短 TTL 缓存该仓库 Key
			isFallback = true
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
		SELECT id, repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules, freeze_friday_evening, freeze_until, created_at, updated_at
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
			&p.SensitivePaths, &p.CustomRules, &p.FreezeFridayEvening, &p.FreezeUntil, &p.CreatedAt, &p.UpdatedAt,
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
		INSERT INTO repo_policies (repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules, freeze_friday_evening, freeze_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (repo_name)
		DO UPDATE SET
			auto_approve_low_risk = EXCLUDED.auto_approve_low_risk,
			auto_merge_low_risk = EXCLUDED.auto_merge_low_risk,
			require_tests = EXCLUDED.require_tests,
			sensitive_paths = EXCLUDED.sensitive_paths,
			custom_rules = EXCLUDED.custom_rules,
			freeze_friday_evening = EXCLUDED.freeze_friday_evening,
			freeze_until = EXCLUDED.freeze_until,
			updated_at = NOW()
		RETURNING id, repo_name, auto_approve_low_risk, auto_merge_low_risk, require_tests, sensitive_paths, custom_rules, freeze_friday_evening, freeze_until, created_at, updated_at
	`, repoName, input.AutoApproveLowRisk, input.AutoMergeLowRisk, input.RequireTests, paths, strings.TrimSpace(input.CustomRules), input.FreezeFridayEvening, input.FreezeUntil).Scan(
		&p.ID, &p.RepoName, &p.AutoApproveLowRisk, &p.AutoMergeLowRisk, &p.RequireTests,
		&p.SensitivePaths, &p.CustomRules, &p.FreezeFridayEvening, &p.FreezeUntil, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert policy failed: %w", err)
	}

	if r.rdb != nil {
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
		} else {
			_ = r.rdb.Del(ctx, policyCacheKey(repoName)).Err()
		}
	}
	return &p, nil
}

func policyCacheKey(repoName string) string {
	name := strings.TrimSpace(repoName)
	if name == "" {
		name = "default"
	}
	return "policy:" + name
}

func policyCacheTTL(isFallback bool) time.Duration {
	if isFallback {
		return 60*time.Second + time.Duration(rand.IntN(30))*time.Second
	}
	return 10*time.Minute + time.Duration(rand.IntN(120))*time.Second
}
