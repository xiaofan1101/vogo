package kms

import (
	"context"
	"encoding/base64"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	alikms "github.com/alibabacloud-go/kms-20160120/v3/client"
	"github.com/alibabacloud-go/tea/dara"
	aliyuncredentials "github.com/aliyun/credentials-go/credentials"
	"github.com/gogf/gf/v2/errors/gerror"
)

func decryptAlibaba(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if config.Region == "" {
		return nil, gerror.New("kms.region is required for Alibaba Cloud KMS")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	credential, err := alibabaKMSCredential()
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
		return nil, gerror.New("Alibaba Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Body.Plaintext)
}

// alibabaKMSCredential 用 ECS 实例的 RAM 角色访问 KMS：角色名和临时凭据都从实例元数据服务取，
// 不读 AccessKey 环境变量和本机凭据文件。
func alibabaKMSCredential() (aliyuncredentials.Credential, error) {
	return aliyuncredentials.NewCredential((&aliyuncredentials.Config{}).SetType("ecs_ram_role"))
}

func encryptAlibaba(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	credential, err := alibabaKMSCredential()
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
		return nil, gerror.New("Alibaba Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.Body.CiphertextBlob)
}
