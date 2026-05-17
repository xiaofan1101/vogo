package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sApp struct{}

var (
	appService    = &sApp{}
	appCodeRegexp = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}[a-z0-9]$`)
)

func App() *sApp {
	return appService
}

func normalizeAppCode(code string) (string, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	if !appCodeRegexp.MatchString(code) {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "应用编码只能包含小写字母、数字、中划线和下划线")
	}
	return code, nil
}

// List 获取应用分页列表
func (s *sApp) List(ctx context.Context, req *v1.AppListReq) (*v1.AppListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Code != "" {
		where += fmt.Sprintf(" AND code ILIKE $%d", argIdx)
		args = append(args, "%"+req.Code+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_app WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, name, code, type, status, remark,
		       COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM sys_app
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.AppItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.AppItem{}
	}
	return &v1.AppListRes{Items: items, Total: totalVal.Int()}, nil
}

// Edit 创建或更新应用，创建时强制校验 max_apps 配额。
func (s *sApp) Edit(ctx context.Context, req *v1.AppEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	code, err := normalizeAppCode(req.Code)
	if err != nil {
		return err
	}
	appType := strings.TrimSpace(req.Type)
	if appType == "" {
		appType = "web"
	}
	now := time.Now().UTC()

	if req.Id > 0 {
		_, err = g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_app
			   SET name = $1, code = $2, type = $3, status = $4, remark = $5,
			       updated_by = $6, updated_at = $7
			 WHERE id = $8 AND tenant_id = $9 AND deleted_at IS NULL
		`, req.Name, code, appType, req.Status, req.Remark, userId, now, req.Id, tenantId)
		return err
	}

	if err = Tenant().EnsureQuotaAvailable(ctx, tenantId, "max_apps", 1); err != nil {
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_app
			(id, tenant_id, name, code, type, status, remark, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, utility.GenID(), tenantId, req.Name, code, appType, req.Status, req.Remark, userId, now)
	return err
}

// Delete 删除应用
func (s *sApp) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().UTC()
	for _, id := range ids {
		if _, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_app
			   SET deleted_by = $1, deleted_at = $2
			 WHERE id = $3 AND tenant_id = $4 AND deleted_at IS NULL
		`, userId, now, id, tenantId); err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改应用状态
func (s *sApp) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	_, err := g.DB().Ctx(ctx).Exec(ctx, `
		UPDATE sys_app
		   SET status = $1, updated_by = $2, updated_at = $3
		 WHERE id = $4 AND tenant_id = $5 AND deleted_at IS NULL
	`, status, userId, time.Now().UTC(), id, tenantId)
	return err
}
