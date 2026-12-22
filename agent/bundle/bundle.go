// Package bundle reads and writes the tenant bootstrap data appended to a
// prebuilt Vogo Agent executable. The fixed-size footer is always the final
// record in the file, so readers never need to know the template binary size.
package bundle

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

const (
	FooterSize              = 64
	FormatVersion           = 1
	MaxPayloadBytes         = 1024 * 1024
	MaxEnrollmentTokenBytes = 2048
)

var (
	ErrBundleMissing = errors.New("Agent bootstrap bundle is missing")
	ErrBundleCorrupt = errors.New("Agent bootstrap bundle is corrupt")

	footerMagic  = [16]byte{'V', 'O', 'G', 'O', '_', 'A', 'G', 'E', 'N', 'T', '_', 'C', 'F', 'G', 0, 0}
	identityPart = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
)

// BootstrapConfig contains only values that vary by tenant installation. The
// SaaS gateway address and public trust roots remain part of the prebuilt
// template.
type BootstrapConfig struct {
	TenantID        string `json:"tenantId"`
	Environment     string `json:"environment"`
	EnrollmentToken string `json:"enrollmentToken,omitempty"`
}

// Pack appends config to a template executable. If template already has a
// valid Vogo footer, its old bundle is replaced instead of nested.
func Pack(template []byte, config BootstrapConfig) ([]byte, error) {
	if err := validateConfig(config); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("encode Agent bootstrap bundle: %w", err)
	}
	if len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return nil, fmt.Errorf("%w: payload exceeds %d bytes", ErrBundleCorrupt, MaxPayloadBytes)
	}

	baseLength := int64(len(template))
	if hasFooterMagic(template) {
		_, baseLength, err = Read(bytes.NewReader(template), int64(len(template)))
		if err != nil {
			return nil, err
		}
	}
	if baseLength < 0 || baseLength > int64(len(template)) {
		return nil, fmt.Errorf("%w: invalid template length", ErrBundleCorrupt)
	}

	result := make([]byte, 0, int(baseLength)+len(payload)+FooterSize)
	result = append(result, template[:baseLength]...)
	result = append(result, payload...)
	result = append(result, encodeFooter(payload)...)
	return result, nil
}

// Read returns the decoded bootstrap configuration and the length of the
// original template executable before its appended payload.
func Read(reader io.ReaderAt, size int64) (BootstrapConfig, int64, error) {
	if size < FooterSize {
		return BootstrapConfig{}, 0, ErrBundleMissing
	}
	footer := make([]byte, FooterSize)
	if _, err := reader.ReadAt(footer, size-FooterSize); err != nil {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: read footer: %v", ErrBundleCorrupt, err)
	}
	if !bytes.Equal(footer[:len(footerMagic)], footerMagic[:]) {
		return BootstrapConfig{}, 0, ErrBundleMissing
	}
	if binary.BigEndian.Uint16(footer[16:18]) != FormatVersion {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: unsupported format version", ErrBundleCorrupt)
	}
	payloadLength := binary.BigEndian.Uint64(footer[20:28])
	if payloadLength == 0 || payloadLength > MaxPayloadBytes || payloadLength > uint64(size-FooterSize) {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: invalid payload length", ErrBundleCorrupt)
	}
	payloadStart := size - FooterSize - int64(payloadLength)
	payload := make([]byte, int(payloadLength))
	if _, err := reader.ReadAt(payload, payloadStart); err != nil {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: read payload: %v", ErrBundleCorrupt, err)
	}
	digest := sha256.Sum256(payload)
	if subtle.ConstantTimeCompare(digest[:], footer[28:60]) != 1 {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: payload checksum mismatch", ErrBundleCorrupt)
	}

	var config BootstrapConfig
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: decode payload: %v", ErrBundleCorrupt, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: trailing payload data", ErrBundleCorrupt)
	}
	if err := validateConfig(config); err != nil {
		return BootstrapConfig{}, 0, fmt.Errorf("%w: %v", ErrBundleCorrupt, err)
	}
	return config, payloadStart, nil
}

func encodeFooter(payload []byte) []byte {
	footer := make([]byte, FooterSize)
	copy(footer[:16], footerMagic[:])
	binary.BigEndian.PutUint16(footer[16:18], FormatVersion)
	binary.BigEndian.PutUint64(footer[20:28], uint64(len(payload)))
	digest := sha256.Sum256(payload)
	copy(footer[28:60], digest[:])
	return footer
}

func hasFooterMagic(value []byte) bool {
	return len(value) >= FooterSize && bytes.Equal(value[len(value)-FooterSize:len(value)-FooterSize+len(footerMagic)], footerMagic[:])
}

func validateConfig(config BootstrapConfig) error {
	if !identityPart.MatchString(config.TenantID) {
		return errors.New("tenantId must be a 1..128 byte safe identifier")
	}
	if !identityPart.MatchString(config.Environment) {
		return errors.New("environment must be a 1..128 byte safe identifier")
	}
	if len(config.EnrollmentToken) > MaxEnrollmentTokenBytes {
		return fmt.Errorf("enrollment token exceeds %d bytes", MaxEnrollmentTokenBytes)
	}
	return nil
}
