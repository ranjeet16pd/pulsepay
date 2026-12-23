package model

import "time"

type Account struct {
	ID           string
	TenantID     *string
	Kind         string
	BalanceCents int64
	UpdatedAt    time.Time
}
