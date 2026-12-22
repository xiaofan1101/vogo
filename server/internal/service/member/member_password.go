package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	systemcredential "vogo/internal/service/system/credential"
)

// setMemberPasswordTx 写入会员的新密码，并把旧密码放进历史（只保留历史密码检查需要的个数，与后台账号共用一项配置）。
// checkReuse 为 true 表示会员本人设置的新密码（修改密码、找回密码、补设密码），先检查历史密码；商家重置的密码不检查。
// where 是更新条件（至少含租户和会员 ID），extra 是同时要改的其他列，密码和历史以这里为准。
func setMemberPasswordTx(ctx context.Context, tx gdb.TX, tenantId string, where do.TenantMember, newPassword, hash string, checkReuse bool, extra do.TenantMember) error {
	var current struct {
		Password        string      `json:"password"`
		PasswordHistory *gjson.Json `json:"password_history"`
	}
	if err := dao.TenantMember.Ctx(ctx).TX(tx).Fields("password, password_history").Where(where).LockUpdate().Scan(&current); err != nil {
		return err
	}
	count := systemcredential.PasswordHistoryCountTx(ctx, tx, tenantId)
	history := systemcredential.PasswordHistoryHashes(current.PasswordHistory)
	if checkReuse {
		if err := systemcredential.CheckPasswordNotReused(newPassword, current.Password, history, count); err != nil {
			return err
		}
	}
	data := extra
	data.Password = hash
	data.PasswordChangedAt = gtime.Now()
	if checkReuse {
		data.MustChangePassword = false
		data.PasswordChangeRequestId = 0
	}
	data.PasswordHistory = gjson.New(systemcredential.NextPasswordHistory(current.Password, history, count))
	return pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(where).Data(data).Update())
}
