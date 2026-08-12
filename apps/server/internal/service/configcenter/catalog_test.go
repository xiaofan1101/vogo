package configcenter

import (
	"reflect"
	"testing"
)

func TestNewDefaultConfigNamespaceData(t *testing.T) {
	data := newDefaultConfigNamespaceData(101, "tenant_a", 201, 301, 401)
	tests := []struct {
		name string
		got  any
		want any
	}{
		{name: "id", got: data.Id, want: int64(101)},
		{name: "tenant", got: data.TenantId, want: "tenant_a"},
		{name: "app", got: data.AppId, want: int64(201)},
		{name: "cluster", got: data.ClusterId, want: int64(301)},
		{name: "name", got: data.Name, want: "application"},
		{name: "format", got: data.Format, want: "properties"},
		{name: "public", got: data.IsPublic, want: false},
		{name: "draft version", got: data.DraftVersion, want: int64(0)},
		{name: "status", got: data.Status, want: 1},
		{name: "remark", got: data.Remark, want: ""},
		{name: "created by", got: data.CreatedBy, want: int64(401)},
		{name: "updated by", got: data.UpdatedBy, want: int64(401)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !reflect.DeepEqual(test.got, test.want) {
				t.Fatalf("got %#v, want %#v", test.got, test.want)
			}
		})
	}
}

func TestConfigCenterRowIDsKeepSnowflakeValues(t *testing.T) {
	rows := []configCenterIDRow{{Id: 2087596610543427584}, {Id: 2087596610543427585}}
	got := configCenterRowIDs(rows)
	want := []int64{2087596610543427584, 2087596610543427585}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("config center ids = %#v, want %#v", got, want)
	}
}

func TestNamespaceLinkCascadeConditionsUseJoinAlias(t *testing.T) {
	if configCenterNamespaceLinkTargetCondition != "l.target_cluster_id = ?" {
		t.Fatalf("unexpected target condition: %q", configCenterNamespaceLinkTargetCondition)
	}
	if configCenterNamespaceLinkSourceCondition != "l.source_namespace_id = ?" {
		t.Fatalf("unexpected source condition: %q", configCenterNamespaceLinkSourceCondition)
	}
}
