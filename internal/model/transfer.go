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

type IdempotencyRecord struct {
	RequestHash    string
	Status         string
	ResponseStatus *int
	ResponseBody   []byte
	LockedUntil    time.Time
	CreatedAt      time.Time
}
