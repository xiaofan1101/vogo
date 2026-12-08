package credential

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
)

// PasswordHistoryCountTx 返回历史密码检查个数（security.password.historyCount）：自己设置新密码时，不能与最近这么多个
// 用过的密码相同，含当前密码；0 表示不检查。后台账号和会员共用。
func PasswordHistoryCountTx(ctx context.Context, tx gdb.TX, tenantId string) int {
	return max(0, systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, systemconfig.PasswordHistoryCountKey, 0))
}

// PasswordHistoryHashes 读出 password_history 列里的旧密码哈希（新的在前）；列为空或格式不对时当作没有历史。
func PasswordHistoryHashes(history *gjson.Json) []string {
	if history == nil {
		return []string{}
	}
	hashes := make([]string, 0)
	for _, item := range history.Array() {
		if hash, ok := item.(string); ok && hash != "" {
			hashes = append(hashes, hash)
		}
	}
	return hashes
}

// CheckPasswordNotReused 检查新密码不在最近 count 个用过的密码里：当前密码加历史里最新的 count-1 个。
// 每个哈希都要做一次 bcrypt 比较，调用方应在密码校验名额内调用。
func CheckPasswordNotReused(newPassword, currentHash string, history []string, count int) error {
	if count <= 0 {
		return nil
	}
	candidates := make([]string, 0, count)
	if currentHash != "" {
		candidates = append(candidates, currentHash)
	}
	for _, hash := range history {
		if len(candidates) >= count {
			break
		}
		candidates = append(candidates, hash)
	}
	for _, hash := range candidates {
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(newPassword)) == nil {
			return passwordReusedError(count)
		}
	}
	return nil
}

func passwordReusedError(count int) error {
	if count == 1 {
		return inputerror.Invalid("user.password_same_as_current")
	}
	return inputerror.Invalid("user.password_reused", i18n.Params{"count": count})
}

// NextPasswordHistory 返回换密码后要保存的历史：当前密码放到最前面，只保留检查需要的 count-1 个；不修改传入的历史。
// 没有当前密码（例如还没设置过本地密码）时不加空项。
func NextPasswordHistory(currentHash string, history []string, count int) []string {
	keep := count - 1
	if keep <= 0 {
		return []string{}
	}
	next := make([]string, 0, keep)
	if currentHash != "" {
		next = append(next, currentHash)
	}
	for _, hash := range history {
		if len(next) >= keep {
			break
		}
		next = append(next, hash)
	}
	return next
}

// SetAdminPasswordTx 写入后台账号的新密码，同时记下设置时间（密码有效天数从这里起算），并把旧密码放进历史。
// checkReuse 为 true 表示本人设置的新密码（修改密码、首次改密、找回密码），先检查历史密码；管理员设置的临时密码不检查。
// extra 是同时要改的其他列（如 MustChangePassword、LockedUntil），密码、设置时间和历史以这里为准。调用方已在事务里锁住账号行。
func SetAdminPasswordTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, newPassword, hash string, checkReuse bool, extra do.AdminUser) error {
	var current struct {
		Password        string      `json:"password"`
		PasswordHistory *gjson.Json `json:"password_history"`
	}
	where := do.AdminUser{TenantId: tenantId, Id: userId}
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("password, password_history").Where(where).LockUpdate().Scan(&current); err != nil {
		return err
	}
	count := PasswordHistoryCountTx(ctx, tx, tenantId)
	history := PasswordHistoryHashes(current.PasswordHistory)
	if checkReuse {
		if err := CheckPasswordNotReused(newPassword, current.Password, history, count); err != nil {
			return err
		}
	}
	data := extra
	data.Password = hash
	data.PasswordChangedAt = gtime.Now()
	data.PasswordHistory = gjson.New(NextPasswordHistory(current.Password, history, count))
	return pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(where).Data(data).Update())
}
