package commerce

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	configservice "vogo/internal/service/system/config"
)

const (
	commerceOrderStatusPending = consts.TenantOrderStatusPending
	commerceOrderStatusPaid    = consts.TenantOrderStatusPaid
	commerceOrderStatusClosed  = consts.TenantOrderStatusClosed

	commerceInvoiceStatusApplied  = "applied"
	commerceInvoiceStatusIssued   = "issued"
	commerceInvoiceStatusRejected = "rejected"
	commerceInvoiceStatusVoided   = "voided"

	commerceContractStatusDraft     = "draft"
	commerceContractStatusReviewing = "reviewing"
	commerceContractStatusApproved  = "approved"
	commerceContractStatusRejected  = "rejected"
	commerceContractStatusSigned    = "signed"
	commerceContractStatusArchived  = "archived"
)

type Service struct {
	configSvc *configservice.Service
}

var (
	orderNoTenantSanitizer = regexp.MustCompile(`[^A-Za-z0-9]+`)
	refundRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,32}$`)
)

func New() *Service {
	return &Service{
		configSvc: configservice.New(),
	}
}

func requireSingleCommerceRow(result sql.Result, message string) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return gerror.New(message)
	}
	return nil
}

// buildCommerceOrderNo 生成订单号，时间取系统时区（time.Local 随 system.timezone 更新）。
func buildCommerceOrderNo(tenantId string, now time.Time, seq int64) string {
	tenantPart := strings.ToUpper(orderNoTenantSanitizer.ReplaceAllString(tenantId, ""))
	if tenantPart == "" {
		tenantPart = "TENANT"
	}
	return fmt.Sprintf("ORD%s%s%d", now.In(time.Local).Format("20060102150405"), tenantPart, seq)
}

func calculateOrderAmountCents(unitAmountCents int64, months int) (int64, error) {
	if unitAmountCents < 0 {
		return 0, inputerror.New(consts.CodeParamInvalid, "commerce.unit_amount_negative")
	}
	if months <= 0 {
		return 0, inputerror.New(consts.CodeParamInvalid, "commerce.months_not_positive")
	}
	return unitAmountCents * int64(months), nil
}

func normalizeCommerceCurrency(currency string) string {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		return "CNY"
	}
	return currency
}

// normalizeCommerceSubject 返回订单标题：没填时按建单人的请求语言生成默认标题。写进去之后是可以修改的数据，读出不再翻译。
func normalizeCommerceSubject(ctx context.Context, subject, tenantName, packageName string, months int) string {
	subject = strings.TrimSpace(subject)
	if subject != "" {
		return subject
	}
	return i18n.T(ctx, "commerce.order_subject_default", i18n.Params{"tenantName": tenantName, "packageName": packageName, "months": months})
}

// normalizeCommerceAttachmentID 解析附件 ID；field 是报错里的字段名称（编码），按请求语言翻译。
func normalizeCommerceAttachmentID(value string, field i18n.Message) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	attachmentId, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, inputerror.Invalid("commerce.attachment_field_invalid", i18n.Params{"field": field})
	}
	if attachmentId < 0 {
		return 0, inputerror.Invalid("commerce.attachment_field_negative", i18n.Params{"field": field})
	}
	return attachmentId, nil
}
