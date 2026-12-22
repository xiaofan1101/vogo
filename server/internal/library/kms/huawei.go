package kms

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gerror"

	huaweicore "github.com/huaweicloud/huaweicloud-sdk-go-v3/core"
	huaweiauth "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth"
	huaweiprovider "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth/provider"
	huaweiconfig "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/config"
	huaweiregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/region"
	huaweikms "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2"
	huaweimodel "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/model"
	huaweikmsregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/kms/v2/region"
)

func decryptHuawei(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if config.Region == "" && config.Endpoint == "" {
		return nil, gerror.New("kms.region or kms.endpoint is required for Huawei Cloud KMS")
	}
	httpClient, err := huaweiKMSHTTPClient(ctx, config)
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
		return nil, gerror.New("Huawei Cloud KMS returned no plaintext")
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
		WithTimeout(callTimeout).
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
		return nil, gerror.Newf("unsupported Huawei Cloud KMS algorithm %q", value)
	}
}

// huaweiKMSCredential 用 ECS 实例的委托（实例角色）访问 KMS：临时凭据从实例元数据服务取，
// 不读 AK/SK 环境变量和本机凭据文件。
func huaweiKMSCredential() (huaweiauth.ICredential, error) {
	return huaweiprovider.BasicCredentialMetadataProvider().GetCredentials()
}

// huaweiKMSHTTPClient 先校验区域、再取实例凭据（要访问元数据服务），区域写错时不用等元数据请求超时；
// 调用方已取消时直接返回。
func huaweiKMSHTTPClient(ctx context.Context, config Config) (*huaweicore.HcHttpClient, error) {
	var kmsRegion *huaweiregion.Region
	if config.Endpoint != "" {
		kmsRegion = huaweiregion.NewRegion(config.Region, config.Endpoint)
	} else {
		region, err := huaweikmsregion.SafeValueOf(config.Region)
		if err != nil {
			return nil, gerror.Newf("Huawei Cloud KMS region %q is not supported", config.Region)
		}
		kmsRegion = region
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	credential, err := huaweiKMSCredential()
	if err != nil {
		return nil, err
	}
	return huaweikms.KmsClientBuilder().WithCredential(credential).WithHttpConfig(huaweiKMSHTTPConfig(ctx)).
		WithRegion(kmsRegion).SafeBuild()
}

func encryptHuawei(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	if !utf8.Valid(plaintext) {
		return nil, gerror.New("Huawei Cloud KMS plaintext must be text")
	}
	httpClient, err := huaweiKMSHTTPClient(ctx, config)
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
		return nil, gerror.New("Huawei Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.CipherText)
}
