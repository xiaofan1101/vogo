// Package sqlfiles 把初始化 SQL 和迁移文件打进 Server 二进制，供 vogo-server migrate 和启动时的版本检查使用。
package sqlfiles

import "embed"

// Files 包含 public.sql、shared.sql 和 migrations 目录。
//
//go:embed public.sql shared.sql migrations
var Files embed.FS
