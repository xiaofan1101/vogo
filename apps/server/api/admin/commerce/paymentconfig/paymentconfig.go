// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package paymentconfig

import (
	"context"

	"vogo/api/admin/commerce/paymentconfig/v1"
)

type IPaymentconfigV1 interface {
	CommercePaymentConfig(ctx context.Context, req *v1.CommercePaymentConfigReq) (res *v1.CommercePaymentConfigRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
