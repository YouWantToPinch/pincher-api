package handler

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/YouWantToPinch/pincher-api/internal/service"
	"github.com/google/uuid"
)

type TxnHandler struct {
	svc service.TxnAPIService
}

func NewTxnHandler(svc service.TxnAPIService) *TxnHandler {
	return &TxnHandler{svc: svc}
}

func (h *TxnHandler) handleGetTransaction(w http.ResponseWriter, r *http.Request) {
	getDetails := strings.HasSuffix(r.URL.Path, "/details")

	id, err := parseUUIDFromPath("transaction_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}
	if !getDetails {
		if txn, err := h.svc.GetTransactionByID(r.Context(), id); err == nil {
			respondWithJSON(w, http.StatusOK, txn)
		}
	} else {
		if txn, err := h.svc.GetTransactionDetailsByID(r.Context(), id); err == nil {
			respondWithJSON(w, http.StatusOK, txn)
		}
	}

	switch {
	case errors.Is(err, service.ErrTxnNotFound):
		respondWithError(w, http.StatusNotFound, "", err)
		return
	default:
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}
}

func (h *TxnHandler) handleGetTransactions(w http.ResponseWriter, r *http.Request) {
	getDetails := strings.HasSuffix(r.URL.Path, "/details")

	parsedStartDate, err := parseDateFromQuery("start_date", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}
	parsedEndDate, err := parseDateFromQuery("end_date", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	accountName := r.URL.Query().Get("account_name")
	categoryName := r.URL.Query().Get("category_name")
	payeeName := r.URL.Query().Get("payee_name")

	filters := service.TxnQueryFilters{
		AccountName:  &accountName,
		CategoryName: &categoryName,
		PayeeName:    &payeeName,
		StartDate:    parsedStartDate,
		EndDate:      parsedEndDate,
	}

	var txns any
	if getDetails {
		txns, err = h.svc.GetTransactionDetails(r.Context(), filters)
	} else {
		txns, err = h.svc.GetTransactions(r.Context(), filters)
	}
	if err == nil {
		type rspSchema struct {
			Transactions any `json:"data"`
		}
		rspPayload := rspSchema{
			Transactions: txns,
		}
		respondWithJSON(w, http.StatusOK, rspPayload)
		return
	}

	switch {
	case errors.Is(err, service.ErrTxnNotFound):
		respondWithError(w, http.StatusNotFound, "", err)
		return
	default:
		respondWithCode(w, http.StatusInternalServerError)
		return
	}
}

func (h *TxnHandler) handleGetTransactionSplits(w http.ResponseWriter, r *http.Request) {
	pathTransactionID, err := parseUUIDFromPath("transaction_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	splits, err := h.svc.GetTransactionSplits(r.Context(), pathTransactionID)
	if err == nil {
		respondWithJSON(w, http.StatusOK, splits)
	}

	switch {
	case errors.Is(err, service.ErrTxnNotFound):
		respondWithError(w, http.StatusNotFound, "", err)
		return
	default:
		respondWithError(w, http.StatusInternalServerError, "could not get splits associated with transaction", err)
		return
	}
}

// UpsertTransactionRequest represents a raw POST or PUT payload sent by a client.
type UpsertTransactionRequest struct {
	AccountName         *string `json:"account_name"`
	TransferAccountName *string `json:"transfer_account_name"`
	PayeeName           *string `json:"payee_name"`
	// TransactionDate is a time string in the custom format "2006-01-02" (YYYY-MM-DD)
	TransactionDate *string `json:"transaction_date"`
	Notes           *string `json:"notes"`
	/* Amounts associates category names with the amount spent from each.
	If there is only one entry in Amounts, the transaction is not truly split.
	Nonetheless, all transactions are associated with at least one txn split.
	A 'txn split' reflects the sum of spending toward one particular category within the transaction.
	*/
	Amounts map[string]int64 `json:"amounts"`
	Cleared *bool            `json:"is_cleared"`
}

// validate returns an error if the fields expected by this request were
// not provided, given an HTTP method.
func (ur UpsertTransactionRequest) validate(method string) error {
	prefix := "incorrect shape for request body"
	switch method {
	case http.MethodPut:
		if ur.Notes == nil ||
			ur.Cleared == nil {
			return fmt.Errorf("%s: missing fields", prefix)
		}
		// POST can provide defaults for 'notes' and 'is_cleared', but PUT is held to a higher standard
		fallthrough
	case http.MethodPost:
		if ur.AccountName == nil ||
			ur.PayeeName == nil ||
			len(ur.Amounts) == 0 {
			return fmt.Errorf("%s: missing fields", prefix)
		}
	case http.MethodPatch:
		if ur.AccountName == nil &&
			ur.PayeeName == nil &&
			ur.TransactionDate == nil &&
			len(ur.Amounts) == 0 &&
			ur.Notes == nil &&
			ur.Cleared == nil {
			return errors.New("no fields provided")
		}
	default:
		return fmt.Errorf("%s: invalid method", prefix)
	}
	return nil
}

func (h *TxnHandler) handleUpsertTransaction(w http.ResponseWriter, r *http.Request) {
	var id uuid.UUID
	var err error
	id, err = parseUUIDFromPath("transaction_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "missing path parameter 'transaction_id'", err)
		return
	}
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusBadRequest, "transaction_date could not be parsed", err)
		return
	}

	rqPayload, err := decodePayload[UpsertTransactionRequest](r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}
	if err := rqPayload.validate(r.Method); err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error(), err)
		return
	}

	var date time.Time
	if requestDate := rqPayload.TransactionDate; requestDate != nil {
		date, err = time.Parse("2006-01-02", *requestDate)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "transaction_date could not be parsed", err)
			return
		}
	}

	amounts := service.AmountMapping{}
	if len(rqPayload.Amounts) > 0 {
		maps.Copy(amounts, rqPayload.Amounts)
	}

	_, err = h.svc.UpsertTransaction(r.Context(), &id, service.UpsertTransactionRequest{
		AccountName:         rqPayload.AccountName,
		TransferAccountName: rqPayload.TransferAccountName,
		PayeeName:           rqPayload.PayeeName,
		Date:                &date,
		Amounts:             amounts,
		Notes:               rqPayload.Notes,
		Cleared:             rqPayload.Cleared,
	})
	if err == nil {
		return
	}
	switch {
	case errors.Is(err, service.ErrTxnEmptyInvalidInput):
		respondWithError(w, http.StatusBadRequest, "invalid input", err)
		return
	case errors.Is(err, service.ErrTxnNotFound), errors.Is(err, service.ErrTxnTransferNotFound):
		respondWithError(w, http.StatusNotFound, "transaction not found", err)
		return
	default:
		respondWithError(w, http.StatusInternalServerError, "could not log transaction", err)
		return
	}
}

func (h *TxnHandler) handleDeleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDFromPath("transaction_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "missing path parameter", err)
		return
	}

	err = h.svc.DeleteTransaction(r.Context(), id)
	if err == nil {
		return
	}

	switch {
	case errors.Is(err, service.ErrTxnNotFound), errors.Is(err, service.ErrTxnTransferNotFound):
		respondWithError(w, http.StatusNotFound, "", err)
		return
	case errors.Is(err, service.ErrTxnForbidden):
		respondWithError(w, http.StatusForbidden, "", err)
		return
	default:
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}
}
