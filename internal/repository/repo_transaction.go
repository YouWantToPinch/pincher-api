package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/YouWantToPinch/pincher-api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

func (r *PGTxnRepository) LogTransaction(ctx context.Context, arg UpsertTransactionParams) (database.Transaction, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return database.Transaction{}, err
	}
	defer tx.Rollback(ctx)

	txn, err := r.upsertTransaction(&tx, ctx, nil, arg)
	if err != nil {
		return database.Transaction{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return database.Transaction{}, err
	}

	return txn, nil
}

func (r *PGTxnRepository) UpdateTransaction(ctx context.Context, id uuid.UUID, arg UpsertTransactionParams) ([]database.Transaction, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	q := r.choose(&tx)

	var txns []database.Transaction
	txn, err := r.upsertTransaction(&tx, ctx, &id, arg)
	if err != nil {
		return nil, fmt.Errorf("could not log new transfer transaction: %w", err)
	}
	txns = append(txns, txn)
	if strings.Contains(txn.TransactionType, "TRANSFER") {
		linkedTxn, err := q.GetLinkedTransaction(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("updated transaction has transfer type '%s', but no linked transaction could be found: %w", txn.TransactionType, err)
		}
		txns = append(txns, linkedTxn)
	}

	if err = r.logAccountTransfer(ctx, txns[0].ID, txns[1].ID); err != nil {
		return nil, fmt.Errorf("could not log new transfer transaction: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return txns, nil
}

func (r *PGTxnRepository) LogAccountTransferTxn(ctx context.Context, from, to UpsertTransactionParams) ([]database.Transaction, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	txns, err := r.logTransactions(&tx, ctx, []UpsertTransactionParams{from, to})
	if err != nil {
		return nil, fmt.Errorf("could not log new transfer transaction: %w", err)
	}

	if len(txns) != 2 {
		return nil, fmt.Errorf("could not log new transfer transaction; expected 2 transactions logged, got %d", len(txns))
	}
	if err = r.logAccountTransfer(ctx, txns[0].ID, txns[1].ID); err != nil {
		return nil, fmt.Errorf("could not log new transfer transaction: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return txns, nil
}

type UpsertTransactionParams struct {
	BudgetID        uuid.UUID
	LoggerID        uuid.UUID
	AccountName     string
	PayeeName       string
	TransactionType string
	TransactionDate time.Time
	Notes           string
	Cleared         bool
	Amounts         map[string]int64
}

func (r *PGTxnRepository) choose(tx *pgx.Tx) *database.Queries {
	if tx != nil {
		return r.queries.WithTx(*tx)
	}
	return r.queries
}

func (r *PGTxnRepository) upsertTransaction(tx *pgx.Tx, ctx context.Context, txnID *uuid.UUID, args UpsertTransactionParams) (database.Transaction, error) {
	q := r.choose(tx)

	accountInfo, err := q.GetBudgetAccountIDAndTypeByName(ctx, database.GetBudgetAccountIDAndTypeByNameParams{
		BudgetID:    args.BudgetID,
		AccountName: args.AccountName,
	})
	if err != nil {
		return database.Transaction{}, fmt.Errorf("could not resolve account by name '%s': %w", args.AccountName, err)
	}

	payeeID, err := q.GetBudgetPayeeIDByName(ctx, database.GetBudgetPayeeIDByNameParams{
		BudgetID:  args.BudgetID,
		PayeeName: args.PayeeName,
	})
	if err != nil {
		return database.Transaction{}, fmt.Errorf("could not resolve account by name '%s': %w", args.AccountName, err)
	}

	var txn database.Transaction
	if txnID != nil {
		if dbTxn, err := q.GetTransactionByID(ctx, *txnID); err != nil {
			txn = dbTxn
		}
	} else {
		txn, err = q.LogTransaction(ctx, database.LogTransactionParams{
			BudgetID:        args.BudgetID,
			AccountID:       accountInfo.ID,
			PayeeID:         payeeID,
			TransactionType: args.TransactionType,
			TransactionDate: args.TransactionDate,
			Notes:           args.Notes,
			Cleared:         args.Cleared,
		})
		if err != nil {
			return database.Transaction{}, err
		}
	}
	if _, err := r.upsertTransactionSplits(tx, ctx, &txn, accountInfo.AccountType, args.Amounts); err != nil {
		return database.Transaction{}, err
	}

	return txn, nil
}

func (r *PGTxnRepository) upsertTransactionSplits(tx *pgx.Tx, ctx context.Context, txn *database.Transaction, accountType string, amounts map[string]int64) ([]database.TransactionSplit, error) {
	q := r.choose(tx)

	if err := q.DeleteTransactionSplits(ctx, txn.ID); err != nil {
		return nil, fmt.Errorf("could not delete transaction splits: %w", err)
	}

	splits := make(map[string]int64, len(amounts))
	for k, v := range amounts {
		if accountType != "OFF_BUDGET" &&
			k != "TRANSFER" &&
			(k != "UNCATEGORIZED" || txn.TransactionType != "DEPOSIT") {
			continue
		}
		if catID, err := q.GetBudgetCategoryIDByName(ctx, database.GetBudgetCategoryIDByNameParams{
			BudgetID:     txn.BudgetID,
			CategoryName: k,
		}); err != nil {
			return nil, fmt.Errorf("could not resolve category by name '%s': %w", k, err)
		} else {
			splits[catID.String()] = v
		}
	}

	bytes, err := json.Marshal(splits)
	if err != nil {
		return nil, fmt.Errorf("could not log transaction splits: %w", err)
	}

	txnSplits, err := q.LogTransactionSplits(ctx, database.LogTransactionSplitsParams{
		TransactionID: txn.ID,
		Amounts:       bytes,
	})
	if err != nil {
		return nil, fmt.Errorf("could not log transaction splits: %w", err)
	}
	return txnSplits, nil
}

func (r *PGTxnRepository) logTransactions(tx *pgx.Tx, ctx context.Context, args []UpsertTransactionParams) ([]database.Transaction, error) {
	var txns []database.Transaction
	for i, a := range args {
		txn, err := r.upsertTransaction(tx, ctx, nil, a)
		if err != nil {
			return nil, fmt.Errorf("could not log new transaction %d of %d: %w", i+1, len(args), err)
		}
		txns = append(txns, txn)
	}

	return txns, nil
}

func (r *PGTxnRepository) logAccountTransfer(ctx context.Context, from, to uuid.UUID) error {
	return r.queries.LogAccountTransfer(ctx, database.LogAccountTransferParams{
		FromTransactionID: from,
		ToTransactionID:   to,
	})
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
