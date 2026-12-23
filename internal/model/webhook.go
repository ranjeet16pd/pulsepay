package model

import "time"

type Tenant struct {
	ID            string
	Name          string
	WebhookURL    string
	WebhookSecret string
	MockMode      string
	CreatedAt     time.Time
}

type WebhookEvent struct {
	ID            int64
	TenantID      string
	PayoutID      string
	Event         string
	StateVersion  int
	Payload       []byte
	Status        string
	Attempts      int
	NextAttemptAt time.Time
	LockedUntil   *time.Time
	LastStatus    *int
	LastError     *string
	CreatedAt     time.Time
	DeliveredAt   *time.Time
}
