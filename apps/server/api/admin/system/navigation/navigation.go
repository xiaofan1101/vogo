// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package navigation

import (
	"context"

	"vogo/api/admin/system/navigation/v1"
)

type INavigationV1 interface {
	GetAllMenus(ctx context.Context, req *v1.GetAllMenusReq) (res *v1.GetAllMenusRes, err error)
}
