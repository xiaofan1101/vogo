package kms

import (
	"context"
	"encoding/base64"

	"github.com/gogf/gf/v2/errors/gerror"
	tencentcommon "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tencentkms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/kms/v20190118"
)

func decryptTencent(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if config.Region == "" {
		return nil, gerror.New("kms.region is required for Tencent Cloud KMS")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	credential, err := tencentKMSCredential()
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
		return nil, gerror.New("Tencent Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Response.Plaintext)
}

// tencentKMSCredential 用 CVM 实例角色访问 KMS：角色名和临时凭据都从实例元数据服务取，
// 不读 SecretId 环境变量和本机凭据文件。
func tencentKMSCredential() (tencentcommon.CredentialIface, error) {
	return tencentcommon.NewCvmRoleProvider("").GetCredential()
}

func encryptTencent(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	credential, err := tencentKMSCredential()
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
		return nil, gerror.New("Tencent Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.Response.CiphertextBlob)
}
