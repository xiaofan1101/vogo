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
		return nil, gerror.New("Tencent Cloud KMS returned no plaintext")
	}
	return decodeProviderPlaintext(*result.Response.Plaintext)
}

func tencentKMSCredential(config Config) (tencentcommon.CredentialIface, error) {
	switch normalizedAuthMethod(config.AuthMethod) {
	case "static":
		if token := config.Auth["token"]; token != "" {
			return tencentcommon.NewTokenCredential(config.Auth["secretId"], config.Auth["secretKey"], token), nil
		}
		return tencentcommon.NewCredential(config.Auth["secretId"], config.Auth["secretKey"]), nil
	case "profile":
		return tencentcommon.DefaultProfileProvider().GetCredential()
	case "cvm_role":
		return tencentcommon.NewCvmRoleProvider(config.Auth["roleName"]).GetCredential()
	case "role_arn":
		duration := int64(parsePositiveInt(config.Auth["durationSeconds"]))
		if duration == 0 {
			duration = 7200
		}
		provider := tencentcommon.NewRoleArnProvider(config.Auth["secretId"], config.Auth["secretKey"], config.Auth["roleArn"], config.Auth["roleSessionName"], duration)
		if endpoint := endpointHost(config.Auth["stsEndpoint"]); endpoint != "" {
			provider.Endpoint = endpoint
		}
		return provider.GetCredential()
	case "oidc_role_arn":
		duration := int64(parsePositiveInt(config.Auth["durationSeconds"]))
		if duration == 0 {
			duration = 7200
		}
		provider := tencentcommon.NewOIDCRoleArnProvider(config.Region, config.Auth["providerId"], config.Auth["webIdentityToken"], config.Auth["roleArn"], config.Auth["roleSessionName"], duration)
		if endpoint := endpointHost(config.Auth["stsEndpoint"]); endpoint != "" {
			provider.Endpoint = endpoint
		}
		return provider.GetCredential()
	default:
		return tencentcommon.DefaultProviderChain().GetCredential()
	}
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
		return nil, gerror.New("Tencent Cloud KMS returned no ciphertext")
	}
	return decodeProviderCiphertext(*result.Response.CiphertextBlob)
}
