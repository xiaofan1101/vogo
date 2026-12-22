package openapi

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
)

// 本包的测试不引入任务中心（任务中心依赖本包），绑定任务时用一个全部放行的授权器代替。
// 任务中心自己的触发授权规则在 jobcenter 包的 open_api_job_access_pg_test.go 里测。
type allowAllJobAuthorizer struct{}

func (allowAllJobAuthorizer) AuthorizeJobBindingTx(context.Context, gdb.TX, string, int64, bool) error {
	return nil
}

func (allowAllJobAuthorizer) JobTriggerOptionsTx(context.Context, gdb.TX, string, string, int) ([]model.OpenAPIOption, error) {
	return []model.OpenAPIOption{}, nil
}

func init() { RegisterOpenAPIJobAuthorizer(allowAllJobAuthorizer{}) }
