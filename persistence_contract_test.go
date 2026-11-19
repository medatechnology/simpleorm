package orm_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	orm "github.com/medatechnology/simpleorm"
	"github.com/medatechnology/simpleorm/postgres"
	"github.com/medatechnology/simpleorm/sqlite"
)

func contractDatabase(t *testing.T, engine string) orm.ContextDatabase {
	t.Helper()
	var db orm.Database
	var err error
	if engine == "sqlite" {
		db, err = sqlite.NewDatabase(sqlite.SqliteConfig{Path: filepath.Join(t.TempDir(), "contract.db"), WAL: true, MaxOpenConns: 1, MaxIdleConns: 1})
	} else {
		dsn := os.Getenv("SIMPLEORM_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("SIMPLEORM_TEST_POSTGRES_DSN not configured; PostgreSQL integration not run")
		}
		cfg, e := postgres.ParseDSN(dsn)
		if e != nil {
			t.Fatal("invalid test PostgreSQL configuration")
		}
		db, err = postgres.NewDatabase(*cfg)
	}
	if err != nil {
		t.Fatal(err)
	}
	capable, ok := db.(orm.ContextDatabase)
	if !ok {
		t.Fatal("context/native SQL capability missing")
	}
	t.Cleanup(func() { capable.SQLDB().Close() })
	return capable
}

func TestPersistenceContract(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			cap := contractDatabase(t, engine)
			db := cap.WithContext(context.Background())
			name := fmt.Sprintf("contract_%d", time.Now().UnixNano())
			idType, binaryType := "TEXT", "BLOB"
			if engine == "postgres" {
				idType, binaryType = "UUID", "BYTEA"
			}
			create := fmt.Sprintf("CREATE TABLE %s (id %s PRIMARY KEY, value TEXT NOT NULL UNIQUE, payload %s)", name, idType, binaryType)
			if r := db.ExecOneSQL(create); r.Error != nil {
				t.Fatal(r.Error)
			}
			t.Cleanup(func() { cap.SQLDB().Exec("DROP TABLE IF EXISTS " + name) })
			id := "b5f4d968-a91d-4e2b-9fb5-f339e17b98cb"
			bytes := []byte("valid-utf8-binary-hash")
			r := db.InsertOneDBRecord(orm.DBRecord{TableName: name, Data: map[string]interface{}{"id": id, "value": "first", "payload": bytes}}, false)
			if r.Error != nil || r.RowsAffected != 1 {
				t.Fatalf("UUID insert failed: %+v", r)
			}
			if engine == "postgres" && r.InsertedID != id {
				t.Fatalf("returned UUID lost: %v", r.InsertedID)
			}
			one, err := db.SelectOnlyOneSQLParameterized(orm.ParametereizedSQL{Query: "SELECT value, payload FROM " + name + " WHERE id = ?", Values: []interface{}{id}})
			if err != nil || one.Data["value"] != "first" {
				t.Fatalf("portable lookup: %v %v", one, err)
			}
			blob, ok := one.Data["payload"].([]byte)
			if !ok || string(blob) != string(bytes) {
				t.Fatalf("binary converted to text or corrupted: %T %v", one.Data["payload"], one.Data["payload"])
			}
			rows, err := db.SelectManyWithCondition(name, &orm.Condition{Field: "value", Operator: "=", Value: "absent"})
			if err != nil || len(rows) != 0 {
				t.Fatalf("collection empty semantics: %v %v", rows, err)
			}
			if _, err := db.SelectOnlyOneSQL("SELECT * FROM " + name + " WHERE 1=0"); !errors.Is(err, orm.ErrSQLNoRows) {
				t.Fatalf("single row cardinality: %v", err)
			}
			if r := db.ExecOneSQLParameterized(orm.ParametereizedSQL{Query: "UPDATE " + name + " SET value=? WHERE id=?", Values: []interface{}{"changed", id}}); r.Error != nil || r.RowsAffected != 1 {
				t.Fatalf("portable update: %+v", r)
			}
			if _, err := db.SelectOneSQLParameterized(orm.ParametereizedSQL{Query: "SELECT '?' AS literal, ? AS parameter", Values: []interface{}{"safe"}}); err != nil {
				t.Fatalf("quoted placeholder: %v", err)
			}

			// A later batch failure must roll back the preceding successful statement.
			second := "b5f4d968-a91d-4e2b-9fb5-f339e17b98cc"
			_, err = db.ExecManySQLParameterized([]orm.ParametereizedSQL{
				{Query: "INSERT INTO " + name + " (id,value) VALUES (?,?)", Values: []interface{}{second, "batch"}},
				{Query: "INSERT INTO " + name + " (id,value) VALUES (?,?)", Values: []interface{}{second, "duplicate"}},
			})
			if err == nil {
				t.Fatal("duplicate batch accepted")
			}
			checkCount(t, db, name, 1)
			_, err = db.ExecManySQL([]string{"UPDATE " + name + " SET value='must_rollback'", "INSERT INTO missing_contract_table VALUES (1)"})
			if err == nil {
				t.Fatal("invalid batch accepted")
			}
			kept, err := db.SelectOnlyOneSQL("SELECT value FROM " + name)
			if err != nil || kept.Data["value"] != "changed" {
				t.Fatal("raw batch committed partially")
			}

			for _, commit := range []bool{false, true} {
				ctx, cancel := context.WithCancel(context.Background())
				tx, err := cap.BeginTransactionContext(ctx, nil)
				if err != nil {
					cancel()
					t.Fatal(err)
				}
				native, ok := tx.(orm.SQLTransaction)
				if !ok {
					t.Fatal("native transaction capability missing")
				}
				if r := tx.ExecOneSQLParameterized(orm.ParametereizedSQL{Query: "UPDATE " + name + " SET value=? WHERE id=?", Values: []interface{}{"via_tx", id}}); r.Error != nil {
					t.Fatal(r.Error)
				}
				// Infrastructure can write through the SAME native transaction (as River does).
				statement := "INSERT INTO " + name + " (id,value) VALUES (?,?)"
				if engine == "postgres" {
					statement = "INSERT INTO " + name + " (id,value) VALUES ($1,$2)"
				}
				if _, err := native.SQLTx().ExecContext(ctx, statement, second, "native_job"); err != nil {
					t.Fatal(err)
				}
				if commit {
					err = tx.Commit()
				} else {
					err = tx.Rollback()
				}
				cancel()
				if err != nil {
					t.Fatal(err)
				}
				count := int64(1)
				if commit {
					count = 2
				}
				checkCount(t, db, name, count)
			}

			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, err = db.(orm.ContextDatabase).WithContext(ctx).SelectOneSQL("SELECT 1")
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("query ignores cancellation: %v", err)
			}
			if _, err := cap.BeginTransactionContext(ctx, nil); !errors.Is(err, context.Canceled) {
				t.Fatalf("begin ignores cancellation: %v", err)
			}

			txctx, stop := context.WithCancel(context.Background())
			tx, err := cap.BeginTransactionContext(txctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if r := tx.ExecOneSQL("DELETE FROM " + name); r.Error != nil {
				t.Fatal(r.Error)
			}
			stop()
			if err := tx.Commit(); err == nil {
				t.Fatal("cancelled transaction committed")
			}
			_ = tx.Rollback()
			checkCount(t, db, name, 2)

			slow := "WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<1000000000) SELECT sum(x) FROM n"
			if engine == "postgres" {
				slow = "SELECT pg_sleep(5)"
			}
			deadline, done := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer done()
			start := time.Now()
			_, err = cap.WithContext(deadline).SelectOneSQL(slow)
			if err == nil || time.Since(start) > 2*time.Second {
				t.Fatalf("running query deadline not enforced: %v", err)
			}

			bad := orm.DBRecord{TableName: name, Data: map[string]interface{}{"id) VALUES (1); DROP TABLE x;--": "bad"}}
			if r := db.InsertOneDBRecord(bad, false); r.Error == nil {
				t.Fatal("unsafe insert identifier accepted")
			}
			checkCount(t, db, name, 2)
		})
	}
}

func checkCount(t *testing.T, db orm.Database, table string, want int64) {
	t.Helper()
	row, err := db.SelectOnlyOneSQL("SELECT count(*) AS n FROM " + table)
	if err != nil || row.Data["n"] != want {
		t.Fatalf("count=%v, want %d: %v", row.Data, want, err)
	}
}

func TestConditionRejectsStructuralInjection(t *testing.T) {
	for _, c := range []*orm.Condition{
		{Field: "id", Operator: "=", Value: 1, Logic: "OR 1=1 --"},
		{OrderBy: []string{"id; DROP TABLE users"}},
		{GroupBy: []string{"id) --"}},
	} {
		if _, _, err := c.ToSelectString("users"); err == nil {
			t.Fatalf("unsafe condition accepted: %+v", c)
		}
	}
}

func TestBatchValidationRejectsMismatchedStructure(t *testing.T) {
	first := orm.DBRecord{TableName: "users", Data: map[string]interface{}{"id": 1, "name": "first"}}
	for _, second := range []orm.DBRecord{
		{TableName: "other", Data: map[string]interface{}{"id": 2, "name": "second"}},
		{TableName: "users", Data: map[string]interface{}{"id": 2, "different": "second"}},
		{TableName: "users", Data: map[string]interface{}{"id": 2}},
	} {
		if err := orm.ValidateInsertBatch([]orm.DBRecord{first, second}); err == nil {
			t.Fatal("mismatched batch accepted")
		}
	}
}

func TestSQLiteBulkInsertRollsBackEarlierChunks(t *testing.T) {
	cap := contractDatabase(t, "sqlite")
	db := cap.WithContext(context.Background())
	if r := db.ExecOneSQL("CREATE TABLE bulk_contract (id INTEGER PRIMARY KEY)"); r.Error != nil {
		t.Fatal(r.Error)
	}
	rows := make([]orm.DBRecord, orm.MAX_MULTIPLE_INSERTS+1)
	for i := range rows {
		rows[i] = orm.DBRecord{TableName: "bulk_contract", Data: map[string]interface{}{"id": i}}
	}
	rows[len(rows)-1].Data["id"] = 0
	if _, err := db.InsertManyDBRecordsSameTable(rows, false); err == nil {
		t.Fatal("duplicate bulk insert accepted")
	}
	checkCount(t, db, "bulk_contract", 0)
}

func TestPostgresGeneratedIDsAndLegacyEmptyResults(t *testing.T) {
	cap := contractDatabase(t, "postgres")
	name := fmt.Sprintf("id_contract_%d", time.Now().UnixNano())
	if r := cap.ExecOneSQL("CREATE TABLE " + name + " (id BIGSERIAL PRIMARY KEY, value TEXT)"); r.Error != nil {
		t.Fatal(r.Error)
	}
	t.Cleanup(func() { cap.SQLDB().Exec("DROP TABLE IF EXISTS " + name) })
	if _, err := cap.SelectMany(name); !errors.Is(err, orm.ErrSQLNoRows) {
		t.Fatalf("legacy empty collection changed: %v", err)
	}
	r := cap.InsertOneDBRecord(orm.DBRecord{TableName: name, Data: map[string]interface{}{"value": "first"}}, false)
	if r.Error != nil || r.LastInsertID != 1 || r.InsertedID != int64(1) {
		t.Fatalf("numeric ID contract changed: %+v", r)
	}
	uuidTable := name + "_uuid"
	if r := cap.ExecOneSQL("CREATE TABLE " + uuidTable + " (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), value TEXT)"); r.Error != nil {
		t.Fatal(r.Error)
	}
	t.Cleanup(func() { cap.SQLDB().Exec("DROP TABLE IF EXISTS " + uuidTable) })
	r = cap.InsertOneDBRecord(orm.DBRecord{TableName: uuidTable, Data: map[string]interface{}{"value": "generated"}}, false)
	id, ok := r.InsertedID.(string)
	if r.Error != nil || !ok || len(id) != 36 {
		t.Fatalf("generated UUID unavailable: %+v", r)
	}
}

func TestCancelledStartupDoesNotCreateDatabase(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(t.TempDir(), "never-created.db")
	if _, err := sqlite.NewDatabaseContext(ctx, sqlite.SqliteConfig{Path: path}); !errors.Is(err, context.Canceled) {
		t.Fatalf("SQLite startup cancellation ignored: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cancelled startup created a database file")
	}
	if _, err := postgres.NewDatabaseContext(ctx, postgres.PostgresConfig{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("PostgreSQL startup cancellation ignored: %v", err)
	}
}
