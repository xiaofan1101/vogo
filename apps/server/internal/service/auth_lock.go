package service

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/system"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sAuthLock struct{}

var authLockService = &sAuthLock{}

func AuthLock() *sAuthLock {
	return authLockService
}

func (s *sAuthLock) List(ctx context.Context, req *v1.AccountLockListReq) (*v1.AccountLockListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	buildModel := func() *gdb.Model {
		model := dao.SysSecurityAccountLock.Ctx(ctx).Where(do.SysSecurityAccountLock{TenantId: tenantId})
		if req.Username != "" {
			model = model.Where("username ILIKE ?", "%"+strings.TrimSpace(req.Username)+"%")
		}
		if req.Status > 0 {
			if req.Status == 1 {
				model = model.Where("status = 1 AND (expires_at IS NULL OR expires_at > NOW())")
			} else {
				model = model.Where("status = 2 OR (status = 1 AND expires_at <= NOW())")
			}
		}
		return model
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	items := make([]v1.AccountLockItem, 0)
	if err := buildModel().
		Fields(`id, username, user_id, reason, expires_at,
			CASE WHEN status = 1 AND expires_at <= NOW() THEN 2 ELSE status END AS status,
			created_at`).
		Order("created_at DESC").
		Limit((req.Page-1)*req.PageSize, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	return &v1.AccountLockListRes{Items: items, Total: total}, nil
}

func (s *sAuthLock) Unlock(ctx context.Context, id int64) error {
	_, err := dao.SysSecurityAccountLock.Ctx(ctx).
		Where(do.SysSecurityAccountLock{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.SysSecurityAccountLock{Status: 2, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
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
