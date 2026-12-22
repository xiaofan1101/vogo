package openapi

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// scopeNamesTx 按编号批量查出业务范围里任务的名称，页面回显已选项用；已删除的任务查不到，名称为空。
func scopeNamesTx(ctx context.Context, tx gdb.TX, tenant string, scopes []model.OpenAPIScope) ([]model.OpenAPIScopeNames, error) {
	jobs := []int64{}
	for _, scope := range scopes {
		if scope.JobId > 0 {
			jobs = append(jobs, scope.JobId)
		}
	}
	jobNames, err := namesByIDTx(ctx, dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: tenant}), jobs)
	if err != nil {
		return nil, err
	}
	out := make([]model.OpenAPIScopeNames, len(scopes))
	for i, scope := range scopes {
		out[i] = model.OpenAPIScopeNames{JobName: jobNames[scope.JobId]}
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
