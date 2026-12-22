package openapi

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

const (
	// tokenExpiringWithin 是列表里标「即将到期」的提前量，和第一次到期提醒一致。
	tokenExpiringWithin = 30 * 24 * time.Hour
	// appTokenListMax 是一个应用的 Token 列表最多返回的条数：有效的最多 2 把，其余是停用、过期的。
	appTokenListMax = 200
)

// tokenGraceOptions 是轮换时旧 Token 的过渡期选项，最长 30 天（用户 2026-12-21 定）；none 表示旧 Token 立即失效（直接删除）。
var tokenGraceOptions = map[string]time.Duration{
	"none": 0, "1h": time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour,
}

const appTokenFields = "id,tenant_id,app_id,name,token_key,status,expires_at,last_used_at,created_by_member,remark,created_at"

// TokenState 是 Token 的实际状态：disabled 停用、expired 已过期、expiring 30 天内到期、active 有效。
func TokenState(status int, expiresAt *gtime.Time, now time.Time) string {
	switch {
	case status != 1:
		return "disabled"
	case expiresAt != nil && !now.Before(expiresAt.Time):
		return "expired"
	case expiresAt != nil && expiresAt.Time.Sub(now) <= tokenExpiringWithin:
		return "expiring"
	}
	return "active"
}

func tokenItem(row entity.OpenApiToken, now time.Time) model.OpenAPITokenItem {
	return model.OpenAPITokenItem{
		Id: row.Id, AppId: row.AppId, Name: row.Name, TokenKey: row.TokenKey, Status: row.Status, State: TokenState(row.Status, row.ExpiresAt, now),
		ExpiresAt: viewtime.Format(row.ExpiresAt), LastUsedAt: viewtime.Format(row.LastUsedAt), CreatedAt: viewtime.Format(row.CreatedAt),
		IssuedByMember: row.CreatedByMember > 0, Remark: row.Remark,
	}
}

// parseTokenExpiry 解析到期时间（RFC 3339），为空表示永不过期；必须晚于现在。
func parseTokenExpiry(value string) (*gtime.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, managedAPIInvalid("openapi.expires_at_format")
	}
	if !t.After(time.Now()) {
		return nil, managedAPIInvalid("openapi.expires_at_past")
	}
	return gtime.NewFromTime(t), nil
}

// AppTokens 列出一个应用的 Token（不返回摘要和明文）。
func (s *Service) AppTokens(ctx context.Context, appID int64) ([]model.OpenAPITokenItem, error) {
	out := []model.OpenAPITokenItem{}
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		var err error
		out, err = appTokensTx(ctx, tx, bizctx.TenantID(ctx), appID)
		return err
	})
	return out, err
}

func appTokensTx(ctx context.Context, tx gdb.TX, tenant string, appID int64) ([]model.OpenAPITokenItem, error) {
	rows := []entity.OpenApiToken{}
	if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(appTokenFields).Where(do.OpenApiToken{TenantId: tenant, AppId: appID}).OrderDesc("created_at").OrderDesc("id").Limit(appTokenListMax).Scan(&rows); err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]model.OpenAPITokenItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, tokenItem(row, now))
	}
	return out, nil
}

// lockTokenAppTx 锁住应用，要求是启用的应用；ownerOnly 为 true 时只允许自有应用（管理员不能替开发者签发或轮换，明文只交给开发者本人）。
func lockTokenAppTx(ctx context.Context, tx gdb.TX, tenant string, appID int64, tenantOwnedOnly bool) (entity.OpenApiApp, error) {
	app, err := lockAppTx(ctx, tx, tenant, appID)
	if err != nil {
		return app, err
	}
	if tenantOwnedOnly && app.OwnerType != AppOwnerTenant {
		return app, managedAPIInvalid("openapi.developer_token_admin_forbidden")
	}
	if app.Status != AppStatusActive {
		return app, managedAPIInvalid("openapi.app_not_active")
	}
	return app, nil
}

// tokenAppIDTx 读出 Token 所属的应用（不会变，不加锁）：改 Token 前先锁应用再锁 Token，和删除应用的顺序一致，避免互相等待。
func tokenAppIDTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (int64, error) {
	appID, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields("app_id").Where(do.OpenApiToken{TenantId: tenant, Id: id}).Value()
	if err != nil {
		return 0, err
	}
	if appID.Int64() == 0 {
		return 0, managedAPIInvalid("openapi.token_not_found")
	}
	return appID.Int64(), nil
}

// activeTokenCountTx 数应用里启用且未过期的 Token，except 不计入。
func activeTokenCountTx(ctx context.Context, tx gdb.TX, tenant string, appID, except int64) (int, error) {
	q := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant, AppId: appID, Status: 1}).Where("(expires_at IS NULL OR expires_at > now())")
	if except > 0 {
		q = q.WhereNot("id", except)
	}
	return q.Count()
}

// authorizeTokenIssueTx 签发、轮换会把明文交给操作人：按应用的授权检查操作人的业务权限（开发者自己签发时不检查）。
func authorizeTokenIssueTx(ctx context.Context, tx gdb.TX, tenant string, app entity.OpenApiApp) error {
	scope := appScope(app)
	if err := ensureOpenAPIAppGrantable(ctx, apiJSONStrings(app.ApiCodes), scope); err != nil {
		return err
	}
	return authorizeOpenAPIJobScopeTx(ctx, tx, tenant, scope, false)
}

type tokenIssue struct {
	appID           int64
	name, remark    string
	expiry          *gtime.Time
	createdBy       int64
	createdByMember int64
}

// insertTokenTx 生成并写入一把 Token 和它的定位记录，返回编号和明文。
func insertTokenTx(ctx context.Context, tx gdb.TX, tenant string, in tokenIssue) (int64, string, error) {
	token, key, hash, err := NewManagedAPIToken(ctx)
	if err != nil {
		return 0, "", err
	}
	id := snowflake.GenID()
	data := do.OpenApiToken{
		Id: id, TenantId: tenant, AppId: in.appID, Name: strings.TrimSpace(in.name), TokenKey: key, SecretHash: hash, Status: 1,
		ExpiresAt: in.expiry, Remark: in.remark, CreatedBy: in.createdBy, CreatedByMember: in.createdByMember, UpdatedBy: in.createdBy,
	}
	if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
		return 0, "", err
	}
	if _, err := ManagedAPILocatorTX(ctx, tx).Data(do.OpenApiAccessLocator{KeyId: key, Kind: "token", TenantId: tenant, RecordId: id}).Insert(); err != nil {
		return 0, "", err
	}
	return id, token, nil
}

func validateTokenText(name, remark string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return managedAPIInvalid("openapi.token_name_required")
	case len([]rune(strings.TrimSpace(name))) > appNameMaxLength:
		return managedAPIInvalid("openapi.token_name_too_long")
	case len([]rune(remark)) > appTextMaxLength:
		return managedAPIInvalid("common.remark_too_long")
	}
	return nil
}

// CreateAppToken 管理员给自有应用签发 Token，明文只返回这一次。
func (s *Service) CreateAppToken(ctx context.Context, in model.OpenAPITokenCreateInput) (int64, string, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:app:manage"); err != nil {
		return 0, "", err
	}
	if err := validateTokenText(in.Name, in.Remark); err != nil {
		return 0, "", err
	}
	expiry, err := parseTokenExpiry(in.ExpiresAt)
	if err != nil {
		return 0, "", err
	}
	var id int64
	var plain string
	err = ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		app, err := lockTokenAppTx(ctx, tx, tenant, in.AppId, true)
		if err != nil {
			return err
		}
		if err := authorizeTokenIssueTx(ctx, tx, tenant, app); err != nil {
			return err
		}
		active, err := activeTokenCountTx(ctx, tx, tenant, app.Id, 0)
		if err != nil {
			return err
		}
		if active >= appActiveTokensMax {
			return managedAPIInvalid("openapi.token_limit_reached")
		}
		id, plain, err = insertTokenTx(ctx, tx, tenant, tokenIssue{appID: app.Id, name: in.Name, remark: in.Remark, expiry: expiry, createdBy: bizctx.UserID(ctx)})
		return err
	})
	if err != nil {
		return 0, "", err
	}
	return id, plain, nil
}

// RotateAppToken 管理员轮换自有应用的 Token：生成一把新 Token，旧 Token 在过渡期后失效（none 表示立即删除旧 Token）。
func (s *Service) RotateAppToken(ctx context.Context, in model.OpenAPITokenRotateInput) (string, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:app:manage"); err != nil {
		return "", err
	}
	var plain string
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		var err error
		plain, err = rotateTokenTx(ctx, tx, bizctx.TenantID(ctx), in, 0, func(app entity.OpenApiApp) error {
			if app.OwnerType != AppOwnerTenant {
				return managedAPIInvalid("openapi.developer_token_admin_forbidden")
			}
			return authorizeTokenIssueTx(ctx, tx, bizctx.TenantID(ctx), app)
		})
		return err
	})
	return plain, err
}

// rotateTokenTx 轮换一把 Token；check 在锁住应用后检查调用方能否轮换，createdByMember 是开发者轮换时的会员编号。
func rotateTokenTx(ctx context.Context, tx gdb.TX, tenant string, in model.OpenAPITokenRotateInput, createdByMember int64, check func(entity.OpenApiApp) error) (string, error) {
	grace, ok := tokenGraceOptions[in.Grace]
	if !ok {
		return "", managedAPIInvalid("openapi.token_grace_invalid")
	}
	expiry, err := parseTokenExpiry(in.ExpiresAt)
	if err != nil {
		return "", err
	}
	appID, err := tokenAppIDTx(ctx, tx, tenant, in.Id)
	if err != nil {
		return "", err
	}
	app, err := lockTokenAppTx(ctx, tx, tenant, appID, false)
	if err != nil {
		return "", err
	}
	if err := check(app); err != nil {
		return "", err
	}
	var old entity.OpenApiToken
	if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(appTokenFields).Where(do.OpenApiToken{TenantId: tenant, Id: in.Id}).LockUpdate().Scan(&old); err != nil && !pgmodel.IsNoRows(err) {
		return "", err
	}
	if old.Id == 0 {
		return "", managedAPIInvalid("openapi.token_not_found")
	}
	others, err := activeTokenCountTx(ctx, tx, tenant, app.Id, old.Id)
	if err != nil {
		return "", err
	}
	// 轮换后有效 Token 不超过 2 把：保留过渡期时旧的这把也还有效。
	if others+1+boolInt(grace > 0 && TokenState(old.Status, old.ExpiresAt, time.Now()) != "expired" && old.Status == 1) > appActiveTokensMax {
		return "", managedAPIInvalid("openapi.token_rotate_needs_slot")
	}
	_, plain, err := insertTokenTx(ctx, tx, tenant, tokenIssue{appID: app.Id, name: old.Name, remark: old.Remark, expiry: expiry, createdBy: bizctx.UserID(ctx), createdByMember: createdByMember})
	if err != nil {
		return "", err
	}
	if grace == 0 {
		return plain, deleteTokensTx(ctx, tx, tenant, []int64{old.Id})
	}
	end := gtime.Now().Add(grace)
	if old.ExpiresAt != nil && old.ExpiresAt.Before(end) {
		end = old.ExpiresAt
	}
	// 旧 Token 到期是轮换的预期结果，记成已提醒，不再发「即将到期」邮件。
	return plain, apiAffected(dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant, Id: old.Id}).
		Data(do.OpenApiToken{ExpiresAt: end, ExpiryReminded: expiryRemind7, UpdatedBy: bizctx.UserID(ctx)}).Update())
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// DeleteAppTokens 撤销并删除一批 Token（管理员可以撤销任何应用的 Token），任一条已不存在时整批不变。
func (s *Service) DeleteAppTokens(ctx context.Context, ids []int64) error {
	if err := requireManagedAPIPermission(ctx, "open-api:app:manage"); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		found, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields("id").Where(do.OpenApiToken{TenantId: tenant}).WhereIn("id", ids).LockUpdate().Array()
		if err != nil {
			return err
		}
		if len(found) != len(ids) {
			return managedAPIInvalid("openapi.record_changed")
		}
		return deleteTokensTx(ctx, tx, tenant, ids)
	})
}

// deleteTokensTx 删除 Token 和它们的定位记录；调用方已确认这些 Token 存在。
func deleteTokensTx(ctx context.Context, tx gdb.TX, tenant string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	result, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant}).WhereIn("id", ids).Delete()
	if err := pgmodel.RequireAffected(result, err, len(ids), "openapi.record_changed"); err != nil {
		return err
	}
	_, err = ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, Kind: "token"}).WhereIn("record_id", ids).Delete()
	return err
}
