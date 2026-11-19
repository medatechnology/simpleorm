package sqlite

import (
	"context"
	"database/sql"
	orm "github.com/medatechnology/simpleorm"
)

var _ orm.ContextDatabase = (*sqliteImpl)(nil)
var _ orm.SQLTransaction = (*sqliteTransaction)(nil)

func (d *sqliteImpl) WithContext(ctx context.Context) orm.Database {
	clone := *d
	if ctx == nil {
		ctx = context.Background()
	}
	clone.ctx = ctx
	return &clone
}
func (d *sqliteImpl) context() context.Context {
	if d.ctx != nil {
		return d.ctx
	}
	return context.Background()
}
func (t *sqliteTransaction) context() context.Context {
	if t.ctx != nil {
		return t.ctx
	}
	return context.Background()
}
func (d *sqliteImpl) SQLDB() *sql.DB                        { return d.db }
func (t *sqliteTransaction) SQLTx() *sql.Tx                 { return t.tx }
func (d *sqliteImpl) PingContext(ctx context.Context) error { return d.db.PingContext(ctx) }
func (d *sqliteImpl) BeginTransactionContext(ctx context.Context, opts *sql.TxOptions) (orm.Transaction, error) {
	tx, err := d.db.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &sqliteTransaction{tx: tx, ctx: ctx}, nil
}
