package configcenter

import (
	"database/sql"
	"fmt"
	"reflect"
	"testing"
)

func TestNormalizeConfigCenterSyncIDs(t *testing.T) {
	got, err := normalizeConfigCenterSyncIDs([]int64{3, 1, 3, 2})
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{3, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized ids = %#v, want %#v", got, want)
	}

	if _, err = normalizeConfigCenterSyncIDs([]int64{1, 0}); err == nil {
		t.Fatal("non-positive ids must be rejected")
	}
}

func TestValidateConfigCenterSyncTarget(t *testing.T) {
	source := configCenterNamespaceSyncScope{
		AppId: 1, EnvironmentId: 10, ClusterCode: "default", DataCenter: "ap-southeast-1",
	}
	tests := []struct {
		name    string
		target  configCenterNamespaceSyncScope
		wantErr bool
	}{
		{
			name:   "same app matching cluster in another environment",
			target: configCenterNamespaceSyncScope{AppId: 1, EnvironmentId: 11, ClusterCode: "default", DataCenter: "ap-southeast-1"},
		},
		{
			name:    "same environment",
			target:  configCenterNamespaceSyncScope{AppId: 1, EnvironmentId: 10, ClusterCode: "default", DataCenter: "ap-southeast-1"},
			wantErr: true,
		},
		{
			name:    "another app",
			target:  configCenterNamespaceSyncScope{AppId: 2, EnvironmentId: 11, ClusterCode: "default", DataCenter: "ap-southeast-1"},
			wantErr: true,
		},
		{
			name:    "different cluster code",
			target:  configCenterNamespaceSyncScope{AppId: 1, EnvironmentId: 11, ClusterCode: "canary", DataCenter: "ap-southeast-1"},
			wantErr: true,
		},
		{
			name:    "different data center",
			target:  configCenterNamespaceSyncScope{AppId: 1, EnvironmentId: 11, ClusterCode: "default", DataCenter: "ap-southeast-3"},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateConfigCenterSyncTarget(source, test.target)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateConfigCenterSyncTarget() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestConfigCenterSyncItemNeedsUpdate(t *testing.T) {
	source := configCenterSyncItem{
		Key: "timeout", Value: "3000", ValueType: "number", Status: 1, Sort: 10, Remark: "request timeout",
	}
	if configCenterSyncItemNeedsUpdate(source, source) {
		t.Fatal("equal items must not create a new draft version")
	}

	target := source
	target.Value = "1000"
	if !configCenterSyncItemNeedsUpdate(source, target) {
		t.Fatal("changed values must be synchronized")
	}

	secretSource := configCenterSyncItem{Key: "token", Value: "aesgcm:v1:source", ValueType: "string", IsSecret: true, Status: 1}
	secretTarget := secretSource
	secretTarget.Value = "aesgcm:v1:target"
	if !configCenterSyncItemNeedsUpdate(secretSource, secretTarget) {
		t.Fatal("different encrypted values must be synchronized without decrypting them")
	}
}

func TestValidateConfigCenterSyncStrategy(t *testing.T) {
	for _, strategy := range []string{"cover", "ignore"} {
		if err := validateConfigCenterSyncStrategy(strategy); err != nil {
			t.Fatalf("strategy %q should be accepted: %v", strategy, err)
		}
	}
	if err := validateConfigCenterSyncStrategy("replace"); err == nil {
		t.Fatal("unsupported strategy must be rejected")
	}
}

func TestConfigCenterSyncRecognizesMissingRows(t *testing.T) {
	if !isConfigCenterNoRows(sql.ErrNoRows) {
		t.Fatal("sql.ErrNoRows must be handled as an absent target resource")
	}
	if !isConfigCenterNoRows(fmt.Errorf("query target namespace: %w", sql.ErrNoRows)) {
		t.Fatal("wrapped sql.ErrNoRows must be handled as an absent target resource")
	}
	if isConfigCenterNoRows(fmt.Errorf("connection failed")) {
		t.Fatal("unrelated database errors must not be ignored")
	}
}
