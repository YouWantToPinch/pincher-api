package service

import (
	"context"
	"encoding/json"
	"errors"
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
	ErrTxnForbidden        = errors.New("forbidden")
	ErrTxnNotFound         = errors.New("could not find transaction")
	ErrTxnTransferNotFound = errors.New("could not get corresponding transfer transaction to delete")
	ErrTxnsNotFound        = errors.New("could not find transactions")
	ErrTxnInternalGet      = errors.New("could not get transaction")
	ErrTxnInternalCreate   = errors.New("could not create new transaction")
	ErrTxnInternalUpdate   = errors.New("could not update transaction")
	ErrTxnInternalDelete   = errors.New("could not delete transaction")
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

// ValidatedTxnPayload represents a validated Upsert request payload.
type ValidatedTxnPayload struct {
	AccountID         uuid.UUID
	TransferAccountID *uuid.UUID
	PayeeID           uuid.UUID
	TxnType           TxnType
	TxnDate           time.Time
	Amounts           AmountMapping
	Notes             string
	Cleared           bool
}

func (s *TxnAPIService) LogTransaction(ctx context.Context, txnPayload ValidatedTxnPayload,) error {
	s.repo.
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

	if txnType, ok := models.ParseTxnType(dbTransaction.TransactionType); ok && txnType.IsTransfer() {
		if linkedTxn, err := s.repo.GetLinkedTransaction(ctx, id); err != nil {
			return ErrTxnTransferNotFound
		} else {
			txns = append(txns, linkedTxn.ID)
		}
	}
	s.repo.DeleteTransactions(ctx, txns)
	return nil
}
