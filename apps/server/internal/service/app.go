package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	v1 "vogo/api/admin/platform"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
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
	buildModel := func() *gdb.Model {
		model := dao.SysApp.Ctx(ctx).Where(do.SysApp{TenantId: tenantIdFromContext(ctx)})
		if req.Name != "" {
			model = model.Where("name ILIKE ?", "%"+req.Name+"%")
		}
		if req.Code != "" {
			model = model.Where("code ILIKE ?", "%"+req.Code+"%")
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var items []v1.AppItem
	if err = buildModel().
		Fields("id,name,code,type,status,remark,created_at").
		Order("created_at DESC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.AppItem{}
	}
	return &v1.AppListRes{Items: items, Total: total}, nil
}

// Edit 创建或更新应用，创建时强制校验 max_apps 配额。
func (s *sApp) Edit(ctx context.Context, req *v1.AppEditReq) error {
	code, err := normalizeAppCode(req.Code)
	if err != nil {
		return err
	}
	appType := strings.TrimSpace(req.Type)
	if appType == "" {
		appType = "web"
	}

	if req.Id > 0 {
		_, err = dao.SysApp.Ctx(ctx).
			Where(do.SysApp{TenantId: tenantIdFromContext(ctx)}).
			Where("id", req.Id).
			Data(do.SysApp{
				Name:      req.Name,
				Code:      code,
				Type:      appType,
				Status:    req.Status,
				Remark:    req.Remark,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		return err
	}

	if err = Tenant().EnsureQuotaAvailable(ctx, tenantIdFromContext(ctx), "max_apps", 1); err != nil {
		return err
	}
	_, err = dao.SysApp.Ctx(ctx).Data(do.SysApp{
		Id:        utility.GenID(),
		TenantId:  tenantIdFromContext(ctx),
		Name:      req.Name,
		Code:      code,
		Type:      appType,
		Status:    req.Status,
		Remark:    req.Remark,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return err
}

// Delete 删除应用
func (s *sApp) Delete(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		if _, err := dao.SysApp.Ctx(ctx).
			Where(do.SysApp{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Data(do.SysApp{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysApp.Ctx(ctx).
			Where(do.SysApp{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改应用状态
func (s *sApp) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := dao.SysApp.Ctx(ctx).
		Where(do.SysApp{TenantId: tenantIdFromContext(ctx)}).
		Where("id", id).
		Data(do.SysApp{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}
