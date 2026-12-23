package model

import "time"

type LedgerEntry struct {
	ID           int64
	AccountID    string
	RefType      string
	RefID        string
	Delta        int64
	BalanceAfter int64
	CreatedAt    time.Time
}
