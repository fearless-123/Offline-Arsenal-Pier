package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"pier/config"
	"pier/gitutil"
	"pier/service"
)

// ReposHandler 提供知识库 POC 仓库的一键添加与更新能力。
type ReposHandler struct {
	cfg     *config.Store
	kn      *service.KnowledgeService
	dataDir string
}

// NewReposHandler 创建仓库处理器；dataDir 为知识库数据目录的绝对路径。
func NewReposHandler(cfg *config.Store, kn *service.KnowledgeService, dataDir string) *ReposHandler {
	return &ReposHandler{cfg: cfg, kn: kn, dataDir: dataDir}
}

// repoInfo 是 GET /repos 返回的单个来源的仓库信息。
type repoInfo struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Type       string `json:"type"`
	IsGit      bool   `json:"is_git"`
	Remote     string `json:"remote"`
	Branch     string `json:"branch"`
	LastCommit string `json:"last_commit"`
	Dirty      bool   `json:"dirty"`
	Status     string `json:"status"`
}

// presets 是内置的热门公开 POC GitHub 仓库快捷入口。
var presets = []struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}{
	{"VulPoc-Platform", "https://github.com/KaGty1/VulPoc-Platform.git"},
	{"Vulnerability-Wiki-PoC", "https://github.com/SourByte05/Vulnerability-Wiki-PoC.git"},
	{"Awesome-POC", "https://github.com/Threekiii/Awesome-POC.git"},
}

// List 返回每个知识库来源的仓库信息。
func (h *ReposHandler) List(c *gin.Context) {
	sources := h.cfg.ResolvedSources()
	out := make([]repoInfo, 0, len(sources))
	for _, source := range sources {
		info := repoInfo{
			Name:   source.Name,
			Path:   source.Path,
			Type:   source.Type,
			Status: "ok",
		}
		if stat, err := os.Stat(source.Path); err != nil || !stat.IsDir() {
			info.Status = "目录不存在"
			out = append(out, info)
			continue
		}
		if !gitutil.IsRepo(source.Path) {
			info.Status = "not a git repo"
			out = append(out, info)
			continue
		}
		info.IsGit = true
		info.Remote = gitutil.Remote(source.Path)
		info.Branch = gitutil.Branch(source.Path)
		info.LastCommit = gitutil.LastCommit(source.Path)
		info.Dirty = gitutil.Dirty(source.Path)
		out = append(out, info)
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": out})
}

// Add 把仓库浅克隆到 <dataDir>/pocs/<sanitized-name> 并追加为知识库来源。
func (h *ReposHandler) Add(c *gin.Context) {
	var input struct {
		URL  string `json:"url"`
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid payload"})
		return
	}

	url := strings.TrimSpace(input.URL)
	if url == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "仓库 URL 为空"})
		return
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") &&
		!strings.HasPrefix(url, "git@") && !strings.HasPrefix(url, "ssh://") {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "仓库 URL 非法（支持 http(s)://、git@、ssh://）"})
		return
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = gitutil.SanitizeRepoName(url)
	} else {
		name = gitutil.SanitizeRepoName(name)
		if name == "repo" && strings.TrimSpace(input.Name) != "" {
			// 名称被清理为空时的兜底
			name = strings.TrimSpace(input.Name)
		}
	}

	pocsDir := filepath.Join(h.dataDir, "pocs")
	if err := os.MkdirAll(pocsDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "创建 pocs 目录失败: " + err.Error()})
		return
	}
	dest := filepath.Join(pocsDir, name)

	// 目录已存在（可能是之前 clone 过），避免覆盖。
	if _, err := os.Stat(dest); err == nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "目录已存在: " + dest})
		return
	}

	// 按 git remote 查重：若该 URL 已对应某个已登记来源，直接返回“已添加”，避免重复 clone。
	if existing := h.findByRemote(url); existing != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 200,
			"data": gin.H{"name": existing.Name, "path": existing.Path, "cloned": false, "already": true},
			"msg":  "该仓库已添加，已跳过 clone",
		})
		return
	}

	if _, err := gitutil.Clone(url, dest, 0); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}

	// clone 后再查一次，防止并发/竞态下的重复。
	if existing := h.findByRemote(url); existing != nil {
		_ = os.RemoveAll(dest)
		c.JSON(http.StatusOK, gin.H{
			"code": 200,
			"data": gin.H{"name": existing.Name, "path": existing.Path, "cloned": false, "already": true},
			"msg":  "该仓库已添加，已跳过 clone",
		})
		return
	}

	// 追加来源并去重（按 resolved path 判断）。
	existing := h.cfg.Get().Sources
	for _, item := range h.cfg.ResolvedSources() {
		if strings.EqualFold(item.Path, dest) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "该仓库已在知识库来源中"})
			return
		}
	}
	next := append(existing, config.Source{Name: name, Path: dest, Type: "repo"})
	if err := h.cfg.SetSources(next); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "保存来源失败: " + err.Error()})
		return
	}

	if err := h.kn.Rebuild(); err != nil {
		c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{"name": name, "path": dest, "cloned": true},
	})
}

// Update 对指定目录执行 git pull。
func (h *ReposHandler) Update(c *gin.Context) {
	var input struct {
		Path string `json:"path"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid payload"})
		return
	}
	dir := h.cfg.ResolvePath(strings.TrimSpace(input.Path))
	if strings.TrimSpace(input.Path) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "缺少 path 参数"})
		return
	}
	if !gitutil.IsRepo(dir) {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "不是 git 仓库: " + dir})
		return
	}
	output, err := gitutil.Pull(dir, 0)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{"ok": true, "path": dir, "output": output},
	})
}

// UpdateAll 对所有是 git 仓库的来源依次执行 git pull。
func (h *ReposHandler) UpdateAll(c *gin.Context) {
	sources := h.cfg.ResolvedSources()
	type result struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	out := make([]result, 0, len(sources))
	for _, source := range sources {
		if !gitutil.IsRepo(source.Path) {
			out = append(out, result{Name: source.Name, Path: source.Path, OK: false, Message: "not a git repo"})
			continue
		}
		output, err := gitutil.Pull(source.Path, 0)
		if err != nil {
			out = append(out, result{Name: source.Name, Path: source.Path, OK: false, Message: err.Error()})
			continue
		}
		message := strings.TrimSpace(output)
		if message == "" {
			message = "Already up to date."
		}
		out = append(out, result{Name: source.Name, Path: source.Path, OK: true, Message: message})
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": out})
}

// Presets 返回内置的“热门公开 POC GitHub 仓库”列表。
func (h *ReposHandler) Presets(c *gin.Context) {
	type preset struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	out := make([]preset, 0, len(presets))
	for _, item := range presets {
		out = append(out, preset{Name: item.Name, URL: item.URL})
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": out})
}

// findByRemote 在所有已登记来源里查找 remote 等于 target 的那个；未找到返回 nil。
func (h *ReposHandler) findByRemote(target string) *config.Source {
	normalized := normalizeRemote(target)
	for _, source := range h.cfg.ResolvedSources() {
		if !gitutil.IsRepo(source.Path) {
			continue
		}
		if normalizeRemote(gitutil.Remote(source.Path)) == normalized {
			sourceCopy := source
			return &sourceCopy
		}
	}
	return nil
}

// normalizeRemote 归一化仓库地址：小写、去尾部斜杠与 .git 后缀。
func normalizeRemote(remote string) string {
	r := strings.TrimSpace(remote)
	r = strings.TrimSuffix(strings.TrimRight(r, "/"), ".git")
	return strings.ToLower(r)
}
