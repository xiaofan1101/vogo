package jobpayload

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/runmode"
)

const repositoryDefaultAESKey = "12345678901234567890123456789012"

type Keyring struct {
	PrimaryID string
	Primary   []byte
	Previous  map[string][]byte
}

var keyrings sync.Map

func resolveKeyring(ctx context.Context) (Keyring, error) {
	configured := strings.TrimSpace(os.Getenv("VOGO_JOB_CENTER_AES_KEY"))
	if configured == "" {
		configured = strings.TrimSpace(g.Cfg().MustGet(ctx, "jobCenter.configAesKey", "").String())
	}
	keyID := strings.TrimSpace(os.Getenv("VOGO_JOB_CENTER_AES_KEY_ID"))
	if keyID == "" {
		keyID = strings.TrimSpace(g.Cfg().MustGet(ctx, "jobCenter.configAesKeyId", "v1").String())
	}
	previous, err := resolvePreviousKeys(ctx)
	if err != nil {
		return Keyring{}, err
	}
	keyring := Keyring{PrimaryID: keyID, Primary: []byte(configured), Previous: previous}
	if err = validateKeyringForMode(gmode.Mode(), keyring); err != nil {
		return Keyring{}, err
	}
	return keyring, nil
}

func resolvePreviousKeys(ctx context.Context) (map[string][]byte, error) {
	values := make(map[string]string)
	if raw, exists := os.LookupEnv("VOGO_JOB_CENTER_AES_PREVIOUS_KEYS"); exists {
		if strings.TrimSpace(raw) != "" {
			if err := json.Unmarshal([]byte(raw), &values); err != nil {
				return nil, fmt.Errorf("VOGO_JOB_CENTER_AES_PREVIOUS_KEYS must be a JSON object")
			}
		}
	} else if value, err := g.Cfg().Get(ctx, "jobCenter.configAesPreviousKeys"); err == nil && !value.IsEmpty() {
		values = value.MapStrStr()
	}
	result := make(map[string][]byte, len(values))
	for id, value := range values {
		result[strings.TrimSpace(id)] = []byte(strings.TrimSpace(value))
	}
	return result, nil
}

func validateKeyringForMode(mode string, keyring Keyring) error {
	if strings.TrimSpace(keyring.PrimaryID) == "" {
		return fmt.Errorf("jobCenter.configAesKeyId is required")
	}
	if err := validateKey(keyring.Primary); err != nil {
		return fmt.Errorf("jobCenter.configAesKey must contain 16, 24, or 32 bytes")
	}
	for id, key := range keyring.Previous {
		if strings.TrimSpace(id) == "" || id == keyring.PrimaryID {
			return fmt.Errorf("jobCenter.configAesPreviousKeys contains an invalid key ID")
		}
		if err := validateKey(key); err != nil {
			return fmt.Errorf("jobCenter.configAesPreviousKeys contains an invalid AES key")
		}
	}
	if runmode.IsProduct(mode) {
		if string(keyring.Primary) == repositoryDefaultAESKey {
			return fmt.Errorf("production must override the repository default jobCenter.configAesKey")
		}
		for _, key := range keyring.Previous {
			if string(key) == repositoryDefaultAESKey {
				return fmt.Errorf("production jobCenter.configAesPreviousKeys must not contain the repository default AES key")
			}
		}
	}
	return nil
}

func registerKeyring(keyring Keyring) {
	keyrings.Store(keyFingerprint(keyring.Primary), cloneKeyring(keyring))
}

func keyringForKey(key []byte) (Keyring, error) {
	if err := validateKey(key); err != nil {
		return Keyring{}, err
	}
	value, ok := keyrings.Load(keyFingerprint(key))
	if !ok {
		return Keyring{}, fmt.Errorf("job payload keyring is not registered")
	}
	keyring := cloneKeyring(value.(Keyring))
	if strings.TrimSpace(keyring.PrimaryID) == "" {
		return Keyring{}, fmt.Errorf("job payload primary key ID is required")
	}
	return keyring, nil
}

func keyFingerprint(key []byte) [32]byte { return sha256.Sum256(key) }

func cloneKeyring(keyring Keyring) Keyring {
	result := Keyring{PrimaryID: keyring.PrimaryID, Primary: append([]byte(nil), keyring.Primary...), Previous: make(map[string][]byte, len(keyring.Previous))}
	for id, key := range keyring.Previous {
		result.Previous[id] = append([]byte(nil), key...)
	}
	return result
}
