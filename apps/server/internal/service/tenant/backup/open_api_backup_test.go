package backup

import (
	"context"
	"fmt"
	"testing"

	systemopenapi "vogo/internal/service/system/openapi"
)

func TestManagedAPIRestoreDoesNotResurrectAccess(t *testing.T) {
	_, key, hash, err := systemopenapi.NewManagedAPIToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, tokens, err := rewriteManagedAPIBatch(context.Background(), "open_api_token",
		backupRowBatch{[]byte(fmt.Sprintf(`{"id":1,"status":1,"token_key":%q,"secret_hash":%q}`, key, hash))})
	if err != nil {
		t.Fatal(err)
	}
	if restoreInt64(tokens[0]["status"]) != 2 || stringFromJSON(tokens[0]["secret_hash"]) == hash || stringFromJSON(tokens[0]["token_key"]) == key {
		t.Fatal("restore revived a credential")
	}
	_, registrations, err := rewriteManagedAPIBatch(context.Background(), "open_api_registration",
		backupRowBatch{[]byte(`{"id":2,"status":1,"public_key":"pub_old","auth_mode":"public"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if restoreInt64(registrations[0]["status"]) != 2 || stringFromJSON(registrations[0]["public_key"]) == "pub_old" {
		t.Fatal("restore revived a public publication")
	}
}
