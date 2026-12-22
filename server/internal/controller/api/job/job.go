package job

import (
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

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
		return "", publicAuthError("job.bearer_token_invalid")
	}
	return token, nil
}

// publicAuthError 创建开放接口凭证报错；key 是翻译表里的编码。
func publicAuthError(key string) error {
	return inputerror.New(consts.CodeInvalidToken, key)
}
