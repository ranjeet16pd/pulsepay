package model

import "time"

type CreateAccountRequest struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	Kind         string `json:"kind"`
	BalanceCents int64  `json:"balance_cents"`
}

type AccountResponse struct {
	ID           string    `json:"id"`
	TenantID     *string   `json:"tenant_id"`
	Kind         string    `json:"kind"`
	BalanceCents int64     `json:"balance_cents"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type TransferRequest struct {
	TenantID    string `json:"tenant_id"`
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	AmountCents int64  `json:"amount_cents"`
}

type TransferResponse struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	FromAccount string    `json:"from_account"`
	ToAccount   string    `json:"to_account"`
	AmountCents int64     `json:"amount_cents"`
	CreatedAt   time.Time `json:"created_at"`
}

type BatchResponse struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenant_id"`
	Filename      string     `json:"filename"`
	Status        string     `json:"status"`
	RowsTotal     int        `json:"rows_total"`
	RowsProcessed int        `json:"rows_processed"`
	RowsOK        int        `json:"rows_ok"`
	RowsError     int        `json:"rows_error"`
	Error         *string    `json:"error"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

type PayoutResponse struct {
	ID                 string     `json:"id"`
	TenantID           string     `json:"tenant_id"`
	BatchID            string     `json:"batch_id"`
	ExternalRef        string     `json:"external_ref"`
	RecipientAccountID string     `json:"recipient_account_id"`
	AmountCents        int64      `json:"amount_cents"`
	UpdatedAtSrc       time.Time  `json:"updated_at_src"`
	State              string     `json:"state"`
	Version            int        `json:"version"`
	FeeCents           int64      `json:"fee_cents"`
	ErrorCode          *string    `json:"error_code"`
	CreatedAt          time.Time  `json:"created_at"`
	SettledAt          *time.Time `json:"settled_at"`
}

type PayoutsResponse struct {
	Items      []PayoutResponse `json:"items"`
	NextCursor string           `json:"next_cursor"`
}

type WebhookConfigResponse struct {
	WebhookURL string `json:"webhook_url"`
	MockMode   string `json:"mock_mode"`
}

type UpdateWebhookConfigRequest struct {
	WebhookURL string `json:"webhook_url"`
	MockMode   string `json:"mock_mode"`
}

type WebhookEventResponse struct {
	ID            int64      `json:"id"`
	TenantID      string     `json:"tenant_id"`
	PayoutID      string     `json:"payout_id"`
	Event         string     `json:"event"`
	StateVersion  int        `json:"state_version"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	LastStatus    *int       `json:"last_status"`
	LastError     *string    `json:"last_error"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	CreatedAt     time.Time  `json:"created_at"`
	DeliveredAt   *time.Time `json:"delivered_at"`
	LatencyMs     *int64     `json:"latency_ms"`
}

type WebhookEventsResponse struct {
	Events []WebhookEventResponse `json:"events"`
}

type RecipientTotalResponse struct {
	RecipientAccountID string `json:"recipient_account_id"`
	PayoutCount        int64  `json:"payout_count"`
	VolumeCents        int64  `json:"volume_cents"`
}

type AnalyticsResponse struct {
	VolumeCents   int64                    `json:"volume_cents"`
	PayoutCount   int64                    `json:"payout_count"`
	FailureRate   float64                  `json:"failure_rate"`
	TopRecipients []RecipientTotalResponse `json:"top_recipients"`
}

type SystemBalanceResponse struct {
	BalanceCents int64 `json:"balance_cents"`
}

type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}
