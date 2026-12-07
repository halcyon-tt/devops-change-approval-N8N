package repositories

import (
	"backend/internal/models"
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ConfigAuditRepository struct {
	db *pgxpool.Pool
}

func NewConfigAuditRepository(db *pgxpool.Pool) *ConfigAuditRepository {
	return &ConfigAuditRepository{db: db}
}

func (r *ConfigAuditRepository) Record(ctx context.Context, actorID *string, entityType, entityID, action string, oldVal, newVal any) error {
	if r == nil || r.db == nil {
		return nil
	}
	oldJSON, err := json.Marshal(defaultMapIfNil(oldVal))
	if err != nil {
		oldJSON = []byte("{}")
	}
	newJSON, err := json.Marshal(defaultMapIfNil(newVal))
	if err != nil {
		newJSON = []byte("{}")
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO config_audit_logs (actor_id, entity_type, entity_id, action, old_value, new_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb)
	`, actorID, entityType, entityID, action, string(oldJSON), string(newJSON))
	if err != nil {
		return fmt.Errorf("insert config audit log: %w", err)
	}
	return nil
}

func (r *ConfigAuditRepository) ListRecent(ctx context.Context, limit int) ([]models.ConfigAuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, actor_id, entity_type, entity_id, action, old_value, new_value, created_at
		FROM config_audit_logs
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list config audit logs: %w", err)
	}
	defer rows.Close()

	logs := make([]models.ConfigAuditLog, 0)
	for rows.Next() {
		var item models.ConfigAuditLog
		var oldBytes, newBytes []byte
		if err := rows.Scan(
			&item.ID, &item.ActorID, &item.EntityType, &item.EntityID,
			&item.Action, &oldBytes, &newBytes, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan config audit log: %w", err)
		}
		_ = json.Unmarshal(oldBytes, &item.OldValue)
		_ = json.Unmarshal(newBytes, &item.NewValue)
		logs = append(logs, item)
	}
	return logs, rows.Err()
}

func defaultMapIfNil(v any) any {
	if v == nil {
		return map[string]any{}
	}
	return v
}
