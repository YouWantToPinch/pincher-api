-- name: LogTransaction :one
INSERT INTO transactions (
    id, created_at, updated_at, budget_id, logger_id,
    account_id, transaction_type, transaction_date,
    payee_id, notes, cleared)
VALUES (
    gen_random_uuid(),
    DEFAULT,
    DEFAULT,
    @budget_id,
    @logger_id,
    @account_id,
    @transaction_type,
    @transaction_date,
    @payee_id,
    @notes,
    @cleared
)
RETURNING *;

-- name: LogTransactionSplits :many
INSERT INTO transaction_splits (id, transaction_id, category_id, amount)
SELECT
  gen_random_uuid(),
  @transaction_id::uuid,
  CASE
    WHEN t.transaction_type ILIKE '%TRANSFER%' OR a.account_type ILIKE '%OFF_BUDGET%' THEN NULL
    WHEN t.transaction_type ILIKE '%DEPOSIT%' AND key ILIKE '%UNCATEGORIZED%' THEN NULL
    ELSE key::uuid
  END,
  value::integer
FROM json_each_text(@amounts::json)
JOIN transactions t ON t.id = @transaction_id::uuid
JOIN accounts a ON t.account_id = a.id
RETURNING *;

-- name: LogAccountTransfer :exec
INSERT INTO account_transfers (from_transaction_id, to_transaction_id)
VALUES (
    @from_transaction_id::uuid,
    @to_transaction_id::uuid
)
RETURNING *;

-- name: GetTransactionDetails :many
WITH params AS (
  SELECT
    @budget_id::uuid AS budget_id,
    NULLIF(sqlc.narg('account_name')::text, '') AS account_name,
    NULLIF(sqlc.narg('payee_name')::text, '') AS payee_name,
    NULLIF(sqlc.narg('category_name')::text, '') AS category_name,
    sqlc.narg('start_date')::date AS start_date,
    sqlc.narg('end_date')::date AS end_date
)
SELECT td.*
FROM transaction_details td
JOIN transactions t ON td.id = t.id
CROSS JOIN params p
WHERE
  t.budget_id = p.budget_id
  AND (p.account_name IS NULL OR td.account_name ILIKE '%' || p.account_name || '%')
  AND (p.payee_name IS NULL OR td.payee_name ILIKE '%' || p.payee_name || '%')
  AND (
    p.category_name IS NULL
    OR EXISTS (
      SELECT 1
      FROM jsonb_object_keys(td.splits) AS cat_name
      WHERE cat_name ILIKE '%' || p.category_name || '%'
    )
  )
  AND (p.start_date IS NULL OR td.transaction_date >= p.start_date)
  AND (p.end_date IS NULL OR td.transaction_date <= p.end_date)
ORDER BY td.transaction_date DESC;

-- name: GetTransactions :many
WITH params AS (
  SELECT
    @budget_id::uuid AS budget_id,
    NULLIF(sqlc.narg('account_name')::text, '') AS account_name,
    NULLIF(sqlc.narg('payee_name')::text, '') AS payee_name,
    NULLIF(sqlc.narg('category_name')::text, '') AS category_name,
    sqlc.narg('start_date')::date AS start_date,
    sqlc.narg('end_date')::date AS end_date
)
SELECT t.*
FROM transactions t
CROSS JOIN params p
LEFT JOIN accounts a ON t.account_id = a.id
LEFT JOIN payees py ON t.payee_id = py.id
WHERE
  t.budget_id = p.budget_id
  AND (p.account_name IS NULL OR a.name ILIKE '%' || p.account_name || '%')
  AND (p.payee_name IS NULL OR py.name ILIKE '%' || p.payee_name || '%')
  AND (
    p.category_name IS NULL
    OR EXISTS (
      SELECT 1
      FROM transaction_splits ts
      JOIN categories c ON ts.category_id = c.id
      WHERE ts.transaction_id = t.id
        AND c.name ILIKE '%' || p.category_name || '%'
    )
  )
  AND (p.start_date IS NULL OR t.transaction_date >= p.start_date)
  AND (p.end_date IS NULL OR t.transaction_date <= p.end_date)
ORDER BY t.transaction_date DESC;

-- name: GetSplitsByTransactionID :many
SELECT *
FROM transaction_splits
WHERE transaction_id = $1;

-- name: GetTransactionByID :one
SELECT *
FROM transactions
WHERE id = $1;

-- name: GetTransactionDetailsByID :one
SELECT *
FROM transaction_details
WHERE id = $1;

-- name: UpdateTransaction :one
UPDATE transactions t
SET
  updated_at = NOW(),
  account_id = @account_id,
  transaction_type = @transaction_type,
  transaction_date = @transaction_date,
  payee_id = @payee_id,
  notes = @notes,
  cleared = @cleared
WHERE t.id = @transaction_id
RETURNING *;

-- name: DeleteTransactionSplits :exec
  DELETE FROM transaction_splits
  WHERE transaction_id = @transaction_id;

-- name: GetLinkedTransaction :one
SELECT t.*
FROM transactions t
JOIN account_transfers at
  ON (t.id = at.to_transaction_id AND at.from_transaction_id = $1)
     OR (t.id = at.from_transaction_id AND at.to_transaction_id = $1);

-- name: DeleteTransaction :exec
DELETE
FROM transactions
WHERE id = $1;
