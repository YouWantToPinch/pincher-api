package api

import (
	"net/http"
	"time"

	db "github.com/YouWantToPinch/pincher-api/internal/database"
)

func (cfg *APIConfig) handleAddAccount(w http.ResponseWriter, r *http.Request) {
	type rqSchema struct {
		AccountType string `json:"account_type"`
		Meta
	}

	rqPayload, err := decodePayload[rqSchema](r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}

	if rqPayload.Name == "" {
		respondWithError(w, http.StatusBadRequest, "name not provided", nil)
		return
	}

	if rqPayload.AccountType != "ON_BUDGET" && rqPayload.AccountType != "OFF_BUDGET" {
		respondWithError(w, http.StatusBadRequest, "invalid account type", nil)
		return
	}

	pathBudgetID := getContextKeyValueAsUUID(r.Context(), "budget_id")

	dbAccount, err := cfg.db.CreateAccount(r.Context(), db.CreateAccountParams{
		BudgetID:    pathBudgetID,
		AccountType: rqPayload.AccountType,
		Name:        rqPayload.Name,
		Notes:       rqPayload.Notes,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "could not create account", err)
		return
	}

	rspPayload := Account{
		ID:          dbAccount.ID,
		CreatedAt:   dbAccount.CreatedAt,
		UpdatedAt:   dbAccount.UpdatedAt,
		AccountType: dbAccount.AccountType,
		IsDeleted:   dbAccount.IsDeleted,
		Meta: Meta{
			Name:  dbAccount.Name,
			Notes: dbAccount.Notes,
		},
	}

	respondWithJSON(w, http.StatusCreated, rspPayload)
}

func (cfg *APIConfig) handleGetAccounts(w http.ResponseWriter, r *http.Request) {
	pathBudgetID := getContextKeyValueAsUUID(r.Context(), "budget_id")
	dbAccounts, err := cfg.db.GetBudgetAccounts(r.Context(), pathBudgetID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "could not retrieve budget accounts", err)
		return
	}

	viewDeleted := r.URL.Query().Has("deleted")

	var accounts []Account
	for _, account := range dbAccounts {
		if account.IsDeleted != viewDeleted {
			continue
		}
		accounts = append(accounts, Account{
			ID:          account.ID,
			CreatedAt:   account.CreatedAt,
			UpdatedAt:   account.UpdatedAt,
			BudgetID:    account.BudgetID,
			AccountType: account.AccountType,
			IsDeleted:   account.IsDeleted,
			Meta: Meta{
				Name:  account.Name,
				Notes: account.Notes,
			},
		})
	}

	type rspSchema struct {
		Accounts []Account `json:"data"`
	}

	rspPayload := rspSchema{
		Accounts: accounts,
	}

	respondWithJSON(w, http.StatusOK, rspPayload)
}

func (cfg *APIConfig) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	pathAccountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	dbAccount, err := cfg.db.GetAccountByID(r.Context(), pathAccountID)
	if err != nil {
		respondWithError(w, http.StatusNotFound, "could not get account", err)
		return
	}

	rspPayload := Account{
		ID:          dbAccount.ID,
		CreatedAt:   dbAccount.CreatedAt,
		UpdatedAt:   dbAccount.UpdatedAt,
		BudgetID:    dbAccount.BudgetID,
		AccountType: dbAccount.AccountType,
		IsDeleted:   dbAccount.IsDeleted,
		Meta: Meta{
			Name:  dbAccount.Name,
			Notes: dbAccount.Notes,
		},
	}

	respondWithJSON(w, http.StatusCreated, rspPayload)
}

func (cfg *APIConfig) handleGetBudgetAccountCapital(w http.ResponseWriter, r *http.Request) {
	pathAccountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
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

	capitalAmount, err := cfg.db.GetBudgetAccountCapital(r.Context(), db.GetBudgetAccountCapitalParams{
		AccountID: pathAccountID,
		MonthID:   parsedMaxMonth,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "could not calculate budget account capital", err)
		return
	}

	type rspSchema struct {
		Capital int64 `json:"capital"`
	}

	rspPayload := rspSchema{
		Capital: capitalAmount,
	}

	respondWithJSON(w, http.StatusOK, rspPayload)
}

func (cfg *APIConfig) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	pathAccountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	type rqSchema struct {
		Meta
	}

	rqPayload, err := decodePayload[rqSchema](r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}

	_, err = cfg.db.UpdateAccount(r.Context(), db.UpdateAccountParams{
		ID:    pathAccountID,
		Name:  rqPayload.Name,
		Notes: rqPayload.Notes,
	})
	if err != nil {
		respondWithError(w, http.StatusConflict, "could not update account", err)
		return
	}

	respondWithCode(w, http.StatusNoContent)
}

func (cfg *APIConfig) handleRestoreAccount(w http.ResponseWriter, r *http.Request) {
	pathAccountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	err = cfg.db.RestoreAccount(r.Context(), pathAccountID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "could not restore account", err)
		return
	}

	respondWithText(w, http.StatusOK, "Account restored")
}

func (cfg *APIConfig) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	type rqSchema struct {
		DeleteHard bool `json:"delete_hard"`
	}

	rqPayload, err := decodePayload[rqSchema](r)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "", err)
		return
	}

	pathAccountID, err := parseUUIDFromPath("account_id", r)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "", err)
		return
	}

	dbAccount, err := cfg.db.GetAccountByID(r.Context(), pathAccountID)
	if err != nil {
		respondWithError(w, http.StatusNotFound, "could not get account", err)
		return
	}

	pathBudgetID := getContextKeyValueAsUUID(r.Context(), "budget_id")
	if pathBudgetID != dbAccount.BudgetID {
		respondWithCode(w, http.StatusForbidden)
		return
	}

	if !rqPayload.DeleteHard {
		if dbAccount.IsDeleted {
			respondWithText(w, http.StatusOK, "Account already soft-deleted.")
			return
		}
		err = cfg.db.DeleteAccountSoft(r.Context(), pathAccountID)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "could not soft-delete account", nil)
			return
		}
		respondWithText(w, http.StatusOK, "Account soft-deleted; it may be restored")
		return
	} else {
		if !dbAccount.IsDeleted {
			respondWithError(w, http.StatusBadRequest, "request for hard delete ignored (soft is required first)", nil)
			return
		}

		err = cfg.db.DeleteAccountHard(r.Context(), pathAccountID)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "could not delete account", err)
			return
		}
		respondWithCode(w, http.StatusNoContent)
		return
	}
}
