package agentsecret

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"
)

const repositoryDefaultAESKey = "12345678901234567890123456789012"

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
	keyring, err := ResolveKeyring(ctx)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), keyring.Primary...), nil
}

func ResolveKeyring(ctx context.Context) (Keyring, error) {
	value := strings.TrimSpace(os.Getenv("VOGO_AGENT_MANAGER_AES_KEY"))
	if value == "" {
		value = configValue(ctx, "agentManager.encryption.aesKey", "")
	}
	keyID := strings.TrimSpace(os.Getenv("VOGO_AGENT_MANAGER_AES_KEY_ID"))
	if keyID == "" {
		keyID = configValue(ctx, "agentManager.encryption.keyId", "v1")
	}
	previous, err := resolvePreviousKeys(ctx)
	if err != nil {
		return Keyring{}, err
	}
	keyring := Keyring{PrimaryID: keyID, Primary: []byte(value), Previous: previous}
	if err = validateKeyringForMode(gmode.Mode(), keyring); err != nil {
		return Keyring{}, err
	}
	return keyring, nil
}

func resolvePreviousKeys(ctx context.Context) (map[string][]byte, error) {
	values := make(map[string]string)
	if raw, exists := os.LookupEnv("VOGO_AGENT_MANAGER_AES_PREVIOUS_KEYS"); exists {
		if strings.TrimSpace(raw) != "" && json.Unmarshal([]byte(raw), &values) != nil {
			return nil, fmt.Errorf("VOGO_AGENT_MANAGER_AES_PREVIOUS_KEYS must be a JSON object")
		}
	} else if value, err := g.Cfg().Get(ctx, "agentManager.encryption.previousKeys"); err == nil && !value.IsEmpty() {
		values = value.MapStrStr()
	}
	result := make(map[string][]byte, len(values))
	for id, value := range values {
		result[strings.TrimSpace(id)] = []byte(strings.TrimSpace(value))
	}
	return result, nil
}

func validateKeyringForMode(mode string, keyring Keyring) error {
	if err := validateKeyring(keyring); err != nil {
		return fmt.Errorf("invalid agentManager encryption keyring: %w", err)
	}
	if mode == "product" {
		if string(keyring.Primary) == repositoryDefaultAESKey {
			return fmt.Errorf("production must override the repository default agentManager.encryption.aesKey")
		}
		for _, key := range keyring.Previous {
			if string(key) == repositoryDefaultAESKey {
				return fmt.Errorf("production agentManager.encryption.previousKeys must not contain the repository default AES key")
			}
		}
	}
	return nil
}

func configValue(ctx context.Context, key, fallback string) string {
	value, err := g.Cfg().Get(ctx, key, fallback)
	if err != nil {
		return fallback
	}
	return strings.TrimSpace(value.String())
}
