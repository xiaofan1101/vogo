//go:build windows

package hostdisk

import (
	"strings"

	"golang.org/x/sys/windows"
)

// isLocalDrive 判断盘符是不是本机磁盘，不要网络驱动器和光驱。
func isLocalDrive(mountPoint string) bool {
	root, err := windows.UTF16PtrFromString(strings.TrimSuffix(mountPoint, `\`) + `\`)
	if err != nil {
		return false
	}
	kind := windows.GetDriveType(root)
	return kind == windows.DRIVE_FIXED || kind == windows.DRIVE_REMOVABLE
}
