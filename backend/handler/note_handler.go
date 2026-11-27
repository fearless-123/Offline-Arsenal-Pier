package handler

import (
	"errors"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"pier/model"
	"pier/store"
)

// NoteHandler 提供 Markdown 笔记的增删改查。
type NoteHandler struct {
	notes *store.NoteStore
}

func NewNoteHandler(notes *store.NoteStore) *NoteHandler {
	return &NoteHandler{notes: notes}
}

// List 返回笔记列表，支持关键词/标签过滤，并附带标签统计。
func (h *NoteHandler) List(c *gin.Context) {
	items, err := h.notes.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}

	tagCounts := make(map[string]int)
	for _, item := range items {
		for _, tag := range item.Tags {
			tagCounts[tag]++
		}
	}
	tags := make([]model.TagInfo, 0, len(tagCounts))
	for name, count := range tagCounts {
		tags = append(tags, model.TagInfo{Name: name, Count: count})
	}
	sort.SliceStable(tags, func(i, j int) bool {
		if tags[i].Count == tags[j].Count {
			return tags[i].Name < tags[j].Name
		}
		return tags[i].Count > tags[j].Count
	})

	keyword := strings.ToLower(strings.TrimSpace(c.Query("keyword")))
	tag := strings.ToLower(strings.TrimSpace(c.Query("tag")))
	if keyword != "" || tag != "" {
		filtered := make([]model.NoteSummary, 0, len(items))
		for _, item := range items {
			if tag != "" && !containsFold(item.Tags, tag) {
				continue
			}
			if keyword != "" && !matchNote(item, keyword) {
				continue
			}
			filtered = append(filtered, item)
		}
		items = filtered
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"list": items, "total": len(items), "tags": tags}})
}

// Get 返回单条笔记全文。
func (h *NoteHandler) Get(c *gin.Context) {
	note, err := h.notes.Get(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "note not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": note})
}

// Create 新建笔记。
func (h *NoteHandler) Create(c *gin.Context) {
	var input model.NoteInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid payload"})
		return
	}
	note, err := h.notes.Create(input, c.GetHeader("X-Pier-Nick"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": note})
}

// Update 更新笔记。
func (h *NoteHandler) Update(c *gin.Context) {
	var input model.NoteInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid payload"})
		return
	}
	note, err := h.notes.Update(c.Param("id"), input, c.GetHeader("X-Pier-Nick"))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"code": status, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": note})
}

// Delete 删除笔记。
func (h *NoteHandler) Delete(c *gin.Context) {
	if err := h.notes.Delete(c.Param("id")); err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "not found") || errors.Is(err, os.ErrNotExist) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"code": status, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"deleted": c.Param("id")}})
}

// Export 以附件形式导出 Markdown 原文。
func (h *NoteHandler) Export(c *gin.Context) {
	note, err := h.notes.Get(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "note not found"})
		return
	}
	name := safeFileName(note.Title)
	c.Header("Content-Type", "text/markdown; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=\""+name+".md\"")
	c.String(http.StatusOK, buildMarkdownDocument(note))
}

func matchNote(item model.NoteSummary, keyword string) bool {
	if strings.Contains(strings.ToLower(item.Title), keyword) {
		return true
	}
	if strings.Contains(strings.ToLower(item.Excerpt), keyword) {
		return true
	}
	if strings.Contains(strings.ToLower(item.Author), keyword) {
		return true
	}
	return containsFold(item.Tags, keyword)
}

func containsFold(items []string, keyword string) bool {
	for _, item := range items {
		if strings.Contains(strings.ToLower(item), keyword) {
			return true
		}
	}
	return false
}

func safeFileName(title string) string {
	replacer := strings.NewReplacer("\\", "-", "/", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	name := strings.TrimSpace(replacer.Replace(title))
	if name == "" {
		name = "note"
	}
	runes := []rune(name)
	if len(runes) > 60 {
		name = string(runes[:60])
	}
	return name
}

func buildMarkdownDocument(note model.Note) string {
	var builder strings.Builder
	builder.WriteString("# " + note.Title + "\n\n")
	if note.Author != "" {
		builder.WriteString("> 作者: " + note.Author + "  \n")
	}
	if len(note.Tags) > 0 {
		builder.WriteString("> 标签: " + strings.Join(note.Tags, " / ") + "  \n")
	}
	builder.WriteString("> 更新时间: " + note.UpdatedAt + "\n\n---\n\n")
	builder.WriteString(note.Content)
	if !strings.HasSuffix(note.Content, "\n") {
		builder.WriteString("\n")
	}
	return builder.String()
}
