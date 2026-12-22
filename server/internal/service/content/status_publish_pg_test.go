package content

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertDraftArticleTx 在默认租户插入一个文章分类和一篇草稿文章，返回文章 ID。
func insertDraftArticleTx(ctx context.Context, tx gdb.TX, actor int64) (int64, error) {
	categoryID, articleID := snowflake.GenID(), snowflake.GenID()
	if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{
		Id: categoryID, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("发布分类%d", categoryID), Slug: fmt.Sprintf("publish-%d", categoryID),
		Type: consts.CmsArticleType, Status: consts.StatusEnabled, CreatedBy: actor,
	}).Insert(); err != nil {
		return 0, err
	}
	_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(do.CmsArticle{
		Id: articleID, TenantId: consts.DefaultTenantId, CategoryId: categoryID, Title: fmt.Sprintf("草稿文章%d", articleID),
		Slug: fmt.Sprintf("draft-article-%d", articleID), Content: "草稿正文", Type: consts.CmsArticleType, Status: 0, CreatedBy: actor,
	}).Insert()
	return articleID, err
}

// 文章和文档第一次发布时记下发布时间；下线再重新发布保留第一次的发布时间（门户按它排序，重新上线不能把旧内容顶到最前），
// 状态照常变化。防的是发布后没有发布时间（门户排序、站点地图都用它），或每次重新上线都改掉发布时间。
func TestPublishingKeepsTheFirstPublishTimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		article, err := insertDraftArticleTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		document, err := insertDraftDocumentTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		for id, setStatus := range map[int64]func(int) error{
			article:  func(status int) error { return New().ArticleStatus(ctx, []int64{article}, status) },
			document: func(status int) error { return New().DocumentStatus(ctx, []int64{document}, status) },
		} {
			state := func() (int, string, error) {
				row, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{TenantId: consts.DefaultTenantId, Id: id}).Fields("status, published_at::text AS published_at").One()
				return row["status"].Int(), row["published_at"].String(), err
			}
			if err := setStatus(consts.StatusEnabled); err != nil {
				return fmt.Errorf("publishing %d: %w", id, err)
			}
			status, first, err := state()
			if err != nil {
				return err
			}
			if status != consts.StatusEnabled || first == "" {
				return fmt.Errorf("record %d after publishing: status=%d published_at=%q, want published with a publish time", id, status, first)
			}
			for _, next := range []int{consts.StatusDisabled, consts.StatusEnabled} {
				if err := setStatus(next); err != nil {
					return fmt.Errorf("changing %d to status %d: %w", id, next, err)
				}
				status, publishedAt, err := state()
				if err != nil {
					return err
				}
				if status != next || publishedAt != first {
					return fmt.Errorf("record %d after changing to %d: status=%d published_at=%q, want the first publish time %q", id, next, status, publishedAt, first)
				}
			}
		}
		return nil
	})
}

func TestBatchPublicationValidatesTypeAndStatePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		a, err := insertDraftArticleTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		b, err := insertDraftArticleTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		d, err := insertDraftDocumentTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		if New().ArticleStatus(ctx, []int64{a, d}, 1) == nil || New().DocumentStatus(ctx, []int64{d, a}, 1) == nil {
			return fmt.Errorf("article and document ids were accepted together")
		}
		if New().ArticleStatus(ctx, []int64{a, b}, 2) == nil {
			return fmt.Errorf("drafts cannot be taken offline")
		}
		if err := New().ArticleStatus(ctx, []int64{a}, 1); err != nil {
			return err
		}
		if err := New().ArticleStatus(ctx, []int64{a}, 2); err != nil {
			return err
		}
		// 一次操作中包含重新上线的文章和第一次发布的草稿。
		if err := New().ArticleStatus(ctx, []int64{b, a, a}, 1); err != nil {
			return err
		}
		count, err := dao.CmsArticle.Ctx(ctx).TX(tx).WhereIn("id", []int64{a, b, d}).Where("status", 1).WhereNotNull("published_at").Count()
		if err != nil || count != 2 {
			return fmt.Errorf("expected two published articles: %d, %v", count, err)
		}
		return New().ArticleStatus(ctx, []int64{a, b}, 2)
	})
}
