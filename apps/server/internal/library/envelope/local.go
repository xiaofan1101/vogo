package envelope

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/library/datadir"
	"vogo/internal/library/safelog"
	"vogo/utility/runmode"
)

const (
	// localKeysRefresh 是重新扫描主密钥目录的间隔，运维放进新文件后不用重启。
	localKeysRefresh = 30 * time.Second
	// localKeyTimeLayout 是主密钥文件名里生成时间的写法（UTC），见 LocalKeyFileName。
	localKeyTimeLayout = "20060102T150405Z"
)

// localKeyFileNamePattern 匹配 LocalKeyFileName 生成的文件名：指纹-生成时间.key。
var localKeyFileNamePattern = regexp.MustCompile(`^([0-9a-f]{16})-([0-9]{8}T[0-9]{6}Z)\.key$`)

// LocalKey 是一把已加载的本地主密钥。GeneratedAt 是生成时间：取文件名里的生成时间和文件修改时间中较早的一个
// （文件复制到别的服务器时修改时间会变晚）。
type LocalKey struct {
	Fingerprint string
	Source      string
	GeneratedAt time.Time
	key         []byte
}

var (
	localMu     sync.Mutex
	localKeys   map[string]LocalKey
	localLoaded time.Time
)

// GenerateLocalKey 生成一把新的本地主密钥，返回 base64 文本和指纹；不保存。
func GenerateLocalKey() (encoded, fingerprint string, err error) {
	key := make([]byte, dataKeySize)
	if _, err = rand.Read(key); err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(key), Fingerprint(key), nil
}

// Fingerprint 是本地主密钥的指纹：SHA-256 前 8 字节的十六进制。
func Fingerprint(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:fingerprintSize])
}

// LocalKeys 返回本节点持有的本地主密钥（不含密钥内容），按指纹排序。
func LocalKeys(ctx context.Context) []LocalKey {
	keys := loadLocalKeys(ctx)
	result := make([]LocalKey, 0, len(keys))
	for _, key := range keys {
		result = append(result, LocalKey{Fingerprint: key.Fingerprint, Source: key.Source, GeneratedAt: key.GeneratedAt})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Fingerprint < result[j].Fingerprint })
	return result
}

// ReloadLocalKeys 立即重新扫描本地主密钥（运维刚放进主密钥文件时，不用等下一次定时扫描）。
func ReloadLocalKeys(ctx context.Context) []LocalKey {
	localMu.Lock()
	localKeys = nil
	localMu.Unlock()
	return LocalKeys(ctx)
}

// ExportLocalKey 返回本节点持有的一把本地主密钥的内容，只供把它同步到别的 Server 节点时加密发送用；
// 返回的是副本，调用方用完要 clear。
func ExportLocalKey(ctx context.Context, fingerprint string) ([]byte, LocalKey, bool) {
	key, ok := localKeyByFingerprint(ctx, fingerprint)
	if !ok {
		return nil, LocalKey{}, false
	}
	return append([]byte(nil), key.key...), LocalKey{Fingerprint: key.Fingerprint, Source: key.Source, GeneratedAt: key.GeneratedAt}, true
}

// HasLocalKey 判断本节点是否持有指纹为 fingerprint 的本地主密钥。
func HasLocalKey(ctx context.Context, fingerprint string) bool {
	_, ok := localKeyByFingerprint(ctx, fingerprint)
	return ok
}

func localKeyByFingerprint(ctx context.Context, fingerprint string) (LocalKey, bool) {
	key, ok := loadLocalKeys(ctx)[strings.ToLower(fingerprint)]
	return key, ok
}

// loadLocalKeys 从主密钥目录读出本地主密钥，缓存一会儿。
// 文件权限必须只有服务账号可读写，否则不加载（打日志）。develop 模式下一把都没有时自动生成一把。
func loadLocalKeys(ctx context.Context) map[string]LocalKey {
	localMu.Lock()
	defer localMu.Unlock()
	if localKeys != nil && time.Since(localLoaded) < localKeysRefresh {
		return localKeys
	}
	keys := map[string]LocalKey{}
	dir := LocalKeyDir()
	readLocalKeyDir(ctx, dir, keys)
	if len(keys) == 0 && !runmode.IsProduct(gmode.Mode()) && !testing.Testing() {
		if key, err := createDevelopKey(); err == nil {
			keys[key.Fingerprint] = key
		} else {
			g.Log().Warningf(ctx, "生成开发用本地主密钥失败 dir=%s error=%s", dir, safelog.DiagnosticError(err))
		}
	}
	localKeys, localLoaded = keys, time.Now()
	return keys
}

// LocalKeyDir 是本节点的本地主密钥目录：数据目录下的 master-keys/，一个文件一把主密钥（base64 编码的 32 字节）。
func LocalKeyDir() string {
	return datadir.Path(datadir.MasterKeys)
}

// LocalKeyFileName 是一把本地主密钥的文件名：指纹加生成时间（UTC），例如 3125dc1777fc320b-20261207T002159Z.key。
// 页面按文件名里的时间区分新旧主密钥；同步到别的节点时沿用原来的生成时间，各节点上的文件名相同。
func LocalKeyFileName(fingerprint string, generatedAt time.Time) string {
	return fingerprint + "-" + generatedAt.UTC().Format(localKeyTimeLayout) + ".key"
}

// localKeyGeneratedAt 取文件名里的生成时间和文件修改时间中较早的一个。文件名不是 LocalKeyFileName 的写法、
// 或其中的指纹和文件里的主密钥对不上时，只用修改时间。
func localKeyGeneratedAt(name, fingerprint string, modified time.Time) time.Time {
	modified = modified.UTC()
	match := localKeyFileNamePattern.FindStringSubmatch(name)
	if match == nil || match[1] != fingerprint {
		return modified
	}
	named, err := time.Parse(localKeyTimeLayout, match[2])
	if err != nil || named.After(modified) {
		return modified
	}
	return named
}

// SaveLocalKey 把一把本地主密钥（base64 文本）写进本节点的主密钥目录，文件名见 LocalKeyFileName，权限 600；
// 写完立即重新扫描。后台生成主密钥、从别的 Server 节点同步主密钥时用。
func SaveLocalKey(encoded string, generatedAt time.Time) (string, error) {
	key, ok := decodeLocalKey(encoded)
	if !ok {
		return "", errors.New("local master key must be base64 of 32 bytes")
	}
	path, err := writeLocalKeyFile(strings.TrimSpace(encoded), LocalKeyFileName(Fingerprint(key), generatedAt))
	if err != nil {
		return "", err
	}
	localMu.Lock()
	localKeys = nil
	localMu.Unlock()
	return path, nil
}

func writeLocalKeyFile(encoded, fileName string) (string, error) {
	dir, err := datadir.Ensure(datadir.MasterKeys)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, fileName)
	if err = os.WriteFile(path, []byte(encoded+"\n"), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func readLocalKeyDir(ctx context.Context, dir string, keys map[string]LocalKey) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			g.Log().Warningf(ctx, "读取本地主密钥目录失败（检查目录属主和权限） dir=%s error=%s", dir, safelog.DiagnosticError(err))
		}
		return
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.Mode().Perm()&0o077 != 0 {
			g.Log().Warningf(ctx, "本地主密钥文件权限过宽，未加载 file=%s mode=%o", path, info.Mode().Perm())
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			g.Log().Warningf(ctx, "读取本地主密钥文件失败（检查文件属主和权限） file=%s error=%s", path, safelog.DiagnosticError(err))
			continue
		}
		key, ok := decodeLocalKey(string(content))
		if !ok {
			g.Log().Warningf(ctx, "本地主密钥文件内容不是 base64 编码的 32 字节，未加载 file=%s", path)
			continue
		}
		fingerprint := Fingerprint(key)
		keys[fingerprint] = LocalKey{Fingerprint: fingerprint, Source: path, key: key,
			GeneratedAt: localKeyGeneratedAt(entry.Name(), fingerprint, info.ModTime())}
	}
}

func decodeLocalKey(value string) ([]byte, bool) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(value))
	return key, err == nil && len(key) == dataKeySize
}

func createDevelopKey() (LocalKey, error) {
	encoded, fingerprint, err := GenerateLocalKey()
	if err != nil {
		return LocalKey{}, err
	}
	generatedAt := time.Now().UTC().Truncate(time.Second)
	path, err := writeLocalKeyFile(encoded, LocalKeyFileName(fingerprint, generatedAt))
	if err != nil {
		return LocalKey{}, err
	}
	key, _ := decodeLocalKey(encoded)
	return LocalKey{Fingerprint: fingerprint, Source: path, GeneratedAt: generatedAt, key: key}, nil
}

// localWrap 用本地主密钥加密数据密钥：AES-256-GCM，附加数据是数据密钥编号；结果为 nonce + 密文 + 标签。
func localWrap(master, dataKey, dataKeyID []byte) ([]byte, error) {
	aead, err := newGCM(master)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize)
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, dataKey, localWrapAAD(dataKeyID)), nil
}

func localUnwrap(master, wrapped, dataKeyID []byte) ([]byte, error) {
	if len(wrapped) != nonceSize+dataKeySize+tagSize {
		return nil, errMalformed
	}
	aead, err := newGCM(master)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, wrapped[:nonceSize], wrapped[nonceSize:], localWrapAAD(dataKeyID))
}

func localWrapAAD(dataKeyID []byte) []byte {
	return append([]byte("vogo:e1:data-key\x00"), dataKeyID...)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
