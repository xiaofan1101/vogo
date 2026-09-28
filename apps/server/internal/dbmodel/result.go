package dbmodel

import (
	"database/sql"
	"errors"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

// RequireSingleRow checks a conditional write while keeping its domain message.
func RequireSingleRow(result sql.Result, message string) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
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
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据已变化，请刷新后重试")
	}
	return nil
}

func IsNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
