package system

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
)

// operationLogChange 是写进操作日志「变更前后」列的内容。
type operationLogChange struct {
	Before any `json:"before"`
	After  any `json:"after"`
}

// RecordOperationLogChangeTx 把一次修改的改前、改后状态写进本次请求的操作日志：操作日志中间层在修改请求开始时
// 预留了一行（状态为结果待确认），这里在业务修改的同一事务里补上变更前后，修改回滚时一起回滚，一次请求只留一条日志。
// 拿不到预留的那一行时拒绝修改，与预留失败时的处理一致。
func RecordOperationLogChangeTx(ctx context.Context, tx gdb.TX, before, after any) error {
	logID := bizctx.OperationLogID(ctx)
	if logID == 0 {
		return operationLogUnavailable()
	}
	data, err := json.Marshal(operationLogChange{Before: before, After: after})
	if err != nil {
		return err
	}
	result, err := dao.SysLog.Ctx(ctx).TX(tx).
		Where(do.SysLog{Id: logID, TenantId: bizctx.TenantID(ctx), Status: 3}).
		Data(do.SysLog{ChangeDetail: string(data)}).
		Update()
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return operationLogUnavailable()
	}
	return nil
}

func operationLogUnavailable() error {
	return inputerror.New(gcode.CodeServerBusy.Code(), "access.audit_unavailable")
}
