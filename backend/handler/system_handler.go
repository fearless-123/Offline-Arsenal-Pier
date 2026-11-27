package handler

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"pier/agent"
	"pier/config"
	"pier/model"
	"pier/netutil"
	"pier/service"
	"pier/store"
)

// SystemHandler 提供运行信息、知识库目录管理与索引控制。
type SystemHandler struct {
	cfg     *config.Store
	kn      *service.KnowledgeService
	notes   *store.NoteStore
	mgr     *agent.Manager
	started time.Time
	version string
}

func NewSystemHandler(cfg *config.Store, kn *service.KnowledgeService, notes *store.NoteStore, mgr *agent.Manager, version string) *SystemHandler {
	return &SystemHandler{
		cfg:     cfg,
		kn:      kn,
		notes:   notes,
		mgr:     mgr,
		started: time.Now(),
		version: version,
	}
}

// Info 汇总服务、局域网地址、数据目录与各子系统状态。
func (h *SystemHandler) Info(c *gin.Context) {
	app := h.cfg.Get()
	dataDir := h.cfg.ResolvePath(app.DataDir)
	hostname, _ := os.Hostname()
	addresses := netutil.Addresses(app.ServerPort)

	sources := h.sourceList()
	stats := h.kn.GetStats()

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"app": gin.H{
				"name":       app.Name,
				"version":    h.version,
				"hostname":   hostname,
				"port":       app.ServerPort,
				"host":       app.Host,
				"started_at": h.started.Format(time.RFC3339),
				"uptime_sec": int64(time.Since(h.started).Seconds()),
				"config":     h.cfg.Path(),
			},
			"lan": gin.H{
				"primary": netutil.PrimaryURL(app.ServerPort),
				"urls":    addresses,
			},
			"data": gin.H{
				"dir":       dataDir,
				"notes_dir": h.notes.Dir(),
				"notes":     h.notes.Count(),
			},
			"knowledge": gin.H{
				"status":         h.kn.Status(),
				"total_entries":  stats.TotalEntries,
				"source_count":   stats.SourceCount,
				"parser_count":   stats.ParserCount,
				"file_types":     stats.FileTypes,
				"last_ingested":  stats.LastIngested,
				"import_summary": stats.Import,
			},
			"agent":   h.mgr.Status(),
			"sources": sources,
		},
	})
}

// Sources 返回已配置的知识库目录及其索引统计。
func (h *SystemHandler) Sources(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": h.sourceList()})
}

// UpdateSources 保存知识库目录并触发重建。
func (h *SystemHandler) UpdateSources(c *gin.Context) {
	var input struct {
		Sources []config.Source `json:"sources"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid payload"})
		return
	}
	if err := h.cfg.SetSources(input.Sources); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}
	if err := h.kn.Rebuild(); err != nil {
		c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "目录已保存，正在重建索引"})
}

// Reindex 手动重建知识库索引。
func (h *SystemHandler) Reindex(c *gin.Context) {
	if err := h.kn.Rebuild(); err != nil {
		c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "已开始重建索引"})
}

// CheckDir 校验一个候选知识库目录。
func (h *SystemHandler) CheckDir(c *gin.Context) {
	raw := strings.TrimSpace(c.Query("path"))
	if raw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "缺少 path 参数"})
		return
	}
	absolute := h.cfg.ResolvePath(raw)
	info, err := os.Stat(absolute)
	if err != nil || !info.IsDir() {
		c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"path": absolute, "exists": false}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"path": absolute, "exists": true}})
}

func (h *SystemHandler) sourceList() []gin.H {
	configured := h.cfg.ResolvedSources()
	indexed := make(map[string]model.SourceInfo)
	for _, info := range h.kn.GetSources() {
		indexed[info.Path] = info
	}

	out := make([]gin.H, 0, len(configured))
	for _, source := range configured {
		info := indexed[source.Path]
		exists := false
		if stat, err := os.Stat(source.Path); err == nil && stat.IsDir() {
			exists = true
		}
		out = append(out, gin.H{
			"name":          source.Name,
			"path":          source.Path,
			"type":          source.Type,
			"exists":        exists,
			"entries":       info.Entries,
			"files_scanned": info.FilesScanned,
			"parse_failed":  info.ParseFailed,
		})
	}
	return out
}
