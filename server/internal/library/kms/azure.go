package kms

import (
	"context"
	"net/url"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azkeys"
	"github.com/gogf/gf/v2/errors/gerror"
)

func validateAzureVaultURL(value string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return gerror.New("Azure Key Vault URL must be an official absolute HTTPS vault URL")
	}
	host := strings.ToLower(parsed.Hostname())
	for _, suffix := range []string{".vault.azure.net", ".vault.azure.cn", ".vault.usgovcloudapi.net", ".vault.microsoftazure.de"} {
		if name := strings.TrimSuffix(host, suffix); name != host && validAzureVaultName(name) {
			return nil
		}
	}
	return gerror.New("Azure Key Vault URL must use an official Azure vault domain")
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

func decryptAzure(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if config.VaultURL == "" || config.KeyID == "" {
		return nil, gerror.New("kms.vaultUrl and kms.keyId are required for Azure Key Vault")
	}
	credential, err := azureKMSCredential()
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

// azureKMSCredential 用云服务器的托管身份（系统分配）访问 Key Vault，不读服务主体密钥、证书和本机 CLI 登录。
// SDK 只按平台自动注入的变量判断运行环境（虚拟机走实例元数据服务）。
func azureKMSCredential() (azcore.TokenCredential, error) {
	return azidentity.NewManagedIdentityCredential(nil)
}

func encryptAzure(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	credential, err := azureKMSCredential()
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
