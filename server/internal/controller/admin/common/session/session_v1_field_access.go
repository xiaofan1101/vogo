package session

import (
	"context"

	"vogo/api/admin/common/session/v1"
	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
)

func (c *ControllerV1) FieldAccess(ctx context.Context, req *v1.FieldAccessReq) (*v1.FieldAccessRes, error) {
	policy, err := systemaccess.CurrentFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	output := &v1.FieldAccessRes{Modes: map[string]map[string]string{}, Routes: map[string]v1.FieldAccessRoute{}}
	for _, resource := range fieldpolicy.Catalog.Resources {
		modes := map[string]string{}
		for _, field := range resource.Fields {
			if field.FixedReason != "" {
				continue
			}
			mode := "hidden"
			if policy.CanView(resource.Code, field.Code) {
				mode = "readonly"
				if policy.CanEdit(resource.Code, field.Code) {
					mode = "editable"
				}
			}
			modes[field.Code] = mode
		}
		output.Modes[resource.Code] = modes
	}
	for key, route := range fieldpolicy.Catalog.Routes {
		inputs := map[string]string{}
		resource, _ := fieldpolicy.ResourceFor(route.Resource)
		if !resource.ReadOnly {
			for path, ref := range route.Inputs {
				if field, ok := fieldpolicy.FieldFor(ref); ok && field.Writable && field.FixedReason == "" {
					inputs[path] = ref
				}
			}
		}
		output.Routes[key] = v1.FieldAccessRoute{Resource: route.Resource, Inputs: inputs, Queries: route.Queries}
	}
	return output, nil
}
