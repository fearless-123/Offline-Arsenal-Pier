// Package mcp 暴露一个极简的 MCP（Model Context Protocol）服务，
// 让内嵌 opencode 能以工具形式检索 Pier 的本地知识库与共享笔记。
package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"pier/model"
	"pier/service"
	"pier/store"
)

// Handler 是 MCP 服务处理器（streamable HTTP / JSON-RPC 2.0）。
type Handler struct {
	knowledge *service.KnowledgeService
	notes     *store.NoteStore
}

func NewHandler(knowledge *service.KnowledgeService, notes *store.NoteStore) *Handler {
	return &Handler{knowledge: knowledge, notes: notes}
}

// Register 挂载 MCP 路由。
func (h *Handler) Register(engine *gin.Engine) {
	engine.POST("/mcp", h.handle)
	engine.GET("/mcp", func(c *gin.Context) {
		c.Data(http.StatusMethodNotAllowed, "text/plain; charset=utf-8", []byte("MCP endpoint (POST only)"))
	})
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type toolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

func (h *Handler) handle(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 4*1024*1024))
	if err != nil {
		c.Data(http.StatusBadRequest, "application/json", []byte(`{"error":"read body"}`))
		return
	}
	var request rpcRequest
	if err := json.Unmarshal(body, &request); err != nil {
		c.Data(http.StatusBadRequest, "application/json", []byte(`{"error":"invalid json"}`))
		return
	}

	// 通知类型（无 id）直接 202 返回
	if len(request.ID) == 0 || string(request.ID) == "null" {
		c.Status(http.StatusAccepted)
		return
	}

	result, isError := h.dispatch(request.Method, request.Params)
	payload := map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(request.ID)}
	if isError {
		payload["error"] = map[string]any{"code": -32601, "message": result}
	} else {
		payload["result"] = result
	}
	c.JSON(http.StatusOK, payload)
}

func (h *Handler) dispatch(method string, params json.RawMessage) (any, bool) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "pier-kb", "version": "1.0.0"},
		}, false
	case "notifications/initialized":
		return nil, false
	case "ping":
		return map[string]any{}, false
	case "tools/list":
		return map[string]any{"tools": h.toolList()}, false
	case "tools/call":
		return h.callTool(params)
	default:
		return fmt.Sprintf("method not found: %s", method), true
	}
}

func (h *Handler) toolList() []toolDef {
	return []toolDef{
		{
			Name:        "search_knowledge",
			Description: "在本地漏洞知识库中检索条目（按关键词/CVE/产品），返回标题、CVE、摘要、来源与 id。",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"关键词或 CVE"},"limit":{"type":"integer","description":"返回条数，默认 5"}},"required":["query"]}`),
		},
		{
			Name:        "get_knowledge_entry",
			Description: "读取本地知识库某条目的详情（描述、正文、PoC 等）。",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string","description":"条目 id"}},"required":["id"]}`),
		},
		{
			Name:        "search_notes",
			Description: "在局域网共享笔记中检索（标题/正文/标签），返回标题、摘要、作者、id。",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"关键词"},"limit":{"type":"integer","description":"返回条数，默认 5"}},"required":["query"]}`),
		},
	}
}

func (h *Handler) callTool(params json.RawMessage) (any, bool) {
	var input struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &input); err != nil {
		return "invalid params", true
	}

	var args map[string]any
	_ = json.Unmarshal(input.Arguments, &args)

	text, errText := h.execTool(input.Name, args)
	result := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}
	if errText != "" {
		result["isError"] = true
		result["content"] = []map[string]any{{"type": "text", "text": errText}}
	}
	return result, false
}

func (h *Handler) execTool(name string, args map[string]any) (string, string) {
	query := str(args["query"])
	limit := 5
	if raw, ok := args["limit"].(float64); ok && raw > 0 && raw <= 20 {
		limit = int(raw)
	}
	if name == "search_knowledge" {
		if query == "" {
			return "", "缺少 query 参数"
		}
		return h.searchKnowledge(query, limit), ""
	}
	if name == "get_knowledge_entry" {
		id := str(args["id"])
		if id == "" {
			return "", "缺少 id 参数"
		}
		entry, err := h.knowledge.GetEntry(id)
		if err != nil {
			return "", fmt.Sprintf("条目不存在：%s", id)
		}
		data, _ := json.MarshalIndent(map[string]any{
			"id": entry.ID, "title": entry.Title, "cve": entry.CVE,
			"description": entry.Description, "content": entry.Content, "poc": entry.POC,
			"tags": entry.Tags, "source": entry.SourceName,
		}, "", "  ")
		return string(data), ""
	}
	if name == "search_notes" {
		if query == "" {
			return "", "缺少 query 参数"
		}
		return h.searchNotes(query, limit), ""
	}
	return "", fmt.Sprintf("未知工具：%s", name)
}

func (h *Handler) searchKnowledge(query string, limit int) string {
	result := h.knowledge.SearchEntries(newSearchQuery(query, limit))
	if result.Total == 0 {
		return "没有匹配的条目。"
	}
	type hit struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		CVE     string `json:"cve"`
		Summary string `json:"summary"`
		Source  string `json:"source"`
	}
	hits := make([]hit, 0, len(result.List))
	for _, item := range result.List {
		hits = append(hits, hit{ID: item.ID, Title: item.Title, CVE: item.CVE, Summary: item.Summary, Source: item.SourceName})
	}
	data, _ := json.MarshalIndent(map[string]any{"total": result.Total, "results": hits}, "", "  ")
	return string(data)
}

func (h *Handler) searchNotes(query string, limit int) string {
	items, err := h.notes.List()
	if err != nil {
		return "读取笔记失败：" + err.Error()
	}
	lower := strings.ToLower(query)
	type hit struct {
		ID      string   `json:"id"`
		Title   string   `json:"title"`
		Excerpt string   `json:"excerpt"`
		Author  string   `json:"author"`
		Tags    []string `json:"tags"`
	}
	hits := make([]hit, 0, limit)
	for _, note := range items {
		if len(hits) >= limit {
			break
		}
		if query != "" && !strings.Contains(strings.ToLower(note.Title+" "+note.Excerpt+" "+note.Author), lower) {
			continue
		}
		hits = append(hits, hit{ID: note.ID, Title: note.Title, Excerpt: note.Excerpt, Author: note.Author, Tags: note.Tags})
	}
	data, _ := json.MarshalIndent(map[string]any{"results": hits}, "", "  ")
	return string(data)
}

func newSearchQuery(keyword string, limit int) model.SearchQuery {
	return model.SearchQuery{Keyword: keyword, Page: 1, PageSize: limit}
}

func str(value any) string {
	switch node := value.(type) {
	case string:
		return strings.TrimSpace(node)
	case float64:
		return strconv.FormatFloat(node, 'f', -1, 64)
	default:
		return ""
	}
}
