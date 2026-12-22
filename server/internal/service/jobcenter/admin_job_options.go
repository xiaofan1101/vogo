package jobcenter

import (
	"context"

	"vogo/internal/dao"
	jobmodel "vogo/internal/model/jobcenter"
)

func (s *Service) JobOptions(ctx context.Context) ([]jobmodel.JobOption, error) {
	model := dao.JobDefinition.Ctx(ctx).As("j").Where("j.tenant_id", tenantIdFromContext(ctx)).Where("j.deleted_at IS NULL")
	model, err := applyJobDataScope(ctx, model, "j")
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.JobOption, 0)
	err = model.Fields("j.id,j.code,j.name").Order("j.name ASC,j.id ASC").Scan(&items)
	return items, err
}
