package repo

import (
	"context"

	"pulsepay/internal/model"
)

func (r *Repo) InsertLedger(ctx context.Context, entries []model.LedgerEntry) error {
	if len(entries) == 0 {
		return nil
	}
	accounts := make([]string, len(entries))
	refTypes := make([]string, len(entries))
	refIDs := make([]string, len(entries))
	deltas := make([]int64, len(entries))
	balances := make([]int64, len(entries))
	for i, e := range entries {
		accounts[i] = e.AccountID
		refTypes[i] = e.RefType
		refIDs[i] = e.RefID
		deltas[i] = e.Delta
		balances[i] = e.BalanceAfter
	}
	_, err := r.conn(ctx).Exec(ctx, `
		insert into ledger (account_id, ref_type, ref_id, delta, balance_after)
		select * from unnest($1::text[], $2::text[], $3::text[], $4::bigint[], $5::bigint[])`,
		accounts, refTypes, refIDs, deltas, balances)
	return err
}
