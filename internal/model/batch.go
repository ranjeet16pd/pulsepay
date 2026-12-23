package model

import "time"

type Batch struct {
	ID            string
	TenantID      string
	Filename      string
	FilePath      string
	Status        string
	RowsTotal     int
	RowsProcessed int
	RowsOK        int
	RowsError     int
	LastRowNumber int
	LockedUntil   *time.Time
	Error         *string
	CreatedAt     time.Time
	StartedAt     *time.Time
	FinishedAt    *time.Time
}

type BatchError struct {
	RowNumber int
	RawLine   string
	Reason    string
}
