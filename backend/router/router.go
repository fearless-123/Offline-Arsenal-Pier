package router

import (
	"github.com/gin-gonic/gin"

	"pier/handler"
)

// InitRouter 注册 Pier 的全部 HTTP 路由。
func InitRouter(engine *gin.Engine, entry *handler.EntryHandler, note *handler.NoteHandler, system *handler.SystemHandler, agentHandler *handler.AgentHandler, repos *handler.ReposHandler, asset *handler.AssetHandler, files *handler.FileHandler) {
	api := engine.Group("/api/v1")
	{
		// 知识库检索
		api.GET("/entries", entry.SearchEntries)
		api.GET("/entries/:id", entry.GetEntry)
		api.GET("/entries/:id/assets", entry.GetAsset)
		api.GET("/sources", entry.ListSources)
		api.GET("/tags", entry.ListTags)
		api.GET("/stats", entry.GetStats)
		api.GET("/index/status", entry.GetStatus)
		api.POST("/index/rebuild", system.Reindex)

		// 知识库 POC 仓库一键更新/添加
		api.GET("/repos", repos.List)
		api.POST("/repos/add", repos.Add)
		api.POST("/repos/update", repos.Update)
		api.POST("/repos/update-all", repos.UpdateAll)
		api.GET("/repos/presets", repos.Presets)

		// 共享笔记
		api.GET("/notes", note.List)
		api.POST("/notes", note.Create)
		api.GET("/notes/:id", note.Get)
		api.PUT("/notes/:id", note.Update)
		api.DELETE("/notes/:id", note.Delete)
		api.GET("/notes/:id/export", note.Export)

		// 笔记图片上传与读取
		api.POST("/assets/upload", asset.Upload)
		api.GET("/assets/:name", asset.Get)

		// 局域网文件交换
		api.POST("/files/upload", files.Upload)
		api.GET("/files", files.List)
		api.GET("/files/:name", files.Download)
		api.DELETE("/files/:name", files.Delete)

		// 运行信息与知识库目录
		api.GET("/system/info", system.Info)
		api.GET("/system/sources", system.Sources)
		api.PUT("/system/sources", system.UpdateSources)
		api.POST("/system/reindex", system.Reindex)
		api.GET("/system/check-dir", system.CheckDir)

		// 内嵌 opencode harness 管理
		api.GET("/agent/status", agentHandler.Status)
		api.GET("/agent/config", agentHandler.GetConfig)
		api.POST("/agent/config", agentHandler.UpdateConfig)
		api.POST("/agent/models", agentHandler.FetchModels)
		api.POST("/agent/test-model", agentHandler.TestModel)
		api.POST("/agent/restart", agentHandler.Restart)
	}

	// 完整 opencode HTTP API（/opencode/doc、/opencode/api/*、/opencode/event 等）
	engine.Any("/opencode", agentHandler.Proxy)
	engine.Any("/opencode/*path", agentHandler.Proxy)
}
