package system

import (
	"encoding/json"
	"strings"
	"testing"

	appsv1 "vogo/api/admin/system/apps/v1"
	apptokensv1 "vogo/api/admin/system/apptokens/v1"
	openapiv1 "vogo/api/admin/system/openapi/v1"
	"vogo/internal/model"
)

func TestOpenAPIEmptyListsSerializeAsArrays(t *testing.T) {
	for _, input := range []any{nil, []model.OpenAPIRegistrationItem(nil), []model.OpenAPIRegistrationItem{}} {
		registrations, err := OpenAPIListItems[openapiv1.RegistrationItem](input)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(openapiv1.GetListRes{Items: registrations})
		if err != nil || string(raw) != `{"items":[]}` {
			t.Fatalf("empty registrations must serialize as an array: %s, %v", raw, err)
		}
	}
	apis, err := OpenAPIListItems[openapiv1.RegistrationItem]([]model.OpenAPIRegistrationItem{})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := OpenAPIListItems[apptokensv1.Item]([]model.OpenAPITokenItem{})
	if err != nil {
		t.Fatal(err)
	}
	apps, err := OpenAPIListItems[appsv1.Item]([]model.OpenAPIAppItem{})
	if err != nil {
		t.Fatal(err)
	}
	options, err := OpenAPIListItems[openapiv1.Option]([]model.OpenAPIOption{})
	if err != nil {
		t.Fatal(err)
	}
	for _, response := range []any{
		openapiv1.GetListRes{Items: apis},
		apptokensv1.GetListRes{Items: tokens},
		appsv1.GetListRes{Items: apps, Total: 0},
		openapiv1.OptionsRes{Items: options},
	} {
		raw, err := json.Marshal(response)
		if err != nil || !strings.Contains(string(raw), `"items":[]`) {
			t.Fatalf("empty response must contain an array: %s, %v", raw, err)
		}
	}
}

func TestOpenAPIListConversionPreservesValuesAndStringIDs(t *testing.T) {
	items, err := OpenAPIListItems[appsv1.Item]([]model.OpenAPIAppItem{{Id: 9007199254740999, Name: "验收应用", DeveloperName: "验收开发者", OpenAPIAppGrant: model.OpenAPIAppGrant{ApiCodes: []string{"openapi:config:read"}}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(appsv1.GetListRes{Items: items, Total: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "验收应用" || items[0].DeveloperName != "验收开发者" || len(items[0].ApiCodes) != 1 || !strings.Contains(string(raw), `"id":"9007199254740999"`) {
		t.Fatalf("list conversion changed populated values: %s", raw)
	}
}
