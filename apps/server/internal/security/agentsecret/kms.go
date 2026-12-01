package agentsecret

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	gcpkms "cloud.google.com/go/kms/apiv1"
	"cloud.google.com/go/kms/apiv1/kmspb"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azkeys"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	alikms "github.com/alibabacloud-go/kms-20160120/v3/client"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/aws/aws-sdk-go-v2/aws"
	awskms "github.com/aws/aws-sdk-go-v2/service/kms"
	awstypes "github.com/aws/aws-sdk-go-v2/service/kms/types"
	huaweiconfig "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/config"
	huaweiregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/region"
	huaweikms "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2"
	huaweimodel "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/model"
	huaweikmsregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/region"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tencentkms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/kms/v20190118"
)

type kmsDecryptor func(context.Context, KMSConfig, []byte) ([]byte, error)

const kmsDecryptTimeout = 30 * time.Second

var kmsDecryptors = map[string]kmsDecryptor{
	"aws":     decryptAWS,
	"gcp":     decryptGCP,
	"azure":   decryptAzure,
	"alibaba": decryptAlibaba,
	"tencent": decryptTencent,
	"huawei":  decryptHuawei,
}

func decryptKMSKey(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	decryptor, ok := kmsDecryptors[provider]
	if !ok {
		return nil, fmt.Errorf("unsupported Agent Manager KMS provider %q", config.Provider)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	decryptCtx, cancel := context.WithTimeout(ctx, kmsDecryptTimeout)
	defer cancel()
	plaintext, err := decryptor(decryptCtx, config, ciphertext)
	if err != nil {
		return nil, fmt.Errorf("Agent Manager %s KMS decrypt failed: %w", provider, err)
	}
	return plaintext, nil
}

func DecryptKMS(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	if err := ValidateKMSConfig(config); err != nil {
		return nil, err
	}
	if len(ciphertext) == 0 {
		return nil, fmt.Errorf("KMS ciphertext is required")
	}
	return decryptKMSKey(ctx, config, ciphertext)
}

func ValidateKMSConfig(config KMSConfig) error {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	method := strings.ToLower(strings.TrimSpace(config.AuthMethod))
	if method == "" {
		method = "default"
	}
	config.Provider = provider
	config.AuthMethod = method
	if config.Auth == nil {
		config.Auth = map[string]string{}
	}
	if strings.TrimSpace(config.Endpoint) != "" {
		return fmt.Errorf("tenant KMS custom endpoint is not allowed")
	}
	switch provider {
	case "aws":
		if err := validateKMSRegion("AWS KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"static": {Required: []string{"accessKeyId", "secretAccessKey"}, Optional: []string{"sessionToken"}},
		})
	case "gcp":
		if strings.TrimSpace(config.KeyID) == "" {
			return fmt.Errorf("Google Cloud KMS keyId is required")
		}
		if err := validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"credentials_json": {Required: []string{"credentialsJson"}},
		}); err != nil {
			return err
		}
		return validateGCPServiceAccountCredentials(config.Auth["credentialsJson"])
	case "azure":
		if err := validateAzureVaultURL(config.VaultURL); err != nil {
			return err
		}
		if strings.TrimSpace(config.KeyID) == "" {
			return fmt.Errorf("Azure Key Vault keyId is required")
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"client_secret": {
				Required: []string{"tenantId", "clientId", "clientSecret"},
			},
			"client_certificate": {
				Required: []string{"tenantId", "clientId", "certificatePem"}, Optional: []string{"certificatePassword"},
			},
		})
	case "alibaba":
		if err := validateKMSRegion("Alibaba Cloud KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"access_key": {Required: []string{"accessKeyId", "accessKeySecret"}},
			"sts":        {Required: []string{"accessKeyId", "accessKeySecret", "securityToken"}},
			"ram_role_arn": {
				Required: []string{"accessKeyId", "accessKeySecret", "roleArn"},
				Optional: []string{"roleSessionName", "externalId", "durationSeconds"},
			},
		})
	case "tencent":
		if err := validateKMSRegion("Tencent Cloud KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"static": {Required: []string{"secretId", "secretKey"}, Optional: []string{"token"}},
			"role_arn": {
				Required: []string{"secretId", "secretKey", "roleArn"},
				Optional: []string{"roleSessionName", "durationSeconds"},
			},
		})
	case "huawei":
		if err := validateKMSRegion("Huawei Cloud KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"static": {
				Required: []string{"accessKey", "secretKey"}, Optional: []string{"securityToken", "projectId"},
			},
		})
	default:
		return fmt.Errorf("unsupported Agent Manager KMS provider %q", config.Provider)
	}
}

// kmsRegionPattern 是云厂商 region 标识的格式：小写字母开头的 2 到 5 段、以连字符分隔，例如 cn-north-4、
// us-gov-west-1、cn-north-2-gov-1。部分 SDK 把 region 拼进请求域名，不能让它带上点号、斜杠或其他字符改写请求地址。
var kmsRegionPattern = regexp.MustCompile(`^[a-z]{2,}(-[a-z0-9]+){1,4}$`)

func validateKMSRegion(label, region string) error {
	if region == "" {
		return fmt.Errorf("%s region is required", label)
	}
	if !kmsRegionPattern.MatchString(region) {
		return fmt.Errorf("%s region must be a region identifier such as cn-north-4", label)
	}
	return nil
}

type kmsAuthFieldPolicy struct {
	Required []string
	Optional []string
}

func validateExplicitAuthFields(provider, method string, auth map[string]string, methods map[string]kmsAuthFieldPolicy) error {
	policy, ok := methods[method]
	if !ok {
		return fmt.Errorf("tenant %s KMS authentication method %q is not allowed", provider, method)
	}
	allowed := make(map[string]struct{}, len(policy.Required)+len(policy.Optional))
	for _, field := range append(append([]string(nil), policy.Required...), policy.Optional...) {
		allowed[field] = struct{}{}
	}
	for field := range auth {
		if _, exists := allowed[field]; !exists {
			return fmt.Errorf("tenant %s KMS authentication field %q is not allowed", provider, field)
		}
	}
	for _, field := range policy.Required {
		if strings.TrimSpace(auth[field]) == "" {
			return fmt.Errorf("%s KMS authentication field %s is required", provider, field)
		}
	}
	return nil
}

func validateGCPServiceAccountCredentials(value string) error {
	var credentials struct {
		Type        string `json:"type"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(value)), &credentials); err != nil {
		return fmt.Errorf("Google Cloud KMS credentialsJson must be valid JSON")
	}
	if credentials.Type != "service_account" || strings.TrimSpace(credentials.ClientEmail) == "" ||
		strings.TrimSpace(credentials.PrivateKey) == "" || credentials.TokenURI != "https://oauth2.googleapis.com/token" {
		return fmt.Errorf("Google Cloud KMS credentialsJson must contain explicit service-account credentials with the standard token URI")
	}
	return nil
}

func validateAzureVaultURL(value string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("Azure Key Vault URL must be an official absolute HTTPS vault URL")
	}
	host := strings.ToLower(parsed.Hostname())
	for _, suffix := range []string{".vault.azure.net", ".vault.azure.cn", ".vault.usgovcloudapi.net", ".vault.microsoftazure.de"} {
		if name := strings.TrimSuffix(host, suffix); name != host && validAzureVaultName(name) {
			return nil
		}
	}
	return fmt.Errorf("Azure Key Vault URL must use an official Azure vault domain")
}

func validAzureVaultName(value string) bool {
	if value == "" || len(value) > 63 || strings.Contains(value, ".") || value[0] == '-' || value[len(value)-1] == '-' {
		return false
	}
	for _, character := range value {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
			return false
		}
	}
	return true
}

func validateHTTPSURL(value, name string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("%s must be an absolute HTTPS URL", name)
	}
	return nil
}

func decryptAWS(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	awsCfg, err := loadAWSKMSConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	client := awskms.NewFromConfig(awsCfg, func(options *awskms.Options) {
		if config.Endpoint != "" {
			options.BaseEndpoint = aws.String(config.Endpoint)
		}
	})
	input := &awskms.DecryptInput{CiphertextBlob: ciphertext}
	if config.KeyID != "" {
		input.KeyId = aws.String(config.KeyID)
	}
	if config.Algorithm != "" {
		input.EncryptionAlgorithm = awstypes.EncryptionAlgorithmSpec(config.Algorithm)
	}
	result, err := client.Decrypt(ctx, input)
	if err != nil {
		return nil, err
	}
	return result.Plaintext, nil
}

func decryptGCP(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	if config.KeyID == "" {
		return nil, fmt.Errorf("kms.keyId must contain the Google Cloud KMS CryptoKey resource name")
	}
	clientOptions := gcpKMSClientOptions(config)
	client, err := gcpkms.NewKeyManagementClient(ctx, clientOptions...)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	result, err := client.Decrypt(ctx, &kmspb.DecryptRequest{Name: config.KeyID, Ciphertext: ciphertext})
	if err != nil {
		return nil, err
	}
	return result.Plaintext, nil
}

func decryptAzure(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	if config.VaultURL == "" || config.KeyID == "" {
		return nil, fmt.Errorf("kms.vaultUrl and kms.keyId are required for Azure Key Vault")
	}
	credential, err := azureKMSCredential(config)
	if err != nil {
		return nil, err
	}
	client, err := azkeys.NewClient(config.VaultURL, credential, nil)
	if err != nil {
		return nil, err
	}
	algorithm := azkeys.EncryptionAlgorithmRSAOAEP256
	if config.Algorithm != "" {
		algorithm = azkeys.EncryptionAlgorithm(config.Algorithm)
	}
	result, err := client.Decrypt(ctx, config.KeyID, config.KeyVersion, azkeys.KeyOperationParameters{
		Algorithm: &algorithm,
		Value:     ciphertext,
	}, nil)
	if err != nil {
		return nil, err
	}
	return result.Result, nil
}

func decryptAlibaba(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	if config.Region == "" {
		return nil, fmt.Errorf("kms.region is required for Alibaba Cloud KMS")
	}
	credential, err := alibabaKMSCredential(config)
	if err != nil {
		return nil, err
	}
	clientConfig := (&openapi.Config{}).SetCredential(credential).SetRegionId(config.Region)
	if config.Endpoint != "" {
		clientConfig.SetEndpoint(endpointHost(config.Endpoint))
	}
	client, err := alikms.NewClient(clientConfig)
	if err != nil {
		return nil, err
	}
	result, err := client.DecryptWithContext(ctx, &alikms.DecryptRequest{
		CiphertextBlob: dara.String(encodeProviderCiphertext(ciphertext)),
	}, &dara.RuntimeOptions{})
	if err != nil {
		return nil, err
	}
	if result == nil || result.Body == nil || result.Body.Plaintext == nil {
		return nil, fmt.Errorf("Alibaba Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Body.Plaintext)
}

func decryptTencent(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	if config.Region == "" {
		return nil, fmt.Errorf("kms.region is required for Tencent Cloud KMS")
	}
	credential, err := tencentKMSCredential(config)
	if err != nil {
		return nil, err
	}
	clientProfile := profile.NewClientProfile()
	if config.Endpoint != "" {
		clientProfile.HttpProfile.Endpoint = endpointHost(config.Endpoint)
	}
	client, err := tencentkms.NewClient(credential, config.Region, clientProfile)
	if err != nil {
		return nil, err
	}
	request := tencentkms.NewDecryptRequest()
	request.CiphertextBlob = stringPointer(encodeProviderCiphertext(ciphertext))
	result, err := client.DecryptWithContext(ctx, request)
	if err != nil {
		return nil, err
	}
	if result == nil || result.Response == nil || result.Response.Plaintext == nil {
		return nil, fmt.Errorf("Tencent Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Response.Plaintext)
}

func decryptHuawei(ctx context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	if config.Region == "" && config.Endpoint == "" {
		return nil, fmt.Errorf("kms.region or kms.endpoint is required for Huawei Cloud KMS")
	}
	credential, err := huaweiKMSCredential(config)
	if err != nil {
		return nil, err
	}
	builder := huaweikms.KmsClientBuilder().WithCredential(credential).WithHttpConfig(huaweiKMSHTTPConfig(ctx))
	if config.Endpoint != "" {
		builder.WithRegion(huaweiregion.NewRegion(config.Region, config.Endpoint))
	} else {
		kmsRegion, regionErr := huaweikmsregion.SafeValueOf(config.Region)
		if regionErr != nil {
			return nil, fmt.Errorf("Huawei Cloud KMS region %q is not supported", config.Region)
		}
		builder.WithRegion(kmsRegion)
	}
	httpClient, err := builder.SafeBuild()
	if err != nil {
		return nil, err
	}
	client := huaweikms.NewKmsClient(httpClient)
	body := &huaweimodel.DecryptDataRequestBody{CipherText: encodeProviderCiphertext(ciphertext)}
	if config.KeyID != "" {
		body.KeyId = stringPointer(config.KeyID)
	}
	if config.Algorithm != "" {
		algorithm, err := huaweiAlgorithm(config.Algorithm)
		if err != nil {
			return nil, err
		}
		body.EncryptionAlgorithm = algorithm
	}
	result, err := client.DecryptData(&huaweimodel.DecryptDataRequest{Body: body})
	if err != nil {
		return nil, err
	}
	if result.PlainTextBase64 != nil && *result.PlainTextBase64 != "" {
		return decodeProviderPlaintext(*result.PlainTextBase64)
	}
	if result.PlainText == nil {
		return nil, fmt.Errorf("Huawei Cloud KMS returned no plaintext")
	}
	return []byte(*result.PlainText), nil
}

type kmsContextRoundTripper struct {
	ctx  context.Context
	next http.RoundTripper
}

func (transport kmsContextRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	next := transport.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(request.Clone(transport.ctx))
}

func huaweiKMSHTTPConfig(ctx context.Context) *huaweiconfig.HttpConfig {
	return huaweiconfig.DefaultHttpConfig().
		WithTimeout(kmsDecryptTimeout).
		WithHttpRoundTripper(kmsContextRoundTripper{ctx: ctx, next: http.DefaultTransport})
}

func huaweiAlgorithm(value string) (*huaweimodel.DecryptDataRequestBodyEncryptionAlgorithm, error) {
	algorithms := huaweimodel.GetDecryptDataRequestBodyEncryptionAlgorithmEnum()
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "SYMMETRIC_DEFAULT":
		return &algorithms.SYMMETRIC_DEFAULT, nil
	case "RSAES_OAEP_SHA_256":
		return &algorithms.RSAES_OAEP_SHA_256, nil
	case "SM2_ENCRYPT":
		return &algorithms.SM2_ENCRYPT, nil
	default:
		return nil, fmt.Errorf("unsupported Huawei Cloud KMS algorithm %q", value)
	}
}

func decodeProviderPlaintext(value string) ([]byte, error) {
	plaintext, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("KMS plaintext is not valid base64")
	}
	return plaintext, nil
}

func encodeProviderCiphertext(value []byte) string {
	return base64.StdEncoding.EncodeToString(value)
}

func stringPointer(value string) *string {
	return &value
}
