package kms

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestKMSProviderDispatchAndErrorWrapping(t *testing.T) {
	original := kmsDecryptors["aws"]
	t.Cleanup(func() { kmsDecryptors["aws"] = original })
	kmsDecryptors["aws"] = func(_ context.Context, config Config, ciphertext []byte) ([]byte, error) {
		if config.KeyID != "key-a" || string(ciphertext) != "ciphertext" {
			t.Fatal("provider input was not forwarded")
		}
		return []byte("12345678901234567890123456789012"), nil
	}
	plaintext, err := decryptKMSKey(context.Background(), Config{Provider: " AWS ", KeyID: "key-a"}, []byte("ciphertext"))
	if err != nil || len(plaintext) != 32 {
		t.Fatalf("unexpected dispatch result: %v", err)
	}
	kmsDecryptors["aws"] = func(context.Context, Config, []byte) ([]byte, error) {
		return nil, errors.New("remote unavailable")
	}
	_, err = decryptKMSKey(context.Background(), Config{Provider: "aws"}, nil)
	if err == nil || !strings.Contains(err.Error(), "aws KMS decrypt failed") {
		t.Fatalf("provider error was not safely wrapped: %v", err)
	}
}

func TestKMSProviderDispatchAppliesTimeoutAndPreservesCancellation(t *testing.T) {
	original := kmsDecryptors["aws"]
	t.Cleanup(func() { kmsDecryptors["aws"] = original })

	kmsDecryptors["aws"] = func(ctx context.Context, _ Config, _ []byte) ([]byte, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("KMS decrypt context must have a deadline")
		}
		remaining := time.Until(deadline)
		if remaining <= 0 || remaining > callTimeout {
			t.Fatalf("KMS decrypt deadline remaining = %s", remaining)
		}
		return nil, ctx.Err()
	}
	if _, err := decryptKMSKey(context.Background(), Config{Provider: "aws"}, nil); err != nil {
		t.Fatalf("background dispatch failed: %v", err)
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := decryptKMSKey(canceledCtx, Config{Provider: "aws"}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled dispatch error = %v, want context.Canceled", err)
	}
}

func TestRegionalKMSDecryptorsHonorCanceledContext(t *testing.T) {
	tests := map[string]struct {
		decryptor kmsDecryptor
		config    Config
	}{
		"Alibaba Cloud": {
			decryptor: decryptAlibaba,
			config: Config{Region: "cn-hangzhou", AuthMethod: "access_key", Auth: map[string]string{
				"accessKeyId": "id", "accessKeySecret": "secret",
			}},
		},
		"Tencent Cloud": {
			decryptor: decryptTencent,
			config: Config{Region: "ap-guangzhou", AuthMethod: "static", Auth: map[string]string{
				"secretId": "id", "secretKey": "secret",
			}},
		},
		"Huawei Cloud": {
			decryptor: decryptHuawei,
			config: Config{Region: "ap-southeast-3", AuthMethod: "static", Auth: map[string]string{
				"accessKey": "id", "secretKey": "secret",
			}},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			startedAt := time.Now()
			_, err := test.decryptor(ctx, test.config, []byte("ciphertext"))
			if !errors.Is(err, context.Canceled) && (err == nil || !strings.Contains(strings.ToLower(err.Error()), "context canceled")) {
				t.Fatalf("decrypt error = %v, want context.Canceled", err)
			}
			if elapsed := time.Since(startedAt); elapsed > time.Second {
				t.Fatalf("canceled decrypt returned after %s", elapsed)
			}
		})
	}
}

func TestKMSContextRoundTripperUsesCallerContext(t *testing.T) {
	type contextKey struct{}
	callerCtx, cancel := context.WithCancel(context.WithValue(context.Background(), contextKey{}, "caller"))
	cancel()
	transport := kmsContextRoundTripper{
		ctx: callerCtx,
		next: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			if request.Context().Value(contextKey{}) != "caller" {
				t.Fatal("caller context value was not propagated")
			}
			return nil, request.Context().Err()
		}),
	}
	request, err := http.NewRequest(http.MethodPost, "https://kms.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = transport.RoundTrip(request); !errors.Is(err, context.Canceled) {
		t.Fatalf("RoundTrip error = %v, want context.Canceled", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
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
	if _, err = decryptKMSKey(context.Background(), Config{Provider: "unknown"}, nil); err == nil {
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
	valid := []Config{
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "static", Auth: map[string]string{"accessKeyId": "id", "secretAccessKey": "secret"}},
		{Provider: "gcp", KeyID: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json", Auth: map[string]string{"credentialsJson": testServiceAccountCredentialsJSON()}},
		{Provider: "azure", VaultURL: "https://vault.vault.azure.net", KeyID: "key", AuthMethod: "client_secret", Auth: map[string]string{"tenantId": "tenant", "clientId": "client", "clientSecret": "secret"}},
		{Provider: "azure", VaultURL: "https://vault.vault.azure.net", KeyID: "key", AuthMethod: "client_certificate", Auth: map[string]string{"tenantId": "tenant", "clientId": "client", "certificatePem": "pem"}},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "access_key", Auth: map[string]string{"accessKeyId": "id", "accessKeySecret": "secret"}},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "sts", Auth: map[string]string{"accessKeyId": "id", "accessKeySecret": "secret", "securityToken": "token"}},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "ram_role_arn", Auth: map[string]string{"accessKeyId": "id", "accessKeySecret": "secret", "roleArn": "role"}},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "static", Auth: map[string]string{"secretId": "id", "secretKey": "secret"}},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "role_arn", Auth: map[string]string{"secretId": "id", "secretKey": "secret", "roleArn": "role"}},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "static", Auth: map[string]string{"accessKey": "id", "secretKey": "secret"}},
	}
	for _, config := range valid {
		if err := ValidateTenantConfig(config); err != nil {
			t.Errorf("valid %s/%s config rejected: %v", config.Provider, config.AuthMethod, err)
		}
	}
	invalid := []Config{
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "static", Auth: map[string]string{"accessKeyId": "id"}},
		{Provider: "gcp", KeyID: "key", AuthMethod: "credentials_json"},
		{Provider: "azure", VaultURL: "http://insecure.test", KeyID: "key", AuthMethod: "default"},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "unknown"},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "role_arn", Auth: map[string]string{"roleArn": "role"}},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "static", Auth: map[string]string{"accessKey": "id"}},
	}
	for _, config := range invalid {
		if err := ValidateTenantConfig(config); err == nil {
			t.Errorf("invalid %s/%s config accepted", config.Provider, config.AuthMethod)
		}
	}
}

func TestTenantKMSRejectsAmbientServerCredentialsAndCustomResourceLocations(t *testing.T) {
	unsafe := []Config{
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "default"},
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "profile", Auth: map[string]string{"profile": "server-admin"}},
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "web_identity", Auth: map[string]string{"roleArn": "arn:aws:iam::1:role/a", "tokenFilePath": "/var/run/secrets/token"}},
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "assume_role", Auth: map[string]string{"roleArn": "arn:aws:iam::1:role/a"}},
		{Provider: "aws", Region: "ap-southeast-1", Endpoint: "https://kms.proxy.invalid", AuthMethod: "static", Auth: map[string]string{"accessKeyId": "id", "secretAccessKey": "secret"}},
		{Provider: "aws", Region: "ap-southeast-1", AuthMethod: "static", Auth: map[string]string{"accessKeyId": "id", "secretAccessKey": "secret", "tokenFilePath": "/etc/passwd"}},
		{Provider: "gcp", KeyID: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "default"},
		{Provider: "gcp", KeyID: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json", Auth: map[string]string{"credentialsJson": `{"type":"external_account","credential_source":{"file":"/var/run/token"}}`}},
		{Provider: "gcp", KeyID: "projects/p/locations/l/keyRings/r/cryptoKeys/k", Endpoint: "https://kms.proxy.invalid", AuthMethod: "credentials_json", Auth: map[string]string{"credentialsJson": testServiceAccountCredentialsJSON()}},
		{Provider: "azure", VaultURL: "https://tenant.vault.azure.net", KeyID: "key", AuthMethod: "default"},
		{Provider: "azure", VaultURL: "https://tenant.vault.azure.net", KeyID: "key", AuthMethod: "workload_identity", Auth: map[string]string{"tenantId": "tenant", "clientId": "client", "tokenFilePath": "/var/run/token"}},
		{Provider: "azure", VaultURL: "https://tenant.vault.azure.net", KeyID: "key", AuthMethod: "managed_identity"},
		{Provider: "azure", VaultURL: "https://tenant.vault.azure.net", KeyID: "key", AuthMethod: "azure_cli"},
		{Provider: "azure", VaultURL: "https://attacker.invalid", KeyID: "key", AuthMethod: "client_secret", Auth: map[string]string{"tenantId": "tenant", "clientId": "client", "clientSecret": "secret"}},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "default"},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "oidc_role_arn", Auth: map[string]string{"roleArn": "role", "oidcProviderArn": "provider", "oidcTokenFilePath": "/var/run/token"}},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "ecs_ram_role"},
		{Provider: "alibaba", Region: "cn-hangzhou", AuthMethod: "credentials_uri", Auth: map[string]string{"credentialsUri": "https://metadata.invalid/credentials"}},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "default"},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "profile"},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "cvm_role"},
		{Provider: "tencent", Region: "ap-guangzhou", AuthMethod: "oidc_role_arn", Auth: map[string]string{"providerId": "provider", "webIdentityToken": "token", "roleArn": "role"}},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "default"},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "profile"},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "metadata"},
		{Provider: "huawei", Region: "ap-southeast-3", AuthMethod: "pod_identity"},
	}
	for _, config := range unsafe {
		if err := ValidateTenantConfig(config); err == nil {
			t.Errorf("unsafe tenant KMS config was accepted: %s/%s", config.Provider, config.AuthMethod)
		}
	}
}

func testServiceAccountCredentialsJSON() string {
	return `{"type":"service_account","client_email":"kms@example.iam.gserviceaccount.com","private_key":"pem","token_uri":"https://oauth2.googleapis.com/token"}`
}

// 修复前 region 只检查非空。阿里云、AWS 等 SDK 把 region 拼进请求域名（如 kms.<region>.aliyuncs.com），
// 租户管理员填入带域名或路径的值，就能让解密请求连同密文和签名发到别的主机。
func TestKMSRegionMustBeAProviderRegionIdentifier(t *testing.T) {
	configs := map[string]Config{
		"aws":     {Provider: "aws", AuthMethod: "static", Auth: map[string]string{"accessKeyId": "id", "secretAccessKey": "secret"}},
		"alibaba": {Provider: "alibaba", AuthMethod: "access_key", Auth: map[string]string{"accessKeyId": "id", "accessKeySecret": "secret"}},
		"tencent": {Provider: "tencent", AuthMethod: "static", Auth: map[string]string{"secretId": "id", "secretKey": "secret"}},
		"huawei":  {Provider: "huawei", AuthMethod: "static", Auth: map[string]string{"accessKey": "id", "secretKey": "secret"}},
	}
	for provider, config := range configs {
		for _, region := range []string{"evil.example.com#", "cn-hangzhou.evil.example.com", "cn-north-4/../x", " cn-north-4", "CN-NORTH-4", "local"} {
			config.Region = region
			if err := ValidateTenantConfig(config); err == nil {
				t.Errorf("%s accepted region %q", provider, region)
			}
		}
		for _, region := range []string{"us-gov-west-1", "cn-shanghai-finance-1", "cn-north-2-gov-1", "ap-guangzhou", "cn-north-4"} {
			config.Region = region
			if err := ValidateTenantConfig(config); err != nil {
				t.Errorf("%s rejected region %q: %v", provider, region, err)
			}
		}
	}
}

// 修复前华为云 region 不在 SDK 内置列表时 ValueOf 直接 panic，Agent 拉取配置的处理协程随之崩溃。
func TestHuaweiUnknownRegionIsAnErrorNotAPanic(t *testing.T) {
	_, err := decryptHuawei(context.Background(), Config{Provider: "huawei", Region: "zz-nowhere-9", AuthMethod: "static",
		Auth: map[string]string{"accessKey": "id", "secretKey": "secret"}}, []byte("ciphertext"))
	if err == nil {
		t.Fatal("an unknown Huawei region must be reported as an error")
	}
}

func TestPlatformDecryptUsesRoleWithoutOpeningTenantAccess(t *testing.T) {
	original := kmsDecryptors["aws"]
	t.Cleanup(func() { kmsDecryptors["aws"] = original })
	count := 0
	kmsDecryptors["aws"] = func(context.Context, Config, []byte) ([]byte, error) { count++; return []byte("plain"), nil }
	config := Config{Provider: "aws", Region: "us-east-1", KeyID: "test", Endpoint: "https://kms.example.org"}
	if _, err := DecryptPlatform(t.Context(), config, []byte("wrapped")); err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(t.Context(), config, []byte("wrapped")); err == nil {
		t.Fatal("tenant must not use platform identity")
	}
	config.Endpoint = ""
	if _, err := Decrypt(t.Context(), config, []byte("wrapped")); err == nil {
		t.Fatal("tenant must not use role with default endpoint")
	}
	config.AuthMethod = "static"
	if _, err := DecryptPlatform(t.Context(), config, []byte("wrapped")); err == nil || count != 1 {
		t.Fatal("explicit credentials must not reach platform client")
	}
}
