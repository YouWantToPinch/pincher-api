package service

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
				expect: TxnTypeWithdrawal,
			},
			{
				name:   fmt.Sprintf("%s; return input unchanged", TxnTypeWithdrawal),
				input:  TxnTypeWithdrawal,
				expect: TxnTypeDeposit,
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

func Test_AmountMapping(t *testing.T) {
	t.Run("Total method", func(t *testing.T) {
		tests := []struct {
			name   string
			expect int64
			input  AmountMapping
		}{
			{
				name:   "1 + 1 = 2",
				input:  map[string]int64{"Category1": 1, "Category2": 1},
				expect: 2,
			},
			{
				name:   "1 + 3 + 5 + 42 = 51",
				input:  map[string]int64{"Category1": 1, "Category2": 3, "Category3": 5, "Category4": 42},
				expect: 51,
			},
			{
				name:   "-1 + -3 + -5 + -42 = -51",
				input:  map[string]int64{"Category1": -1, "Category2": -3, "Category3": -5, "Category4": -42},
				expect: -51,
			},
			{
				name:   "-1 + 3 + -5 + 42 = 39",
				input:  map[string]int64{"Category1": -1, "Category2": 3, "Category3": -5, "Category4": 42},
				expect: 39,
			},
			{
				name:   "empty map zero",
				input:  map[string]int64{},
				expect: 0,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				actual := tt.input.Total()
				if actual != tt.expect {
					t.Errorf("want: %v | acatual: %v", tt.expect, actual)
				}
			})
		}
	})

	t.Run("Invert method", func(t *testing.T) {
		tests := []struct {
			input  AmountMapping
			expect AmountMapping
			name   string
		}{
			{
				name:   "Zero len map returns identical",
				input:  map[string]int64{},
				expect: map[string]int64{},
			},
			{
				name:   "Positives -> Negatives",
				input:  map[string]int64{"Category1": 1, "Category2": 3, "Category3": 5, "Category4": 42},
				expect: map[string]int64{"Category1": -1, "Category2": -3, "Category3": -5, "Category4": -42},
			},
			{
				name:   "Negatives -> Positives",
				input:  map[string]int64{"Category1": -1, "Category2": -3, "Category3": -5, "Category4": -42},
				expect: map[string]int64{"Category1": 1, "Category2": 3, "Category3": 5, "Category4": 42},
			},
			{
				// NOTE: validateTxn function should return an error on mixed signs when validating amounts.
				// Still, this is a good sanity-check test for this unit.
				name:   "Mixed signs invert",
				input:  map[string]int64{"Category1": -1, "Category2": 3, "Category3": -5, "Category4": 42},
				expect: map[string]int64{"Category1": 1, "Category2": -3, "Category3": 5, "Category4": -42},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if len(tt.expect) != len(tt.input) {
					t.Errorf("unexpected map length; want: %v | actual: %v", len(tt.input), len(tt.expect))
				}
				inverted := tt.input.Invert()
				for k, v := range tt.input {
					if tt.expect[k] != inverted[k] {
						t.Errorf("for key %v in expected map; want: %v | actual: %v", k, -v, tt.expect[k])
					}
				}
			})
		}
	})
}
