package models

import (
	"fmt"
	"testing"
)

func Test_TxnType(t *testing.T) {
	t.Run("IsTransfer method", func(t *testing.T) {
		tests := []struct {
			name   string
			input  TxnType
			expect bool
		}{
			{
				name:   "Is Transfer: TRANSFER_TO",
				input:  TxnTypeTransferTo,
				expect: true,
			},
			{
				name:   "Is Transfer: TRANSFER_FROM",
				input:  TxnTypeTransferFrom,
				expect: true,
			},
			{
				name:   "Not Transfer: TRANSFER",
				input:  "TRANSFER",
				expect: false,
			},
			{
				name:   "Not Transfer: WITHDRAWAL",
				input:  TxnTypeWithdrawal,
				expect: false,
			},
			{
				name:   "Not Transfer: DEPOSIT",
				input:  TxnTypeDeposit,
				expect: false,
			},
			{
				name:   "Not Transfer: NONE",
				input:  TxnTypeNone,
				expect: false,
			},
			{
				name:   "Not Transfer: UNKNOWN",
				input:  "UNKNOWN",
				expect: false,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				actual := tt.input.IsTransfer()
				if actual != tt.expect {
					t.Errorf("want: %v | actual: %v", tt.expect, actual)
				}
			})
		}
	})

	t.Run("Invert method", func(t *testing.T) {
		tests := []struct {
			name   string
			input  TxnType
			expect TxnType
		}{
			{
				name:   fmt.Sprintf("%s -> %s", TxnTypeTransferTo, TxnTypeTransferFrom),
				input:  TxnTypeTransferTo,
				expect: TxnTypeTransferFrom,
			},
			{
				name:   fmt.Sprintf("%s -> %s", TxnTypeTransferFrom, TxnTypeTransferTo),
				input:  TxnTypeTransferFrom,
				expect: TxnTypeTransferTo,
			},
			{
				name:   fmt.Sprintf("%s; return input unchanged", TxnTypeWithdrawal),
				input:  TxnTypeDeposit,
				expect: TxnTypeDeposit,
			},
			{
				name:   fmt.Sprintf("%s; return input unchanged", TxnTypeWithdrawal),
				input:  TxnTypeWithdrawal,
				expect: TxnTypeWithdrawal,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				actual := tt.input.Invert()
				if actual != tt.expect {
					t.Errorf("want: %v | actual: %v", tt.expect, actual)
				}
			})
		}
	})
}
