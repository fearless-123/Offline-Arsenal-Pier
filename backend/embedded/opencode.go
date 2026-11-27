// Package embedded 内嵌 opencode 可执行文件，使 pier.exe 可单文件分发。
package embedded

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed opencode.exe
var FS embed.FS

// ExtractOpenCode 把内嵌的 opencode.exe 写到 dest。
// 若 dest 已存在且大小一致则直接复用，避免每次启动重复写盘。
func ExtractOpenCode(dest string) (string, error) {
	data, err := fs.ReadFile(FS, "opencode.exe")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if info, statErr := os.Stat(dest); statErr == nil && info.Size() == int64(len(data)) {
		return dest, nil
	}
	if err := os.WriteFile(dest, data, 0o755); err != nil {
		return "", err
	}
	return dest, nil
}
