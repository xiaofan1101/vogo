package configcenter

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// 配置值和备注在接口入口先按长度拦截，导入的每一项同样校验；服务层另按 UTF-8 字节精确检查。
func TestItemWriteRequestsRejectOversizedFields(t *testing.T) {
	oversized := strings.Repeat("v", 64<<10+1)
	for name, req := range map[string]any{
		"save value":    &ItemSaveReq{NamespaceId: 1, Key: "k", Value: oversized},
		"save remark":   &ItemSaveReq{NamespaceId: 1, Key: "k", Remark: strings.Repeat("备", 501)},
		"import value":  &ItemImportReq{NamespaceId: 1, Items: []ImportItem{{Key: "k", Value: oversized}}},
		"import remark": &ItemImportReq{NamespaceId: 1, Items: []ImportItem{{Key: "k", Remark: strings.Repeat("备", 501)}}},
		"publish note":  &PublishReq{NamespaceId: 1, Title: "t", Comment: strings.Repeat("说", 1001)},
	} {
		if err := g.Validator().Data(req).Run(context.Background()); err == nil {
			t.Errorf("%s: oversized field must be rejected", name)
		}
	}
	if err := g.Validator().Data(&ItemImportReq{NamespaceId: 1, Items: []ImportItem{{Key: "k", Value: strings.Repeat("v", 64<<10)}}}).Run(context.Background()); err != nil {
		t.Errorf("a value at the limit must pass request validation: %v", err)
	}
}

func TestNamespaceSaveReqUsesClusterAsParentContext(t *testing.T) {
	reqType := reflect.TypeOf(NamespaceSaveReq{})
	if _, ok := reqType.FieldByName("AppId"); ok {
		t.Fatal("namespace save must derive app id from cluster id")
	}
	if _, ok := reqType.FieldByName("ClusterId"); !ok {
		t.Fatal("namespace save must require cluster id")
	}
}

func TestItemSyncContractUsesSourceNamespaceAndTargetClusters(t *testing.T) {
	reqType := reflect.TypeOf(ItemSyncReq{})
	for _, field := range []string{"SourceNamespaceId", "TargetClusterIds", "ItemIds", "Strategy"} {
		if _, ok := reqType.FieldByName(field); !ok {
			t.Fatalf("item sync request must contain %s", field)
		}
	}
	if _, ok := reqType.FieldByName("TargetEnvironmentIds"); ok {
		t.Fatal("item sync must target exact matching clusters, not ambiguous environments")
	}

	targetReqType := reflect.TypeOf(ItemSyncTargetListReq{})
	if _, ok := targetReqType.FieldByName("SourceNamespaceId"); !ok {
		t.Fatal("sync target lookup must derive source application and cluster from namespace")
	}
}

func manyIDs(count int) []int64 {
	ids := make([]int64, count)
	for index := range ids {
		ids[index] = int64(index + 1)
	}
	return ids
}

// 应用、环境、集群、命名空间和配置键按初始化 SQL 的列宽拦截；批量 ID、导入条数、同步范围和灰度 IP 按服务层上限拦截。
func TestConfigCenterRequestsBoundTextAndCollections(t *testing.T) {
	ctx := context.Background()
	ips := make([]string, 200)
	for index := range ips {
		ips[index] = "10.0.0.1"
	}
	atLimit := map[string]any{
		"app":       &AppSaveReq{AppId: strings.Repeat("a", 64), Name: strings.Repeat("名", 128), Owner: strings.Repeat("o", 128), Description: strings.Repeat("述", 2000)},
		"env":       &EnvironmentSaveReq{AppId: 1, Code: strings.Repeat("E", 32), Name: strings.Repeat("环", 64)},
		"cluster":   &ClusterSaveReq{EnvironmentId: 1, Code: strings.Repeat("c", 64), Name: strings.Repeat("群", 128), DataCenter: strings.Repeat("d", 64)},
		"item key":  &ItemSaveReq{NamespaceId: 1, Key: strings.Repeat("k", 256)},
		"gray ips":  &PublishReq{NamespaceId: 1, Title: "t", ReleaseType: "gray", GrayRule: GrayRule{IPs: ips}},
		"app ids":   &AppDeleteReq{Ids: manyIDs(100)},
		"sync ids":  &ItemSyncReq{SourceNamespaceId: 1, TargetClusterIds: manyIDs(100), ItemIds: manyIDs(5000), Strategy: "cover"},
		"import":    &ItemImportReq{NamespaceId: 1, Items: make([]ImportItem, 2000)},
		"search kw": &SearchReq{Page: 1, PageSize: 20, Keyword: strings.Repeat("s", 100)},
	}
	for name, req := range atLimit {
		if err := g.Validator().Data(req).Run(ctx); err != nil {
			t.Errorf("%s at the limit rejected: %v", name, err)
		}
	}
	oversized := map[string]any{
		"app id":         &AppSaveReq{AppId: strings.Repeat("a", 65), Name: "n"},
		"app desc":       &AppSaveReq{AppId: "a", Name: "n", Description: strings.Repeat("述", 2001)},
		"env code":       &EnvironmentSaveReq{AppId: 1, Code: strings.Repeat("E", 33), Name: "n"},
		"cluster dc":     &ClusterSaveReq{EnvironmentId: 1, Code: "c", Name: "n", DataCenter: strings.Repeat("d", 65)},
		"namespace":      &NamespaceSaveReq{ClusterId: 1, Name: strings.Repeat("n", 129)},
		"item key":       &ItemSaveReq{NamespaceId: 1, Key: strings.Repeat("k", 257)},
		"gray ip count":  &PublishReq{NamespaceId: 1, Title: "t", GrayRule: GrayRule{IPs: append(ips, "10.0.0.2")}},
		"gray ip length": &PublishReq{NamespaceId: 1, Title: "t", GrayRule: GrayRule{IPs: []string{strings.Repeat("1", 65)}}},
		"item ids":       &ItemStatusReq{Ids: manyIDs(101), Status: 1},
		"sync targets":   &ItemSyncReq{SourceNamespaceId: 1, TargetClusterIds: manyIDs(101), Strategy: "cover"},
		"sync items":     &ItemSyncReq{SourceNamespaceId: 1, TargetClusterIds: manyIDs(1), ItemIds: manyIDs(5001), Strategy: "cover"},
		"import count":   &ItemImportReq{NamespaceId: 1, Items: make([]ImportItem, 2001)},
		"search keyword": &SearchReq{Page: 1, PageSize: 20, Keyword: strings.Repeat("s", 101)},
	}
	for name, req := range oversized {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s: oversized field must be rejected", name)
		}
	}
}
