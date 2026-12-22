package openapi

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/viewtime"
)

// appRequestedCondition 是「有待审批的授权申请或应用申请」。
const appRequestedCondition = "jsonb_array_length(pending_api_codes) > 0"

func appItem(app entity.OpenApiApp) model.OpenAPIAppItem {
	item := model.OpenAPIAppItem{
		Id: app.Id, Name: app.Name, Description: app.Description, OwnerType: app.OwnerType, DeveloperId: app.DeveloperId, Status: app.Status,
		PendingApiCodes: apiJSONStrings(app.PendingApiCodes), PendingReason: app.PendingReason, ReviewRemark: app.ReviewRemark,
		ReviewedAt: viewtime.Format(app.ReviewedAt), ContactEmail: app.ContactEmail, LastUsedAt: viewtime.Format(app.LastUsedAt), Remark: app.Remark,
		CreatedAt: viewtime.Format(app.CreatedAt), UpdatedAt: viewtime.Format(app.UpdatedAt),
		OpenAPIAppGrant: model.OpenAPIAppGrant{
			ApiCodes: apiJSONStrings(app.ApiCodes), IpAllowlist: apiJSONStrings(app.IpAllowlist), IpAllowlistRequired: app.IpAllowlistRequired,
			RateLimitPerMinute: app.RateLimitPerMinute, DailyQuota: app.DailyQuota, OpenAPIScope: appScope(app),
		},
	}
	if len(item.PendingApiCodes) > 0 {
		item.PendingAt = viewtime.Format(app.PendingAt)
	}
	return item
}

// Apps 分页查询本租户的应用：关键字搜应用名称和开发者名称；状态 requested 表示有待审批的申请。
func (s *Service) Apps(ctx context.Context, in model.OpenAPIAppListInput) (*model.OpenAPIAppListOutput, error) {
	page, size := in.Page, in.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 || size > appListPageSizeMax {
		size = 20
	}
	out := &model.OpenAPIAppListOutput{Items: []model.OpenAPIAppItem{}}
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		query := dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant})
		if k := strings.TrimSpace(in.Keyword); k != "" {
			like := pgmodel.LikeContains(k)
			query = query.Where("(name ILIKE ? OR developer_id IN (SELECT id FROM open_api_developer WHERE tenant_id = ? AND display_name ILIKE ?))", like, tenant, like)
		}
		switch in.Status {
		case "":
		case "requested":
			query = query.Where(appRequestedCondition)
		case AppStatusPending, AppStatusActive, AppStatusDisabled, AppStatusRejected:
			query = query.Where(do.OpenApiApp{Status: in.Status})
		default:
			return managedAPIInvalid("openapi.app_status_invalid")
		}
		if in.OwnerType != "" {
			if in.OwnerType != AppOwnerTenant && in.OwnerType != AppOwnerDeveloper {
				return managedAPIInvalid("openapi.app_owner_invalid")
			}
			query = query.Where(do.OpenApiApp{OwnerType: in.OwnerType})
		}
		var err error
		if out.Total, err = query.Clone().Count(); err != nil {
			return err
		}
		if out.PendingCount, err = dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant}).Where(appRequestedCondition).Count(); err != nil {
			return err
		}
		rows := []entity.OpenApiApp{}
		if err = query.Fields(appFields).OrderDesc("id").Page(page, size).Scan(&rows); err != nil {
			return err
		}
		out.Items, err = appItemsTx(ctx, tx, tenant, rows)
		return err
	})
	return out, err
}

// appItemsTx 补上开发者名称和有效 Token 数。
func appItemsTx(ctx context.Context, tx gdb.TX, tenant string, rows []entity.OpenApiApp) ([]model.OpenAPIAppItem, error) {
	items := make([]model.OpenAPIAppItem, 0, len(rows))
	if len(rows) == 0 {
		return items, nil
	}
	appIDs, developerIDs := []int64{}, []int64{}
	for _, row := range rows {
		appIDs = append(appIDs, row.Id)
		if row.DeveloperId > 0 {
			developerIDs = append(developerIDs, row.DeveloperId)
		}
	}
	names := map[int64]string{}
	if len(developerIDs) > 0 {
		var developers []entity.OpenApiDeveloper
		if err := dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Fields("id,display_name").Where(do.OpenApiDeveloper{TenantId: tenant}).WhereIn("id", developerIDs).Scan(&developers); err != nil {
			return nil, err
		}
		for _, developer := range developers {
			names[developer.Id] = developer.DisplayName
		}
	}
	var counts []struct {
		AppId int64
		Total int
	}
	if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields("app_id,COUNT(*) AS total").Where(do.OpenApiToken{TenantId: tenant, Status: 1}).WhereIn("app_id", appIDs).
		Where("(expires_at IS NULL OR expires_at > now())").Group("app_id").Scan(&counts); err != nil {
		return nil, err
	}
	active := map[int64]int{}
	for _, count := range counts {
		active[count.AppId] = count.Total
	}
	scopes := make([]model.OpenAPIScope, 0, len(rows))
	for _, row := range rows {
		scopes = append(scopes, appScope(row))
	}
	scopeNames, err := scopeNamesTx(ctx, tx, tenant, scopes)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		item := appItem(row)
		item.DeveloperName = names[row.DeveloperId]
		item.ActiveTokens = active[row.Id]
		item.OpenAPIScopeNames = scopeNames[i]
		items = append(items, item)
	}
	return items, nil
}

// AppDetail 应用详情，开发者应用带开发者资料（含会员邮箱、会员是否有效）。
func (s *Service) AppDetail(ctx context.Context, id int64) (*model.OpenAPIAppDetail, error) {
	var out *model.OpenAPIAppDetail
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		var app entity.OpenApiApp
		if err := dao.OpenApiApp.Ctx(ctx).TX(tx).Fields(appFields).Where(do.OpenApiApp{TenantId: tenant, Id: id}).Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if app.Id == 0 {
			return managedAPIInvalid("openapi.app_not_found")
		}
		items, err := appItemsTx(ctx, tx, tenant, []entity.OpenApiApp{app})
		if err != nil {
			return err
		}
		out = &model.OpenAPIAppDetail{OpenAPIAppItem: items[0]}
		if app.DeveloperId > 0 {
			out.Developer, err = developerInfoTx(ctx, tx, tenant, app.DeveloperId)
		}
		return err
	})
	return out, err
}

func developerInfoTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (*model.OpenAPIDeveloperInfo, error) {
	var developer entity.OpenApiDeveloper
	if err := dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Fields("id,member_id,display_name,contact_name,website,status").Where(do.OpenApiDeveloper{TenantId: tenant, Id: id}).Scan(&developer); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if developer.Id == 0 {
		return nil, nil
	}
	info := &model.OpenAPIDeveloperInfo{Id: developer.Id, MemberId: developer.MemberId, DisplayName: developer.DisplayName, ContactName: developer.ContactName, Website: developer.Website, Status: developer.Status}
	var member struct {
		Id     int64
		Email  string
		Status int
	}
	if err := dao.TenantMember.Ctx(ctx).TX(tx).Fields("id,email,status").Where(do.TenantMember{TenantId: tenant, Id: developer.MemberId}).Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	info.ContactEmail = member.Email
	info.MemberActive = member.Id > 0 && member.Status == 1
	return info, nil
}
