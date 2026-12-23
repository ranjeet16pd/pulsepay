package model

import "time"

type Payout struct {
	ID                 string
	TenantID           string
	BatchID            string
	ExternalRef        string
	RecipientAccountID string
	AmountCents        int64
	UpdatedAtSrc       time.Time
	State              string
	Version            int
	FeeCents           int64
	ErrorCode          *string
	CreatedAt          time.Time
	SettledAt          *time.Time
}

type RecipientTotal struct {
	RecipientAccountID string
	PayoutCount        int64
	VolumeCents        int64
}

type Analytics struct {
	VolumeCents   int64
	PayoutCount   int64
	FailedCount   int64
	FailureRate   float64
	TopRecipients []RecipientTotal
}
