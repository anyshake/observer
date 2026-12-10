package sqlite_modernc

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"testing"
	"time"

	gosqlite "github.com/glebarez/go-sqlite"
)

func TestRetryAfterBusyCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "observer.db")
	db, err := (&SQLite{}).Open("", "", "", path, "", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	w, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err = w.Exec("CREATE TABLE samples (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	r, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	reader, err := r.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	var count int
	if err = reader.QueryRow("SELECT count(*) FROM samples").Scan(&count); err != nil {
		t.Fatal(err)
	}
	insert := func() error {
		tx, err := w.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec("INSERT INTO samples VALUES (1)"); err != nil {
			t.Fatal(err)
		}
		return tx.Commit()
	}
	err = insert()
	var busy *gosqlite.Error
	if !errors.As(err, &busy) || busy.Code() != 5 {
		t.Fatalf("expected SQLITE_BUSY on commit, got %v", err)
	}
	if err = reader.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err = insert(); err != nil {
		t.Fatalf("retry after failed commit: %v", err)
	}
	if err = w.QueryRow("SELECT count(*) FROM samples").Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}

func TestGlobalScalarFunctionsAvailable(t *testing.T) {
	const name = "observer_test_double"
	if err := gosqlite.RegisterDeterministicScalarFunction(name, 1, func(_ *gosqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		return args[0].(int64) * 2, nil
	}); err != nil {
		t.Fatal(err)
	}
	db, err := (&SQLite{}).Open("", "", "", filepath.Join(t.TempDir(), "observer.db"), "", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	var got int64
	if err := sqlDB.QueryRow("SELECT " + name + "(21)").Scan(&got); err != nil {
		t.Fatalf("globally registered function unavailable: %v", err)
	}
	if got != 42 {
		t.Fatalf("%s(21) = %d, want 42", name, got)
	}
}

func TestOpen(t *testing.T) {
	if _, err := (&SQLite{}).Open("", "", "", filepath.Join(t.TempDir(), "missing", "observer.db"), "t_", time.Second); err == nil {
		t.Fatal("missing directory was accepted")
	}
	db, err := (&SQLite{}).Open("", "", "", filepath.Join(t.TempDir(), "observer.db"), "t_", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
}
