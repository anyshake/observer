package sqlite_modernc

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"

	_ "github.com/glebarez/go-sqlite"
)

const (
	driverName     = "observer_sqlite"
	baseDriverName = "sqlite" // registered by github.com/glebarez/go-sqlite
)

func init() {
	// Wrap the driver instance that go-sqlite registered globally rather than
	// a new Driver value: functions added with gosqlite.RegisterScalarFunction
	// are stored on that instance and installed on every connection it opens.
	// sql.Open does not connect, it only looks up the registered driver.
	db, err := sql.Open(baseDriverName, "")
	if err != nil {
		panic(fmt.Sprintf("sqlite driver %q is not registered: %v", baseDriverName, err))
	}
	base := db.Driver()
	_ = db.Close()
	sql.Register(driverName, cleanDriver{base: base})
}

type cleanDriver struct{ base driver.Driver }

// Keep the underlying driver's context-aware execution paths (in particular,
// cancellation of long-running waveform queries).
type sqliteConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
}

func (d cleanDriver) Open(dsn string) (driver.Conn, error) {
	c, err := d.base.Open(dsn)
	if err != nil {
		return nil, err
	}
	base, ok := c.(sqliteConn)
	if !ok {
		_ = c.Close()
		return nil, fmt.Errorf("unsupported SQLite connection %T", c)
	}
	return &cleanConn{sqliteConn: base}, nil
}

type cleanConn struct {
	sqliteConn
	invalid bool
}

func (c *cleanConn) IsValid() bool { return !c.invalid }
func (c *cleanConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *cleanConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.sqliteConn.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &cleanTx{Tx: tx, conn: c}, nil
}

type cleanTx struct {
	driver.Tx
	conn *cleanConn
}

func (t *cleanTx) Rollback() error {
	err := t.Tx.Rollback()
	if err != nil {
		t.conn.invalid = true
	}
	return err
}

func (t *cleanTx) Commit() error {
	if err := t.Tx.Commit(); err != nil {
		// SQLITE_BUSY can leave the transaction open. Only the driver still
		// owns the physical connection here; a later sql.Tx.Rollback is too late.
		if rb := t.Rollback(); rb != nil {
			return errors.Join(err, fmt.Errorf("rollback after failed commit: %w", rb))
		}
		return err
	}
	return nil
}
