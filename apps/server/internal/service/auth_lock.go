package service

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sAuthLock struct{}

var authLockService = &sAuthLock{}

func AuthLock() *sAuthLock {
	return authLockService
}

func (s *sAuthLock) IsLocked(ctx context.Context, tenantId, username string, userId int64) (bool, string, error) {
	username = strings.TrimSpace(username)
	if username == "" && userId == 0 {
		return false, "", nil
	}

	var row struct {
		Id     int64  `json:"id"`
		Reason string `json:"reason"`
	}
	err := dao.SysSecurityAccountLock.Ctx(ctx).
		Fields("id, reason").
		Where(do.SysSecurityAccountLock{TenantId: tenantId, Status: 1}).
		Where("(expires_at IS NULL OR expires_at > NOW())").
		Where("((? <> '' AND username = ?) OR (? > 0 AND user_id = ?))", username, username, userId, userId).
		Scan(&row)
	if err != nil && !isNoRowsError(err) {
		return false, "", err
	}
	return row.Id > 0, row.Reason, nil
}

func (s *sAuthLock) RecordFailure(ctx context.Context, tenantId, username string, userId int64) error {
	maxAttempts := Config().RuntimeIntForTenant(ctx, tenantId, "security.login.maxFailedAttempts", "", 5)
	if maxAttempts <= 0 {
		return nil
	}
	lockMinutes := Config().RuntimeIntForTenant(ctx, tenantId, "security.login.lockMinutes", "", 30)
	if lockMinutes <= 0 {
		lockMinutes = 30
	}

	failures, err := dao.SysLoginLog.Ctx(ctx).
		Where(do.SysLoginLog{TenantId: tenantId, Username: username, Status: 2}).
		Where("login_time >= ?", gtime.Now().Add(-time.Duration(lockMinutes)*time.Minute)).
		Count()
	if err != nil {
		return err
	}
	if failures+1 < maxAttempts {
		return nil
	}

	_, err = dao.SysSecurityAccountLock.Ctx(ctx).Data(do.SysSecurityAccountLock{
		Id:        utility.GenID(),
		TenantId:  tenantId,
		Username:  username,
		UserId:    userId,
		Reason:    "登录失败次数过多",
		ExpiresAt: gtime.Now().Add(time.Duration(lockMinutes) * time.Minute),
		Status:    1,
	}).Insert()
	return err
}
