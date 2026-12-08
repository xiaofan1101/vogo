package session

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

const (
	SessionPrincipalAdmin  = "admin"
	SessionPrincipalMember = "member"
)

type sessionVersionRow struct {
	Version int64 `json:"version"`
}

type adminCSVExportActorRow struct {
	IdentitySourceId int64       `json:"identity_source_id"`
	Id               int64       `json:"id"`
	Status           int         `json:"status"`
	ValidFrom        *gtime.Time `json:"valid_from"`
	ValidUntil       *gtime.Time `json:"valid_until"`
}

func EnsureAdminSessionVersionTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (int64, error) {
	return EnsureSessionVersionTx(ctx, tx, tenantId, SessionPrincipalAdmin, userId)
}

func EnsureMemberSessionVersionTx(ctx context.Context, tx gdb.TX, tenantId string, memberId int64) (int64, error) {
	return EnsureSessionVersionTx(ctx, tx, tenantId, SessionPrincipalMember, memberId)
}

func BumpAdminSessionVersionTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) error {
	_, err := BumpSessionVersionTx(ctx, tx, tenantId, SessionPrincipalAdmin, userId)
	return err
}

func BumpMemberSessionVersionTx(ctx context.Context, tx gdb.TX, tenantId string, memberId int64) error {
	_, err := BumpSessionVersionTx(ctx, tx, tenantId, SessionPrincipalMember, memberId)
	return err
}

func EnsureSessionVersionTx(ctx context.Context, tx gdb.TX, tenantId, principalType string, principalId int64) (int64, error) {
	if err := validateSessionVersionIdentity(tenantId, principalType, principalId); err != nil {
		return 0, err
	}
	// 会话版本使用 PostgreSQL ON CONFLICT 保证同一主体并发首次登录时只创建一条权威记录。
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO auth_session_version (tenant_id, principal_type, principal_id, version)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant_id, principal_type, principal_id) DO NOTHING
	`, tenantId, principalType, principalId); err != nil {
		return 0, err
	}
	return CurrentSessionVersionTx(ctx, tx, tenantId, principalType, principalId)
}

func BumpSessionVersionTx(ctx context.Context, tx gdb.TX, tenantId, principalType string, principalId int64) (int64, error) {
	if err := validateSessionVersionIdentity(tenantId, principalType, principalId); err != nil {
		return 0, err
	}
	var row sessionVersionRow
	// 与安全状态变更共用事务。TX.GetScan 不会像 Model.Scan 那样向 DML 追加 LIMIT 1。
	err := tx.Ctx(ctx).GetScan(&row, `
		INSERT INTO auth_session_version (tenant_id, principal_type, principal_id, version)
		VALUES ($1, $2, $3, 2)
		ON CONFLICT (tenant_id, principal_type, principal_id)
		DO UPDATE SET version = auth_session_version.version + 1,
		              updated_at = NOW()
		RETURNING version
	`, tenantId, principalType, principalId)
	if err != nil {
		return 0, err
	}
	if row.Version <= 0 {
		return 0, fmt.Errorf("会话版本递增失败")
	}
	return row.Version, nil
}

func CurrentSessionVersionTx(ctx context.Context, tx gdb.TX, tenantId, principalType string, principalId int64) (int64, error) {
	if err := validateSessionVersionIdentity(tenantId, principalType, principalId); err != nil {
		return 0, err
	}
	var row sessionVersionRow
	err := tx.Ctx(ctx).Raw(`
		SELECT version
		  FROM auth_session_version
		 WHERE tenant_id = $1 AND principal_type = $2 AND principal_id = $3
	`, tenantId, principalType, principalId).Scan(&row)
	if err != nil {
		return 0, err
	}
	if row.Version <= 0 {
		return 0, fmt.Errorf("会话版本不存在")
	}
	return row.Version, nil
}

// ValidateAdminCSVExportActorTx revalidates the authenticated admin while a bounded export page is read.
func ValidateAdminCSVExportActorTx(ctx context.Context, tx gdb.TX, tenantId string, userId, expectedVersion int64) error {
	if err := validateSessionVersionIdentity(tenantId, SessionPrincipalAdmin, userId); err != nil || expectedVersion <= 0 {
		return systemaccess.AuthSessionExpiredError()
	}

	var actor adminCSVExportActorRow
	if err := dao.AdminUser.Ctx(ctx).TX(tx).
		Fields("id, status, identity_source_id, valid_from, valid_until").
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		Scan(&actor); err != nil && !pgmodel.IsNoRows(err) {
		return gerror.Wrap(err, "复核 CSV 导出账号失败")
	}
	if actor.Id == 0 {
		return systemaccess.AuthSessionExpiredError()
	}

	var session sessionVersionRow
	if err := tx.Ctx(ctx).Raw(`
		SELECT version
		  FROM auth_session_version
		 WHERE tenant_id = $1
		   AND principal_type = $2
		   AND principal_id = $3
	`, tenantId, SessionPrincipalAdmin, userId).Scan(&session); err != nil && !pgmodel.IsNoRows(err) {
		return gerror.Wrap(err, "复核 CSV 导出会话版本失败")
	}
	if err := ValidateAdminIdentityTx(ctx, tx, tenantId, userId, actor.IdentitySourceId); err != nil {
		return err
	}
	effectiveStatus := systemaccess.AccountEffectiveStatusAt(time.Now(), actor.Status, actor.ValidFrom, actor.ValidUntil)
	return validateAdminCSVExportActorState(actor.Id, session.Version, expectedVersion, effectiveStatus)
}

func ValidateAdminCSVExportActor(ctx context.Context, tenantId string, userId, expectedVersion int64) error {
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return ValidateAdminCSVExportActorTx(ctx, tx, tenantId, userId, expectedVersion)
	})
}

func validateAdminCSVExportActorState(actorId, currentVersion, expectedVersion int64, effectiveStatus string) error {
	if actorId <= 0 || !SessionVersionsMatch(currentVersion, expectedVersion) {
		return systemaccess.AuthSessionExpiredError()
	}
	if effectiveStatus != systemaccess.AccountEffectiveStatusActive {
		return systemaccess.AccountSessionUnavailableError(effectiveStatus)
	}
	return nil
}

func advanceAdminSessionVersionIfCurrent(ctx context.Context, tenantId string, userId, expectedVersion int64) (bool, error) {
	var advanced bool
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		advanced, err = bumpAdminSessionVersionIfCurrentTx(ctx, tx, tenantId, userId, expectedVersion)
		return err
	})
	return advanced, err
}

func bumpAdminSessionVersionIfCurrentTx(ctx context.Context, tx gdb.TX, tenantId string, userId, expectedVersion int64) (bool, error) {
	if err := validateSessionVersionIdentity(tenantId, SessionPrincipalAdmin, userId); err != nil {
		return false, err
	}
	if expectedVersion <= 0 {
		return false, gerror.New("会话版本无效")
	}
	// 使用版本条件原子更新，避免旧 JWT 在新会话建立后再次递增权威版本。
	result, err := tx.ExecContext(ctx, `
		UPDATE auth_session_version
		   SET version = version + 1,
		       updated_at = NOW()
		 WHERE tenant_id = $1
		   AND principal_type = $2
		   AND principal_id = $3
		   AND version = $4
	`, tenantId, SessionPrincipalAdmin, userId, expectedVersion)
	if err != nil {
		return false, gerror.Wrap(err, "条件递增后台账号会话版本失败")
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, gerror.Wrap(err, "读取后台账号会话版本递增结果失败")
	}
	if affected > 1 {
		return false, gerror.New("后台账号会话版本递增影响了多条记录")
	}
	return affected == 1, nil
}

// SessionVersionsMatch 校验 JWT 会话版本是否仍等于数据库权威值。
func SessionVersionsMatch(currentVersion, tokenVersion int64) bool {
	return currentVersion > 0 && tokenVersion > 0 && currentVersion == tokenVersion
}

func validateSessionVersionIdentity(tenantId, principalType string, principalId int64) error {
	if tenantId == "" || principalId <= 0 {
		return fmt.Errorf("会话版本主体无效")
	}
	if principalType != SessionPrincipalAdmin && principalType != SessionPrincipalMember {
		return fmt.Errorf("会话版本主体类型无效")
	}
	return nil
}

// ValidateAdminIdentityTx is also called by refresh, AccountGuard and long-running exports.
// A local account remains independent from enterprise directory availability.
func ValidateAdminIdentityTx(ctx context.Context, tx gdb.TX, tenant string, userID, sourceID int64) error {
	if sourceID == 0 {
		return nil
	}
	count, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).As("ei").InnerJoin("admin_identity_source es", "es.id=ei.source_id AND es.tenant_id=ei.tenant_id").
		Where("ei.tenant_id", tenant).Where("ei.user_id", userID).Where("ei.source_id", sourceID).Where("ei.status", "active").Where("es.status", 1).Where("ei.source_version=es.version AND ei.valid_until>NOW()").Count()
	if err != nil {
		return err
	}
	if count != 1 {
		return systemaccess.AuthSessionExpiredError()
	}
	return nil
}
