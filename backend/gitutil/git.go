// Package gitutil 提供知识库 POC 仓库的 git 操作：判断仓库、读取元信息、pull、clone。
package gitutil

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	// DefaultCloneTimeout 是 clone 的默认超时时间。
	DefaultCloneTimeout = 10 * time.Minute
	// DefaultPullTimeout 是 pull 的默认超时时间。
	DefaultPullTimeout = 5 * time.Minute
)

// IsRepo 判断目录是否是 git 工作树。
func IsRepo(dir string) bool {
	if _, err := os.Stat(dir); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree")
	hideWindow(cmd)
	return cmd.Run() == nil
}

// Remote 返回 origin 的远端地址；无远端或不是仓库时返回空串。
func Remote(dir string) string {
	out, err := gitOutput(dir, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Branch 返回当前分支名。
func Branch(dir string) string {
	out, err := gitOutput(dir, "branch", "--show-current")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// LastCommit 返回最近一次提交的短哈希与主题（形如 "abc1234 fix: xxx"）。
func LastCommit(dir string) string {
	out, err := gitOutput(dir, "log", "-1", "--pretty=format:%h %s")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Dirty 判断工作区是否有未提交改动。
func Dirty(dir string) bool {
	out, err := gitOutput(dir, "status", "--porcelain")
	if err != nil {
		return false
	}
	return strings.TrimSpace(out) != ""
}

// Pull 在指定目录执行 git pull --ff-only，返回合并后的输出（stdout+stderr）。
// 若 dir 是某个仓库的子目录，会自动解析到仓库根目录再 pull。
func Pull(dir string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = DefaultPullTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	root := dir
	if out, err := gitOutput(dir, "rev-parse", "--show-toplevel"); err == nil {
		if top := strings.TrimSpace(out); top != "" {
			root = top
		}
	}

	cmd := exec.CommandContext(ctx, "git", "-c", "http.sslBackend=openssl", "-C", root, "pull", "--ff-only")
	cmd.Dir = root
	hideWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return buf.String(), fmt.Errorf("git pull 失败: %w\n%s", err, buf.String())
	}
	return buf.String(), nil
}

// Clone 把 url 浅克隆到 dest，返回输出；dest 已存在时返回错误。
func Clone(url, dest string, timeout time.Duration) (string, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return "", fmt.Errorf("仓库 URL 为空")
	}
	if _, err := os.Stat(dest); err == nil {
		// 目标目录若已存在（空目录 / 残留 / 部分克隆），一律先删除，保证干净 clone，
		// 避免 "Untracked working tree file ... would be overwritten" 这类 checkout 冲突。
		if err := os.RemoveAll(dest); err != nil {
			return "", fmt.Errorf("清理目标目录失败: %w", err)
		}
	}
	if timeout <= 0 {
		timeout = DefaultCloneTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "-c", "http.sslBackend=openssl", "clone", "--depth", "1", url, dest)
	hideWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return buf.String(), fmt.Errorf("git clone 失败: %w\n%s", err, buf.String())
	}
	return buf.String(), nil
}

// SanitizeRepoName 从仓库 URL 提取安全的目录名：取最后一段、去掉 .git、只保留字母数字 . _ -。
func SanitizeRepoName(url string) string {
	base := strings.TrimSpace(url)
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	base = strings.TrimSuffix(base, ".git")

	var builder strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '_', r == '-':
			builder.WriteRune(r)
		}
	}
	out := builder.String()
	if out == "" {
		out = "repo"
	}
	return out
}

func gitOutput(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	full := append([]string{"-c", "http.sslBackend=openssl", "-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	hideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}
