package maintenance

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func execOrphanFixture(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func insertChunkUpload(t *testing.T, tenantID string) int64 {
	t.Helper()
	id := snowflake.GenID()
	execOrphanFixture(t, `INSERT INTO shared.sys_attachment_chunk_upload
		(id,tenant_id,created_by,file_name,file_size,head_sha256,chunk_size,chunk_count,storage_config_id,attachment_id,locator,oper_log_id)
		VALUES($1,$2,1,'a.bin',1,$3,1,1,1,0,'local:orphan-scan',0)`, id, tenantID, strings.Repeat("a", 64))
	return id
}

func insertCmsArticle(t *testing.T, tenantID string, categoryID int64, deleted bool) {
	t.Helper()
	id := snowflake.GenID()
	var deletedAt any
	if deleted {
		deletedAt = time.Now()
	}
	execOrphanFixture(t, `INSERT INTO shared.cms_article (id,tenant_id,title,slug,category_id,deleted_at) VALUES($1,$2,'t',$3,$4,$5)`,
		id, tenantID, "orphan-scan-"+strconv.FormatInt(id, 10), categoryID, deletedAt)
}

// countOrphansInOneStatement 用整张子表一条语句（buildTenantOrphanProbeSQL）数孤儿，作为分批结果的对照。
// 正式巡检只对没有 id 列的子表这样整表查（countTenantOrphansAtOnce），有 id 列的都分批：整表一条语句在 1000 万行的子表上
// 要一两秒。这里的查询写在测试的回调里，SQL 大数据量性能测试把它记成测试自己的语句，不当成正式巡检的语句去测。
func countOrphansInOneStatement(ctx context.Context, scope tenancy.ScopeInfo, tenantID string, relation relations.TenantOrphanRelation) (int64, error) {
	query, err := buildTenantOrphanProbeSQL(relation)
	if err != nil {
		return 0, err
	}
	var count int64
	err = withOrphanScanTenant(ctx, scope, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.Ctx(ctx).Raw(query, tenantID, systemopenapi.OrphanScanRowLimit).Value()
		count = value.Int64()
		return err
	})
	return count, err
}

// 孤儿巡检按子表主键分批，每批一个短事务：孤儿分散在不同批里也都要数到，强关系的父记录已删除算孤儿、已删除的子记录
// 不算，没有 id 列的子表整表查一次；每条关系分批数的结果和整张表一条语句数的相同。
func TestTenantOrphanScanCountsOrphansInEveryBatchPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()

	upload := insertChunkUpload(t, tenantID)
	// 五个分片的编号递增：第 1、3 个指向存在的上传记录，第 2、4、5 个指向不存在的；两行一批时三个孤儿分在三批里。
	for index, uploadID := range []int64{upload, snowflake.GenID(), upload, snowflake.GenID(), snowflake.GenID()} {
		execOrphanFixture(t, `INSERT INTO shared.sys_attachment_chunk_part (id,tenant_id,upload_id,chunk_index,size) VALUES($1,$2,$3,$4,1)`,
			snowflake.GenID(), tenantID, uploadID, index)
	}
	activeCategory, deletedCategory := snowflake.GenID(), snowflake.GenID()
	execOrphanFixture(t, `INSERT INTO shared.cms_category (id,tenant_id,name,slug) VALUES($1,$2,'a',$3)`, activeCategory, tenantID, "orphan-scan-a")
	execOrphanFixture(t, `INSERT INTO shared.cms_category (id,tenant_id,name,slug,deleted_at) VALUES($1,$2,'b',$3,now())`, deletedCategory, tenantID, "orphan-scan-b")
	insertCmsArticle(t, tenantID, activeCategory, false)
	insertCmsArticle(t, tenantID, deletedCategory, false)   // 文章和分类是强关系：分类已删除，文章算孤儿
	insertCmsArticle(t, tenantID, snowflake.GenID(), false) // 分类不存在
	insertCmsArticle(t, tenantID, snowflake.GenID(), true)  // 文章自己已删除，不算
	insertCmsArticle(t, tenantID, 0, false)                 // 没有分类，不算
	execOrphanFixture(t, `INSERT INTO shared.diagnostic_capture_chunk (tenant_id,capture_id,seq,data) VALUES($1,$2,0,'\x01'::bytea)`, tenantID, snowflake.GenID())

	found, err := scanTenantOrphans(ctx, tenantID, 2)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	want := []string{
		tenantID + ":cms_article.category_id->cms_category=2",
		tenantID + ":diagnostic_capture_chunk.capture_id->diagnostic_capture=1",
		tenantID + ":sys_attachment_chunk_part.upload_id->sys_attachment_chunk_upload=3",
	}
	if !slices.Equal(found, want) {
		t.Fatalf("batched orphan scan: want %v, got %v", want, found)
	}

	scope := tenancy.ScopeInfo{Id: tenantID}
	keyless, err := tenantTablesWithoutID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !keyless["diagnostic_capture_chunk"] || keyless["sys_attachment_chunk_part"] {
		t.Fatalf("tables without an id column are scanned at once, the others in batches: %v", keyless)
	}
	for _, relation := range relations.TenantOrphanRelations() {
		if keyless[relation.ChildTable] {
			continue
		}
		batched, err := countTenantOrphans(ctx, scope, tenantID, relation, true, 2)
		if err != nil {
			t.Fatalf("batched scan %s.%s: %v", relation.ChildTable, relation.ChildColumn, err)
		}
		whole, err := countOrphansInOneStatement(ctx, scope, tenantID, relation)
		if err != nil {
			t.Fatalf("whole-table scan %s.%s: %v", relation.ChildTable, relation.ChildColumn, err)
		}
		if batched != whole {
			t.Errorf("%s.%s->%s: batched scan counted %d orphans, the whole-table scan %d", relation.ChildTable, relation.ChildColumn, relation.ParentTable, batched, whole)
		}
	}
}

// 一条关系的孤儿跨批累计到上限时报成「1000+」。
func TestTenantOrphanScanReportsCappedCountAcrossBatchesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	execOrphanFixture(t, `INSERT INTO shared.sys_attachment_chunk_part (id,tenant_id,upload_id,chunk_index,size)
		SELECT $1::bigint + n, $2, $3::bigint + n, 0, 1 FROM generate_series(1, 1200) AS n`, snowflake.GenID(), tenantID, snowflake.GenID())

	found, err := scanTenantOrphans(context.Background(), tenantID, 500)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{tenantID + ":sys_attachment_chunk_part.upload_id->sys_attachment_chunk_upload=1000+"}
	if !slices.Equal(found, want) {
		t.Fatalf("want %v, got %v", want, found)
	}
}

func TestArrayOrphansCountEachActiveChildOncePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	scope, err := tenancy.Service().GetTenantScope(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	id := snowflake.GenID()
	for _, ids := range []string{`[]`, `["` + strconv.FormatInt(id, 10) + `"]`, `["1","2"]`, `[3]`, `["9223372036854775808"]`, `{}`} {
		execOrphanFixture(t, `INSERT INTO shared.admin_notice (id,tenant_id,title,target_ids) VALUES($1,$2,'array',$3::jsonb)`, id, tenantID, ids)
		id = snowflake.GenID()
	}
	rel := relations.TenantOrphanRelation{ChildTable: "admin_notice", ChildColumn: "target_ids", ParentTable: "admin_notice", ChildSoftDelete: true, ParentMustBeActive: true, ArrayReference: true}
	for _, batched := range []bool{false, true} {
		count, err := countTenantOrphans(ctx, scope, tenantID, rel, batched, 2)
		if err != nil || count != 4 {
			t.Errorf("batched=%v orphan rows=%d err=%v", batched, count, err)
		}
	}
}
