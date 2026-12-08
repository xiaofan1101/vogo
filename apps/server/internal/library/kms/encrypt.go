package kms

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	gcpkms "cloud.google.com/go/kms/apiv1"
	"cloud.google.com/go/kms/apiv1/kmspb"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azkeys"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	alikms "github.com/alibabacloud-go/kms-20160120/v3/client"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/aws/aws-sdk-go-v2/aws"
	awskms "github.com/aws/aws-sdk-go-v2/service/kms"
	huaweiregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/region"
	huaweikms "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2"
	huaweimodel "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/model"
	huaweikmsregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/region"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tencentkms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/kms/v20190118"
)

type kmsEncryptor func(context.Context, Config, []byte) ([]byte, error)

var kmsEncryptors = map[string]kmsEncryptor{
	"aws":     encryptAWS,
	"gcp":     encryptGCP,
	"azure":   encryptAzure,
	"alibaba": encryptAlibaba,
	"tencent": encryptTencent,
	"huawei":  encryptHuawei,
}

// Encrypt 用 KMS 密钥加密一小段数据（如数据密钥），返回的密文交给 Decrypt 能原样解出。
// 阿里云、腾讯云、华为云的接口收发文本：密文按 base64 解码后返回，Decrypt 时再编码回去；
// 华为云要求明文本身是文本，调用方应传 base64 等文本。
func Encrypt(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	encryptor, ok := kmsEncryptors[provider]
	if !ok {
		return nil, fmt.Errorf("unsupported KMS provider %q", config.Provider)
	}
	if len(plaintext) == 0 {
		return nil, fmt.Errorf("KMS plaintext is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ciphertext, err := encryptor(callCtx, config, plaintext)
	if err != nil {
		return nil, fmt.Errorf("%s KMS encrypt failed: %w", provider, err)
	}
	if len(ciphertext) == 0 {
		return nil, fmt.Errorf("%s KMS returned no ciphertext", provider)
	}
	return ciphertext, nil
}

// decodeProviderCiphertext 把文本接口返回的 base64 密文解成字节；编码回去必须和原文一致，否则 Decrypt 会解不开。
func decodeProviderCiphertext(value string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || encodeProviderCiphertext(raw) != value {
		return nil, fmt.Errorf("KMS ciphertext is not canonical base64")
	}
	return raw, nil
}

func encryptAWS(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	awsCfg, err := loadAWSKMSConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	client := awskms.NewFromConfig(awsCfg, func(options *awskms.Options) {
		if config.Endpoint != "" {
			options.BaseEndpoint = aws.String(config.Endpoint)
		}
	})
	result, err := client.Encrypt(ctx, &awskms.EncryptInput{KeyId: aws.String(config.KeyID), Plaintext: plaintext})
	if err != nil {
		return nil, err
	}
	return result.CiphertextBlob, nil
}

func encryptGCP(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	client, err := gcpkms.NewKeyManagementClient(ctx, gcpKMSClientOptions(config)...)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	result, err := client.Encrypt(ctx, &kmspb.EncryptRequest{Name: config.KeyID, Plaintext: plaintext})
	if err != nil {
		return nil, err
	}
	return result.Ciphertext, nil
}

func encryptAzure(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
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
	result, err := client.Encrypt(ctx, config.KeyID, config.KeyVersion, azkeys.KeyOperationParameters{
		Algorithm: &algorithm,
		Value:     plaintext,
	}, nil)
	if err != nil {
		return nil, err
	}
	return result.Result, nil
}

func encryptAlibaba(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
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
	result, err := client.EncryptWithContext(ctx, &alikms.EncryptRequest{
		KeyId:     dara.String(config.KeyID),
		Plaintext: dara.String(base64.StdEncoding.EncodeToString(plaintext)),
	}, &dara.RuntimeOptions{})
	if err != nil {
		return nil, err
	}
	if result == nil || result.Body == nil || result.Body.CiphertextBlob == nil {
		return nil, fmt.Errorf("Alibaba Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.Body.CiphertextBlob)
}

func encryptTencent(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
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
	request := tencentkms.NewEncryptRequest()
	request.KeyId = stringPointer(config.KeyID)
	request.Plaintext = stringPointer(base64.StdEncoding.EncodeToString(plaintext))
	result, err := client.EncryptWithContext(ctx, request)
	if err != nil {
		return nil, err
	}
	if result == nil || result.Response == nil || result.Response.CiphertextBlob == nil {
		return nil, fmt.Errorf("Tencent Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.Response.CiphertextBlob)
}

func encryptHuawei(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	if !utf8.Valid(plaintext) {
		return nil, fmt.Errorf("Huawei Cloud KMS plaintext must be text")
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
	algorithms := huaweimodel.GetEncryptDataRequestBodyEncryptionAlgorithmEnum()
	result, err := huaweikms.NewKmsClient(httpClient).EncryptData(&huaweimodel.EncryptDataRequest{Body: &huaweimodel.EncryptDataRequestBody{
		KeyId: config.KeyID, PlainText: string(plaintext), EncryptionAlgorithm: &algorithms.SYMMETRIC_DEFAULT,
	}})
	if err != nil {
		return nil, err
	}
	if result == nil || result.CipherText == nil {
		return nil, fmt.Errorf("Huawei Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.CipherText)
}
