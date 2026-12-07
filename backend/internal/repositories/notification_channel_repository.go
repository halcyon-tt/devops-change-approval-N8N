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

type NotificationChannelRepository struct {
	db *pgxpool.Pool
}

func NewNotificationChannelRepository(db *pgxpool.Pool) *NotificationChannelRepository {
	return &NotificationChannelRepository{db: db}
}

func (r *NotificationChannelRepository) ListAll(ctx context.Context) ([]models.NotificationChannel, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, name, channel_type, webhook_url, secret_enc, key_version, is_enabled, created_by_user_id, created_at, updated_at
		FROM notification_channels
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list notification channels: %w", err)
	}
	defer rows.Close()

	channels := make([]models.NotificationChannel, 0)
	for rows.Next() {
		var ch models.NotificationChannel
		if err := rows.Scan(
			&ch.ID, &ch.Name, &ch.ChannelType, &ch.WebhookURL, &ch.SecretEnc,
			&ch.KeyVersion, &ch.IsEnabled, &ch.CreatedByUserID, &ch.CreatedAt, &ch.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan notification channel: %w", err)
		}
		ch.HasSecret = ch.SecretEnc != ""
		channels = append(channels, ch)
	}
	return channels, rows.Err()
}

func (r *NotificationChannelRepository) FindByID(ctx context.Context, id string) (*models.NotificationChannel, error) {
	var ch models.NotificationChannel
	err := r.db.QueryRow(ctx, `
		SELECT id, name, channel_type, webhook_url, secret_enc, key_version, is_enabled, created_by_user_id, created_at, updated_at
		FROM notification_channels
		WHERE id = $1
	`, strings.TrimSpace(id)).Scan(
		&ch.ID, &ch.Name, &ch.ChannelType, &ch.WebhookURL, &ch.SecretEnc,
		&ch.KeyVersion, &ch.IsEnabled, &ch.CreatedByUserID, &ch.CreatedAt, &ch.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("find notification channel: %w", err)
	}
	ch.HasSecret = ch.SecretEnc != ""
	return &ch, nil
}

func (r *NotificationChannelRepository) Create(ctx context.Context, ch models.NotificationChannel) (*models.NotificationChannel, error) {
	var out models.NotificationChannel
	keyVer := ch.KeyVersion
	if keyVer <= 0 {
		keyVer = 1
	}
	err := r.db.QueryRow(ctx, `
		INSERT INTO notification_channels (name, channel_type, webhook_url, secret_enc, key_version, is_enabled, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, name, channel_type, webhook_url, secret_enc, key_version, is_enabled, created_by_user_id, created_at, updated_at
	`, strings.TrimSpace(ch.Name), defaultString(ch.ChannelType, "feishu"), strings.TrimSpace(ch.WebhookURL), ch.SecretEnc, keyVer, ch.IsEnabled, ch.CreatedByUserID).Scan(
		&out.ID, &out.Name, &out.ChannelType, &out.WebhookURL, &out.SecretEnc,
		&out.KeyVersion, &out.IsEnabled, &out.CreatedByUserID, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create notification channel: %w", err)
	}
	out.HasSecret = out.SecretEnc != ""
	return &out, nil
}

// Update 更新通知渠道；仅当 updateSecret == true 时才覆写 secret_enc，避免前端留空误覆盖原密钥。
func (r *NotificationChannelRepository) Update(ctx context.Context, ch models.NotificationChannel, updateSecret bool) (*models.NotificationChannel, error) {
	var out models.NotificationChannel
	err := r.db.QueryRow(ctx, `
		UPDATE notification_channels
		SET name = $2,
			channel_type = $3,
			webhook_url = $4,
			secret_enc = CASE WHEN $5 THEN $6 ELSE secret_enc END,
			is_enabled = $7,
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, channel_type, webhook_url, secret_enc, key_version, is_enabled, created_by_user_id, created_at, updated_at
	`, ch.ID, strings.TrimSpace(ch.Name), defaultString(ch.ChannelType, "feishu"), strings.TrimSpace(ch.WebhookURL), updateSecret, ch.SecretEnc, ch.IsEnabled).Scan(
		&out.ID, &out.Name, &out.ChannelType, &out.WebhookURL, &out.SecretEnc,
		&out.KeyVersion, &out.IsEnabled, &out.CreatedByUserID, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update notification channel: %w", err)
	}
	out.HasSecret = out.SecretEnc != ""
	return &out, nil
}

func (r *NotificationChannelRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM notification_channels WHERE id = $1`, strings.TrimSpace(id))
	if err != nil {
		return fmt.Errorf("delete notification channel: %w", err)
	}
	return nil
}
