package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/YouWantToPinch/pincher-api/internal/auth"
	db "github.com/YouWantToPinch/pincher-api/internal/database"
	"github.com/YouWantToPinch/pincher-api/internal/service"
	"github.com/google/uuid"
)

// ================= MIDDLEWARE ================= //

// middlewareHandleCORS handles preflight OPTIONS requests to
// tell browsers that cross-origin requests are permitted.
//
// By default, the API allows any origin. The ALLOWED_ORIGINS
// environment variable may be set to specify a whitelist as a
// string separated by commas.
func (cfg *APIConfig) middlewareHandleCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {

			w.Header().Set("Vary", "Origin")

			if len(cfg.origins) > 0 {
				// use origin whitelist
				if _, allowed := cfg.origins[origin]; allowed {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			} else {
				// allow any origins
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}

		} else {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, PATCH, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Auth-Transport, X-API-Key")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// middlewareAuthenticate authenticates an expected bearer JSON Web Token found in
// the Authorization header before passing off requests to another handler.
func (cfg *APIConfig) middlewareAuthenticate(next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenString, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "no token provided", err)
			return
		}
		validatedUserID, err := auth.ValidateJWT(tokenString, cfg.jwtSecret, "HS256")
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "invalid token provided", err)
			return
		}
		ctxUserID := service.CTXKey("user_id")
		ctx := context.WithValue(r.Context(), ctxUserID, validatedUserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// middlewareCheckClearance evaluates whether or not a user can perform
// the action that they intend to perform at a persmissions level,
// dependent on their member role within the budget in question.
func (cfg *APIConfig) middlewareCheckClearance(required BudgetMemberRole, next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		validatedUserID := getContextKeyValueAsUUID(r.Context(), "user_id")

		pathBudgetID, err := parseUUIDFromPath("budget_id", r)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "", err)
			return
		}

		callerRole, err := cfg.db.GetBudgetMemberRole(r.Context(), db.GetBudgetMemberRoleParams{
			BudgetID: pathBudgetID,
			UserID:   validatedUserID,
		})
		if err != nil {
			respondWithError(w, http.StatusForbidden, "user not found as member", err)
			return
		}

		callerBudgetMemberRole, err := BMRFromString(callerRole)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "invalid role", err)
			return
		}

		if callerBudgetMemberRole > required {
			respondWithError(w, http.StatusForbidden, "user does not have clearance for action", err)
			return
		}
		ctxBudgetID := service.CTXKey("budget_id")
		ctx := context.WithValue(r.Context(), ctxBudgetID, pathBudgetID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// middlewareValidateTxn validates transaction request payloads,
// then converts relevant resource names to their corresponding UUIDs where valid,
// in preparation for a database query to log or update the transaction.
func (cfg *APIConfig) middlewareValidateTxn(next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pathBudgetID := getContextKeyValueAsUUID(r.Context(), "budget_id")
		rqPayload, err := decodePayload[UpsertTransactionRqSchema](r)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "", err)
			return
		}
		validatedTxn, err := validateTxnInput(&rqPayload)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "", err)
			return
		}
		if validatedTxn.txnType == "NONE" {
			respondWithError(w, http.StatusInternalServerError, "transaction type could not be inferred", nil)
		}

		accountID, err := lookupResourceIDByName(r.Context(),
			db.GetBudgetAccountIDByNameParams{
				AccountName: rqPayload.AccountName,
				BudgetID:    pathBudgetID,
			}, cfg.db.GetBudgetAccountIDByName)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "could not get account by given name", err)
			return
		}
		validatedTxn.accountID = *accountID

		accountIDAndType, err := cfg.db.GetBudgetAccountIDAndTypeByName(r.Context(), db.GetBudgetAccountIDAndTypeByNameParams{
			AccountName: rqPayload.AccountName,
			BudgetID:    pathBudgetID,
		})
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "could not get account by given name", err)
			return
		}
		validatedTxn.accountID = accountIDAndType.ID

		if validatedTxn.isTransfer {
			transferAccountID, err := lookupResourceIDByName(r.Context(),
				db.GetBudgetAccountIDByNameParams{
					AccountName: rqPayload.TransferAccountName,
					BudgetID:    pathBudgetID,
				}, cfg.db.GetBudgetAccountIDByName)
			if err != nil {
				respondWithError(w, http.StatusBadRequest, "could not get transfer account by given name", err)
				return
			}
			validatedTxn.transferAccountID = *transferAccountID
			validatedTxn.payeeID = uuid.Nil
		} else {
			payeeID, err := lookupResourceIDByName(r.Context(),
				db.GetBudgetPayeeIDByNameParams{
					PayeeName: rqPayload.PayeeName,
					BudgetID:  pathBudgetID,
				}, cfg.db.GetBudgetPayeeIDByName)
			if err != nil {
				respondWithError(w, http.StatusBadRequest, "could not get payee by given name", err)
				return
			}
			validatedTxn.payeeID = *payeeID
			validatedTxn.transferAccountID = uuid.Nil
		}

		// convert names to IDs if needed
		for k, v := range rqPayload.Amounts {
			if _, ok := validatedTxn.amounts[k]; !ok {
				// validation already weeded this one out; move on to the next
				continue
			}
			if accountIDAndType.AccountType == "OFF_BUDGET" ||
				k == "TRANSFER" ||
				(k == "UNCATEGORIZED" && validatedTxn.txnType == "DEPOSIT") {
				// categories are not relevant
				continue
			}
			categoryID, err := lookupResourceIDByName(r.Context(),
				db.GetBudgetCategoryIDByNameParams{
					CategoryName: k,
					BudgetID:     pathBudgetID,
				}, cfg.db.GetBudgetCategoryIDByName)
			if err != nil {
				errMessage := "could not get category by given name for transaction split"
				if len(rqPayload.Amounts) > 1 {
					errMessage = "could not get category by given name for one or more transaction splits"
				}
				respondWithError(w, http.StatusBadRequest, errMessage, err)
				return
			}
			validatedTxn.amounts[categoryID.String()] = v
			delete(validatedTxn.amounts, k)
		}

		ctxValidatedTxn := service.CTXKey("validated_txn")
		ctx := context.WithValue(r.Context(), ctxValidatedTxn, validatedTxn)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ============== HELPERS =================

func getContextKeyValueAsUUID(ctx context.Context, key string) uuid.UUID {
	contextKeyValue, ok := ctx.Value(service.CTXKey(key)).(uuid.UUID)
	if !ok {
		slog.Warn("failed to retrieve key from context", slog.String("key", key))
		return uuid.Nil
	}
	return contextKeyValue
}

func getContextKeyValueAsTxn(ctx context.Context, key string) *validatedTxnPayload {
	contextKeyValue, ok := ctx.Value(service.CTXKey(key)).(*validatedTxnPayload)
	if !ok {
		slog.Warn("failed to retrieve key from context", slog.String("key", key))
		return nil
	}
	return contextKeyValue
}
