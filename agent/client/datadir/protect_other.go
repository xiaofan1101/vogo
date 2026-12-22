//go:build !windows

package datadir

// Protect 在 Windows 以外不用做事：各处创建目录和文件时用的 0700、0600 权限已经挡住其他用户。
func Protect(string) error {
	return nil
}
