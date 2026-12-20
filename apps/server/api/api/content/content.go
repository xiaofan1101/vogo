// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package content

import (
	"context"

	"vogo/api/api/content/v1"
)

type IContentV1 interface {
	PortalArticleDetail(ctx context.Context, req *v1.PortalArticleDetailReq) (res *v1.PortalArticleDetailRes, err error)
	PortalArticleList(ctx context.Context, req *v1.PortalArticleListReq) (res *v1.PortalArticleListRes, err error)
	PortalHome(ctx context.Context, req *v1.PortalHomeReq) (res *v1.PortalHomeRes, err error)
	PortalLegal(ctx context.Context, req *v1.PortalLegalReq) (res *v1.PortalLegalRes, err error)
	PortalLegalVersions(ctx context.Context, req *v1.PortalLegalVersionsReq) (res *v1.PortalLegalVersionsRes, err error)
	PortalSiteConfig(ctx context.Context, req *v1.PortalSiteConfigReq) (res *v1.PortalSiteConfigRes, err error)
}
