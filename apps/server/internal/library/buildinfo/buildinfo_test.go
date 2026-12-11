package buildinfo

import "testing"

// gf build 写进程序的是：-v 给的版本、「提交时间 提交哈希」和构建机当地时间（构建时设 TZ=UTC）；
// 这里换成版本、提交哈希和 RFC 3339 的 UTC 时间。不是 gf build 编的程序三项都是 dev。
func TestFromGFBuild(t *testing.T) {
	version, commit, builtAt := fromGFBuild("v1.2.3-4-gabc1234", "2026-12-11 08:30:00 0123456789abcdef", "2026-12-11 09:15:42")
	if version != "v1.2.3-4-gabc1234" || commit != "0123456789abcdef" || builtAt != "2026-12-11T09:15:42Z" {
		t.Fatalf("fromGFBuild = %q %q %q", version, commit, builtAt)
	}
	if version, commit, builtAt = fromGFBuild("", "", ""); version != "dev" || commit != "dev" || builtAt != "dev" {
		t.Fatalf("a binary not built by gf build must report dev, got %q %q %q", version, commit, builtAt)
	}
}
