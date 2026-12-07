package repositories

import (
	"backend/internal/models"
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type SubmissionFileRepository struct {
	db *pgxpool.Pool
}

func NewSubmissionFileRepository(db *pgxpool.Pool) *SubmissionFileRepository {
	return &SubmissionFileRepository{db: db}
}

func (r *SubmissionFileRepository) ReplaceForSubmission(ctx context.Context, submissionID string, files []models.SubmissionFile) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin replace submission files tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM submission_files WHERE submission_id = $1`, submissionID); err != nil {
		return fmt.Errorf("clear old submission files: %w", err)
	}

	for _, f := range files {
		status := f.Status
		if status == "" {
			status = "modified"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO submission_files (
				submission_id, path, previous_path, status, additions, deletions, patch, truncated_reason, is_sensitive
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, submissionID, f.Path, f.PreviousPath, status, f.Additions, f.Deletions, f.Patch, f.TruncatedReason, f.IsSensitive); err != nil {
			return fmt.Errorf("insert submission file %s: %w", f.Path, err)
		}
	}

	return tx.Commit(ctx)
}

func (r *SubmissionFileRepository) ListBySubmissionID(ctx context.Context, submissionID string) ([]models.SubmissionFile, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, submission_id, path, previous_path, status, additions, deletions, patch, truncated_reason, is_sensitive, created_at
		FROM submission_files
		WHERE submission_id = $1
		ORDER BY is_sensitive DESC, path ASC
	`, submissionID)
	if err != nil {
		return nil, fmt.Errorf("list submission files: %w", err)
	}
	defer rows.Close()

	out := make([]models.SubmissionFile, 0)
	for rows.Next() {
		var f models.SubmissionFile
		if err := rows.Scan(
			&f.ID, &f.SubmissionID, &f.Path, &f.PreviousPath, &f.Status,
			&f.Additions, &f.Deletions, &f.Patch, &f.TruncatedReason, &f.IsSensitive, &f.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan submission file: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
