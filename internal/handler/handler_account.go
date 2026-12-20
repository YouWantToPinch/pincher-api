package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/YouWantToPinch/pincher-api/internal/models"
	"github.com/YouWantToPinch/pincher-api/internal/service"
)

type AccountHandler struct {
	svc service.AccountService
}

func NewAccountHandler(svc service.AccountService) *AccountHandler {
	return &AccountHandler{svc: svc}
}

type AccountUpdatePayload struct {
	Name  string `json:"name"`
	Notes string `json:"notes"`
}

type AccountCreatePayload struct {
	AccountType string `json:"account_type"`
	AccountUpdatePayload
}

func (h *AccountHandler) HandleCreateAccount(w http.ResponseWriter, r *http.Request) {
	p, err := decodePayload[AccountCreatePayload](r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}

	account, err := h.svc.CreateAccount(r.Context(), p.AccountType, p.Name, p.Notes)
	if err == nil {
		respondWithJSON(w, http.StatusCreated, account)
		return
	}
	switch {
	case errors.Is(err, service.ErrAccountInvalidInputName),
		errors.Is(err, service.ErrAccountInvalidInputType):
		respondWithError(w, http.StatusBadRequest, err.Error(), err)
	case errors.Is(err, service.ErrAccountInternalCreate):
		respondWithError(w, http.StatusConflict, err.Error(), err)
	default:
		respondWithCode(w, http.StatusInternalServerError)
	}
}

func (h *AccountHandler) HandleGetAccounts(w http.ResponseWriter, r *http.Request) {
	type rspSchema struct {
		Accounts []models.Account `json:"data"`
	}

	accounts, err := h.svc.GetAccounts(r.Context())
	if err == nil {
		respondWithJSON(w, http.StatusOK, rspSchema{
			Accounts: accounts,
		})
	}

	respondWithCode(w, http.StatusInternalServerError)
}

func (h *AccountHandler) HandleGetAccount(w http.ResponseWriter, r *http.Request) {
	accountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	account, err := h.svc.GetAccount(r.Context(), accountID)
	if err == nil {
		respondWithJSON(w, http.StatusOK, account)
		return
	}

	respondWithCode(w, http.StatusInternalServerError)
}

func (h *AccountHandler) HandleGetAccountCapital(w http.ResponseWriter, r *http.Request) {
	type rspSchema struct {
		Capital int64 `json:"capital"`
	}

	accountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	var parsedMaxMonth time.Time
	if r.URL.Query().Has("month_id") {
		parsedMaxMonth, err = parseDateFromQuery("month_id", r)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "", err)
			return
		}
	} else {
		parsedMaxMonth = time.Now()
	}

	capital, err := h.svc.GetAccountCapital(r.Context(), accountID, parsedMaxMonth)
	if err == nil {
		rspPayload := rspSchema{
			Capital: capital,
		}
		respondWithJSON(w, http.StatusOK, rspPayload)
		return
	}

	switch {
	case errors.Is(err, service.ErrAccountInvalidInputID):
		respondWithError(w, http.StatusBadRequest, err.Error(), err)
	default:
		respondWithCode(w, http.StatusInternalServerError)
	}
}

func (h *AccountHandler) HandleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	p, err := decodePayload[AccountUpdatePayload](r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}

	accountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	err = h.svc.UpdateAccount(r.Context(), p.Name, p.Notes, accountID)
	if err == nil {
		respondWithCode(w, http.StatusNoContent)
		return
	}
	switch {
	case errors.Is(err, service.ErrAccountInvalidInputName):
		respondWithError(w, http.StatusBadRequest, err.Error(), err)
	case errors.Is(err, service.ErrAccountInternalUpdate):
		respondWithError(w, http.StatusConflict, err.Error(), err)
	default:
		respondWithCode(w, http.StatusInternalServerError)
	}
}

type AccountDeletePayload struct {
	DeleteHard bool `json:"delete_hard"`
}

func (h *AccountHandler) HandleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	accountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	p, err := decodePayload[AccountDeletePayload](r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}

	err = h.svc.DeleteAccount(r.Context(), accountID, p.DeleteHard)
	if err == nil {
		respondWithCode(w, http.StatusNoContent)
		return
	}
	switch {
	case errors.Is(err, service.ErrAccountInvalidDeleteRequestSoft),
		errors.Is(err, service.ErrAccountInvalidDeleteRequestHard):
		respondWithError(w, http.StatusBadRequest, err.Error(), err)
	default:
		respondWithCode(w, http.StatusInternalServerError)
	}
}

func (h *AccountHandler) HandleRestoreAccount(w http.ResponseWriter, r *http.Request) {
	pathAccountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	err = h.svc.RestoreAccount(r.Context(), pathAccountID)
	if err == nil {
		respondWithText(w, http.StatusNoContent, "Account restored")
	}

	switch {
	case errors.Is(err, service.ErrAccountInvalidInputID):
		respondWithError(w, http.StatusBadRequest, err.Error(), err)
		return
	case errors.Is(err, service.ErrAccountInvalidRestoreRequest):
		respondWithCode(w, http.StatusNoContent)
		return
	default:
		respondWithCode(w, http.StatusInternalServerError)
	}
}
