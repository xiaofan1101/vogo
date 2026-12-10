package envelope

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

// Prefix 是信封字符串的开头：vogo 的信封，结构版本 1。结构定义见 docs/vogo/superpowers/specs/2026-12-06-envelope-encryption-design.md。
const Prefix = "vogo:e1:"

// Algorithm 是业务数据的加密算法编号；0 是 e1 的默认算法，不写进信封。编号一经使用不再改动或复用。
type Algorithm uint64

const AlgorithmAES256GCM Algorithm = 0

// Provider 是加密数据密钥的主密钥来源编号；0 是本地主密钥，不写进信封。
type Provider uint64

const (
	ProviderLocal   Provider = 0
	ProviderAWS     Provider = 1
	ProviderAlibaba Provider = 2
	ProviderTencent Provider = 3
	ProviderHuawei  Provider = 4
	ProviderAzure   Provider = 5
	ProviderGCP     Provider = 6
)

// providerNames 是编号对应的服务商名称，与平台主密钥配置里的 provider 一致。
var providerNames = map[Provider]string{
	ProviderAWS: "aws", ProviderAlibaba: "alibaba", ProviderTencent: "tencent",
	ProviderHuawei: "huawei", ProviderAzure: "azure", ProviderGCP: "gcp",
}

// ProviderByName 按名称找服务商编号。
func ProviderByName(name string) (Provider, bool) {
	for id, value := range providerNames {
		if value == name {
			return id, true
		}
	}
	return 0, false
}

// Name 返回服务商名称；本地主密钥返回 local。
func (p Provider) Name() string {
	if p == ProviderLocal {
		return "local"
	}
	if name, ok := providerNames[p]; ok {
		return name
	}
	return fmt.Sprintf("unknown(%d)", uint64(p))
}

// WrapAlgorithm 是用主密钥加密数据密钥的方式；0 是该来源的默认方式，不写进信封。
type WrapAlgorithm uint64

const WrapDefault WrapAlgorithm = 0

const (
	dataKeySize   = 32
	dataKeyIDSize = 8
	nonceSize     = 12
	tagSize       = 16
	// fingerprintSize 是本地主密钥指纹的字节数（SHA-256 前 8 字节）。
	fingerprintSize = 8
)

// 信封各字段的 protobuf 字段编号。
const (
	fieldAlgorithm  protowire.Number = 1
	fieldDataKeyID  protowire.Number = 2
	fieldKeys       protowire.Number = 3
	fieldNonce      protowire.Number = 4
	fieldCiphertext protowire.Number = 5

	fieldProvider      protowire.Number = 1
	fieldRegion        protowire.Number = 2
	fieldKeyID         protowire.Number = 3
	fieldFingerprint   protowire.Number = 4
	fieldWrapAlgorithm protowire.Number = 5
	fieldWrapped       protowire.Number = 6
)

// wrappedKey 是用一把主密钥加密后的数据密钥，以及找到这把主密钥所需的说明。
type wrappedKey struct {
	Provider      Provider
	Region        string
	KeyID         string
	Fingerprint   []byte
	WrapAlgorithm WrapAlgorithm
	Wrapped       []byte
}

// sealed 是解析后的信封。
type sealed struct {
	Algorithm  Algorithm
	DataKeyID  []byte
	Keys       []wrappedKey
	Nonce      []byte
	Ciphertext []byte
}

var errMalformed = errors.New("malformed envelope")

// IsEnvelope 判断字符串是不是本系统的信封。
func IsEnvelope(value string) bool {
	return strings.HasPrefix(value, Prefix)
}

func (s sealed) encode() string {
	return Prefix + base64.RawURLEncoding.EncodeToString(s.marshal())
}

func (s sealed) marshal() []byte {
	var b []byte
	if s.Algorithm != AlgorithmAES256GCM {
		b = protowire.AppendTag(b, fieldAlgorithm, protowire.VarintType)
		b = protowire.AppendVarint(b, uint64(s.Algorithm))
	}
	b = appendBytes(b, fieldDataKeyID, s.DataKeyID)
	for _, key := range s.Keys {
		b = appendBytes(b, fieldKeys, key.marshal())
	}
	b = appendBytes(b, fieldNonce, s.Nonce)
	return appendBytes(b, fieldCiphertext, s.Ciphertext)
}

func (k wrappedKey) marshal() []byte {
	var b []byte
	if k.Provider != ProviderLocal {
		b = protowire.AppendTag(b, fieldProvider, protowire.VarintType)
		b = protowire.AppendVarint(b, uint64(k.Provider))
	}
	b = appendString(b, fieldRegion, k.Region)
	b = appendString(b, fieldKeyID, k.KeyID)
	b = appendBytes(b, fieldFingerprint, k.Fingerprint)
	if k.WrapAlgorithm != WrapDefault {
		b = protowire.AppendTag(b, fieldWrapAlgorithm, protowire.VarintType)
		b = protowire.AppendVarint(b, uint64(k.WrapAlgorithm))
	}
	return appendBytes(b, fieldWrapped, k.Wrapped)
}

func appendBytes(b []byte, number protowire.Number, value []byte) []byte {
	if len(value) == 0 {
		return b
	}
	b = protowire.AppendTag(b, number, protowire.BytesType)
	return protowire.AppendBytes(b, value)
}

func appendString(b []byte, number protowire.Number, value string) []byte {
	if value == "" {
		return b
	}
	b = protowire.AppendTag(b, number, protowire.BytesType)
	return protowire.AppendString(b, value)
}

// parse 解析信封字符串；不认识的字段按 protobuf 规则跳过，不认识的版本、算法由调用方拒绝。
func parse(value string) (sealed, error) {
	if !IsEnvelope(value) {
		return sealed{}, errMalformed
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(value, Prefix))
	if err != nil {
		return sealed{}, errMalformed
	}
	var s sealed
	err = consumeFields(raw, func(number protowire.Number, typ protowire.Type, b []byte) (int, error) {
		switch {
		case number == fieldAlgorithm && typ == protowire.VarintType:
			v, n := protowire.ConsumeVarint(b)
			s.Algorithm = Algorithm(v)
			return n, nil
		case number == fieldDataKeyID && typ == protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			s.DataKeyID = clone(v)
			return n, nil
		case number == fieldKeys && typ == protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			if n < 0 {
				return n, nil
			}
			key, err := parseWrappedKey(v)
			if err != nil {
				return 0, err
			}
			s.Keys = append(s.Keys, key)
			return n, nil
		case number == fieldNonce && typ == protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			s.Nonce = clone(v)
			return n, nil
		case number == fieldCiphertext && typ == protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			s.Ciphertext = clone(v)
			return n, nil
		}
		return protowire.ConsumeFieldValue(number, typ, b), nil
	})
	if err != nil {
		return sealed{}, err
	}
	if len(s.DataKeyID) != dataKeyIDSize || len(s.Keys) == 0 || len(s.Nonce) != nonceSize || len(s.Ciphertext) < tagSize {
		return sealed{}, errMalformed
	}
	return s, nil
}

func parseWrappedKey(raw []byte) (wrappedKey, error) {
	var k wrappedKey
	err := consumeFields(raw, func(number protowire.Number, typ protowire.Type, b []byte) (int, error) {
		switch {
		case number == fieldProvider && typ == protowire.VarintType:
			v, n := protowire.ConsumeVarint(b)
			k.Provider = Provider(v)
			return n, nil
		case number == fieldRegion && typ == protowire.BytesType:
			v, n := protowire.ConsumeString(b)
			k.Region = v
			return n, nil
		case number == fieldKeyID && typ == protowire.BytesType:
			v, n := protowire.ConsumeString(b)
			k.KeyID = v
			return n, nil
		case number == fieldFingerprint && typ == protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			k.Fingerprint = clone(v)
			return n, nil
		case number == fieldWrapAlgorithm && typ == protowire.VarintType:
			v, n := protowire.ConsumeVarint(b)
			k.WrapAlgorithm = WrapAlgorithm(v)
			return n, nil
		case number == fieldWrapped && typ == protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			k.Wrapped = clone(v)
			return n, nil
		}
		return protowire.ConsumeFieldValue(number, typ, b), nil
	})
	if err != nil {
		return wrappedKey{}, err
	}
	if len(k.Wrapped) == 0 {
		return wrappedKey{}, errMalformed
	}
	return k, nil
}

// consumeFields 逐个读出字段交给 handle；handle 返回读掉的字节数，负数表示格式错误。
func consumeFields(raw []byte, handle func(protowire.Number, protowire.Type, []byte) (int, error)) error {
	for len(raw) > 0 {
		number, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return errMalformed
		}
		raw = raw[n:]
		m, err := handle(number, typ, raw)
		if err != nil {
			return err
		}
		if m < 0 {
			return errMalformed
		}
		raw = raw[m:]
	}
	return nil
}

func clone(b []byte) []byte {
	return append([]byte(nil), b...)
}
