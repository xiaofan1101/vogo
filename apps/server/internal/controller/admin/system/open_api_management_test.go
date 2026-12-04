package system

import (
	"encoding/json"
	"strings"
	"testing"

	api "vogo/api/admin/system"
	"vogo/internal/model"
)

func TestOpenAPIEmptyListsSerializeAsArrays(t *testing.T) {
	for _, input := range []any{nil, []model.OpenAPIRegistrationItem(nil), []model.OpenAPIRegistrationItem{}} {
		registrations, err := openAPIListItems[api.OpenAPIRegistrationItem](input)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(api.OpenAPIListRes{Items: registrations})
		if err != nil || string(raw) != `{"items":[]}` {
			t.Fatalf("empty registrations must serialize as an array: %s, %v", raw, err)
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
	items, err := openAPIListItems[api.OpenAPITokenItem]([]model.OpenAPITokenItem{{Id: 9007199254740999, Name: "验收令牌", RoleName: "验收角色"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(api.OpenAPITokenListRes{Items: items, Total: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "验收令牌" || items[0].RoleName != "验收角色" || !strings.Contains(string(raw), `"id":"9007199254740999"`) {
		t.Fatalf("list conversion changed populated values: %s", raw)
	}
}
