package pulse_user_center

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/connect"
)

const gameIdentityBody = `{"subject":"42","view":"game_identity","page":1}`

func TestConnectGameIdentityIsBridgeOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CONNECT_BRIDGE_KEY", strings.Repeat("x", 32))
	if (connect.Query{Subject: "42", View: "game_identity", Page: 1}).Valid() {
		t.Fatal("binding became an ordinary projection")
	}
	personal := new(stubConnect)
	guard := &communityTestGuard{identity: "1001"}
	uc := &UserCenter{Guard: guard}
	h := uc.connectRead(personal.open)
	for _, body := range []string{
		`{"subject":"42","view":"game_identity","page":0}`,
		`{"subject":"42","view":"game_identity","page":2}`,
		`{"subject":"042","view":"game_identity","page":1}`,
		`{"subject":"9223372036854775808","view":"game_identity","page":1}`,
		`{"subject":"42","view":"game_identity","page":1,"account":"8"}`,
		`{"subject":"42","view":"active","view":"game_identity","page":1}`,
	} {
		connectRun(t, h, connectRequest(body), 400)
	}
	for _, name := range []string{"Cookie", "Origin", "Authorization", "X-Forwarded-For"} {
		req := connectRequest(gameIdentityBody)
		req.Header.Set(name, "synthetic")
		connectRun(t, h, req, 403)
	}
	req := connectRequest(gameIdentityBody)
	req.Header.Del("X-Connect-Bridge")
	connectRun(t, h, req, 401)
	req = connectRequest(gameIdentityBody)
	req.Header.Add("X-Connect-Bridge", "synthetic")
	connectRun(t, h, req, 401)
	if guard.seen != "" || personal.calls != 0 {
		t.Fatal("untrusted request reached a reader")
	}
	// The normal active projection must not consult the binding or include an account.
	if body := connectRun(t, h, connectRequest(activeBody), 200); body != `{"data":{"active":true}}` || guard.seen != "" || personal.calls != 1 {
		t.Fatal("ordinary read crossed the binding boundary")
	}
	for _, bad := range []string{"", "0", "+11", "01", "11 ", "1.0", "18446744073709551616"} {
		guard.identity = bad
		connectRun(t, h, connectRequest(gameIdentityBody), 503)
	}
	// A runtime reload must replace the guard even for an already registered handler.
	replacement := &communityTestGuard{identity: "9007199254740993"}
	uc.Guard = replacement
	req = connectRequest(gameIdentityBody)
	req.Header.Set("X-User-ID", "11")
	req.Header.Set("X-Account", "22")
	if body := connectRun(t, h, req, 200); body != `{"data":{"account":"9007199254740993"}}` || replacement.seen != "42" {
		t.Fatal("wrong subject or unexpected fields")
	}
	replacement.err = errors.New("private storage failure")
	connectRun(t, h, connectRequest(gameIdentityBody), 503)
	uc.Guard = nil
	connectRun(t, h, connectRequest(gameIdentityBody), 503)
	uc.Guard = &fakeBindingGuard{}
	connectRun(t, h, connectRequest(gameIdentityBody), 503)
	if personal.calls != 1 {
		t.Fatal("game identity opened the general projection pool")
	}
}

// Exercise the real CommunityIdentity -> Ready chain with synthetic schema
// metadata, no DSN or network. Only the expected read queries are supported.
type gameGuardFixture struct {
	t               *testing.T
	missing         string
	bindings        [][]driver.Value
	checks, lookups int
}

func (f *gameGuardFixture) Connect(context.Context) (driver.Conn, error) { return f, nil }
func (f *gameGuardFixture) Driver() driver.Driver                        { return f }
func (f *gameGuardFixture) Open(string) (driver.Conn, error)             { return f, nil }
func (f *gameGuardFixture) Close() error                                 { return nil }
func (f *gameGuardFixture) Prepare(string) (driver.Stmt, error) {
	f.t.Fatal("unexpected prepare")
	return nil, driver.ErrSkip
}
func (f *gameGuardFixture) Begin() (driver.Tx, error) {
	f.t.Fatal("unexpected transaction")
	return nil, driver.ErrSkip
}
func (f *gameGuardFixture) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	f.t.Fatal("unexpected write")
	return nil, driver.ErrSkip
}

type gameRows struct{ values [][]driver.Value }

func (r *gameRows) Columns() []string {
	if len(r.values) == 0 {
		return []string{"empty"}
	}
	return make([]string, len(r.values[0]))
}
func (r *gameRows) Close() error { return nil }
func (r *gameRows) Next(dst []driver.Value) error {
	if len(r.values) == 0 {
		return io.EOF
	}
	copy(dst, r.values[0])
	r.values = r.values[1:]
	return nil
}

func (f *gameGuardFixture) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if _, ok := ctx.Deadline(); !ok || !strings.HasPrefix(strings.TrimSpace(query), "SELECT ") {
		f.t.Fatal("unbounded or non-read operation")
	}
	row := func(v ...driver.Value) (driver.Rows, error) { return &gameRows{[][]driver.Value{v}}, nil }
	switch {
	case strings.Contains(query, "FROM information_schema.TABLES"):
		f.checks++
		return row(int64(1))
	case strings.Contains(query, "LEFT JOIN user_external_login"):
		if len(args) != 2 || args[0].Value != pluginSlug || args[1].Value != "42" || !strings.Contains(query, "LIMIT 2") {
			f.t.Fatal("unscoped binding lookup")
		}
		f.lookups++
		return &gameRows{f.bindings}, nil
	case len(args) == 1 && strings.Contains(query, "FROM information_schema."):
		if args[0].Value == f.missing {
			return &gameRows{}, nil
		}
		switch args[0].Value {
		case bindingGuardExternalColumn:
			return row("varchar", "varchar(128)", "STORED GENERATED", "IF(provider='pulse_user_center',external_id,NULL)")
		case bindingGuardUserColumn:
			return row("bigint", "bigint", "STORED GENERATED", "IF(provider='pulse_user_center',user_id,NULL)")
		case bindingGuardExternalIndex:
			return row(bindingGuardExternalColumn, int64(0), int64(1))
		case bindingGuardUserIndex:
			return row(bindingGuardUserColumn, int64(0), int64(1))
		case bindingGuardInsertTrigger:
			return row("BEFORE", "INSERT", triggerActionStatement(insertTriggerDDL()))
		case bindingGuardUpdateTrigger:
			return row("BEFORE", "UPDATE", triggerActionStatement(updateTriggerDDL()))
		case bindingGuardDeleteTrigger:
			return row("BEFORE", "DELETE", triggerActionStatement(deleteTriggerDDL()))
		}
	}
	f.t.Fatal("unexpected database dependency")
	return nil, driver.ErrSkip
}

func TestConnectGameIdentityRechecksLiveProtection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CONNECT_BRIDGE_KEY", strings.Repeat("x", 32))
	f := &gameGuardFixture{t: t, bindings: [][]driver.Value{{int64(1), int64(1), "222"}}}
	db := sql.OpenDB(f)
	t.Cleanup(func() { db.Close() })
	uc := &UserCenter{Guard: &mysqlBindingGuard{db: db}}
	personal := new(stubConnect)
	h := uc.connectRead(personal.open)
	run := func(code int) string {
		t.Helper()
		before := f.checks
		body := connectRun(t, h, connectRequest(gameIdentityBody), code)
		if f.checks != before+1 || personal.calls != 0 {
			t.Fatal("identity must use one fresh live guard check")
		}
		return body
	}
	if run(200) != `{"data":{"account":"222"}}` {
		t.Fatal("unexpected game identity contract")
	}
	for _, part := range []string{bindingGuardExternalColumn, bindingGuardUserColumn, bindingGuardExternalIndex, bindingGuardUserIndex, bindingGuardInsertTrigger, bindingGuardUpdateTrigger, bindingGuardDeleteTrigger} {
		f.missing = part
		run(503)
	}
	if f.lookups != 1 {
		t.Fatal("read binding before protection was complete")
	}
	f.missing = ""
	for _, tc := range []struct {
		rows [][]driver.Value
		code int
	}{
		{nil, 403},
		{[][]driver.Value{{int64(9), int64(1), "222"}}, 403},
		{[][]driver.Value{{int64(1), int64(2), "222"}}, 403},
		{[][]driver.Value{{int64(1), int64(1), nil}}, 403},
		{[][]driver.Value{{int64(1), int64(1), "0222"}}, 503},
		{[][]driver.Value{{int64(1), int64(1), "222"}, {int64(1), int64(1), "333"}}, 503},
	} {
		f.bindings = tc.rows
		run(tc.code)
	}
}
