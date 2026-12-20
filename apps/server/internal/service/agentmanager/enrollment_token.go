package agentmanager

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	enrollmentTicketPrefix         = "vge_"
	certificateAuthorityIDSetting  = "__vogoCertificateAuthorityId"
	certificateValidityDaysSetting = "__vogoCertificateValidityDays"
	defaultCertificateValidityDays = 90
	maxCertificateValidityDays     = 3650
	defaultEnrollmentTicketMinutes = 30
	maxEnrollmentTicketMinutes     = 30 * 24 * 60
	maxEnrollmentTicketBytes       = 2048
)

type enrollmentTicketClaims struct {
	TenantID        string `json:"tenantId"`
	ConfigurationID int64  `json:"configurationId"`
	TicketID        int64  `json:"ticketId"`
	ExpiresAt       int64  `json:"expiresAt"`
	Nonce           string `json:"nonce"`
}

func issueEnrollmentTicketToken(tenantID string, configurationID, ticketID int64, expiresAt time.Time) (string, string, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" || configurationID <= 0 || ticketID <= 0 || !expiresAt.After(time.Now().UTC()) {
		return "", "", adminInputError("agent.ticket_scope_invalid")
	}
	nonce := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", "", gerror.Wrap(err, "generate Agent enrollment token")
	}
	raw, err := json.Marshal(enrollmentTicketClaims{
		TenantID: tenantID, ConfigurationID: configurationID, TicketID: ticketID, ExpiresAt: expiresAt.Unix(),
		Nonce: base64.RawURLEncoding.EncodeToString(nonce),
	})
	if err != nil {
		return "", "", gerror.Wrap(err, "encode Agent enrollment token")
	}
	token := enrollmentTicketPrefix + base64.RawURLEncoding.EncodeToString(raw)
	return token, enrollmentTicketHash(token), nil
}

func parseEnrollmentTicketToken(token string) (enrollmentTicketClaims, error) {
	var claims enrollmentTicketClaims
	token = strings.TrimSpace(token)
	if len(token) == 0 || len(token) > maxEnrollmentTicketBytes || !strings.HasPrefix(token, enrollmentTicketPrefix) {
		return claims, publicAuthError("agent.ticket_invalid")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, enrollmentTicketPrefix))
	if err != nil {
		return claims, publicAuthError("agent.ticket_invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&claims); err != nil {
		return claims, publicAuthError("agent.ticket_invalid")
	}
	if err = ensureJSONEOF(decoder); err != nil {
		return claims, publicAuthError("agent.ticket_invalid")
	}
	if strings.TrimSpace(claims.TenantID) == "" || claims.ConfigurationID <= 0 || claims.TicketID <= 0 || claims.ExpiresAt <= 0 {
		return claims, publicAuthError("agent.ticket_invalid")
	}
	nonce, err := base64.RawURLEncoding.DecodeString(claims.Nonce)
	if err != nil || len(nonce) != 32 {
		return claims, publicAuthError("agent.ticket_invalid")
	}
	return claims, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("multiple JSON values")
	}
	return err
}

func enrollmentTicketHash(token string) string {
	digest := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(digest[:])
}

func verifyEnrollmentTicketToken(token, expectedHash string) bool {
	actual, actualErr := hex.DecodeString(enrollmentTicketHash(token))
	expected, expectedErr := hex.DecodeString(strings.TrimSpace(expectedHash))
	if actualErr != nil || expectedErr != nil || len(actual) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func storeEnrollmentSettings(settings map[string]any, authorityID int64, validityDays int) map[string]any {
	result := cloneSettings(settings)
	result[certificateAuthorityIDSetting] = strconv.FormatInt(authorityID, 10)
	result[certificateValidityDaysSetting] = validityDays
	return result
}

func splitEnrollmentSettings(settings map[string]any) (map[string]any, int64, int, error) {
	result := cloneSettings(settings)
	authorityID, err := settingInt64(result[certificateAuthorityIDSetting])
	if err != nil {
		return nil, 0, 0, gerror.Wrap(err, "invalid Agent certificate authority setting")
	}
	validityDays := defaultCertificateValidityDays
	if value, exists := result[certificateValidityDaysSetting]; exists {
		parsed, parseErr := settingInt64(value)
		if parseErr != nil || parsed < 1 || parsed > maxCertificateValidityDays {
			return nil, 0, 0, gerror.New("invalid Agent certificate validity setting")
		}
		validityDays = int(parsed)
	}
	delete(result, certificateAuthorityIDSetting)
	delete(result, certificateValidityDaysSetting)
	return result, authorityID, validityDays, nil
}

func cloneSettings(settings map[string]any) map[string]any {
	result := make(map[string]any, len(settings))
	for key, value := range settings {
		result[key] = value
	}
	return result
}

func settingInt64(value any) (int64, error) {
	switch typed := value.(type) {
	case nil:
		return 0, nil
	case string:
		if strings.TrimSpace(typed) == "" {
			return 0, nil
		}
		return strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
	case json.Number:
		return typed.Int64()
	case float64:
		if math.Trunc(typed) != typed || typed > math.MaxInt64 || typed < math.MinInt64 {
			return 0, errors.New("not an integer")
		}
		return int64(typed), nil
	case int:
		return int64(typed), nil
	case int64:
		return typed, nil
	default:
		return 0, errors.New("not an integer")
	}
}
