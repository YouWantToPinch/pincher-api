package handler

import (
	"errors"
	"net/http"

	"github.com/YouWantToPinch/pincher-api/internal/service"
)

type TxnHandler struct {
	svc service.TxnAPIService
}

func NewTxnHandler(svc service.TxnAPIService) *TxnHandler {
	return &TxnHandler{svc: svc}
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
