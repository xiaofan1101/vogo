package pgmodel

import (
	"database/sql"
	"errors"

	"vogo/internal/library/inputerror"
)

// RequireSingleRow checks a conditional write while keeping its domain message.
// key 是没有恰好改到一行时的提示编码，由调用方按业务登记（如 notification.delivery_changed）。
func RequireSingleRow(result sql.Result, key string) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return inputerror.Invalid(key)
	}
	return nil
}

// RequireOne preserves write errors and rejects missing or concurrently changed rows.
func RequireOne(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return inputerror.Invalid("data.changed")
	}
	return nil
}

func IsNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

// RequireAffected 更新的行数少于请求的记录数时，说明有记录已被删除，提示刷新而不是假装成功；key 是翻译表里的编码。
func RequireAffected(result sql.Result, err error, want int, key string) error {
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(want) {
		return inputerror.Invalid(key)
	}
	return nil
}
