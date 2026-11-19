package postgres

import (
	"context"
	"database/sql"
	orm "github.com/medatechnology/simpleorm"
)

var _ orm.ContextDatabase = (*postgres)(nil)
var _ orm.SQLTransaction = (*postgresTransaction)(nil)

func (d *postgres) WithContext(ctx context.Context) orm.Database {
	clone := *d
	if ctx == nil {
		ctx = context.Background()
	}
	clone.ctx = ctx
	return &clone
}
func (d *postgres) context() context.Context {
	if d.ctx != nil {
		return d.ctx
	}
	return context.Background()
}
func (t *postgresTransaction) context() context.Context {
	if t.ctx != nil {
		return t.ctx
	}
	return context.Background()
}
func (d *postgres) SQLDB() *sql.DB                        { return d.db }
func (t *postgresTransaction) SQLTx() *sql.Tx             { return t.tx }
func (d *postgres) PingContext(ctx context.Context) error { return d.db.PingContext(ctx) }
func (d *postgres) BeginTransactionContext(ctx context.Context, opts *sql.TxOptions) (orm.Transaction, error) {
	tx, err := d.db.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &postgresTransaction{tx: tx, ctx: ctx}, nil
}

func (d *postgres) exec(query string, args ...interface{}) (sql.Result, error) {
	if len(args) > 0 {
		query = convertToPostgreSQLPlaceholders(query)
	}
	return d.db.ExecContext(d.context(), query, args...)
}

func (d *postgres) query(query string, args ...interface{}) (*sql.Rows, error) {
	if len(args) > 0 {
		query = convertToPostgreSQLPlaceholders(query)
	}
	return d.db.QueryContext(d.context(), query, args...)
}

func (d *postgres) queryRow(query string, args ...interface{}) *sql.Row {
	if len(args) > 0 {
		query = convertToPostgreSQLPlaceholders(query)
	}
	return d.db.QueryRowContext(d.context(), query, args...)
}

func (t *postgresTransaction) exec(query string, args ...interface{}) (sql.Result, error) {
	if len(args) > 0 {
		query = convertToPostgreSQLPlaceholders(query)
	}
	return t.tx.ExecContext(t.context(), query, args...)
}

func (t *postgresTransaction) query(query string, args ...interface{}) (*sql.Rows, error) {
	if len(args) > 0 {
		query = convertToPostgreSQLPlaceholders(query)
	}
	return t.tx.QueryContext(t.context(), query, args...)
}

func (t *postgresTransaction) queryRow(query string, args ...interface{}) *sql.Row {
	if len(args) > 0 {
		query = convertToPostgreSQLPlaceholders(query)
	}
	return t.tx.QueryRowContext(t.context(), query, args...)
}
