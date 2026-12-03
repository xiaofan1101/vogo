package antivirus

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/safelog"
)

// startupNote 是启动检查要记录的一条日志；warning 为假时按提示级别记录。
type startupNote struct {
	warning bool
	message string
}

// CheckAtStartup 在启动时记录上传扫描的状态，从不阻止启动：未启用时只在生产模式提示一次；启用时 PING 一次 clamd，
// 配置无效或 clamd 不可用只记警告，因为上传时扫描不可用会直接拒绝上传。
func CheckAtStartup(ctx context.Context, isProduct bool) {
	note, ok := checkStartup(ctx, isProduct)
	if !ok {
		return
	}
	if note.warning {
		g.Log().Warning(ctx, note.message)
		return
	}
	g.Log().Notice(ctx, note.message)
}

func checkStartup(ctx context.Context, isProduct bool) (startupNote, bool) {
	config, err := LoadConfig(ctx)
	if err != nil {
		return startupNote{warning: true, message: fmt.Sprintf("上传文件病毒扫描配置无效，修正前所有上传都会被拒绝 error=%s", safelog.DiagnosticError(err))}, true
	}
	if !config.Enabled {
		if !isProduct {
			return startupNote{}, false
		}
		return startupNote{message: "上传文件病毒扫描未启用（upload.antivirus.enabled=false），上传的文件不经病毒扫描"}, true
	}
	client, err := NewClamd(config)
	if err == nil {
		err = client.Ping(ctx)
	}
	if err != nil {
		return startupNote{warning: true, message: fmt.Sprintf("启动检查 clamd 不可用，恢复前所有上传都会被拒绝 address=%s error=%s", config.Address, safelog.DiagnosticError(err))}, true
	}
	return startupNote{message: fmt.Sprintf("上传文件病毒扫描已启用，clamd 连接正常 address=%s", config.Address)}, true
}
