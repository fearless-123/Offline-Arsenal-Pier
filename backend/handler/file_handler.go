package handler

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// FileHandler 提供局域网文件交换：上传/列出/下载/删除任意后缀文件。
type FileHandler struct {
	filesDir string
}

func NewFileHandler(filesDir string) *FileHandler {
	return &FileHandler{filesDir: filesDir}
}

// safeName 只取文件名（去掉任何路径），并拒绝危险名，防止目录遍历。
func (h *FileHandler) safeName(raw string) (string, bool) {
	name := filepath.Base(strings.TrimSpace(raw))
	if name == "" || name == "." || name == ".." {
		return "", false
	}
	return name, true
}

// within 校验目标文件确实落在 filesDir 目录内。
func (h *FileHandler) within(full string) bool {
	dir := filepath.Clean(h.filesDir) + string(filepath.Separator)
	return strings.HasPrefix(filepath.Clean(full)+string(filepath.Separator), dir)
}

// Upload 保存上传的文件（任意类型，不检查内容）。
func (h *FileHandler) Upload(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "缺少 file 字段"})
		return
	}
	name, ok := h.safeName(file.Filename)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "非法文件名"})
		return
	}
	if err := os.MkdirAll(h.filesDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	dst := filepath.Join(h.filesDir, name)
	if !h.within(dst) {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "非法文件名"})
		return
	}
	if err := c.SaveUploadedFile(file, dst); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	info, _ := os.Stat(dst)
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{
		"name": name, "size": info.Size(), "uploaded_at": info.ModTime().Format("2006-01-02 15:04:05"),
	}})
}

// List 列出已上传的文件（按时间倒序）。
func (h *FileHandler) List(c *gin.Context) {
	_ = os.MkdirAll(h.filesDir, 0o755)
	entries, _ := os.ReadDir(h.filesDir)
	out := make([]gin.H, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, gin.H{
			"name":        e.Name(),
			"size":        info.Size(),
			"uploaded_at": info.ModTime().Format("2006-01-02 15:04:05"),
			"url":         "/api/v1/files/" + url.PathEscape(e.Name()),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["uploaded_at"].(string) > out[j]["uploaded_at"].(string)
	})
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": out})
}

// Download 下载文件（防遍历）；带 ?inline=1 时以内联方式返回，供 Web 预览。
func (h *FileHandler) Download(c *gin.Context) {
	name, ok := h.safeName(c.Param("name"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "文件不存在"})
		return
	}
	full := filepath.Join(h.filesDir, name)
	if !h.within(full) {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "文件不存在"})
		return
	}
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "文件不存在"})
		return
	}
	if c.Query("inline") == "1" {
		c.File(full)
		return
	}
	c.FileAttachment(full, name)
}

// Delete 删除文件（防遍历）。
func (h *FileHandler) Delete(c *gin.Context) {
	name, ok := h.safeName(c.Param("name"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "文件不存在"})
		return
	}
	full := filepath.Join(h.filesDir, name)
	if !h.within(full) {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "文件不存在"})
		return
	}
	if err := os.Remove(full); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "已删除"})
}
