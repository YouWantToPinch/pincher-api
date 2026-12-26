package repository

import (
	"context"

	"github.com/YouWantToPinch/pincher-api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGTxnRepository struct {
	queries *database.Queries
	Pool    *pgxpool.Pool // for running transactions
}

func NewPGTxnRepository(db *pgxpool.Pool) *PGTxnRepository {
	return &PGTxnRepository{
		queries: database.New(db),
		Pool:    db,
	}
}

func (r *PGTxnRepository) GetTransactionByID(ctx context.Context, id uuid.UUID) (database.Transaction, error) {
	return r.queries.GetTransactionByID(ctx, id)
}

func (r *PGTxnRepository) GetTransactionDetailsByID(ctx context.Context, id uuid.UUID) (database.TransactionDetail, error) {
	return r.queries.GetTransactionDetailsByID(ctx, id)
}

func (r *PGTxnRepository) GetTransactions(ctx context.Context, arg database.GetTransactionsParams) ([]database.Transaction, error) {
	return r.queries.GetTransactions(ctx, arg)
}

func (r *PGTxnRepository) GetTransactionDetails(ctx context.Context, arg database.GetTransactionDetailsParams) ([]database.TransactionDetail, error) {
	return r.queries.GetTransactionDetails(ctx, arg)
}

func (r *PGTxnRepository) GetTransactionSplits(ctx context.Context, id uuid.UUID) ([]database.TransactionSplit, error) {
	return r.queries.GetSplitsByTransactionID(ctx, id)
}

func (r *PGTxnRepository) GetLinkedTransaction(ctx context.Context, id uuid.UUID) (database.Transaction, error) {
	return r.queries.GetLinkedTransaction(ctx, id)
}

func (r *PGTxnRepository) LogTransferTransaction(ctx context.Context, id uuid.UUID) (database.Transaction, error) {
	return r.queries.GetLinkedTransaction(ctx, id)
}

func (r *PGTxnRepository) logTransactions(ctx context.Context, args []database.LogTransactionParams) ([]database.Transaction, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var txns []database.Transaction
	for _, a := range args {
		txn, err := r.queries.LogTransaction(ctx, a)
		if err != nil {
			return nil, err
		}
		txns = append(txns, txn)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return txns, nil
}

func (r *PGTxnRepository) logTransactionSplits(ctx context.Context, data []byte) ([]database.Transaction, error) {
	return nil, nil
}

func (r *PGTxnRepository) DeleteTransactions(ctx context.Context, ids []uuid.UUID) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := r.queries.WithTx(tx)

	for _, id := range ids {
		if err = q.DeleteTransaction(ctx, id); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return nil
}
