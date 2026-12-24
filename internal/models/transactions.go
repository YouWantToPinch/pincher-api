package models

import (
	"time"

	"github.com/google/uuid"
)

type Transaction struct {
	ID              uuid.UUID `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	BudgetID        uuid.UUID `json:"budget_id"`
	LoggerID        uuid.UUID `json:"logger_id"`
	AccountID       uuid.UUID `json:"account_id"`
	TransactionType string    `json:"transaction_type"`
	TransactionDate time.Time `json:"transaction_date"`
	PayeeID         uuid.UUID `json:"payee_id"`
	Notes           string    `json:"notes"`
	Cleared         bool      `json:"is_cleared"`
}

type TransactionSplit struct {
	ID            uuid.UUID  `json:"id"`
	TransactionID uuid.UUID  `json:"transaction_id"`
	CategoryID    *uuid.UUID `json:"category_id"`
	Amount        int64      `json:"amount"`
}

type TransactionDetail struct {
	ID              uuid.UUID        `json:"id"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	TransactionDate time.Time        `json:"transaction_date"`
	TransactionType string           `json:"transaction_type"`
	Notes           string           `json:"notes"`
	PayeeName       string           `json:"payee_name"`
	BudgetName      string           `json:"budget_name"`
	AccountName     string           `json:"account_name"`
	LoggerName      string           `json:"logger_name"`
	TotalAmount     int64            `json:"total_amount"`
	Splits          map[string]int64 `json:"splits"`
	Cleared         bool             `json:"cleared"`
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
	}
	return t
}
