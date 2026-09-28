package recycle

import (
	"reflect"
	"testing"

	"vogo/internal/service/system/menuseed"
	recyclecatalog "vogo/internal/service/system/recycle/catalog"
)

func TestDeletedDataMutationRequiresViewAndAction(t *testing.T) {
	for _, action := range []string{"restore", "purge"} {
		want := []string{"system:user:deleted:list", "system:user:deleted:" + action}
		if got := deletedDataRequiredCodes("system:user", action); !reflect.DeepEqual(got, want) {
			t.Fatalf("permission conjunction: got %v, want %v", got, want)
		}
	}
}

func TestDeletedDataCatalogDoesNotExposeSecrets(t *testing.T) {
	for resource, definition := range recyclecatalog.DeletedDataResources {
		for _, field := range definition.Fields {
			switch field {
			case "password", "email", "phone", "secret_hash", "token_id", "value", "field_permissions":
				t.Fatalf("resource %s exposes a sensitive field without the field-permission mapper: %s", resource, field)
			}
		}
	}
}

func TestDeletedDataButtonsFollowPackageBusinessScope(t *testing.T) {
	rows := []menuseed.TenantMenuSeedRow{
		{Id: 1, AuthCode: "system:user:list"},
		{Id: 2, AuthCode: "system:user:deleted:list"},
		{Id: 3, AuthCode: "system:user:deleted:restore"},
		{Id: 4, AuthCode: "system:role:deleted:purge"},
	}
	allowed := menuseed.BuildTenantSeedMenuAllowSet(rows, []int64{1})
	if !allowed[2] || !allowed[3] || allowed[4] {
		t.Fatalf("package availability = %v", allowed)
	}
	for _, code := range []string{"system:user:deleted:list", "system:user:deleted:restore", "system:user:deleted:purge"} {
		if !recyclecatalog.IsDeletedDataPermission(code) {
			t.Fatalf("must require explicit role grant: %s", code)
		}
	}
}
