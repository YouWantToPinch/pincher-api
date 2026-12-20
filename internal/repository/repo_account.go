package repository

import (
	"context"
	"time"

	"github.com/YouWantToPinch/pincher-api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AccountRepository interface {
	GetBudgetAccount(ctx context.Context, id uuid.UUID) (database.Account, error)
	GetBudgetAccounts(ctx context.Context, budgetID uuid.UUID) ([]database.Account, error)
	GetBudgetAccountCapital(ctx context.Context, id uuid.UUID, month time.Time) (int64, error)
	CreateAccount(ctx context.Context, arg database.CreateAccountParams) (database.Account, error)
	UpdateAccount(ctx context.Context, arg database.UpdateAccountParams) (database.Account, error)
	RestoreAccount(ctx context.Context, id uuid.UUID) error
	DeleteAccountSoft(ctx context.Context, id uuid.UUID) error
	DeleteAccountHard(ctx context.Context, id uuid.UUID) error
}

type PGAccountRepository struct {
	queries *database.Queries
	Pool    *pgxpool.Pool // for running transactions
}

func NewPGAccountRepository(db *pgxpool.Pool) *PGAccountRepository {
	return &PGAccountRepository{
		queries: database.New(db),
		Pool:    db,
	}
}

func (r *PGAccountRepository) GetBudgetAccount(ctx context.Context, id uuid.UUID) (database.Account, error) {
	return r.queries.GetAccountByID(ctx, id)
}

func (r *PGAccountRepository) GetBudgetAccountCapital(ctx context.Context, id uuid.UUID, month time.Time) (int64, error) {
	return r.queries.GetBudgetAccountCapital(ctx, database.GetBudgetAccountCapitalParams{
		AccountID: id,
		MonthID:   month,
	})
}

func (r *PGAccountRepository) GetBudgetAccounts(ctx context.Context, budgetID uuid.UUID) ([]database.Account, error) {
	return r.queries.GetBudgetAccounts(ctx, budgetID)
}

func (r *PGAccountRepository) CreateAccount(ctx context.Context, arg database.CreateAccountParams) (database.Account, error) {
	return r.queries.CreateAccount(ctx, arg)
}

func (r *PGAccountRepository) UpdateAccount(ctx context.Context, arg database.UpdateAccountParams) (database.Account, error) {
	return r.queries.UpdateAccount(ctx, arg)
}

func (r *PGAccountRepository) RestoreAccount(ctx context.Context, id uuid.UUID) error {
	return r.queries.RestoreAccount(ctx, id)
}

func (r *PGAccountRepository) DeleteAccountSoft(ctx context.Context, id uuid.UUID) error {
	return r.queries.DeleteAccountSoft(ctx, id)
}

func (r *PGAccountRepository) DeleteAccountHard(ctx context.Context, id uuid.UUID) error {
	return r.queries.DeleteAccountHard(ctx, id)
}
