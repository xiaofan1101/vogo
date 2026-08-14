package agentsecret

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	gcpkms "cloud.google.com/go/kms/apiv1"
	"cloud.google.com/go/kms/apiv1/kmspb"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azkeys"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	alikms "github.com/alibabacloud-go/kms-20160120/v3/client"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/aws/aws-sdk-go-v2/aws"
	awskms "github.com/aws/aws-sdk-go-v2/service/kms"
	awstypes "github.com/aws/aws-sdk-go-v2/service/kms/types"
	huaweiregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/region"
	huaweikms "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2"
	huaweimodel "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/model"
	huaweikmsregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/region"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tencentkms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/kms/v20190118"
)

type kmsDecryptor func(context.Context, KMSConfig, []byte) ([]byte, error)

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
	plaintext, err := decryptor(ctx, config, ciphertext)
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
	if config.Endpoint != "" {
		if err := validateHTTPSURL(config.Endpoint, "KMS endpoint"); err != nil {
			return err
		}
	}
	if value := strings.TrimSpace(config.Auth["stsEndpoint"]); value != "" {
		if err := validateHTTPSURL(value, "STS endpoint"); err != nil {
			return err
		}
	}
	for _, field := range []string{"tokenFilePath", "oidcTokenFilePath"} {
		if value := strings.TrimSpace(config.Auth[field]); value != "" && !filepath.IsAbs(value) {
			return fmt.Errorf("%s must be an absolute Server file path", field)
		}
	}
	switch provider {
	case "aws":
		if strings.TrimSpace(config.Region) == "" {
			return fmt.Errorf("AWS KMS region is required")
		}
		return validateAuthFields(provider, method, config.Auth, map[string][]string{
			"default": {}, "static": {"accessKeyId", "secretAccessKey"}, "profile": {"profile"},
			"web_identity": {"roleArn", "tokenFilePath"}, "assume_role": {"roleArn"},
		})
	case "gcp":
		if strings.TrimSpace(config.KeyID) == "" {
			return fmt.Errorf("Google Cloud KMS keyId is required")
		}
		return validateAuthFields(provider, method, config.Auth, map[string][]string{
			"default": {}, "credentials_json": {"credentialsJson"},
		})
	case "azure":
		if err := validateHTTPSURL(config.VaultURL, "Azure Key Vault URL"); err != nil {
			return err
		}
		if strings.TrimSpace(config.KeyID) == "" {
			return fmt.Errorf("Azure Key Vault keyId is required")
		}
		return validateAuthFields(provider, method, config.Auth, map[string][]string{
			"default": {}, "client_secret": {"tenantId", "clientId", "clientSecret"},
			"client_certificate": {"tenantId", "clientId", "certificatePem"},
			"workload_identity":  {"tenantId", "clientId", "tokenFilePath"},
			"managed_identity":   {}, "azure_cli": {}, "azure_developer_cli": {}, "azure_powershell": {},
		})
	case "alibaba":
		if strings.TrimSpace(config.Region) == "" {
			return fmt.Errorf("Alibaba Cloud KMS region is required")
		}
		if method == "credentials_uri" {
			if err := validateHTTPSURL(config.Auth["credentialsUri"], "Alibaba credentials URI"); err != nil {
				return err
			}
		}
		return validateAuthFields(provider, method, config.Auth, map[string][]string{
			"default": {}, "access_key": {"accessKeyId", "accessKeySecret"},
			"sts":           {"accessKeyId", "accessKeySecret", "securityToken"},
			"ram_role_arn":  {"accessKeyId", "accessKeySecret", "roleArn"},
			"oidc_role_arn": {"roleArn", "oidcProviderArn", "oidcTokenFilePath"},
			"ecs_ram_role":  {}, "credentials_uri": {"credentialsUri"},
		})
	case "tencent":
		if strings.TrimSpace(config.Region) == "" {
			return fmt.Errorf("Tencent Cloud KMS region is required")
		}
		return validateAuthFields(provider, method, config.Auth, map[string][]string{
			"default": {}, "static": {"secretId", "secretKey"}, "profile": {}, "cvm_role": {},
			"role_arn":      {"secretId", "secretKey", "roleArn"},
			"oidc_role_arn": {"providerId", "webIdentityToken", "roleArn"},
		})
	case "huawei":
		if strings.TrimSpace(config.Region) == "" && strings.TrimSpace(config.Endpoint) == "" {
			return fmt.Errorf("Huawei Cloud KMS region or endpoint is required")
		}
		return validateAuthFields(provider, method, config.Auth, map[string][]string{
			"default": {}, "static": {"accessKey", "secretKey"}, "profile": {}, "metadata": {}, "pod_identity": {},
		})
	default:
		return fmt.Errorf("unsupported Agent Manager KMS provider %q", config.Provider)
	}
}

func validateAuthFields(provider, method string, auth map[string]string, methods map[string][]string) error {
	required, ok := methods[method]
	if !ok {
		return fmt.Errorf("unsupported %s KMS authentication method %q", provider, method)
	}
	for _, field := range required {
		if strings.TrimSpace(auth[field]) == "" {
			return fmt.Errorf("%s KMS authentication field %s is required", provider, field)
		}
	}
	return nil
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

func decryptAlibaba(_ context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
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
	result, err := client.Decrypt(&alikms.DecryptRequest{CiphertextBlob: dara.String(encodeProviderCiphertext(ciphertext))})
	if err != nil {
		return nil, err
	}
	if result == nil || result.Body == nil || result.Body.Plaintext == nil {
		return nil, fmt.Errorf("Alibaba Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Body.Plaintext)
}

func decryptTencent(_ context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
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
	result, err := client.Decrypt(request)
	if err != nil {
		return nil, err
	}
	if result == nil || result.Response == nil || result.Response.Plaintext == nil {
		return nil, fmt.Errorf("Tencent Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Response.Plaintext)
}

func decryptHuawei(_ context.Context, config KMSConfig, ciphertext []byte) ([]byte, error) {
	if config.Region == "" && config.Endpoint == "" {
		return nil, fmt.Errorf("kms.region or kms.endpoint is required for Huawei Cloud KMS")
	}
	credential, err := huaweiKMSCredential(config)
	if err != nil {
		return nil, err
	}
	builder := huaweikms.KmsClientBuilder().WithCredential(credential)
	if config.Endpoint != "" {
		builder.WithRegion(huaweiregion.NewRegion(config.Region, config.Endpoint))
	} else {
		builder.WithRegion(huaweikmsregion.ValueOf(config.Region))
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
