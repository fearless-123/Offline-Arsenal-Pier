package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"pier/agent"
	"pier/config"
)

// AgentHandler 暴露内嵌 opencode 的状态、配置与反向代理入口。
type AgentHandler struct {
	mgr *agent.Manager
	cfg *config.Store
}

func NewAgentHandler(mgr *agent.Manager, cfg *config.Store) *AgentHandler {
	return &AgentHandler{mgr: mgr, cfg: cfg}
}

// Status 返回 opencode 进程状态。
func (h *AgentHandler) Status(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": h.mgr.Status()})
}

// GetConfig 返回 agent 配置（密钥只返回是否已设置）。
func (h *AgentHandler) GetConfig(c *gin.Context) {
	cfg := h.cfg.Get().Agent
	dataDir := h.cfg.ResolvePath(h.cfg.Get().DataDir)
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"enabled":     cfg.Enabled,
			"binary":      cfg.Binary,
			"port":        cfg.Port,
			"workdir":     cfg.WorkDir,
			"config_mode": cfg.ConfigMode,
			"config_file": cfg.ConfigFile,
			"model":       cfg.Model,
			"models":      cfg.Models,
			"provider":    cfg.Provider,
			"base_url":    cfg.BaseURL,
			"api_key_set": cfg.APIKey != "",
			"token_set":   cfg.Token != "",
			"auto_approve": cfg.AutoApprove,
			"mcp_enabled":  cfg.MCPEnabled,
			"data_dir":    dataDir,
			"status":      h.mgr.Status(),
		},
	})
}

// UpdateConfig 更新 agent 配置并重启内嵌 opencode。
func (h *AgentHandler) UpdateConfig(c *gin.Context) {
	var input struct {
		Enabled     *bool    `json:"enabled"`
		Binary      *string  `json:"binary"`
		Port        *int     `json:"port"`
		WorkDir     *string  `json:"workdir"`
		ConfigMode   *string  `json:"config_mode"`
		Model        *string  `json:"model"`
		Models       []string `json:"models"`
		Provider     *string  `json:"provider"`
		ProviderName *string  `json:"provider_name"`
		BaseURL     *string  `json:"base_url"`
		APIKey      *string  `json:"api_key"`
		ClearAPIKey  bool     `json:"clear_api_key"`
		Token        *string  `json:"token"`
		ClearToken   bool     `json:"clear_token"`
		AutoApprove  *bool    `json:"auto_approve"`
		MCPEnabled   *bool    `json:"mcp_enabled"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid payload"})
		return
	}

	cfg := h.cfg.Get().Agent
	if input.Enabled != nil {
		cfg.Enabled = *input.Enabled
	}
	if input.Binary != nil {
		cfg.Binary = strings.TrimSpace(*input.Binary)
	}
	if input.Port != nil {
		cfg.Port = *input.Port
	}
	if input.WorkDir != nil {
		cfg.WorkDir = strings.TrimSpace(*input.WorkDir)
	}
	if input.ConfigMode != nil {
		cfg.ConfigMode = strings.TrimSpace(*input.ConfigMode)
	}
	if input.Model != nil {
		cfg.Model = strings.TrimSpace(*input.Model)
	}
	if input.Models != nil {
		cfg.Models = input.Models
	}
	if input.ProviderName != nil {
		cfg.Provider = strings.TrimSpace(*input.ProviderName)
	} else if input.Provider != nil {
		cfg.Provider = strings.TrimSpace(*input.Provider)
	}
	if cfg.Provider != "" && strings.HasPrefix(cfg.Model, cfg.Provider+"/") {
		cfg.Model = strings.TrimPrefix(cfg.Model, cfg.Provider+"/")
	}
	if input.BaseURL != nil {
		cfg.BaseURL = strings.TrimSpace(*input.BaseURL)
	}
	if input.APIKey != nil && strings.TrimSpace(*input.APIKey) != "" {
		cfg.APIKey = strings.TrimSpace(*input.APIKey)
	}
	if input.ClearAPIKey {
		cfg.APIKey = ""
	}
	if input.Token != nil {
		cfg.Token = strings.TrimSpace(*input.Token)
	}
	if input.ClearToken {
		cfg.Token = ""
	}
	if input.AutoApprove != nil {
		cfg.AutoApprove = *input.AutoApprove
	}
	if input.MCPEnabled != nil {
		cfg.MCPEnabled = *input.MCPEnabled
	}

	if cfg.ConfigMode == "custom" {
		if cfg.BaseURL == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "托管模式必须填写 baseURL"})
			return
		}
		if len(cfg.Models) == 0 && strings.TrimSpace(cfg.Model) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "请先点击「获取模型」或填写模型名"})
			return
		}
	}

	if err := h.cfg.SetAgent(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	h.mgr.ApplyConfig(cfg)
	if cfg.Enabled {
		go func() { _ = h.mgr.Restart() }()
	} else {
		h.mgr.Stop()
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "配置已保存，正在重启内嵌 opencode", "data": h.mgr.Status()})
}

// Restart 重启内嵌 opencode。
func (h *AgentHandler) Restart(c *gin.Context) {
	cfg := h.cfg.Get().Agent
	h.mgr.ApplyConfig(cfg)
	go func() { _ = h.mgr.Restart() }()
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "已触发重启", "data": h.mgr.Status()})
}

// FetchModels 从 OpenAI 兼容服务拉取模型列表（对应「获取模型」按钮）。
func (h *AgentHandler) FetchModels(c *gin.Context) {
	var input struct {
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
	}
	_ = c.ShouldBindJSON(&input)

	cfg := h.cfg.Get().Agent
	baseURL := strings.TrimSpace(input.BaseURL)
	if baseURL == "" {
		baseURL = cfg.BaseURL
	}
	if baseURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "请先填写 baseURL"})
		return
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if apiKey == "" {
		apiKey = cfg.APIKey
	}

	result, err := agent.FetchModels(baseURL, apiKey)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"models":     result.Models,
			"count":      len(result.Models),
			"url":        result.URL,
			"latency_ms": result.LatencyMS,
		},
	})
}

// TestModel 对模型做一次最小对话请求，验证模型名与 Key 是否真的可用。
func (h *AgentHandler) TestModel(c *gin.Context) {
	var input struct {
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
		Model   string `json:"model"`
	}
	_ = c.ShouldBindJSON(&input)

	cfg := h.cfg.Get().Agent
	baseURL := strings.TrimSpace(input.BaseURL)
	if baseURL == "" {
		baseURL = cfg.BaseURL
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if apiKey == "" {
		apiKey = cfg.APIKey
	}
	model := strings.TrimSpace(input.Model)
	if model == "" {
		model = cfg.Model
	}

	result, err := agent.TestModel(baseURL, apiKey, model)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}

// Proxy 把 /agent/* 转发到内嵌 opencode 的完整 HTTP API。
func (h *AgentHandler) Proxy(c *gin.Context) {
	h.mgr.ServeProxy(c.Writer, c.Request)
}
