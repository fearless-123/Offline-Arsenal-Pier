package handler

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// AssetHandler 负责笔记/知识库图片的保存与读取。
type AssetHandler struct {
	uploadDir string
}

func NewAssetHandler(uploadDir string) *AssetHandler {
	return &AssetHandler{uploadDir: uploadDir}
}

var allowedImageExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
}

// Upload 保存上传的图片，返回可访问的相对 URL。
func (h *AssetHandler) Upload(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "缺少 file 字段"})
		return
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedImageExt[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "仅支持 png/jpg/jpeg/gif/webp"})
		return
	}
	if file.Size > 10*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "图片过大（≤10MB）"})
		return
	}
	if err := os.MkdirAll(h.uploadDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	name := fmt.Sprintf("%d%s", time.Now().UnixNano(), ext)
	if err := c.SaveUploadedFile(file, filepath.Join(h.uploadDir, name)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"url": "/api/v1/assets/" + name, "name": name}})
}

// Get 读取已上传的图片。
func (h *AssetHandler) Get(c *gin.Context) {
	name := filepath.Base(c.Param("name"))
	path := filepath.Join(h.uploadDir, name)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "asset not found"})
		return
	}
	c.File(path)
}
