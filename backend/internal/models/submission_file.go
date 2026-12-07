package models

import "time"

type SubmissionFile struct {
	ID              string    `json:"id"`
	SubmissionID    string    `json:"submission_id"`
	Path            string    `json:"path"`
	PreviousPath    string    `json:"previous_path"`
	Status          string    `json:"status"`
	Additions       int       `json:"additions"`
	Deletions       int       `json:"deletions"`
	Patch           string    `json:"patch"`
	TruncatedReason string    `json:"truncated_reason"`
	IsSensitive     bool      `json:"is_sensitive"`
	CreatedAt       time.Time `json:"created_at"`
}
