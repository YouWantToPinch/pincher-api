package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/YouWantToPinch/pincher-api/internal/service"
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

func (h *TxnHandler) handleDeleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDFromPath("transaction_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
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
