package gallery

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 图库列表是页面列表：总数先数到 pgmodel.ListTotalCap 条，超过时停在上限；后面的页照常能翻。
func TestGalleryListTotalStopsAtTheListCapPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	stubGallerySigning(t)
	actor := bizfixture.InsertGalleryActor(t, tenant)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: actor})
	base := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_gallery_image (id, tenant_id, name, attachment_id, status, sort)
		SELECT $1::bigint + n, $2, 'cap', $1::bigint + n, 1, 0 FROM generate_series(1, $3::int) AS n`, base, tenant, pgmodel.ListTotalCap+1); err != nil {
		t.Fatal(err)
	}

	list, err := NewGalleryService().List(ctx, &model.GalleryListInput{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != pgmodel.ListTotalCap || !list.TotalCapped || len(list.Items) != 10 {
		t.Fatalf("the total must stop at the list cap %d, got total=%d capped=%v items=%d", pgmodel.ListTotalCap, list.Total, list.TotalCapped, len(list.Items))
	}
	// 页面带 exactTotal 再请求一次：在图库的读事务里数全，事务照常提交。
	exact, err := NewGalleryService().List(pgmodel.WithExactListTotal(ctx, true), &model.GalleryListInput{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if exact.Total != pgmodel.ListTotalCap+1 || exact.TotalCapped || len(exact.Items) != 10 {
		t.Fatalf("an exact total must count every image, got total=%d capped=%v items=%d", exact.Total, exact.TotalCapped, len(exact.Items))
	}
	deep, err := NewGalleryService().List(ctx, &model.GalleryListInput{Page: pgmodel.ListTotalCap/10 + 1, PageSize: 10})
	if err != nil || len(deep.Items) != 1 {
		t.Fatalf("the row past the capped total must stay reachable, got %+v err=%v", deep, err)
	}
}
