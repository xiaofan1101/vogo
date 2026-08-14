package agentsecret

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestKMSProviderDispatchAndErrorWrapping(t *testing.T) {
	original := kmsDecryptors["aws"]
	t.Cleanup(func() { kmsDecryptors["aws"] = original })
	kmsDecryptors["aws"] = func(_ context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
		if config.KeyID != "key-a" || string(ciphertext) != "ciphertext" {
			t.Fatal("provider input was not forwarded")
		}
		return []byte("12345678901234567890123456789012"), nil
	}
	plaintext, err := decryptKMSKey(context.Background(), KMSConfig{Provider: " AWS ", KeyID: "key-a"}, []byte("ciphertext"))
	if err != nil || len(plaintext) != 32 {
		t.Fatalf("unexpected dispatch result: %v", err)
	}
	kmsDecryptors["aws"] = func(context.Context, KMSConfig, []byte) ([]byte, error) {
		return nil, errors.New("remote unavailable")
	}
	_, err = decryptKMSKey(context.Background(), KMSConfig{Provider: "aws"}, nil)
	if err == nil || !strings.Contains(err.Error(), "aws KMS decrypt failed") {
		t.Fatalf("provider error was not safely wrapped: %v", err)
	}
}

func TestKMSProviderPlaintextDecodingAndUnsupportedProvider(t *testing.T) {
	want := []byte("1234567890123456")
	got, err := decodeProviderPlaintext(base64.StdEncoding.EncodeToString(want))
	if err != nil || string(got) != string(want) {
		t.Fatalf("base64 plaintext decode failed: %v", err)
	}
	if _, err = decodeProviderPlaintext("not-base64"); err == nil {
		t.Fatal("invalid plaintext encoding must fail")
	}
	if _, err = decryptKMSKey(context.Background(), KMSConfig{Provider: "unknown"}, nil); err == nil {
		t.Fatal("unsupported provider must fail")
	}
}

func TestEncodeProviderCiphertextPreservesConfiguredBase64Value(t *testing.T) {
	configured := "cHJvdmlkZXItY2lwaGVydGV4dA=="
	raw, err := base64.StdEncoding.DecodeString(configured)
	if err != nil {
		t.Fatal(err)
	}
	if got := encodeProviderCiphertext(raw); got != configured {
		t.Fatalf("provider ciphertext = %q, want %q", got, configured)
	}
}

func TestHuaweiAlgorithmWhitelist(t *testing.T) {
	for _, value := range []string{"SYMMETRIC_DEFAULT", "RSAES_OAEP_SHA_256", "SM2_ENCRYPT"} {
		if _, err := huaweiAlgorithm(value); err != nil {
			t.Fatalf("algorithm %s should be accepted: %v", value, err)
		}
	}
	if _, err := huaweiAlgorithm("unsafe"); err == nil {
		t.Fatal("unknown algorithm must fail")
	}
}

func TestKMSAuthenticationMethodMatrix(t *testing.T) {
	valid := []KMSConfig{
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "static", Auth: map[string]string{"accessKeyId": "id", "secretAccessKey": "secret"}},
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "profile", Auth: map[string]string{"profile": "production"}},
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "web_identity", Auth: map[string]string{"roleArn": "arn:aws:iam::1:role/a", "tokenFilePath": "/var/run/token"}},
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "assume_role", Auth: map[string]string{"roleArn": "arn:aws:iam::1:role/a"}},
		{Provider: "gcp", KeyID: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json", Auth: map[string]string{"credentialsJson": `{"type":"service_account"}`}},
		{Provider: "azure", VaultURL: "https://vault.vault.azure.net", KeyID: "key", AuthMethod: "client_secret", Auth: map[string]string{"tenantId": "tenant", "clientId": "client", "clientSecret": "secret"}},
		{Provider: "azure", VaultURL: "https://vault.vault.azure.net", KeyID: "key", AuthMethod: "client_certificate", Auth: map[string]string{"tenantId": "tenant", "clientId": "client", "certificatePem": "pem"}},
		{Provider: "azure", VaultURL: "https://vault.vault.azure.net", KeyID: "key", AuthMethod: "workload_identity", Auth: map[string]string{"tenantId": "tenant", "clientId": "client", "tokenFilePath": "/var/run/token"}},
		{Provider: "azure", VaultURL: "https://vault.vault.azure.net", KeyID: "key", AuthMethod: "managed_identity"},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "access_key", Auth: map[string]string{"accessKeyId": "id", "accessKeySecret": "secret"}},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "oidc_role_arn", Auth: map[string]string{"roleArn": "role", "oidcProviderArn": "provider", "oidcTokenFilePath": "/var/run/token"}},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "static", Auth: map[string]string{"secretId": "id", "secretKey": "secret"}},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "role_arn", Auth: map[string]string{"secretId": "id", "secretKey": "secret", "roleArn": "role"}},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "static", Auth: map[string]string{"accessKey": "id", "secretKey": "secret"}},
	}
	for _, config := range valid {
		if err := ValidateKMSConfig(config); err != nil {
			t.Errorf("valid %s/%s config rejected: %v", config.Provider, config.AuthMethod, err)
		}
	}
	for _, provider := range []string{"aws", "gcp", "azure", "alibaba", "tencent", "huawei"} {
		config := KMSConfig{Provider: provider, AuthMethod: "default", Region: "ap-southeast-1", KeyID: "key", VaultURL: "https://vault.vault.azure.net"}
		if err := ValidateKMSConfig(config); err != nil {
			t.Errorf("default %s authentication rejected: %v", provider, err)
		}
	}
	invalid := []KMSConfig{
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "static", Auth: map[string]string{"accessKeyId": "id"}},
		{Provider: "gcp", KeyID: "key", AuthMethod: "credentials_json"},
		{Provider: "azure", VaultURL: "http://insecure.test", KeyID: "key", AuthMethod: "default"},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "unknown"},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "role_arn", Auth: map[string]string{"roleArn": "role"}},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "static", Auth: map[string]string{"accessKey": "id"}},
	}
	for _, config := range invalid {
		if err := ValidateKMSConfig(config); err == nil {
			t.Errorf("invalid %s/%s config accepted", config.Provider, config.AuthMethod)
		}
	}
}
