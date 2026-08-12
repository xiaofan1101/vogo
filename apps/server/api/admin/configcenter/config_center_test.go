package configcenter

import (
	"reflect"
	"testing"
)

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
