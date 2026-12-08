package commerce

import (
	"context"

	"vogo/internal/library/i18n"
)

// refundErrorKeys 是退款最近查询错误分类（tenant_refund.last_error_code）对应的提示编码。
var refundErrorKeys = map[string]string{
	"provider_query_failed": "commerce.refund_query_failed",
}

// RefundErrorText 按请求语言返回退款最近查询错误的说明；没有错误时为空，没有登记的分类原样返回。
func RefundErrorText(ctx context.Context, code string) string {
	if code == "" {
		return ""
	}
	if key, ok := refundErrorKeys[code]; ok {
		return i18n.T(ctx, key, nil)
	}
	return code
}
