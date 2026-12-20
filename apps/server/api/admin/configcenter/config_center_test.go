package configcenter_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	appv1 "vogo/api/admin/configcenter/app/v1"
	clusterv1 "vogo/api/admin/configcenter/cluster/v1"
	configcenterv1 "vogo/api/admin/configcenter/configcenter/v1"
	environmentv1 "vogo/api/admin/configcenter/environment/v1"
	itemv1 "vogo/api/admin/configcenter/item/v1"
	itemsynctargetv1 "vogo/api/admin/configcenter/itemsynctarget/v1"
	namespacev1 "vogo/api/admin/configcenter/namespace/v1"
	releasev1 "vogo/api/admin/configcenter/release/v1"
)

// 配置值和备注在接口入口先按长度拦截，导入的每一项同样校验；服务层另按 UTF-8 字节精确检查。
func TestItemWriteRequestsRejectOversizedFields(t *testing.T) {
	oversized := strings.Repeat("v", 64<<10+1)
	for name, req := range map[string]any{
		"save value":    &itemv1.CreateReq{Fields: itemv1.Fields{NamespaceId: 1, Key: "k", Value: oversized}},
		"save remark":   &itemv1.CreateReq{Fields: itemv1.Fields{NamespaceId: 1, Key: "k", Remark: strings.Repeat("备", 501)}},
		"import value":  &itemv1.ImportReq{NamespaceId: 1, Items: []itemv1.ImportItem{{Key: "k", Value: oversized}}},
		"import remark": &itemv1.ImportReq{NamespaceId: 1, Items: []itemv1.ImportItem{{Key: "k", Remark: strings.Repeat("备", 501)}}},
		"publish note":  &releasev1.PublishReq{NamespaceId: 1, Title: "t", Comment: strings.Repeat("说", 1001)},
	} {
		if err := g.Validator().Data(req).Run(context.Background()); err == nil {
			t.Errorf("%s: oversized field must be rejected", name)
		}
	}
	if err := g.Validator().Data(&itemv1.ImportReq{NamespaceId: 1, Items: []itemv1.ImportItem{{Key: "k", Value: strings.Repeat("v", 64<<10)}}}).Run(context.Background()); err != nil {
		t.Errorf("a value at the limit must pass request validation: %v", err)
	}
}

func TestNamespaceSaveReqUsesClusterAsParentContext(t *testing.T) {
	reqType := reflect.TypeOf(namespacev1.CreateReq{Fields: namespacev1.Fields{}})
	if _, ok := reqType.FieldByName("AppId"); ok {
		t.Fatal("namespace save must derive app id from cluster id")
	}
	if _, ok := reqType.FieldByName("ClusterId"); !ok {
		t.Fatal("namespace save must require cluster id")
	}
}

func TestItemSyncContractUsesSourceNamespaceAndTargetClusters(t *testing.T) {
	reqType := reflect.TypeOf(itemv1.SyncReq{})
	for _, field := range []string{"SourceNamespaceId", "TargetClusterIds", "ItemIds", "Strategy"} {
		if _, ok := reqType.FieldByName(field); !ok {
			t.Fatalf("item sync request must contain %s", field)
		}
	}
	if _, ok := reqType.FieldByName("TargetEnvironmentIds"); ok {
		t.Fatal("item sync must target exact matching clusters, not ambiguous environments")
	}

	targetReqType := reflect.TypeOf(itemsynctargetv1.GetListReq{})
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
		"app":       &appv1.CreateReq{Fields: appv1.Fields{AppId: strings.Repeat("a", 64), Name: strings.Repeat("名", 128), Owner: strings.Repeat("o", 128), Description: strings.Repeat("述", 2000)}},
		"env":       &environmentv1.CreateReq{Fields: environmentv1.Fields{AppId: 1, Code: strings.Repeat("E", 32), Name: strings.Repeat("环", 64)}},
		"cluster":   &clusterv1.CreateReq{Fields: clusterv1.Fields{EnvironmentId: 1, Code: strings.Repeat("c", 64), Name: strings.Repeat("群", 128), DataCenter: strings.Repeat("d", 64)}},
		"item key":  &itemv1.CreateReq{Fields: itemv1.Fields{NamespaceId: 1, Key: strings.Repeat("k", 256)}},
		"gray ips":  &releasev1.PublishReq{NamespaceId: 1, Title: "t", ReleaseType: "gray", GrayRule: releasev1.GrayRule{IPs: ips}},
		"app ids":   &appv1.DeleteReq{Ids: manyIDs(100)},
		"sync ids":  &itemv1.SyncReq{SourceNamespaceId: 1, TargetClusterIds: manyIDs(100), ItemIds: manyIDs(5000), Strategy: "cover"},
		"import":    &itemv1.ImportReq{NamespaceId: 1, Items: make([]itemv1.ImportItem, 2000)},
		"search kw": &configcenterv1.SearchReq{Page: 1, PageSize: 20, Keyword: strings.Repeat("s", 100)},
	}
	for name, req := range atLimit {
		if err := g.Validator().Data(req).Run(ctx); err != nil {
			t.Errorf("%s at the limit rejected: %v", name, err)
		}
	}
	oversized := map[string]any{
		"app id":         &appv1.CreateReq{Fields: appv1.Fields{AppId: strings.Repeat("a", 65), Name: "n"}},
		"app desc":       &appv1.CreateReq{Fields: appv1.Fields{AppId: "a", Name: "n", Description: strings.Repeat("述", 2001)}},
		"env code":       &environmentv1.CreateReq{Fields: environmentv1.Fields{AppId: 1, Code: strings.Repeat("E", 33), Name: "n"}},
		"cluster dc":     &clusterv1.CreateReq{Fields: clusterv1.Fields{EnvironmentId: 1, Code: "c", Name: "n", DataCenter: strings.Repeat("d", 65)}},
		"namespace":      &namespacev1.CreateReq{Fields: namespacev1.Fields{ClusterId: 1, Name: strings.Repeat("n", 129)}},
		"item key":       &itemv1.CreateReq{Fields: itemv1.Fields{NamespaceId: 1, Key: strings.Repeat("k", 257)}},
		"gray ip count":  &releasev1.PublishReq{NamespaceId: 1, Title: "t", GrayRule: releasev1.GrayRule{IPs: append(ips, "10.0.0.2")}},
		"gray ip length": &releasev1.PublishReq{NamespaceId: 1, Title: "t", GrayRule: releasev1.GrayRule{IPs: []string{strings.Repeat("1", 65)}}},
		"item ids":       &itemv1.StatusReq{Ids: manyIDs(101), Status: 1},
		"sync targets":   &itemv1.SyncReq{SourceNamespaceId: 1, TargetClusterIds: manyIDs(101), Strategy: "cover"},
		"sync items":     &itemv1.SyncReq{SourceNamespaceId: 1, TargetClusterIds: manyIDs(1), ItemIds: manyIDs(5001), Strategy: "cover"},
		"import count":   &itemv1.ImportReq{NamespaceId: 1, Items: make([]itemv1.ImportItem, 2001)},
		"search keyword": &configcenterv1.SearchReq{Page: 1, PageSize: 20, Keyword: strings.Repeat("s", 101)},
	}
	for name, req := range oversized {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s: oversized field must be rejected", name)
		}
	}
}
