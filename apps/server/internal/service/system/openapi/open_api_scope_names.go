package openapi

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// scopeNamesTx 按编号批量查出业务范围里配置应用、环境和任务的名称，页面回显已选项用；已删除的对象查不到，名称为空。
func scopeNamesTx(ctx context.Context, tx gdb.TX, tenant string, scopes []model.OpenAPIScope) ([]model.OpenAPIScopeNames, error) {
	apps, envs, jobs := []int64{}, []int64{}, []int64{}
	for _, scope := range scopes {
		if scope.ConfigAppId > 0 {
			apps = append(apps, scope.ConfigAppId)
		}
		if scope.ConfigEnvironmentId > 0 {
			envs = append(envs, scope.ConfigEnvironmentId)
		}
		if scope.JobId > 0 {
			jobs = append(jobs, scope.JobId)
		}
	}
	appNames, err := namesByIDTx(ctx, dao.ConfigApp.Ctx(ctx).TX(tx).Where(do.ConfigApp{TenantId: tenant}), apps)
	if err != nil {
		return nil, err
	}
	envNames, err := namesByIDTx(ctx, dao.ConfigEnvironment.Ctx(ctx).TX(tx).Where(do.ConfigEnvironment{TenantId: tenant}), envs)
	if err != nil {
		return nil, err
	}
	jobNames, err := namesByIDTx(ctx, dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: tenant}), jobs)
	if err != nil {
		return nil, err
	}
	out := make([]model.OpenAPIScopeNames, len(scopes))
	for i, scope := range scopes {
		out[i] = model.OpenAPIScopeNames{ConfigAppName: appNames[scope.ConfigAppId], ConfigEnvironmentName: envNames[scope.ConfigEnvironmentId], JobName: jobNames[scope.JobId]}
	}
	return out, nil
}

func namesByIDTx(_ context.Context, query *gdb.Model, ids []int64) (map[int64]string, error) {
	names := map[int64]string{}
	if len(ids) == 0 {
		return names, nil
	}
	var rows []struct {
		Id   int64
		Name string
	}
	if err := query.Fields("id,name").WhereIn("id", ids).Scan(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		names[row.Id] = row.Name
	}
	return names, nil
}
