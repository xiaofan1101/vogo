// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package docs

import (
	"context"

	"vogo/api/api/docs/v1"
)

type IDocsV1 interface {
	Documents(ctx context.Context, req *v1.DocumentsReq) (res *v1.DocumentsRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Search(ctx context.Context, req *v1.SearchReq) (res *v1.SearchRes, err error)
	Tree(ctx context.Context, req *v1.TreeReq) (res *v1.TreeRes, err error)
}
