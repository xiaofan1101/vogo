package agentsecret

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
)

type KMSConfig struct {
	Provider   string
	KeyID      string
	Region     string
	Endpoint   string
	VaultURL   string
	KeyVersion string
	Algorithm  string
	AuthMethod string
	Auth       map[string]string
}

func ResolveKey(ctx context.Context) ([]byte, error) {
	value := strings.TrimSpace(os.Getenv("VOGO_AGENT_MANAGER_AES_KEY"))
	if value == "" {
		value = configValue(ctx, "agentManager.encryption.aesKey", "")
	}
	key := []byte(value)
	if err := ValidateKey(key); err != nil {
		return nil, fmt.Errorf("agentManager.encryption.aesKey must contain 16, 24, or 32 bytes")
	}
	return key, nil
}

func configValue(ctx context.Context, key, fallback string) string {
	value, err := g.Cfg().Get(ctx, key, fallback)
	if err != nil {
		return fallback
	}
	return strings.TrimSpace(value.String())
}
