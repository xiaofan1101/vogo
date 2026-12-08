package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	systemopenapi "vogo/internal/service/system/openapi"
)

func TestManagedAPIRestoreDoesNotResurrectAccess(t *testing.T) {
	_, key, hash, err := systemopenapi.NewManagedAPIToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]json.RawMessage{
		"open_api_token":        json.RawMessage(fmt.Sprintf(`[{"id":1,"status":1,"token_key":%q,"secret_hash":%q}]`, key, hash)),
		"open_api_registration": json.RawMessage(`[{"id":2,"status":1,"public_key":"pub_old","auth_mode":"public"}]`),
	}
	if err := prepareManagedAPIRestore(context.Background(), tables); err != nil {
		t.Fatal(err)
	}
	tokens, err := decodeRestoreRows(tables["open_api_token"])
	if err != nil {
		t.Fatal(err)
	}
	if restoreInt64(tokens[0]["status"]) != 2 || stringFromJSON(tokens[0]["secret_hash"]) == hash || stringFromJSON(tokens[0]["token_key"]) == key {
		t.Fatal("restore revived a credential")
	}
	registrations, _ := decodeRestoreRows(tables["open_api_registration"])
	if restoreInt64(registrations[0]["status"]) != 2 || stringFromJSON(registrations[0]["public_key"]) == "pub_old" {
		t.Fatal("restore revived a public publication")
	}
}
