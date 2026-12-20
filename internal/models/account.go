package models

import (
	"time"

	"github.com/google/uuid"
)

type Account struct {
	ID          uuid.UUID `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	BudgetID    uuid.UUID `json:"budget_id"`
	AccountType string    `json:"account_type"`
	IsDeleted   bool      `json:"is_deleted"`
	Meta
}
