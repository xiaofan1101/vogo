package jobcenter

import "testing"

func TestCredentialRoundTripAndHashVerification(t *testing.T) {
	for _, prefix := range []string{AgentTokenPrefix, TriggerTokenPrefix} {
		credential, err := GenerateCredential(prefix)
		if err != nil {
			t.Fatal(err)
		}
		tokenID, err := ParseCredentialID(credential.Token, prefix)
		if err != nil {
			t.Fatal(err)
		}
		if tokenID != credential.TokenID {
			t.Fatalf("token id = %q, want %q", tokenID, credential.TokenID)
		}
		if !VerifyCredential(credential.Token, credential.SecretHash) {
			t.Fatal("fresh credential did not verify")
		}
		if VerifyCredential(credential.Token+"x", credential.SecretHash) {
			t.Fatal("modified credential verified")
		}
	}
}

func TestParseCredentialRejectsWrongPrefixAndMalformedValues(t *testing.T) {
	credential, err := GenerateCredential(AgentTokenPrefix)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"", "vja_missing-secret", "vja_.secret", credential.Token + ".extra"} {
		if _, err := ParseCredentialID(token, AgentTokenPrefix); err == nil {
			t.Fatalf("expected malformed token error for %q", token)
		}
	}
	if _, err := ParseCredentialID(credential.Token, TriggerTokenPrefix); err == nil {
		t.Fatal("expected wrong-prefix error")
	}
}
