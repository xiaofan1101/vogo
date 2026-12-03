package commerce

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

// 后台手工确认收款登记的凭证：凭证号写入支付流水的渠道交易号（provider_trade_no，varchar(128)），
// 回调幂等键随之为「渠道:凭证号」，同一渠道的凭证号因此只能登记一次；备注、确认人和确认时间写入
// 支付流水的 raw_payload，与流水同生命周期，不随用户改名或删除而变化。
const (
	paymentVoucherMaxRunes = 128
	paymentRemarkMaxRunes  = 500
)

// manualPaymentConfirmation 是后台登记收款时的确认信息。ConfirmedByName 保存确认人用户名快照。
type manualPaymentConfirmation struct {
	Remark          string
	ConfirmedBy     int64
	ConfirmedByName string
}

// normalizeManualPaymentVoucher 校验收款凭证：凭证号去首尾空格后 1-128 个字符，备注去首尾空格后不超过 500 个字符。
// 字符数按 Unicode 字符计，与接口 max-length 校验和 PostgreSQL varchar 长度一致。
func normalizeManualPaymentVoucher(voucherNo, remark string) (string, string, error) {
	voucherNo = strings.TrimSpace(voucherNo)
	if voucherNo == "" {
		return "", "", gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "收款凭证号不能为空")
	}
	if utf8.RuneCountInString(voucherNo) > paymentVoucherMaxRunes {
		return "", "", commerceInputError("收款凭证号不能超过128个字符")
	}
	remark = strings.TrimSpace(remark)
	if utf8.RuneCountInString(remark) > paymentRemarkMaxRunes {
		return "", "", commerceInputError("收款备注不能超过500个字符")
	}
	return voucherNo, remark, nil
}

// orderPaymentRawPayload 生成支付流水的 raw_payload：渠道回调只记渠道和交易号；
// 后台手工确认另记备注、确认人和确认时间（UTC，与列表时间格式一致）。
func orderPaymentRawPayload(provider, providerTradeNo string, manual *manualPaymentConfirmation, confirmedAt time.Time) ([]byte, error) {
	payload := map[string]string{
		"provider":        strings.ToLower(provider),
		"providerTradeNo": providerTradeNo,
	}
	if manual != nil {
		payload["remark"] = manual.Remark
		payload["confirmedBy"] = strconv.FormatInt(manual.ConfirmedBy, 10)
		payload["confirmedByName"] = manual.ConfirmedByName
		payload["confirmedAt"] = confirmedAt.UTC().Format(time.RFC3339)
	}
	return json.Marshal(payload)
}
