//go:build !windows

package hostdisk

// isLocalDrive 只有 Windows 要另外判断驱动器类型，其他系统看设备名和文件系统（isLocalDisk）。
func isLocalDrive(string) bool { return true }
