package orm

import (
	"context"
	"database/sql"
)

// ContextDatabase is an optional capability implemented by PostgreSQL and SQLite.
// Database remains unchanged so other drivers and existing consumers still compile.
// WithContext returns a lightweight view sharing the original pool. The caller
// closes the original pool once; the view does not own a separate connection.
// Collection queries on this view return an empty result without ErrSQLNoRows;
// single-row queries still enforce their existing cardinality contract.
type ContextDatabase interface {
	Database
	WithContext(context.Context) Database
	BeginTransactionContext(context.Context, *sql.TxOptions) (Transaction, error)
	SQLDB() *sql.DB
	PingContext(context.Context) error
}

// SQLTransaction permits infrastructure such as River to enqueue on the exact
// same transaction. Native access bypasses ORM safeguards; it is not a new pool.
type SQLTransaction interface {
	Transaction
	SQLTx() *sql.Tx
}
