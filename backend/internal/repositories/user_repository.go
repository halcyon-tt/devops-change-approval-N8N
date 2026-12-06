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

type UserRepository struct {
	db *pgxpool.Pool
}

type UpsertUserInput struct {
	Email          string
	Name           string
	AvatarURL      string
	GitHubID       int64
	GitHubUsername string
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) UpsertByEmail(ctx context.Context, input UpsertUserInput) (*models.User, error) {

	var user models.User

	email := strings.TrimSpace(strings.ToLower(input.Email))
	name := strings.TrimSpace(input.Name)
	avatarURL := strings.TrimSpace(input.AvatarURL)
	ghUsername := strings.TrimSpace(input.GitHubUsername)

	if input.GitHubID > 0 {
		err := r.db.QueryRow(ctx, `
			UPDATE users
						SET email = $1,
						    name = $2,
						    avatar_url = $3,
						    github_username = $4
						WHERE github_id = $5
						RETURNING id, email, COALESCE(name, ''), COALESCE(avatar_url, ''), role, created_at
			`, email, name, avatarURL, ghUsername, input.GitHubID).Scan(&user.ID, &user.Email, &user.Name, &user.AvatarURL, &user.Role, &user.CreateAt)
		if err == nil {
			return &user, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("update user by github_id failed: %w", err)
		}
	}

	err := r.db.QueryRow(ctx, `
		INSERT INTO users (email, name, avatar_url, github_id, github_username, role)
		VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, ''), 'user')
		ON CONFLICT (email)
		DO UPDATE SET
			name = EXCLUDED.name,
			avatar_url = EXCLUDED.avatar_url,
			github_id = COALESCE(users.github_id, EXCLUDED.github_id),
			github_username = COALESCE(NULLIF(EXCLUDED.github_username, ''), users.github_username)
		RETURNING id, email, COALESCE(name, ''), COALESCE(avatar_url, ''), role, created_at
		`,
		email, name, avatarURL, input.GitHubID, ghUsername,
	).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.AvatarURL,
		&user.Role,
		&user.CreateAt,
	)

	if err != nil {
		return nil, fmt.Errorf("upsert user by email failed:%w", err)
	}
	return &user, nil
}

func (r *UserRepository) FindByID(ctx context.Context, userID string) (*models.User, error) {
	var user models.User

	err := r.db.QueryRow(ctx, `
		SELECT id, email, COALESCE(name, ''), COALESCE(avatar_url, ''),role,created_at
				FROM users
				WHERE id = $1
		`, strings.TrimSpace(userID)).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.AvatarURL,
		&user.Role,
		&user.CreateAt,
	)
	if err != nil {
		return nil, fmt.Errorf("find user by id failed:%w", err)
	}
	return &user, nil
}

func (r *UserRepository) FindOrCreateByGitHub(ctx context.Context, githubID int64, username string) (*models.User, error) {
	var user models.User
	placeholderEmail := fmt.Sprintf("%d+%s@users.noreply.github.com", githubID, strings.ToLower(username))

	err := r.db.QueryRow(ctx, `
		INSERT INTO users (email, name, github_id, github_username, role)
        VALUES ($1, $2, $3, $4, 'user')
        ON CONFLICT (github_id) DO UPDATE SET
            github_username = EXCLUDED.github_username
        RETURNING id, email, COALESCE(name, ''), COALESCE(avatar_url, ''), role, created_at
		`, placeholderEmail, username, githubID, username).Scan(&user.ID, &user.Email, &user.Name, &user.AvatarURL, &user.Role, &user.CreateAt)
	if err != nil {
		return nil, fmt.Errorf("find or create github user:%w", err)
	}
	return &user, nil
}
