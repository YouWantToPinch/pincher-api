package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/YouWantToPinch/pincher-api/internal/database"
	"github.com/YouWantToPinch/pincher-api/internal/models"
	"github.com/YouWantToPinch/pincher-api/internal/repository"
	"github.com/google/uuid"
)

type Account = models.Account

type AccountService interface {
	GetAccount(ctx context.Context, id uuid.UUID) (Account, error)
	GetAccountCapital(ctx context.Context, id uuid.UUID, monthID time.Time) (int64, error)
	GetAccounts(ctx context.Context) ([]Account, error)
	CreateAccount(ctx context.Context, accountType, name, notes string) (Account, error)
	UpdateAccount(ctx context.Context, name, notes string, id uuid.UUID) error
	DeleteAccount(ctx context.Context, id uuid.UUID, deleteHard bool) error
	RestoreAccount(ctx context.Context, id uuid.UUID) error
}

var (
	ErrAccountInvalidInputType         = errors.New("invalid accont type")
	ErrAccountInvalidInputName         = errors.New("account name not provided")
	ErrAccountInvalidInputID           = errors.New("account ID not provided")
	ErrAccountForbidden                = errors.New("forbidden")
	ErrAccountNotFound                 = errors.New("could not find account")
	ErrAccountsNotFound                = errors.New("could not find accounts")
	ErrAccountInternalCreate           = errors.New("could not create new account")
	ErrAccountInternalUpdate           = errors.New("could not update account")
	ErrAccountInternalDelete           = errors.New("could not delete account")
	ErrAccountInternalRestore          = errors.New("could not restore account")
	ErrAccountInternalGetCapital       = errors.New("could not calculate budget account capital")
	ErrAccountInvalidDeleteRequestSoft = errors.New("account already soft-deleted")
	ErrAccountInvalidDeleteRequestHard = errors.New("account cannot be hard-deleted (soft required first)")
	ErrAccountInvalidRestoreRequest    = errors.New("account already active (not deleted)")
	ErrAccountInvalidReplacementName   = errors.New("replacement account name not provided")
)

type AccountAPIService struct {
	repo repository.AccountRepository
}

func NewAccountService(repo repository.AccountRepository) *AccountAPIService {
	return &AccountAPIService{repo: repo}
}

type AccountType string

const (
	AccountTypeOnBudget  AccountType = "ON_BUDGET"
	AccountTypeOffBudget AccountType = "OFF_BUDGET"
	AccountTypeInvalid   AccountType = "INVALID"
)

func parseAccountType(s string) (AccountType, error) {
	t := AccountType(s)
	switch t {
	case AccountTypeOnBudget, AccountTypeOffBudget:
		return t, nil
	default:
		return AccountTypeInvalid, fmt.Errorf("invalid accont type '%s'", s)
	}
}

func (s *AccountAPIService) CreateAccount(ctx context.Context, accountType, name, notes string) (Account, error) {
	if name == "" {
		return Account{}, ErrAccountInvalidInputName
	}

	if _, err := parseAccountType(accountType); err != nil {
		return Account{}, ErrAccountInvalidInputType
	}

	budgetID := UUIDFromContext(ctx, "budget_id")
	account, err := s.repo.CreateAccount(ctx, database.CreateAccountParams{
		BudgetID: budgetID,
		Name:     name,
		Notes:    notes,
	})
	if err != nil {
		return Account{}, ErrAccountInternalCreate
	}

	return Account{
		CreatedAt: account.CreatedAt,
		UpdatedAt: account.UpdatedAt,
		ID:        account.ID,
		Meta: models.Meta{
			Name:  account.Name,
			Notes: account.Notes,
		},
	}, nil
}

func (s *AccountAPIService) GetAccount(ctx context.Context, id uuid.UUID) (Account, error) {
	if id == uuid.Nil {
		return Account{}, ErrAccountInvalidInputID
	}

	account, err := s.repo.GetBudgetAccount(ctx, id)
	if err != nil {
		return Account{}, ErrAccountNotFound
	}

	budgetID := UUIDFromContext(ctx, "budget_id")
	if budgetID != account.ID {
		return Account{}, ErrAccountForbidden
	}

	return Account{
		CreatedAt: account.CreatedAt,
		UpdatedAt: account.UpdatedAt,
		ID:        account.ID,
		Meta: models.Meta{
			Name:  account.Name,
			Notes: account.Notes,
		},
	}, nil
}

func (s *AccountAPIService) GetAccountCapital(ctx context.Context, id uuid.UUID, monthID time.Time) (int64, error) {
	if id == uuid.Nil {
		return 0, ErrAccountInvalidInputID
	}

	capitalAmount, err := s.repo.GetBudgetAccountCapital(ctx, id, monthID)
	if err != nil {
		return 0, ErrAccountInternalGetCapital
	}

	return capitalAmount, nil
}

func (s *AccountAPIService) GetAccounts(ctx context.Context) ([]Account, error) {
	budgetID := UUIDFromContext(ctx, "budget_id")

	dbAccounts, err := s.repo.GetBudgetAccounts(ctx, budgetID)
	if err != nil {
		return nil, ErrAccountsNotFound
	}

	var accounts []Account
	for _, dbAccount := range dbAccounts {
		accounts = append(accounts, Account{
			ID:        dbAccount.ID,
			CreatedAt: dbAccount.CreatedAt,
			UpdatedAt: dbAccount.UpdatedAt,
			BudgetID:  dbAccount.BudgetID,
			Meta: models.Meta{
				Name:  dbAccount.Name,
				Notes: dbAccount.Notes,
			},
		})
	}

	return accounts, nil
}

func (s *AccountAPIService) UpdateAccount(ctx context.Context, name, notes string, id uuid.UUID) error {
	if name == "" {
		return ErrAccountInvalidInputName
	}

	if id == uuid.Nil {
		return ErrAccountInvalidInputID
	}

	_, err := s.repo.UpdateAccount(ctx, database.UpdateAccountParams{
		ID:    id,
		Name:  name,
		Notes: notes,
	})
	if err != nil {
		return ErrAccountInternalUpdate
	}

	return nil
}

func (s *AccountAPIService) DeleteAccount(ctx context.Context, id uuid.UUID, deleteHard bool) error {
	if id == uuid.Nil {
		return ErrAccountInvalidInputID
	}

	a, err := s.repo.GetBudgetAccount(ctx, id)
	if err != nil {
		return ErrAccountNotFound
	}

	if !deleteHard {
		if a.IsDeleted {
			return ErrAccountInvalidDeleteRequestSoft
		}
		if err = s.repo.DeleteAccountSoft(ctx, id); err != nil {
			return ErrAccountInternalDelete
		}
		return nil
	} else {
		if !a.IsDeleted {
			return ErrAccountInvalidDeleteRequestHard
		}
		if err = s.repo.DeleteAccountHard(ctx, id); err != nil {
			return ErrAccountInternalDelete
		}
		return nil
	}
}

func (s *AccountAPIService) RestoreAccount(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrAccountInvalidInputID
	}

	a, err := s.repo.GetBudgetAccount(ctx, id)
	if err != nil {
		return ErrAccountNotFound
	}
	if !a.IsDeleted {
		return ErrAccountInvalidRestoreRequest
	}

	if err = s.repo.RestoreAccount(ctx, id); err != nil {
		return ErrAccountInternalRestore
	}

	return nil
}
