package configuration

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/agentmanager/configuration/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Package(ctx context.Context, req *v1.PackageReq) (*v1.PackageRes, error) {
	file, err := c.agentManagerSvc.ConfigurationPackage(ctx, agentmodel.ConfigurationPackageInput{
		ConfigurationId: req.Id, OS: req.OS, Arch: req.Arch,
		Activation: req.Activation, ValidityMinutes: req.ValidityMinutes,
	})
	if err != nil {
		return nil, err
	}
	response := ghttp.RequestFromCtx(ctx).Response
	response.Header().Set("Content-Type", "application/octet-stream")
	response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, file.Filename))
	response.Header().Set("X-Vogo-Agent-Version", file.Version)
	response.Header().Set("X-Vogo-Agent-Sha256", file.SHA256)
	response.Header().Set("Access-Control-Expose-Headers", "Content-Disposition, X-Vogo-Agent-Version, X-Vogo-Agent-Sha256")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Write(file.Content)
	return nil, nil
}
