package dbmodel

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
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

func TestRequireSingleRowRetainsDomainMessage(t *testing.T) {
	const message = "发送记录状态已变化"
	for _, rows := range []int64{0, 2} {
		err := RequireSingleRow(affectedResult{rows: rows}, message)
		if gerror.Code(err).Code() != consts.CodeParamInvalid || err.Error() != message {
			t.Fatalf("rows=%d: %v", rows, err)
		}
	}
	if err := RequireSingleRow(affectedResult{rows: 1}, message); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("rows affected unavailable")
	if err := RequireSingleRow(affectedResult{err: sentinel}, message); err != sentinel {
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
