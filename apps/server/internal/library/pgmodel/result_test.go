package pgmodel

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

type affectedResult struct {
	rows int64
	err  error
}

func (r affectedResult) LastInsertId() (int64, error) { return 0, nil }
func (r affectedResult) RowsAffected() (int64, error) { return r.rows, r.err }

func TestRequireOnePreservesDatabaseFailureAndRejectsLostUpdates(t *testing.T) {
	sentinel := errors.New("database write failed")
	if err := RequireOne(nil, sentinel); err != sentinel {
		t.Fatalf("write error lost: %v", err)
	}
	if err := RequireOne(affectedResult{err: sentinel}, nil); err != sentinel {
		t.Fatalf("rows error lost: %v", err)
	}
	if err := RequireOne(affectedResult{rows: 1}, nil); err != nil {
		t.Fatal(err)
	}
	for _, rows := range []int64{0, 2} {
		err := RequireOne(affectedResult{rows: rows}, nil)
		if gerror.Code(err).Code() != consts.CodeParamInvalid || err.Error() != "数据已变化，请刷新后重试" {
			t.Fatalf("rows=%d: %v", rows, err)
		}
	}
}

// 调用方传入业务自己的提示编码，报错带上这个编码，服务器日志里是对应的中文。
func TestRequireSingleRowRetainsDomainKey(t *testing.T) {
	const key = "notification.delivery_changed"
	for _, rows := range []int64{0, 2} {
		err := RequireSingleRow(affectedResult{rows: rows}, key)
		message, keyed := inputerror.Message(err)
		if gerror.Code(err).Code() != consts.CodeParamInvalid || !keyed || message.Key != key || err.Error() != "投递状态已变化" {
			t.Fatalf("rows=%d: %v", rows, err)
		}
	}
	if err := RequireSingleRow(affectedResult{rows: 1}, key); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("rows affected unavailable")
	if err := RequireSingleRow(affectedResult{err: sentinel}, key); err != sentinel {
		t.Fatalf("rows error lost: %v", err)
	}
}

func TestIsNoRowsDoesNotHideDatabaseFailures(t *testing.T) {
	if !IsNoRows(sql.ErrNoRows) || !IsNoRows(fmt.Errorf("read: %w", sql.ErrNoRows)) {
		t.Fatal("no-row error not recognized")
	}
	if IsNoRows(nil) || IsNoRows(errors.New("connection failed")) {
		t.Fatal("unrelated error classified as empty result")
	}
}

// IsNoRows 只认 sql.ErrNoRows 这个哨兵错误（包括包装过的），不按报错文字判断。
func TestNoRowsErrorRequiresSentinel(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want bool
	}{
		{name: "success"},
		{name: "empty", err: sql.ErrNoRows, want: true},
		{name: "wrapped empty", err: fmt.Errorf("lookup: %w", sql.ErrNoRows), want: true},
		{name: "same message is not the sentinel", err: errors.New(sql.ErrNoRows.Error())},
		{name: "query failure mentioning no rows", err: fmt.Errorf("query conversion failed after %s", sql.ErrNoRows)},
		{name: "connection error", err: errors.New("database connection closed")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := IsNoRows(test.err); got != test.want {
				t.Fatalf("IsNoRows(%v) = %v, want %v", test.err, got, test.want)
			}
		})
	}
}
