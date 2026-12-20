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
		return nil, gerror.New("Alibaba Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Body.Plaintext)
}

func alibabaKMSCredential(config Config) (aliyuncredentials.Credential, error) {
	method := normalizedAuthMethod(config.AuthMethod)
	if method == "default" {
		return aliyuncredentials.NewCredential(nil)
	}
	credentialConfig := (&aliyuncredentials.Config{}).SetType(method)
	setAlibabaString(credentialConfig.SetAccessKeyId, config.Auth["accessKeyId"])
	setAlibabaString(credentialConfig.SetAccessKeySecret, config.Auth["accessKeySecret"])
	setAlibabaString(credentialConfig.SetSecurityToken, config.Auth["securityToken"])
	setAlibabaString(credentialConfig.SetRoleArn, config.Auth["roleArn"])
	setAlibabaString(credentialConfig.SetRoleSessionName, config.Auth["roleSessionName"])
	setAlibabaString(credentialConfig.SetExternalId, config.Auth["externalId"])
	setAlibabaString(credentialConfig.SetOIDCProviderArn, config.Auth["oidcProviderArn"])
	setAlibabaString(credentialConfig.SetOIDCTokenFilePath, config.Auth["oidcTokenFilePath"])
	setAlibabaString(credentialConfig.SetRoleName, config.Auth["roleName"])
	setAlibabaString(credentialConfig.SetURLCredential, config.Auth["credentialsUri"])
	setAlibabaString(credentialConfig.SetSTSEndpoint, endpointHost(config.Auth["stsEndpoint"]))
	if duration := parsePositiveInt(config.Auth["durationSeconds"]); duration > 0 {
		credentialConfig.SetRoleSessionExpiration(duration)
	}
	return aliyuncredentials.NewCredential(credentialConfig)
}

func setAlibabaString(setter func(string) *aliyuncredentials.Config, value string) {
	if value != "" {
		setter(value)
	}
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
		return nil, gerror.New("Alibaba Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.Body.CiphertextBlob)
}
