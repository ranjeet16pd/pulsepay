package model

import "time"

type Transfer struct {
	ID          string
	TenantID    string
	FromAccount string
	ToAccount   string
	AmountCents int64
	CreatedAt   time.Time
}
