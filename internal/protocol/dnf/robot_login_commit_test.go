package dnf

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

type loginCommitDriver struct {
	committed atomic.Bool
	queried   chan struct{}
	err       error
}

func (d *loginCommitDriver) Open(string) (driver.Conn, error) {
	return &loginCommitConn{driver: d}, nil
}

type loginCommitConn struct {
	blockingStoreConn
	driver *loginCommitDriver
}

func (c *loginCommitConn) QueryContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	online := c.driver.committed.Load()
	select {
	case c.driver.queried <- struct{}{}:
	default:
	}
	if c.driver.err != nil {
		return nil, c.driver.err
	}
	return &storeTestRows{columns: []string{"online"}, rows: [][]driver.Value{{online}}}, nil
}

func loginCommitTestRobot(t *testing.T, drv *loginCommitDriver) (*RobotVo, *captureSessionConn) {
	t.Helper()
	name := fmt.Sprintf("login-commit-%d", blockingStoreDriverID.Add(1))
	sql.Register(name, drv)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	conn := &captureSessionConn{}
	r := newLoginPacketTestRobot(t, conn)
	r.DB, r.UID = db, 17000015
	return r, conn
}

func TestSelectCharacterWaitsForAccountLoginCommit(t *testing.T) {
	drv := &loginCommitDriver{queried: make(chan struct{}, 1)}
	r, conn := loginCommitTestRobot(t, drv)
	done := make(chan bool, 1)
	go func() { done <- r.sendSelectCharacUnsafe("character list") }()
	select {
	case <-drv.queried:
	case <-time.After(time.Second):
		t.Fatal("account login query did not start")
	}
	select {
	case <-done:
		t.Fatal("selected character before the account login committed")
	default:
	}
	if len(conn.written) != 0 {
		t.Fatal("sent command 4 before login commit")
	}
	drv.committed.Store(true)
	select {
	case ok := <-done:
		if !ok || !r.SelectCharacSent || len(conn.written) != 29 {
			t.Fatal("did not select character after login commit")
		}
	case <-time.After(time.Second):
		t.Fatal("committed login did not release character selection")
	}
}

func TestSelectCharacterDoesNotProceedAfterLoginQueryFailure(t *testing.T) {
	drv := &loginCommitDriver{queried: make(chan struct{}, 1), err: errors.New("database unavailable")}
	r, conn := loginCommitTestRobot(t, drv)
	if r.sendSelectCharacUnsafe("character list") || r.SelectCharacSent || len(conn.written) != 0 {
		t.Fatal("selected character without observing the account login commit")
	}
}
