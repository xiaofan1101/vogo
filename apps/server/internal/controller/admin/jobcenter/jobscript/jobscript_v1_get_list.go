package jobscript

import (
	"context"

	"vogo/api/admin/jobcenter/jobscript/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.jobCenterSvc.JobScriptList(ctx, req.EnvironmentId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data))
	for _, item := range data {
		params := make([]v1.Param, 0, len(item.Spec.Params))
		for _, param := range item.Spec.Params {
			params = append(params, v1.Param{
				Name: param.Name, Type: param.Type, Required: param.Required, Description: param.Description,
				MaxLength: param.MaxLength, Min: param.Min, Max: param.Max, Enum: append([]string{}, param.Enum...), Pattern: param.Pattern,
			})
		}
		items = append(items, v1.Item{
			Type: item.Spec.Type, Name: item.Spec.Name, Description: item.Spec.Description, TimeoutSeconds: item.Spec.TimeoutSeconds,
			Params: params, Digest: item.Spec.Digest, AgentCount: item.AgentCount,
		})
	}
	return &v1.GetListRes{Items: items}, nil
}
