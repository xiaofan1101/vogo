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
