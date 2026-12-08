package envelope

import (
	"context"
	"crypto/rand"
	"sync"
	"time"
)

// 测试二进制里没有注册配置读取函数时，各包的测试直接用一把只在内存里的本地主密钥，
// 不需要各自准备主密钥（testing.Testing() 在正式程序里恒为 false）。

var (
	testOnce     sync.Once
	testSettings Settings
)

func testFallbackSettings() Settings {
	testOnce.Do(func() {
		key := make([]byte, dataKeySize)
		_, _ = rand.Read(key)
		fingerprint := addTestLocalKey(key)
		settings := DefaultSettings()
		settings.Current = &MasterKeyConfig{Mode: ModeLocal, Fingerprint: fingerprint}
		signing, err := NewSigningKey(context.Background(), settings)
		if err != nil {
			panic(err)
		}
		settings.SigningKey = signing
		testSettings = settings
	})
	return testSettings
}

// addTestLocalKey 把一把只在内存里的本地主密钥加进本节点持有的主密钥，返回指纹。之后不再定时重新扫描主密钥目录：
// 扫描结果里没有这把主密钥，测试跑过扫描间隔时它会被丢掉。只在测试里用。
func addTestLocalKey(key []byte) string {
	fingerprint := Fingerprint(key)
	localMu.Lock()
	defer localMu.Unlock()
	if localKeys == nil {
		localKeys = map[string]LocalKey{}
	}
	localKeys[fingerprint] = LocalKey{Fingerprint: fingerprint, Source: "test", key: key}
	localLoaded = time.Now().Add(100 * 365 * 24 * time.Hour)
	return fingerprint
}
