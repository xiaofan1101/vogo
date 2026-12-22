// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package deptmember

import (
	"context"

	"vogo/api/admin/system/deptmember/v1"
)

type IDeptmemberV1 interface {
	MemberAssociate(ctx context.Context, req *v1.MemberAssociateReq) (res *v1.MemberAssociateRes, err error)
	MemberPrimary(ctx context.Context, req *v1.MemberPrimaryReq) (res *v1.MemberPrimaryRes, err error)
	Members(ctx context.Context, req *v1.MembersReq) (res *v1.MembersRes, err error)
}
