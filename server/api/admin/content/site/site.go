// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package site

import (
	"context"

	"vogo/api/admin/content/site/v1"
)

type ISiteV1 interface {
	Appearance(ctx context.Context, req *v1.AppearanceReq) (res *v1.AppearanceRes, err error)
	Get(ctx context.Context, req *v1.GetReq) (res *v1.GetRes, err error)
	Section(ctx context.Context, req *v1.SectionReq) (res *v1.SectionRes, err error)
	Seo(ctx context.Context, req *v1.SeoReq) (res *v1.SeoRes, err error)
}
