package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	systemservice "vogo/internal/service/system"
	"vogo/internal/snapshot"
)

func TestManagedAPIRestoreDoesNotResurrectAccess(t *testing.T) {
	_, key, hash, err := systemservice.NewManagedAPIToken(context.Background())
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
	tokens, err := snapshot.DecodeRestoreRows(tables["open_api_token"])
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.RestoreInt64(tokens[0]["status"]) != 2 || snapshot.StringFromJSON(tokens[0]["secret_hash"]) == hash || snapshot.StringFromJSON(tokens[0]["token_key"]) == key {
		t.Fatal("restore revived a credential")
	}
	registrations, _ := snapshot.DecodeRestoreRows(tables["open_api_registration"])
	if snapshot.RestoreInt64(registrations[0]["status"]) != 2 || snapshot.StringFromJSON(registrations[0]["public_key"]) == "pub_old" {
		t.Fatal("restore revived a public publication")
	}
}
