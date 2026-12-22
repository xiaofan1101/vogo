package kms

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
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
			config:    Config{Region: "cn-hangzhou"},
		},
		"Tencent Cloud": {
			decryptor: decryptTencent,
			config:    Config{Region: "ap-guangzhou"},
		},
		"Huawei Cloud": {
			decryptor: decryptHuawei,
			config:    Config{Region: "ap-southeast-3"},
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

// 部分 SDK 把 region 拼进请求域名：填入带域名或路径的值，就能让加解密请求连同密文和签名发到别的主机。
func TestKMSRegionMustBeAProviderRegionIdentifier(t *testing.T) {
	for _, provider := range []string{"aws", "alibaba", "tencent", "huawei"} {
		config := Config{Provider: provider, KeyID: "key"}
		for _, region := range []string{"evil.example.com#", "cn-hangzhou.evil.example.com", "cn-north-4/../x", " cn-north-4", "CN-NORTH-4", "local"} {
			config.Region = region
			if err := ValidatePlatformConfig(config); err == nil {
				t.Errorf("%s accepted region %q", provider, region)
			}
		}
		for _, region := range []string{"us-gov-west-1", "cn-shanghai-finance-1", "cn-north-2-gov-1", "ap-guangzhou", "cn-north-4"} {
			config.Region = region
			if err := ValidatePlatformConfig(config); err != nil {
				t.Errorf("%s rejected region %q: %v", provider, region, err)
			}
		}
	}
}

// 修复前华为云 region 不在 SDK 内置列表时 ValueOf 直接 panic，Agent 拉取配置的处理协程随之崩溃。
func TestHuaweiUnknownRegionIsAnErrorNotAPanic(t *testing.T) {
	_, err := decryptHuawei(context.Background(), Config{Provider: "huawei", Region: "zz-nowhere-9"}, []byte("ciphertext"))
	if err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("an unknown Huawei region must be reported before fetching credentials, got %v", err)
	}
}

// Google Cloud KMS 走 gRPC：配置里的 https 地址要换成「主机:端口」才能拨号，没写端口时补 443。
func TestGCPGRPCEndpointUsesHostAndPort(t *testing.T) {
	cases := map[string]string{
		"https://cloudkms.googleapis.com":               "cloudkms.googleapis.com:443",
		"https://cloudkms.us-east1.rep.googleapis.com/": "cloudkms.us-east1.rep.googleapis.com:443",
		"https://kms.private.example.com:8443":          "kms.private.example.com:8443",
	}
	for endpoint, want := range cases {
		if got := gcpGRPCEndpoint(endpoint); got != want {
			t.Errorf("gcpGRPCEndpoint(%q) = %q, want %q", endpoint, got, want)
		}
	}
}

// 平台主密钥只用 Server 所在云服务器的实例角色：环境变量里放着访问密钥也不用（Server 不读环境变量）。
func TestPlatformKMSUsesOnlyTheInstanceRole(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAENVIRONMENT")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "environment-secret")
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_ID", "environment-id")
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET", "environment-secret")
	t.Setenv("AZURE_CLIENT_SECRET", "environment-secret")

	awsConfig := loadAWSKMSConfig(Config{KeyID: "arn:aws:kms:eu-west-1:111122223333:key/k"})
	if awsConfig.Credentials != awsInstanceRoleCredentials() || awsConfig.Region != "eu-west-1" {
		t.Fatalf("AWS KMS must use the instance role and the key ARN region, got region %q", awsConfig.Region)
	}
	alibaba, err := alibabaKMSCredential()
	if err != nil {
		t.Fatal(err)
	}
	if kind := alibaba.GetType(); kind == nil || *kind != "ecs_ram_role" {
		t.Fatalf("Alibaba Cloud KMS credential type = %v, want ecs_ram_role", kind)
	}
	azure, err := azureKMSCredential()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := azure.(*azidentity.ManagedIdentityCredential); !ok {
		t.Fatalf("Azure Key Vault credential = %T, want a managed identity", azure)
	}
}
