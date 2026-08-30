package configcenter

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
)

const (
	accessTokenPrefix = "vcfg_"
	maskedSecretValue = "******"
)

type configCenterSnapshotItem struct {
	Value     string `json:"value"`
	ValueType string `json:"valueType"`
	Secret    bool   `json:"secret"`
	Remark    string `json:"remark,omitempty"`
}

type configCenterSnapshot map[string]configCenterSnapshotItem

type configCenterGrayRule struct {
	IPs    []string            `json:"ips"`
	Labels map[string][]string `json:"labels"`
}

func validateConfigCenterValue(valueType, value string) error {
	switch valueType {
	case "string", "text", "secret":
		return nil
	case "number":
		if _, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err != nil {
			return newConfigCenterParamErrorf("配置值不是有效数字")
		}
	case "boolean":
		if value != "true" && value != "false" {
			return newConfigCenterParamErrorf("布尔配置值只能是 true 或 false")
		}
	case "json":
		if !json.Valid([]byte(value)) {
			return newConfigCenterParamErrorf("配置值不是有效 JSON")
		}
	default:
		return newConfigCenterParamErrorf("不支持的配置值类型: %s", valueType)
	}
	return nil
}

func newConfigCenterParamErrorf(format string, args ...interface{}) error {
	return gerror.NewCodef(gcode.New(consts.CodeParamInvalid, "", nil), format, args...)
}

func matchConfigCenterGrayRule(rule configCenterGrayRule, ip string, labels map[string]string) bool {
	for _, candidate := range rule.IPs {
		if strings.TrimSpace(candidate) == ip && ip != "" {
			return true
		}
	}
	if len(rule.Labels) == 0 {
		return false
	}
	for key, allowed := range rule.Labels {
		actual, ok := labels[key]
		if !ok {
			return false
		}
		matched := false
		for _, candidate := range allowed {
			if actual == candidate {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func mergeConfigCenterSnapshots(snapshots ...configCenterSnapshot) configCenterSnapshot {
	merged := make(configCenterSnapshot)
	for _, snapshot := range snapshots {
		for key, item := range snapshot {
			merged[key] = item
		}
	}
	return merged
}

func checksumConfigCenterSnapshot(snapshot configCenterSnapshot) (string, []byte, error) {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), raw, nil
}

func diffConfigCenterSnapshots(oldSnapshot, newSnapshot configCenterSnapshot) []model.ConfigCenterReleaseDiffItem {
	keySet := make(map[string]struct{}, len(oldSnapshot)+len(newSnapshot))
	for key := range oldSnapshot {
		keySet[key] = struct{}{}
	}
	for key := range newSnapshot {
		keySet[key] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	diff := make([]model.ConfigCenterReleaseDiffItem, 0)
	for _, key := range keys {
		oldItem, oldExists := oldSnapshot[key]
		newItem, newExists := newSnapshot[key]
		if oldExists && newExists && oldItem == newItem {
			continue
		}
		item := model.ConfigCenterReleaseDiffItem{Key: key}
		switch {
		case !oldExists:
			item.Change = "added"
		case !newExists:
			item.Change = "removed"
		default:
			item.Change = "modified"
		}
		if newExists {
			item.ValueType = newItem.ValueType
			item.IsSecret = newItem.Secret
			item.NewValue = newItem.Value
		}
		if oldExists {
			if item.ValueType == "" {
				item.ValueType = oldItem.ValueType
			}
			item.IsSecret = item.IsSecret || oldItem.Secret
			item.OldValue = oldItem.Value
		}
		if item.IsSecret {
			if oldExists {
				item.OldValue = maskedSecretValue
			}
			if newExists {
				item.NewValue = maskedSecretValue
			}
		}
		diff = append(diff, item)
	}
	return diff
}

func newConfigCenterAccessToken() (token, keyID, hash string, err error) {
	keyBytes := make([]byte, 9)
	secretBytes := make([]byte, 32)
	if _, err = rand.Read(keyBytes); err != nil {
		return "", "", "", err
	}
	if _, err = rand.Read(secretBytes); err != nil {
		return "", "", "", err
	}
	keyID = base64.RawURLEncoding.EncodeToString(keyBytes)
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	token = accessTokenPrefix + keyID + "." + secret
	return token, keyID, hashConfigCenterAccessToken(token), nil
}

func parseConfigCenterAccessToken(token string) (string, error) {
	if !strings.HasPrefix(token, accessTokenPrefix) {
		return "", newConfigCenterInvalidTokenError()
	}
	parts := strings.Split(strings.TrimPrefix(token, accessTokenPrefix), ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", newConfigCenterInvalidTokenError()
	}
	return parts[0], nil
}

func newConfigCenterInvalidTokenError() error {
	return gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), "无效的配置中心接入令牌")
}

func hashConfigCenterAccessToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func verifyConfigCenterAccessToken(token, expectedHash string) bool {
	actual, err := hex.DecodeString(hashConfigCenterAccessToken(token))
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(expectedHash)
	if err != nil || len(actual) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
