// Package api handles routes and their associated handlers
package api

import (
	"net/http"

	"github.com/YouWantToPinch/pincher-api/internal/handler"
	reg "github.com/YouWantToPinch/pincher-api/internal/registrar"
	"github.com/YouWantToPinch/pincher-api/internal/repository"
	"github.com/YouWantToPinch/pincher-api/internal/service"
)

func SetupMux(cfg *APIConfig) http.Handler {
	mux := http.NewServeMux()

	// middleware
	mdAuth := cfg.middlewareAuthenticate
	mdClear := cfg.middlewareCheckClearance
	mdValidateTxn := cfg.middlewareValidateTxn

	// REGISTER API HANDLERS
	// ======================

	r, err := reg.NewRegistrar(mux)
	if err != nil {
		panic(err)
	}

	admin, err := reg.NewBuilder("admin")
	if err != nil {
		panic(err)
	}
	api, err := reg.NewBuilder("api")
	if err != nil {
		panic(err)
	}

	// Admin & State
	r.Handle(
		admin.Build().Post().Add("reset"),
		cfg.handleDeleteAllUsers,
	)
	r.Handle(
		admin.Build().Get().Add("users"),
		cfg.handleGetAllUsers,
	)
	r.Handle(
		admin.Build().Get().Add("users").Add("count"),
		cfg.handleGetTotalUserCount,
	)
	r.Handle(
		api.Build().Get().Add("healthz"),
		cfg.handleReadiness,
	)

	// User layers
	userRepo := repository.NewPGUserRepository(cfg.Pool)
	userService := service.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userService)

	// User authentication
	r.Handle(
		api.Build().Post().Add("users"),
		userHandler.HandleCreateUser,
	)
	r.Handle(
		api.Build().Delete().Add("users"),
		mdAuth(userHandler.HandleDeleteUser),
	)
	r.Handle(
		api.Build().Put().Add("users"),
		mdAuth(userHandler.HandleUpdateUserCredentials),
	)
	r.Handle(
		api.Build().Post().Add("login"),
		cfg.handleLoginUser,
	)
	r.Handle(
		api.Build().Post().Add("refresh"),
		cfg.handleCheckRefreshToken,
	)
	r.Handle(
		api.Build().Post().Add("revoke"),
		cfg.handleRevokeRefreshToken,
	)
	// Budgets
	r.Handle(
		api.Build().Post().Budget().Col(),
		mdAuth(cfg.handleCreateBudget),
	)
	r.Handle(
		api.Build().Post().Budget().Member().Col(),
		mdAuth(mdClear(MANAGER, cfg.handleAddBudgetMemberWithRole)),
	)
	r.Handle(
		api.Build().Put().Budget(),
		mdAuth(mdClear(MANAGER, cfg.handleUpdateBudget)),
	)
	r.Handle(
		api.Build().Delete().Budget(),
		mdAuth(mdClear(ADMIN, cfg.handleDeleteBudget)),
	)
	r.Handle(
		api.Build().Delete().Budget().Member(),
		mdAuth(mdClear(MANAGER, cfg.handleRemoveBudgetMember)),
	)
	r.Handle(
		api.Build().Get().Budget().Col(),
		mdAuth(cfg.handleGetUserBudgets),
	)
	r.Handle(
		api.Build().Get().Budget(),
		mdAuth(mdClear(VIEWER, cfg.handleGetBudget)),
	)
	r.Handle(
		api.Build().Get().Budget().Add("capital"),
		mdAuth(mdClear(VIEWER, cfg.handleGetBudgetCapital)),
	)

	// GROUPS
	// Group layers
	groupRepo := repository.NewPGGroupRepository(cfg.Pool)
	groupService := service.NewGroupService(groupRepo)
	groupHandler := handler.NewGroupHandler(groupService)

	r.Handle(
		api.Build().Post().Budget().Group().Col(),
		mdAuth(mdClear(MANAGER, groupHandler.HandleCreateGroup)),
	)
	r.Handle(
		api.Build().Get().Budget().Group().Col(),
		mdAuth(mdClear(VIEWER, groupHandler.HandleGetGroups)),
	)
	r.Handle(
		api.Build().Get().Budget().Group(),
		mdAuth(mdClear(VIEWER, groupHandler.HandleGetGroup)),
	)
	r.Handle(
		api.Build().Put().Budget().Group(),
		mdAuth(mdClear(MANAGER, groupHandler.HandleUpdateGroup)),
	)
	r.Handle(
		api.Build().Delete().Budget().Group(),
		mdAuth(mdClear(MANAGER, groupHandler.HandleDeleteGroup)),
	)

	// CATEGORIES
	// Category layers
	categoryRepo := repository.NewPGCategoryRepository(cfg.Pool)
	categoryService := service.NewCategoryService(categoryRepo)
	categoryHandler := handler.NewCategoryHandler(categoryService)

	r.Handle(
		api.Build().Post().Budget().Category().Col(),
		mdAuth(mdClear(MANAGER, categoryHandler.HandleCreateCategory)),
	)
	r.Handle(
		api.Build().Get().Budget().Category().Col(),
		mdAuth(mdClear(VIEWER, categoryHandler.HandleGetCategories)),
	)
	r.Handle(
		api.Build().Get().Budget().Category(),
		mdAuth(mdClear(VIEWER, categoryHandler.HandleGetCategory)),
	)
	r.Handle(
		api.Build().Put().Budget().Category(),
		mdAuth(mdClear(MANAGER, categoryHandler.HandleUpdateCategory)),
	)
	r.Handle(
		api.Build().Delete().Budget().Category(),
		mdAuth(mdClear(MANAGER, categoryHandler.HandleDeleteCategory)),
	)
	// PAYEES
	// Payee layers
	payeeRepo := repository.NewPGPayeeRepository(cfg.Pool)
	payeeService := service.NewPayeeService(payeeRepo)
	payeeHandler := handler.NewPayeeHandler(payeeService)
	r.Handle(
		api.Build().Post().Budget().Payee().Col(),
		mdAuth(mdClear(CONTRIBUTOR, payeeHandler.HandleCreatePayee)),
	)
	r.Handle(
		api.Build().Get().Budget().Payee().Col(),
		mdAuth(mdClear(VIEWER, payeeHandler.HandleGetPayees)),
	)
	r.Handle(
		api.Build().Get().Budget().Payee(),
		mdAuth(mdClear(VIEWER, payeeHandler.HandleGetPayee)),
	)
	r.Handle(
		api.Build().Put().Budget().Payee(),
		mdAuth(mdClear(MANAGER, payeeHandler.HandleUpdatePayee)),
	)
	r.Handle(
		api.Build().Delete().Budget().Payee(),
		mdAuth(mdClear(CONTRIBUTOR, payeeHandler.HandleDeletePayee)),
	)
	// ACCOUNTS
	// Account layers
	accountRepo := repository.NewPGAccountRepository(cfg.Pool)
	accountService := service.NewAccountService(accountRepo)
	accountHandler := handler.NewAccountHandler(accountService)
	r.Handle(
		api.Build().Post().Budget().Account().Col(),
		mdAuth(mdClear(CONTRIBUTOR, accountHandler.HandleCreateAccount)),
	)
	r.Handle(
		api.Build().Get().Budget().Account().Col(),
		mdAuth(mdClear(VIEWER, accountHandler.HandleGetAccounts)),
	)
	r.Handle(
		api.Build().Get().Budget().Account(),
		mdAuth(mdClear(VIEWER, accountHandler.HandleGetAccount)),
	)
	r.Handle(
		api.Build().Get().Budget().Account().Add("capital"),
		mdAuth(mdClear(VIEWER, accountHandler.HandleGetAccountCapital)),
	)
	r.Handle(
		api.Build().Put().Budget().Account(),
		mdAuth(mdClear(MANAGER, accountHandler.HandleUpdateAccount)),
	)
	r.Handle(
		api.Build().Patch().Budget().Account(),
		mdAuth(mdClear(MANAGER, accountHandler.HandleRestoreAccount)),
	)
	r.Handle(
		api.Build().Delete().Budget().Account(),
		mdAuth(mdClear(MANAGER, accountHandler.HandleDeleteAccount)),
	)
	// Transactions
	r.Handle(
		api.Build().Post().Budget().Transaction().Col(),
		mdAuth(mdClear(CONTRIBUTOR, mdValidateTxn(cfg.handleLogTransaction))),
	)
	r.Handle(
		api.Build().Get().Budget().Transaction().Col(),
		mdAuth(mdClear(VIEWER, cfg.handleGetTransactions)),
	)
	r.Handle(
		api.Build().Get().Budget().Transaction().Col().Add("details"),
		mdAuth(mdClear(VIEWER, cfg.handleGetTransactions)),
	)
	r.Handle(
		api.Build().Get().Budget().Transaction(),
		mdAuth(mdClear(VIEWER, cfg.handleGetTransaction)),
	)
	r.Handle(
		api.Build().Get().Budget().Transaction().Add("details"),
		mdAuth(mdClear(VIEWER, cfg.handleGetTransaction)),
	)
	r.Handle(
		api.Build().Get().Budget().Transaction().Add("splits"),
		mdAuth(mdClear(VIEWER, cfg.handleGetTransactionSplits)),
	)
	r.Handle(
		api.Build().Put().Budget().Transaction(),
		mdAuth(mdClear(MANAGER, mdValidateTxn(cfg.handleUpdateTransaction))),
	)
	r.Handle(
		api.Build().Delete().Budget().Transaction(),
		mdAuth(mdClear(MANAGER, cfg.handleDeleteTransaction)),
	)

	// Dollar Assignment
	r.Handle(
		api.Build().Post().Budget().Month().Category().Col(),
		mdAuth(mdClear(MANAGER, cfg.handleAssignAmountToCategory)),
	)
	r.Handle(
		api.Build().Put().Budget().Month().Category().Col(),
		mdAuth(mdClear(MANAGER, cfg.handleAssignAmountToCategory)),
	)
	// Reporting
	r.Handle(
		api.Build().Get().Budget().Month().Category(),
		mdAuth(mdClear(VIEWER, cfg.handleGetMonthCategoryReport)),
	)
	r.Handle(
		api.Build().Get().Budget().Month().Category().Col(),
		mdAuth(mdClear(VIEWER, cfg.handleGetMonthCategories)),
	)
	r.Handle(
		api.Build().Get().Budget().Month().Group(),
		mdAuth(mdClear(VIEWER, cfg.handleGetMonthGroupReport)),
	)
	r.Handle(
		api.Build().Get().Budget().Month().Group().Col(),
		mdAuth(mdClear(VIEWER, cfg.handleGetMonthGroups)),
	)
	r.Handle(
		api.Build().Get().Budget().Month(),
		mdAuth(mdClear(VIEWER, cfg.handleGetMonthReport)),
	)

	handler := cfg.middlewareHandleCORS(mux)

	return handler
}
