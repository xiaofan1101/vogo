package job

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/api/job/v1"
	"vogo/internal/consts"
	jobcenterService "vogo/internal/service/jobcenter"
)

var Job = cJob{}

type cJob struct{}

func (c *cJob) Trigger(ctx context.Context, req *v1.TriggerReq) (*v1.TriggerRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredBearerToken(ghttp.RequestFromCtx(ctx))
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateTrigger(ctx, bearer)
	if err != nil {
		return nil, err
	}
	data, err := service.TriggerAPI(ctx, identity, req.RequestId, req.Params)
	if err != nil {
		return nil, err
	}
	return &v1.TriggerRes{ExecutionId: data.ExecutionId, Accepted: true}, nil
}

func bearerToken(r *ghttp.Request) string {
	if r == nil {
		return ""
	}
	return parseBearerToken(r.GetHeader("Authorization"))
}

func parseBearerToken(authorization string) string {
	parts := strings.Fields(strings.TrimSpace(authorization))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func requiredBearerToken(r *ghttp.Request) (string, error) {
	token := bearerToken(r)
	if token == "" {
		return "", publicAuthError("Authorization Bearer 凭证缺失或格式错误")
	}
	return token, nil
}

func publicAuthError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), message)
}
