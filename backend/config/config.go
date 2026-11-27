package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

const (
	DefaultPort        = "7788"
	DefaultHost        = "0.0.0.0"
	DefaultDataDir     = "data"
	DefaultFrontendDir = "../frontend/dist"
	DefaultMaxInline   = 256 * 1024
)

// Source 描述一个本地知识库目录。
type Source struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
}

// AgentConfig 描述内嵌的 opencode harness 启动参数。
type AgentConfig struct {
	Enabled    bool     `json:"enabled"`
	Binary     string   `json:"binary"`
	Port       int      `json:"port"`
	WorkDir    string   `json:"workdir"`
	ConfigMode string   `json:"config_mode"`
	ConfigFile string   `json:"config_file"`
	Model      string   `json:"model"`
	Models     []string `json:"models"`
	Provider   string   `json:"provider_name"`
	BaseURL     string   `json:"base_url"`
	APIKey      string   `json:"api_key"`
	Token       string   `json:"token"`
	AutoApprove bool     `json:"auto_approve"`
	MCPEnabled  bool     `json:"mcp_enabled"`
}

// App 是落盘的配置结构。相对路径均相对于进程工作目录解析。
type App struct {
	Name              string      `json:"name"`
	ServerPort        string      `json:"server_port"`
	Host              string      `json:"host"`
	DataDir           string      `json:"data_dir"`
	FrontendDist      string      `json:"frontend_dist"`
	MaxInlineFileSize int64       `json:"max_inline_file_size"`
	Sources           []Source    `json:"sources"`
	Agent             AgentConfig `json:"agent"`
}

// Store 负责配置的读取、修改与持久化（并发安全）。
type Store struct {
	mu   sync.RWMutex
	path string
	cwd  string
	app  App
}

type appFile struct {
	Name              string       `json:"name"`
	ServerPort        string       `json:"server_port"`
	Host              string       `json:"host"`
	DataDir           string       `json:"data_dir"`
	FrontendDist      string       `json:"frontend_dist"`
	MaxInlineFileSize int64        `json:"max_inline_file_size"`
	Sources           *[]Source    `json:"sources"`
	Agent             *AgentConfig `json:"agent"`
}

// Load 读取配置文件；不存在时生成一份默认配置（含自动探测到的本地知识库目录）。
func Load() (*Store, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("get working dir: %w", err)
	}

	path := strings.TrimSpace(os.Getenv("PIER_CONFIG"))
	if path == "" {
		path = filepath.Join("config", "app.json")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}

	store := &Store{path: path, cwd: cwd, app: defaultApp(cwd)}
	created := false

	if data, readErr := os.ReadFile(path); readErr == nil {
		var file appFile
		if err := json.Unmarshal(data, &file); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
		app := defaultApp(cwd)
		if strings.TrimSpace(file.Name) != "" {
			app.Name = strings.TrimSpace(file.Name)
		}
		if strings.TrimSpace(file.ServerPort) != "" {
			app.ServerPort = strings.TrimSpace(file.ServerPort)
		}
		if strings.TrimSpace(file.Host) != "" {
			app.Host = strings.TrimSpace(file.Host)
		}
		if strings.TrimSpace(file.DataDir) != "" {
			app.DataDir = strings.TrimSpace(file.DataDir)
		}
		if strings.TrimSpace(file.FrontendDist) != "" {
			app.FrontendDist = strings.TrimSpace(file.FrontendDist)
		}
		if file.MaxInlineFileSize > 0 {
			app.MaxInlineFileSize = file.MaxInlineFileSize
		}
		if file.Sources != nil {
			app.Sources = normalizeSources(*file.Sources)
		}
		if file.Agent != nil {
			app.Agent = normalizeAgent(*file.Agent)
		}
		store.app = app
	} else if os.IsNotExist(readErr) {
		created = true
	} else {
		return nil, fmt.Errorf("read config %s: %w", path, readErr)
	}

	overrideFromEnv(&store.app)
	store.normalize()

	if created {
		if err := store.Save(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func defaultApp(cwd string) App {
	return App{
		Name:              "Pier 局域网协作台",
		ServerPort:        DefaultPort,
		Host:              DefaultHost,
		DataDir:           DefaultDataDir,
		FrontendDist:      DefaultFrontendDir,
		MaxInlineFileSize: DefaultMaxInline,
		Sources:           defaultSources(cwd),
		Agent:             defaultAgent(),
	}
}

func defaultAgent() AgentConfig {
	return AgentConfig{
		Enabled:    true,
		Port:       4599,
		WorkDir:    filepath.Join(DefaultDataDir, "agent", "workspace"),
		ConfigMode:  "custom",
		ConfigFile:  filepath.Join(DefaultDataDir, "agent", "opencode.json"),
		Provider:    "pier",
		AutoApprove: true,
		MCPEnabled:  true,
	}
}

// defaultSources 只返回随包自带的 "共享文档"；PoC 仓库由启动时的引导流程克隆到数据目录下。
func defaultSources(cwd string) []Source {
	return []Source{{Name: "共享文档", Path: "knowledge", Type: "repo"}}
}

func normalizeAgent(cfg AgentConfig) AgentConfig {
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = 4599
	}
	if strings.TrimSpace(cfg.WorkDir) == "" {
		cfg.WorkDir = filepath.Join(DefaultDataDir, "agent", "workspace")
	}
	cfg.ConfigMode = "custom"
	if strings.TrimSpace(cfg.ConfigFile) == "" {
		cfg.ConfigFile = filepath.Join(DefaultDataDir, "agent", "opencode.json")
	}
	if strings.TrimSpace(cfg.Provider) == "" {
		cfg.Provider = "pier"
	}
	cfg.Binary = strings.TrimSpace(cfg.Binary)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.Models = normalizeModels(cfg.Models)
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.Token = strings.TrimSpace(cfg.Token)
	return cfg
}

func normalizeModels(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item)
		if id == "" || len(id) > 200 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) >= 200 {
			break
		}
	}
	return out
}

func (s *Store) normalize() {
	if strings.TrimSpace(s.app.Name) == "" {
		s.app.Name = "Pier 局域网协作台"
	}
	if strings.TrimSpace(s.app.ServerPort) == "" {
		s.app.ServerPort = DefaultPort
	}
	if strings.TrimSpace(s.app.Host) == "" {
		s.app.Host = DefaultHost
	}
	if strings.TrimSpace(s.app.DataDir) == "" {
		s.app.DataDir = DefaultDataDir
	}
	if s.app.MaxInlineFileSize <= 0 {
		s.app.MaxInlineFileSize = DefaultMaxInline
	}
	s.app.Sources = normalizeSources(s.app.Sources)
	s.app.Agent = normalizeAgent(s.app.Agent)
}

func normalizeSources(items []Source) []Source {
	out := make([]Source, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item.Name = strings.TrimSpace(item.Name)
		item.Path = strings.TrimSpace(item.Path)
		item.Type = strings.TrimSpace(item.Type)
		if item.Path == "" {
			continue
		}
		if item.Type == "" {
			item.Type = "repo"
		}
		if item.Name == "" {
			item.Name = filepath.Base(item.Path)
		}
		key := strings.ToLower(filepath.Clean(item.Path))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	return out
}

func overrideFromEnv(app *App) {
	if value := strings.TrimSpace(os.Getenv("PIER_PORT")); value != "" {
		app.ServerPort = value
	}
	if value := strings.TrimSpace(os.Getenv("PIER_HOST")); value != "" {
		app.Host = value
	}
	if value := strings.TrimSpace(os.Getenv("PIER_DATA_DIR")); value != "" {
		app.DataDir = value
	}
	if value := strings.TrimSpace(os.Getenv("PIER_FRONTEND_DIST")); value != "" {
		app.FrontendDist = value
	}
	if raw := strings.TrimSpace(os.Getenv("PIER_SOURCE_DIRS")); raw != "" {
		items := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' })
		sources := make([]Source, 0, len(items))
		for _, item := range items {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			sources = append(sources, Source{Name: filepath.Base(item), Path: item, Type: "repo"})
		}
		if len(sources) > 0 {
			app.Sources = sources
		}
	}
}

// Get 返回当前配置快照。
func (s *Store) Get() App {
	s.mu.RLock()
	defer s.mu.RUnlock()
	app := s.app
	app.Sources = append([]Source(nil), s.app.Sources...)
	return app
}

// Path 返回配置文件路径。
func (s *Store) Path() string {
	return s.path
}

// ResolvePath 将配置里的相对路径转换为绝对路径。
func (s *Store) ResolvePath(p string) string {
	if strings.TrimSpace(p) == "" {
		return s.cwd
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(s.cwd, p))
}

// ResolvedSources 返回解析为绝对路径后的来源列表，供索引器使用。
func (s *Store) ResolvedSources() []Source {
	app := s.Get()
	out := make([]Source, 0, len(app.Sources))
	for _, item := range app.Sources {
		out = append(out, Source{Name: item.Name, Path: s.ResolvePath(item.Path), Type: item.Type})
	}
	return out
}

// SetSources 校验并持久化新的来源列表。
func (s *Store) SetSources(items []Source) error {
	if len(items) == 0 {
		return fmt.Errorf("至少保留一个知识库目录")
	}
	next := normalizeSources(items)

	missing := make([]string, 0, len(next))
	for i := range next {
		full := s.ResolvePath(next[i].Path)
		info, err := os.Stat(full)
		if err != nil || !info.IsDir() {
			missing = append(missing, next[i].Path)
			continue
		}
		next[i].Path = full
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("目录不存在或不可读: %s", strings.Join(missing, "、"))
	}

	s.mu.Lock()
	s.app.Sources = next
	s.mu.Unlock()
	return s.Save()
}

// SetAgent 更新内嵌 agent 配置并持久化。
func (s *Store) SetAgent(cfg AgentConfig) error {
	s.mu.Lock()
	s.app.Agent = normalizeAgent(cfg)
	s.mu.Unlock()
	return s.Save()
}

// Save 将当前配置写回磁盘（先写临时文件再替换）。
func (s *Store) Save() error {
	s.mu.RLock()
	data, err := json.MarshalIndent(s.app, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}
