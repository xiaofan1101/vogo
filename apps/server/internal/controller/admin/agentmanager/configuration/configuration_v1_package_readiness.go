package configuration

import (
	"context"

	"vogo/api/admin/agentmanager/configuration/v1"
)

func (c *ControllerV1) PackageReadiness(ctx context.Context, req *v1.PackageReadinessReq) (*v1.PackageReadinessRes, error) {
	readiness, err := c.agentManagerSvc.ConfigurationPackageReadiness(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	targets := make([]v1.PackageTarget, 0, len(readiness.Targets))
	for _, target := range readiness.Targets {
		targets = append(targets, v1.PackageTarget{
			OS: target.OS, Arch: target.Arch, Available: target.Available, Reason: target.Reason,
			FileName: target.FileName, Version: target.Version, TemplateSHA256: target.TemplateSHA256,
		})
	}
	return &v1.PackageReadinessRes{
		Ready: readiness.Ready, Reasons: readiness.Reasons, Version: readiness.Version, Targets: targets,
	}, nil
}
