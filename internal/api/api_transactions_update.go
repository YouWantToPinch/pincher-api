package api

import (
	"net/http"

	db "github.com/YouWantToPinch/pincher-api/internal/database"
)

func (cfg *APIConfig) handleUpdateTransaction(w http.ResponseWriter, r *http.Request) {
	validatedTxn := getContextKeyValueAsTxn(r.Context(), "validated_txn")

	pathTransactionID, err := parseUUIDFromPath("transaction_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	dbTxnDetails, err := cfg.db.GetTransactionDetailsByID(r.Context(), pathTransactionID)
	if err != nil {
		respondWithError(w, http.StatusNotFound, "could not get transaction", err)
		return
	}
	// Non-transfer TXNs may not be updated as transfer TXNs, and vice versa
	if tType, ok := parseTxnType(dbTxnDetails.TransactionType); !ok || validatedTxn.isTransfer != tType.IsTransfer() {
		respondWithError(w, http.StatusBadRequest, "cannot change transfer txn to non-transfer txn, nor vice-versa", nil)
		return
	}

	// DB TRANSACTION BLOCK
	{
		tx, err := cfg.Pool.Begin(r.Context())
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "", err)
			return
		}
		defer tx.Rollback(r.Context())

		q := cfg.db.WithTx(tx)

		splits := AmountMapping{}
		// if amount values did not change, splits may remain untouched
		if dbTxnDetails.TotalAmount != validatedTxn.amounts.Total() {
			splits = validatedTxn.amounts
		}
		if msg, err := pgxUpdateTxn(q, r.Context(), db.UpdateTransactionParams{
			TransactionID:   pathTransactionID,
			AccountID:       validatedTxn.accountID,
			TransactionType: string(validatedTxn.txnType),
			TransactionDate: validatedTxn.txnDate,
			PayeeID:         validatedTxn.payeeID,
			Notes:           validatedTxn.notes,
			Cleared:         validatedTxn.cleared,
		}, splits); err != nil {
			errMsgPrefix := "could not update transaction"
			if validatedTxn.isTransfer {
				errMsgPrefix = "could not update transfer transaction"
			}
			respondWithError(w, http.StatusConflict, errMsgPrefix+": "+msg, err)
			return
		}
		if validatedTxn.isTransfer {
			linkedTxn, err := q.GetLinkedTransaction(r.Context(), pathTransactionID)
			if err != nil {
				respondWithError(w, http.StatusInternalServerError, "could not find corresponding txn to update", err)
				return
			}
			if msg, err := pgxUpdateTxn(q, r.Context(), db.UpdateTransactionParams{
				TransactionID:   linkedTxn.ID,
				AccountID:       linkedTxn.AccountID,
				TransactionType: string(validatedTxn.txnType.Invert()),
				TransactionDate: validatedTxn.txnDate,
				PayeeID:         validatedTxn.payeeID,
				Notes:           validatedTxn.notes,
				Cleared:         linkedTxn.Cleared,
			}, splits.Invert()); err != nil {
				respondWithError(w, http.StatusConflict, "could not update corresponding transfer transaction: "+msg, err)
				return
			}
		}
		if err := tx.Commit(r.Context()); err != nil {
			// NOTE: Different meaning of 'transaction', here.
			respondWithError(w, http.StatusInternalServerError, "could not complete database transaction", err)
			return
		}
	}

	respondWithCode(w, http.StatusNoContent)
}
