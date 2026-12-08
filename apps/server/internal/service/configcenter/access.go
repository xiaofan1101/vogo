package configcenter

import (
	"context"
	"strings"
	"vogo/internal/library/fieldpolicy"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model"
)

type configCenterInstanceRow struct {
	model.ConfigCenterInstanceItem
	LabelsJSON *gjson.Json `json:"labels"`
}

func (s *Service) InstanceList(ctx context.Context, in model.ConfigCenterInstanceListInput) (*model.ConfigCenterInstanceListOutput, error) {
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(in.Page, in.PageSize)
	buildModel := func() *gdb.Model {
		query := dao.ConfigInstance.Ctx(ctx).As("i").
			InnerJoin("config_app a", "a.id=i.app_id AND a.tenant_id=i.tenant_id AND a.deleted_at IS NULL").
			InnerJoin("config_environment e", "e.id=i.environment_id AND e.tenant_id=i.tenant_id AND e.deleted_at IS NULL").
			Where("i.tenant_id", tenantID)
		if in.AppId > 0 {
			query = query.Where("i.app_id", in.AppId)
		}
		if in.EnvironmentId > 0 {
			query = query.Where("i.environment_id", in.EnvironmentId)
		}
		if keyword := strings.TrimSpace(in.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "i.client_ip ILIKE ? OR i.key_id ILIKE ? OR i.namespace_name ILIKE ?"), "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
		}
		return query
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	rows := make([]configCenterInstanceRow, 0)
	if err = buildModel().Fields("i.id,i.app_id,a.app_id AS app_code,e.code AS environment_code,i.cluster_name,i.data_center,i.namespace_name,i.key_id,i.client_ip,i.labels,i.release_key,i.last_seen_at").
		Order("i.last_seen_at DESC,i.id DESC").Limit((page-1)*pageSize, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.ConfigCenterInstanceItem, 0, len(rows))
	for _, row := range rows {
		item := row.ConfigCenterInstanceItem
		item.Labels = make(map[string]string)
		if row.LabelsJSON != nil && !row.LabelsJSON.IsNil() {
			_ = row.LabelsJSON.Scan(&item.Labels)
		}
		items = append(items, item)
	}
	return &model.ConfigCenterInstanceListOutput{Items: items, Total: total}, nil
}
