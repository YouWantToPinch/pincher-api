package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/YouWantToPinch/pincher-api/internal/database"
	"github.com/YouWantToPinch/pincher-api/internal/models"
	"github.com/YouWantToPinch/pincher-api/internal/repository"
	"github.com/google/uuid"
)

type Txn = models.Transaction

type TxnAPIService struct {
	repo repository.PGTxnRepository
}

var (
	ErrTxnEmptyInvalidInput = errors.New("invalid input")
	ErrTxnForbidden         = errors.New("forbidden")
	ErrTxnNotFound          = errors.New("could not find transaction")
	ErrTxnTransferNotFound  = errors.New("could not get corresponding transfer transaction to delete")
	ErrTxnsNotFound         = errors.New("could not find transactions")
	ErrTxnInternalGet       = errors.New("could not get transaction")
	ErrTxnInternalCreate    = errors.New("could not create new transaction")
	ErrTxnInternalUpdate    = errors.New("could not update transaction")
	ErrTxnInternalDelete    = errors.New("could not delete transaction")
)

func (s *TxnAPIService) GetTransactionByID(ctx context.Context, id uuid.UUID) (models.Transaction, error) {
	if dbTxn, err := s.repo.GetTransactionByID(ctx, id); err == nil {
		txn := models.Transaction(dbTxn)
		return txn, nil
	}
	return models.Transaction{}, ErrTxnNotFound
}

type TxnQueryFilters struct {
	AccountName  *string
	CategoryName *string
	PayeeName    *string
	StartDate    *time.Time
	EndDate      *time.Time
}

// AmountMapping represents some count assigned to a label.
// It is used to match category names against monetary amounts.
type AmountMapping map[string]int64

// Total calculates and returns the combined amounts from this mapping.
func (m AmountMapping) Total() int64 {
	var total int64
	for _, v := range m {
		total += v
	}
	return total
}

// Invert returns a copy of this mapping with each of its values
// multiplied by -1.
func (m AmountMapping) Invert() AmountMapping {
	inverted := make(AmountMapping)
	for k, v := range m {
		inverted[k] = -1 * v
	}
	return inverted
}

// interpretTxnType interprets a TxnType value from this AmountMapping's internal values,
// dependent on transfer context. It also deletes any zero-value splits within this
// mapping, along the way.
func (m AmountMapping) interpretTxnType(isTransfer bool) (TxnType, error) {
	setTxnType := func(ptr *TxnType, val TxnType) error {
		switch *ptr {
		case TxnTypeNone:
			*ptr = val
			return nil
		case val:
			return nil
		default:
			return fmt.Errorf("one or more splits do not match expected type '%v'", *ptr)
		}
	}

	var err error
	txnType := TxnTypeNone

	for k, v := range m {
		if k == "" {
			return TxnTypeNone, fmt.Errorf("found missing category name from one or more fields")
		}
		switch {
		case v > 0:
			if isTransfer {
				err = setTxnType(&txnType, TxnTypeTransferTo)
			} else {
				err = setTxnType(&txnType, TxnTypeDeposit)
			}
		case v < 0:
			if isTransfer {
				err = setTxnType(&txnType, TxnTypeTransferFrom)
			} else {
				err = setTxnType(&txnType, TxnTypeWithdrawal)
			}
		default:
			delete(m, k)
		}
		// return error on txnType mismatch
		if err != nil {
			return TxnTypeNone, fmt.Errorf("inconsistent signage on amount values")
		}
	}
	// return error on txn amount of 0
	if len(m) == 0 {
		return TxnTypeNone, fmt.Errorf("no non-zero amount specified for transaction")
	}

	if isTransfer != txnType.IsTransfer() {
		return TxnTypeNone, fmt.Errorf("request implied transfer intent, but interpreted type as '%s'", txnType)
	}
	return txnType, nil
}

// TxnType is one of four valid strings used to represent
// the classification of a transaction's purpose.
type TxnType string

const (
	TxnTypeNone         TxnType = "NONE"
	TxnTypeTransferTo   TxnType = "TRANSFER_TO"
	TxnTypeTransferFrom TxnType = "TRANSFER_FROM"
	TxnTypeWithdrawal   TxnType = "WITHDRAWAL"
	TxnTypeDeposit      TxnType = "DEPOSIT"
)

// ParseTxnType interprets a transaction type from the given
// string, or "NONE" if the type cannot be interpreted as a
// transfer.
func ParseTxnType(s string) (TxnType, bool) {
	tType := TxnType(s)
	switch tType {
	case TxnTypeTransferTo, TxnTypeTransferFrom, TxnTypeWithdrawal, TxnTypeDeposit:
		return tType, true
	case TxnTypeNone:
		// NONE is an invalid transaction type.
		fallthrough
	default:
		return TxnTypeNone, false
	}
}

// IsTransfer reports whether or not his transaction type is part of
// a transfer transaction.
func (t TxnType) IsTransfer() bool {
	switch t {
	case TxnTypeTransferTo, TxnTypeTransferFrom:
		return true
	default:
		return false
	}
}

// Invert returns the inverse value of this transaction type. For example,
// "TRANSFER_TO" becomes "TRANSFER_FROM", and vice versa. Any other value
// is returned as-is.
func (t TxnType) Invert() TxnType {
	if t.IsTransfer() {
		if t == TxnTypeTransferTo {
			return TxnTypeTransferFrom
		}
		return TxnTypeTransferTo
	} else if t == TxnTypeDeposit {
		return TxnTypeWithdrawal
	} else if t == TxnTypeWithdrawal {
		return TxnTypeDeposit
	}
	return t
}

func (s *TxnAPIService) GetTransactions(ctx context.Context, filters TxnQueryFilters) ([]models.Transaction, error) {
	pathBudgetID := UUIDFromContext(ctx, "budget_id")

	dbTransactions, err := s.repo.GetTransactions(ctx, database.GetTransactionsParams{
		AccountName:  filters.AccountName,
		CategoryName: filters.CategoryName,
		PayeeName:    filters.PayeeName,
		StartDate:    filters.StartDate,
		EndDate:      filters.EndDate,
		BudgetID:     pathBudgetID,
	})
	if err != nil {
		return nil, ErrTxnsNotFound
	}

	var transactions []models.Transaction
	for _, txn := range dbTransactions {
		transactions = append(transactions, models.Transaction(txn))
	}

	return transactions, nil
}

func (s *TxnAPIService) GetTransactionDetails(ctx context.Context, filters TxnQueryFilters) ([]models.TransactionDetail, error) {
	pathBudgetID := UUIDFromContext(ctx, "budget_id")

	detailedTxns, err := s.repo.GetTransactionDetails(ctx, database.GetTransactionDetailsParams{
		AccountName:  filters.AccountName,
		CategoryName: filters.CategoryName,
		PayeeName:    filters.PayeeName,
		StartDate:    filters.StartDate,
		EndDate:      filters.EndDate,
		BudgetID:     pathBudgetID,
	})
	if err != nil {
		return nil, ErrTxnsNotFound
	}

	var transactions []models.TransactionDetail
	for _, detailedTxn := range detailedTxns {

		respSplits := make(map[string]int64)
		{
			data := []byte(detailedTxn.Splits)
			source := (*json.RawMessage)(&data)
			err := json.Unmarshal(*source, &respSplits)
			if err != nil {
				return nil, ErrTxnInternalGet
			}
		}

		transactions = append(transactions, models.TransactionDetail{
			ID:              detailedTxn.ID,
			CreatedAt:       detailedTxn.CreatedAt,
			UpdatedAt:       detailedTxn.UpdatedAt,
			TransactionType: detailedTxn.TransactionType,
			TransactionDate: detailedTxn.TransactionDate,
			PayeeName:       detailedTxn.PayeeName,
			BudgetName:      detailedTxn.BudgetName.String,
			AccountName:     detailedTxn.AccountName.String,
			LoggerName:      detailedTxn.LoggerName.String,
			TotalAmount:     detailedTxn.TotalAmount,
			Notes:           detailedTxn.Notes,
			Cleared:         detailedTxn.Cleared,
			Splits:          respSplits,
		})
	}

	return transactions, nil
}

func (s *TxnAPIService) GetTransactionDetailsByID(ctx context.Context, id uuid.UUID) (models.TransactionDetail, error) {
	if dbTxn, err := s.repo.GetTransactionDetailsByID(ctx, id); err == nil {

		respSplits := make(map[string]int64)
		{
			data := []byte(dbTxn.Splits)
			source := (*json.RawMessage)(&data)
			err := json.Unmarshal(*source, &respSplits)
			if err != nil {
				return models.TransactionDetail{}, ErrTxnInternalGet
			}
		}

		txn := models.TransactionDetail{
			ID:              dbTxn.ID,
			TransactionType: dbTxn.TransactionType,
			TransactionDate: dbTxn.TransactionDate,
			PayeeName:       dbTxn.PayeeName,
			BudgetName:      dbTxn.BudgetName.String,
			AccountName:     dbTxn.AccountName.String,
			LoggerName:      dbTxn.LoggerName.String,
			TotalAmount:     dbTxn.TotalAmount,
			Notes:           dbTxn.Notes,
			Cleared:         dbTxn.Cleared,
			Splits:          respSplits,
		}
		return txn, nil
	}
	return models.TransactionDetail{}, ErrTxnNotFound
}

func (s *TxnAPIService) GetTransactionSplits(ctx context.Context, id uuid.UUID) ([]models.TransactionSplit, error) {
	dbSplits, err := s.repo.GetTransactionSplits(ctx, id)
	if err != nil {
		return nil, ErrTxnNotFound
	}

	var splits []models.TransactionSplit
	for _, split := range dbSplits {
		addSplit := models.TransactionSplit(split)
		splits = append(splits, addSplit)
	}

	return splits, ErrTxnNotFound
}

// UpsertTransactionRequest represents any POST, PUT, or PATCH request which
// would seek to add or modify a transaction in some way.
type UpsertTransactionRequest struct {
	AccountName         *string
	TransferAccountName *string
	PayeeName           *string
	Date                *time.Time
	Amounts             AmountMapping
	Notes               *string
	Cleared             *bool

	txnType TxnType
}

// validate returns an error if any required values were provided but left empty.
// A transaction type is also interpreted and stored internally.
func (r *UpsertTransactionRequest) validate() error {
	for k, v := range map[string]*string{
		"account_name":          r.AccountName,
		"transfer_account_name": r.TransferAccountName,
		"payee_name":            r.PayeeName,
	} {
		if v != nil && *v != "" {
			return fmt.Errorf("expected non-empty string for field '%s', got '%s'", k, *v)
		}
	}
	var err error
	if r.txnType, err = r.Amounts.interpretTxnType(r.hasTransferIntent()); err != nil {
		return fmt.Errorf("could not to interpret transfer type: %w", err)
	}

	return nil
}

func (r UpsertTransactionRequest) hasTransferIntent() bool {
	return r.TransferAccountName != nil && *r.TransferAccountName != ""
}

func (r UpsertTransactionRequest) IsTransfer() bool {
	return r.hasTransferIntent() && r.txnType.IsTransfer()
}

func (s *TxnAPIService) UpsertTransaction(ctx context.Context, id *uuid.UUID, r UpsertTransactionRequest) ([]models.Transaction, error) {
	if id == nil {
		return s.logTransaction(ctx, r)
	} else {
		return s.updateTransaction(ctx, *id, r)
	}
}

func (s *TxnAPIService) logTransaction(ctx context.Context, r UpsertTransactionRequest) ([]models.Transaction, error) {
	pathBudgetID := UUIDFromContext(ctx, "budget_id")
	validatedUserID := UUIDFromContext(ctx, "user_id")

	if err := r.validate(); err != nil {
		return nil, ErrTxnEmptyInvalidInput
	}

	// set log-time default values for is_cleared, date fields
	if r.Cleared == nil {
		val := false
		r.Cleared = &val
	}
	if r.Date == nil {
		now := time.Now()
		r.Date = &now
	}

	mainTxn := repository.UpsertTransactionParams{
		BudgetID:        pathBudgetID,
		LoggerID:        validatedUserID,
		AccountName:     *r.AccountName,
		TransactionType: string(r.txnType),
		TransactionDate: *r.Date,
		PayeeName:       *r.PayeeName,
		Notes:           *r.Notes,
		Cleared:         *r.Cleared,
		Amounts:         r.Amounts,
	}

	var loggedTxns []database.Transaction
	if r.IsTransfer() {
		inverseTxn := repository.UpsertTransactionParams{
			BudgetID:        pathBudgetID,
			LoggerID:        validatedUserID,
			AccountName:     *r.TransferAccountName,
			TransactionType: string(r.txnType.Invert()),
			TransactionDate: *r.Date,
			PayeeName:       *r.PayeeName,
			Notes:           *r.Notes,
			Cleared:         *r.Cleared,
			Amounts:         r.Amounts.Invert(),
		}

		dbTxns, err := s.repo.LogAccountTransferTxn(ctx, mainTxn, inverseTxn)
		if err != nil {
			return nil, ErrTxnInternalCreate
		}
		loggedTxns = dbTxns
	} else {
		dbTxn, err := s.repo.LogTransaction(ctx, mainTxn)
		if err != nil {
			return nil, ErrTxnInternalCreate
		}
		loggedTxns = []database.Transaction{dbTxn}
	}

	var txns []models.Transaction
	for _, dbTxn := range loggedTxns {
		txns = append(txns, models.Transaction(dbTxn))
	}

	return txns, nil
}

func (s *TxnAPIService) updateTransaction(ctx context.Context, id uuid.UUID, r UpsertTransactionRequest) ([]models.Transaction, error) {
	pathBudgetID := UUIDFromContext(ctx, "budget_id")
	validatedUserID := UUIDFromContext(ctx, "user_id")

	if err := r.validate(); err != nil {
		return nil, ErrTxnEmptyInvalidInput
	}

	dbTxns, err := s.repo.UpdateTransaction(ctx, id, repository.UpsertTransactionParams{
		BudgetID:        pathBudgetID,
		LoggerID:        validatedUserID,
		AccountName:     *r.AccountName,
		TransactionType: string(r.txnType),
		TransactionDate: *r.Date,
		PayeeName:       *r.PayeeName,
		Notes:           *r.Notes,
		Cleared:         *r.Cleared,
		Amounts:         r.Amounts,
	})
	if err != nil {
		return nil, ErrTxnInternalCreate
	}

	var txns []models.Transaction
	for _, dbTxn := range dbTxns {
		txns = append(txns, models.Transaction(dbTxn))
	}

	return txns, nil
}

func (s *TxnAPIService) DeleteTransaction(ctx context.Context, id uuid.UUID) error {
	dbTransaction, err := s.repo.GetTransactionByID(ctx, id)
	if err != nil {
		return ErrTxnNotFound
	}
	pathBudgetID := UUIDFromContext(ctx, "budget_id")
	if pathBudgetID != dbTransaction.BudgetID {
		return ErrTxnForbidden
	}

	txns := []uuid.UUID{id}

	if txnType, ok := ParseTxnType(dbTransaction.TransactionType); ok && txnType.IsTransfer() {
		if linkedTxn, err := s.repo.GetLinkedTransaction(ctx, id); err != nil {
			return ErrTxnTransferNotFound
		} else {
			txns = append(txns, linkedTxn.ID)
		}
	}
	s.repo.DeleteTransactions(ctx, txns)
	return nil
}
