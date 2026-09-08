package system

import (
	"encoding/json"
	"strings"
	"testing"

	api "vogo/api/admin/system"
	"vogo/internal/model"
)

func TestOpenAPIEmptyListsSerializeAsArrays(t *testing.T) {
	for _, input := range []any{nil, []model.OpenAPIGroupItem(nil), []model.OpenAPIGroupItem{}} {
		groups, err := openAPIListItems[api.OpenAPIGroupItem](input)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(api.OpenAPIGroupListRes{Items: groups})
		if err != nil || string(raw) != `{"items":[]}` {
			t.Fatalf("empty groups must serialize as an array: %s, %v", raw, err)
		}
	}
	apis, err := openAPIListItems[api.OpenAPIRegistrationItem]([]model.OpenAPIRegistrationItem{})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := openAPIListItems[api.OpenAPITokenItem]([]model.OpenAPITokenItem{})
	if err != nil {
		t.Fatal(err)
	}
	options, err := openAPIListItems[api.OpenAPIOption]([]model.OpenAPIOption{})
	if err != nil {
		t.Fatal(err)
	}
	for _, response := range []any{
		api.OpenAPIListRes{Items: apis},
		api.OpenAPITokenListRes{Items: tokens, Total: 0},
		api.OpenAPIOptionsRes{Items: options},
	} {
		raw, err := json.Marshal(response)
		if err != nil || !strings.Contains(string(raw), `"items":[]`) {
			t.Fatalf("empty response must contain an array: %s, %v", raw, err)
		}
	}
}

func TestOpenAPIListConversionPreservesValuesAndStringIDs(t *testing.T) {
	items, err := openAPIListItems[api.OpenAPIGroupItem]([]model.OpenAPIGroupItem{{Id: 9007199254740999, Name: "验收分组", APICount: 2}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(api.OpenAPIGroupListRes{Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "验收分组" || items[0].APICount != 2 || !strings.Contains(string(raw), `"id":"9007199254740999"`) {
		t.Fatalf("list conversion changed populated values: %s", raw)
	}
}
