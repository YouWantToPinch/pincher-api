package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	db "github.com/YouWantToPinch/pincher-api/internal/database"
)

// validateTxnInput parses relevant inputs: txn amounts, txnDate, transfer status, txnType.
// Any txn with no amount, or with amounts not matching in type, are rejected.
// Any error returned implies a bad request.
func validateTxnInput(rqPayload *UpsertTransactionRqSchema) (*validatedTxnPayload, error) {
	validatedTxn := &validatedTxnPayload{amounts: map[string]int64{}}
	var err error

	validatedTxn.txnDate, err = time.Parse("2006-01-02", rqPayload.TransactionDate)
	if err != nil {
		return nil, fmt.Errorf("transaction date could not be parsed")
	}

	validatedTxn.isTransfer = (rqPayload.TransferAccountName != "")
	validatedTxn.txnType = "NONE"

	setTxnType := func(ptr *TxnType, val TxnType) error {
		switch *ptr {
		case "NONE":
			*ptr = val
			return nil
		case val:
			return nil
		default:
			return fmt.Errorf("one or more splits do not match expected type '%v'", *ptr)
		}
	}

	maps.Copy(validatedTxn.amounts, rqPayload.Amounts)
	for k, v := range rqPayload.Amounts {
		if k == "" {
			return nil, fmt.Errorf("found missing category name from one or more amount fields")
		}
		switch {
		case v > 0:
			if validatedTxn.isTransfer {
				err = setTxnType(&validatedTxn.txnType, TxnTypeTransferTo)
			} else {
				err = setTxnType(&validatedTxn.txnType, TxnTypeDeposit)
			}
		case v < 0:
			if validatedTxn.isTransfer {
				err = setTxnType(&validatedTxn.txnType, TxnTypeTransferFrom)
			} else {
				err = setTxnType(&validatedTxn.txnType, TxnTypeWithdrawal)
			}
		default:
			delete(validatedTxn.amounts, k)
		}
		// return error on txnType mismatch
		if err != nil {
			return nil, fmt.Errorf("inconsistent signage on amount values")
		}
	}
	// return error on txn amount of 0
	if len(validatedTxn.amounts) == 0 {
		return nil, fmt.Errorf("no non-zero amount specified for transaction")
	}
	validatedTxn.notes = rqPayload.Notes
	return validatedTxn, nil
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
	inverted := make(map[string]int64)
	for k, v := range m {
		inverted[k] = -1 * v
	}
	return inverted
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

// parseTxnType interprets a transaction type from the given
// string, or "NONE" if the type cannot be interpreted as a
// transfer.
func parseTxnType(s string) (TxnType, bool) {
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

// sortTxnsByTransferType returns two given LogTransactionRow pointers in 'to, from' order,
// according to their underlying TransactionType fields.
// If the type of either is NOT a transfer, an error is returned.
func sortTxnsByTransferType(t1, t2 *db.Transaction) (toTxn *db.Transaction, fromTxn *db.Transaction, err error) {
	notTransferErr := errors.New("one or more txns given is not a transfer type")
	t1Type, ok := parseTxnType(t1.TransactionType)
	if ok && !t1Type.IsTransfer() {
		return nil, nil, notTransferErr
	}
	if t2Type, ok := parseTxnType(t2.TransactionType); ok && !t2Type.IsTransfer() {
		return nil, nil, notTransferErr
	}

	if t1.TransactionType == t2.TransactionType {
		return nil, nil, fmt.Errorf("txn types given do not correspond")
	}
	if t1Type == TxnTypeTransferFrom {
		return t2, t1, nil
	} else {
		return t1, t2, nil
	}
}

// pgxUpdateTxn performs an update on a transaction given the parameters,
// including deletion of existing splits and re-insertion of new ones, if necessary.
func pgxUpdateTxn(q *db.Queries, ctx context.Context, params db.UpdateTransactionParams, splits AmountMapping) (errMsg string, err error) {
	txnType, ok := parseTxnType(params.TransactionType)
	if ok && txnType.IsTransfer() {
		amount := splits.Total()
		slog.Debug("TRANSFER TXN", slog.Int64("amount", amount))
	}
	chooseErrMsg := func(onTransferFail, onOther string) string {
		if txnType.IsTransfer() {
			return onTransferFail
		}
		return onOther
	}
	if _, err = q.UpdateTransaction(ctx, params); err != nil {
		return chooseErrMsg("could not update corresponding transfer transaction",
			"could not update transaction"), nil
	}
	if len(splits) == 0 {
		return "", nil
	} else {
		var amountsJSONBytes []byte
		if amountsJSONBytes, err = json.Marshal(splits); err != nil {
			return chooseErrMsg("could not marshal split for corresponding transfer transaction",
				"could not marshal splits for transaction"), nil
		}
		if err = q.DeleteTransactionSplits(ctx, params.TransactionID); err != nil {
			return chooseErrMsg("could not delete corresponding transfer transaction splits",
				"could not delete transaction splits"), nil
		}
		if _, err = q.LogTransactionSplits(ctx, db.LogTransactionSplitsParams{
			TransactionID: params.TransactionID,
			Amounts:       amountsJSONBytes,
		}); err != nil {
			return chooseErrMsg("could not update corresponding transfer transaction with new splits",
				"could not update transaction with new splits"), nil
		}
	}
	return "", nil
}

// pgxLogTxn performs an insert on the transasction table given the parameters,
// and inserts the relevant transaction splits as well.
func pgxLogTxn(q *db.Queries, ctx context.Context, params db.LogTransactionParams, splits AmountMapping) (txn *db.Transaction, errMsg string, err error) {
	txnType, ok := parseTxnType(params.TransactionType)
	if ok && txnType.IsTransfer() {
		amount := splits.Total()
		slog.Debug("TRANSFER TXN", slog.Int64("amount", amount))
	}
	chooseErrMsg := func(onTransferFail, onOther string) string {
		if txnType.IsTransfer() {
			return onTransferFail
		}
		return onOther
	}
	newTxn, err := q.LogTransaction(ctx, params)
	if err != nil {
		return nil, "could not log transaction", err
	}
	if len(splits) == 0 {
		return nil, "", nil
	} else {
		var amountsJSONBytes []byte
		if amountsJSONBytes, err = json.Marshal(splits); err != nil {
			return nil, chooseErrMsg("could not marshal split for corresponding transfer transaction to log",
				"could not marshal splits for new transaction"), nil
		}
		if _, err := q.LogTransactionSplits(ctx, db.LogTransactionSplitsParams{
			TransactionID: newTxn.ID,
			Amounts:       amountsJSONBytes,
		}); err != nil {
			return nil, chooseErrMsg("could not log txn splits",
				"could not log transaction splits"), nil
		}
	}
	return &newTxn, "", nil
}
