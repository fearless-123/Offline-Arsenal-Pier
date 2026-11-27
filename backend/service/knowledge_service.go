package service

import (
	"errors"
	"sync"
	"time"

	"pier/config"
	"pier/indexer"
	"pier/ingest"
	"pier/model"
	"pier/parser"
	"pier/repository"
)

// IndexStatus 描述知识库索引状态。
type IndexStatus struct {
	State        string `json:"state"`
	Message      string `json:"message"`
	StartedAt    string `json:"started_at"`
	FinishedAt   string `json:"finished_at"`
	ElapsedMS    int64  `json:"elapsed_ms"`
	Entries      int    `json:"entries"`
	SourceCount  int    `json:"source_count"`
	FilesScanned int    `json:"files_scanned"`
}

// KnowledgeService 管理知识库快照，支持后台重建（HTTP 服务无需等待索引完成）。
type KnowledgeService struct {
	mu     sync.RWMutex
	cfg    *config.Store
	repo   *repository.MemoryRepository
	index  *indexer.MemoryIndex
	stats  model.Stats
	status IndexStatus
	busy   bool
}

// New 创建知识库服务。
func New(cfg *config.Store) *KnowledgeService {
	return &KnowledgeService{
		cfg:    cfg,
		status: IndexStatus{State: "idle", Message: "等待首次索引"},
	}
}

// Start 在后台执行首次索引。
func (s *KnowledgeService) Start() {
	_ = s.Rebuild()
}

// Rebuild 触发一次后台重建；已有任务在跑时返回错误。
func (s *KnowledgeService) Rebuild() error {
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		return errors.New("索引正在构建中，请稍候")
	}
	s.busy = true
	s.mu.Unlock()
	go s.build()
	return nil
}

func (s *KnowledgeService) build() {
	started := time.Now()
	s.mu.Lock()
	s.status = IndexStatus{
		State:     "indexing",
		Message:   "正在扫描本地知识库目录...",
		StartedAt: started.Format(time.RFC3339),
	}
	s.mu.Unlock()

	app := s.cfg.Get()
	app.Sources = s.cfg.ResolvedSources()

	registry := parser.NewRegistry()
	result, err := ingest.LoadSources(app, registry)
	if err != nil {
		s.mu.Lock()
		s.busy = false
		s.status.State = "error"
		s.status.Message = "索引失败: " + err.Error()
		s.status.FinishedAt = time.Now().Format(time.RFC3339)
		s.status.ElapsedMS = time.Since(started).Milliseconds()
		s.mu.Unlock()
		return
	}

	repo := repository.NewMemoryRepository(result.Entries, result.Sources, result.Stats, registry.Names())
	idx := indexer.New(result.Entries)
	stats := repo.GetStats()

	s.mu.Lock()
	s.repo = repo
	s.index = idx
	s.stats = stats
	s.busy = false
	s.status = IndexStatus{
		State:        "ready",
		Message:      "索引就绪",
		StartedAt:    started.Format(time.RFC3339),
		FinishedAt:   time.Now().Format(time.RFC3339),
		ElapsedMS:    time.Since(started).Milliseconds(),
		Entries:      stats.TotalEntries,
		SourceCount:  stats.SourceCount,
		FilesScanned: stats.Import.FilesScanned,
	}
	s.mu.Unlock()
}

// Status 返回索引状态。
func (s *KnowledgeService) Status() IndexStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

// Ready 表示索引是否可用。
func (s *KnowledgeService) Ready() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.index != nil
}

// SearchEntries 检索知识库条目。
func (s *KnowledgeService) SearchEntries(query model.SearchQuery) model.SearchResult {
	s.mu.RLock()
	index := s.index
	s.mu.RUnlock()
	if index == nil {
		if query.Page < 1 {
			query.Page = 1
		}
		if query.PageSize < 1 {
			query.PageSize = 12
		}
		return model.SearchResult{List: []model.EntrySummary{}, Total: 0, Page: query.Page, PageSize: query.PageSize}
	}
	return index.Search(query)
}

// GetEntry 读取条目详情。
func (s *KnowledgeService) GetEntry(id string) (model.Entry, error) {
	s.mu.RLock()
	repo := s.repo
	s.mu.RUnlock()
	if repo == nil {
		return model.Entry{}, errors.New("entry not found")
	}
	return repo.GetEntry(id)
}

// GetAsset 读取条目引用文件。
func (s *KnowledgeService) GetAsset(id, path string) (model.EntryFile, error) {
	s.mu.RLock()
	repo := s.repo
	s.mu.RUnlock()
	if repo == nil {
		return model.EntryFile{}, errors.New("asset not found")
	}
	return repo.GetAsset(id, path)
}

// GetSources 返回来源信息；索引未完成时回退到配置的目录列表。
func (s *KnowledgeService) GetSources() []model.SourceInfo {
	s.mu.RLock()
	repo := s.repo
	s.mu.RUnlock()
	if repo != nil {
		return repo.ListSources()
	}
	return s.configSources()
}

// GetTags 返回标签统计。
func (s *KnowledgeService) GetTags() []model.TagInfo {
	s.mu.RLock()
	index := s.index
	s.mu.RUnlock()
	if index == nil {
		return []model.TagInfo{}
	}
	return index.Tags()
}

// GetStats 返回统计信息；索引未完成时回退到配置的来源列表。
func (s *KnowledgeService) GetStats() model.Stats {
	s.mu.RLock()
	repo := s.repo
	stats := s.stats
	s.mu.RUnlock()
	if repo == nil {
		return model.Stats{Sources: s.configSources()}
	}
	return stats
}

func (s *KnowledgeService) configSources() []model.SourceInfo {
	resolved := s.cfg.ResolvedSources()
	infos := make([]model.SourceInfo, 0, len(resolved))
	for _, source := range resolved {
		infos = append(infos, model.SourceInfo{
			Name:         source.Name,
			Type:         source.Type,
			Path:         source.Path,
			LastIngested: "",
		})
	}
	return infos
}
