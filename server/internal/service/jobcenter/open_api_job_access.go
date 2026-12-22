package jobcenter

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	systemopenapi "vogo/internal/service/system/openapi"
)

func init() {
	systemopenapi.RegisterOpenAPIJobAuthorizer(openAPIJobAuthorizer{})
}

// openAPIJobAuthorizer 让开放 API 管理复用任务中心的触发授权，见 authorizeJobTrigger。
type openAPIJobAuthorizer struct{}

func (openAPIJobAuthorizer) AuthorizeJobBindingTx(ctx context.Context, _ gdb.TX, tenantID string, jobID int64, public bool) error {
	job, err := authorizeJobTrigger(ctx, tenantID, jobID)
	if err != nil {
		return err
	}
	// 公开接口没有调用方身份，脚本任务只允许通过有角色约束的 Token 触发。
	if public && isScriptHandler(job.HandlerType) {
		return permissionError("job.script_open_api_forbidden")
	}
	return nil
}

func (openAPIJobAuthorizer) JobTriggerOptionsTx(ctx context.Context, tx gdb.TX, tenantID, keyword string, limit int) ([]model.OpenAPIOption, error) {
	query := dao.JobDefinition.Ctx(ctx).TX(tx).As("j").
		Where("j.tenant_id", tenantID).Where("j.status", jobmodel.StatusEnabled).Where("j.api_trigger_enabled", true)
	query, err := applyJobDataScope(ctx, query, "j")
	if err != nil {
		return nil, err
	}
	canTriggerScripts, err := systemaccess.HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:job:script"})
	if err != nil {
		return nil, err
	}
	if !canTriggerScripts {
		query = query.WhereNotIn("j.handler_type", scriptHandlerTypes())
	}
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		query = query.Where("j.name ILIKE ?", pgmodel.LikeContains(keyword))
	}
	out := []model.OpenAPIOption{}
	err = query.Fields("j.id,j.name").Order("j.id").Limit(limit).Scan(&out)
	return out, err
}
