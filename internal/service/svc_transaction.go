package service

import (
	"context"
	"errors"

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
	ErrTxnInternalCreate   = errors.New("could not create new transaction")
	ErrTxnInternalUpdate   = errors.New("could not update transaction")
	ErrTxnInternalDelete   = errors.New("could not delete transaction")
)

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
