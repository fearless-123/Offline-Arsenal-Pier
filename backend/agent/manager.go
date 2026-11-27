// Package agent 负责内嵌 opencode harness：定位二进制、拉起无头服务、健康检查、
// 进程生命周期管理，以及把 /agent/* 反向代理到本地 opencode 服务（含 SSE）。
package agent

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"pier/config"
	"pier/embedded"
)

const logLimit = 200

// ProxyPrefix 是内嵌 opencode 完整 HTTP API 的对外挂载前缀。
const ProxyPrefix = "/opencode"

// Status 是暴露给前端的 agent 运行状态。
type Status struct {
	State      string   `json:"state"`
	OK         bool     `json:"ok"`
	Message    string   `json:"message"`
	LastError  string   `json:"last_error"`
	Port       int      `json:"port"`
	Binary     string   `json:"binary"`
	WorkDir    string   `json:"workdir"`
	ConfigMode string   `json:"config_mode"`
	ConfigFile string   `json:"config_file"`
	Model      string   `json:"model"`
	PID        int      `json:"pid"`
	StartedAt  string   `json:"started_at"`
	UptimeSec  int64    `json:"uptime_sec"`
	Token      bool     `json:"token_enabled"`
	Logs       []string `json:"logs"`
}

// Manager 管理 opencode serve 子进程与反向代理。
type Manager struct {
	mu        sync.RWMutex
	cfg       config.AgentConfig
	dataDir   string
	cwd       string
	pierPort  string
	state     string
	message   string
	lastErr   string
	startedAt time.Time
	cmd       *exec.Cmd
	port      int
	binary    string
	logs      []string
	proxy     *httputil.ReverseProxy
	client    *http.Client
}

// New 创建一个 manager；dataDir 为 Pier 数据目录绝对路径。
func New(cfg config.AgentConfig, dataDir, cwd, serverPort string) *Manager {
	m := &Manager{
		cfg:      cfg,
		dataDir:  dataDir,
		cwd:      cwd,
		pierPort: serverPort,
		state:    "stopped",
		message:  "尚未启动",
		client:   &http.Client{Timeout: 5 * time.Second},
	}
	m.proxy = m.newProxy()
	return m
}

// ApplyConfig 更新配置（不自动重启）。
func (m *Manager) ApplyConfig(cfg config.AgentConfig) {
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()
}

// Config 返回当前 agent 配置。
func (m *Manager) Config() config.AgentConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// StartAsync 在后台启动 agent（不会阻塞 HTTP 服务）。
func (m *Manager) StartAsync() {
	go func() { _ = m.Start() }()
}

// Start 拉起 opencode serve；已在运行则直接返回。
func (m *Manager) Start() error {
	m.mu.Lock()
	if m.cmd != nil {
		m.mu.Unlock()
		return nil
	}
	cfg := m.cfg
	m.mu.Unlock()

	if !cfg.Enabled {
		m.setStatus("disabled", "已在内嵌 agent 配置中禁用", "")
		return nil
	}

	binary, err := m.resolveBinary(cfg.Binary)
	if err != nil {
		m.setStatus("missing", err.Error(), err.Error())
		return err
	}

	workdir := m.resolve(cfg.WorkDir)
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		msg := fmt.Sprintf("创建 agent 工作目录失败: %v", err)
		m.setStatus("error", msg, msg)
		return err
	}

	// 让 opencode 完全自包含：HOME/临时目录/缓存都落在 Pier 数据目录里，
	// 这样即使用户的 C:\Users\...\AppData\Local\Temp 等目录因系统限制不可写，agent 也能正常启动。
	agentHome := filepath.Join(m.dataDir, "agent-home")
	for _, sub := range []string{".config", ".local/share", ".cache", "tmp", "npm-cache"} {
		_ = os.MkdirAll(filepath.Join(agentHome, filepath.FromSlash(sub)), 0o755)
	}

	env := os.Environ()
	env = setEnv(env, "HOME", agentHome)
	env = setEnv(env, "USERPROFILE", agentHome)
	env = setEnv(env, "XDG_CONFIG_HOME", filepath.Join(agentHome, ".config"))
	env = setEnv(env, "XDG_DATA_HOME", filepath.Join(agentHome, ".local", "share"))
	env = setEnv(env, "XDG_CACHE_HOME", filepath.Join(agentHome, ".cache"))
	env = setEnv(env, "TMP", filepath.Join(agentHome, "tmp"))
	env = setEnv(env, "TEMP", filepath.Join(agentHome, "tmp"))
	env = setEnv(env, "TMPDIR", filepath.Join(agentHome, "tmp"))
	env = setEnv(env, "NPM_CONFIG_CACHE", filepath.Join(agentHome, "npm-cache"))
	env = append(env, "OPENCODE_DISABLE_TELEMETRY=1")
	if strings.TrimSpace(cfg.BaseURL) != "" {
		configPath := m.resolve(cfg.ConfigFile)
		if err := m.writeOpencodeConfig(configPath, cfg); err != nil {
			msg := fmt.Sprintf("写入 opencode 配置失败: %v", err)
			m.setStatus("error", msg, msg)
			return err
		}
		env = append(env, "OPENCODE_CONFIG="+configPath)
	}

	port := findFreePort(cfg.Port)
	args := []string{
		"serve",
		"--hostname", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--print-logs",
		"--log-level", "INFO",
	}
	cmd := exec.Command(binary, args...)
	cmd.Dir = workdir
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.setStatus("error", "无法接管 opencode 输出: "+err.Error(), err.Error())
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.setStatus("error", "无法接管 opencode 输出: "+err.Error(), err.Error())
		return err
	}

	if err := cmd.Start(); err != nil {
		msg := fmt.Sprintf("启动 opencode 失败: %v", err)
		m.setStatus("error", msg, msg)
		return err
	}

	m.mu.Lock()
	m.cmd = cmd
	m.port = port
	m.binary = binary
	m.startedAt = time.Now()
	m.state = "starting"
	m.message = fmt.Sprintf("正在启动 opencode（端口 %d）", port)
	m.lastErr = ""
	m.logs = nil
	m.mu.Unlock()

	go m.consume(stdout)
	go m.consume(stderr)
	go m.waitExit(cmd)
	go m.waitHealthy(port, cmd)

	return nil
}

// Stop 结束 opencode 进程树。
func (m *Manager) Stop() {
	m.mu.Lock()
	cmd := m.cmd
	m.cmd = nil
	m.state = "stopped"
	m.message = "已停止"
	m.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		killTree(cmd.Process.Pid)
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			m.mu.RLock()
			running := m.cmd != nil
			m.mu.RUnlock()
			if !running {
				return
			}
			time.Sleep(120 * time.Millisecond)
		}
		_ = cmd.Process.Kill()
	}
}

// Restart 重启 opencode。
func (m *Manager) Restart() error {
	m.Stop()
	time.Sleep(400 * time.Millisecond)
	return m.Start()
}

// Status 返回当前状态快照。
func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()

	status := Status{
		State:      m.state,
		OK:         m.state == "running",
		Message:    m.message,
		LastError:  m.lastErr,
		Port:       m.port,
		Binary:     m.binary,
		WorkDir:    m.resolve(m.cfg.WorkDir),
		ConfigMode: m.cfg.ConfigMode,
		ConfigFile: m.effectiveConfigFile(),
		Model:      m.cfg.Model,
		StartedAt:  "",
		Token:      m.cfg.Token != "",
		Logs:       append([]string(nil), m.logs...),
	}
	if m.cmd != nil && m.cmd.Process != nil {
		status.PID = m.cmd.Process.Pid
	}
	if !m.startedAt.IsZero() && m.state == "running" {
		status.StartedAt = m.startedAt.Format(time.RFC3339)
		status.UptimeSec = int64(time.Since(m.startedAt).Seconds())
	}
	if status.WorkDir == "" {
		status.WorkDir = m.resolve(m.cfg.WorkDir)
	}
	return status
}

// setEnv 在 env 里设置或覆盖指定环境变量，返回新的环境切片。
func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i, kv := range env {
		if len(kv) >= len(prefix) && kv[:len(prefix)] == prefix {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

// Enabled 表示配置里是否启用了 agent。
func (m *Manager) Enabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.Enabled
}

// WorkDir 返回 agent 工作目录绝对路径。
func (m *Manager) WorkDir() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.resolve(m.cfg.WorkDir)
}

// ServeProxy 处理 /agent/* 请求：鉴权后转发给本地 opencode。
func (m *Manager) ServeProxy(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	state := m.state
	token := m.cfg.Token
	m.mu.RUnlock()

	if token != "" && !matchToken(r, token) {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "缺少或错误的 agent 访问口令")
		return
	}
	if state != "running" {
		writeJSONError(w, http.StatusServiceUnavailable, "agent_unavailable",
			"内嵌 opencode 当前不可用（状态: "+state+"），请在 设置 → 内嵌 Agent 中查看日志")
		return
	}
	m.proxy.ServeHTTP(w, r)
}

func (m *Manager) newProxy() *httputil.ReverseProxy {
	transport := &http.Transport{
		Proxy:                 nil,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 0,
		DisableCompression:    true,
	}
	return &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			port := m.currentPort()
			req.URL.Scheme = "http"
			req.URL.Host = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
			req.Host = req.URL.Host
			path := strings.TrimPrefix(req.URL.Path, ProxyPrefix)
			if path == "" {
				path = "/"
			}
			req.URL.Path = path
			req.URL.RawPath = ""
		},
		Transport:     transport,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			writeJSONError(w, http.StatusBadGateway, "proxy_error", err.Error())
		},
	}
}

func (m *Manager) currentPort() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.port == 0 {
		return m.cfg.Port
	}
	return m.port
}

func (m *Manager) waitHealthy(port int, cmd *exec.Cmd) {
	deadline := time.Now().Add(60 * time.Second)
	url := fmt.Sprintf("http://127.0.0.1:%d/doc", port)
	for time.Now().Before(deadline) {
		m.mu.RLock()
		alive := m.cmd == cmd
		m.mu.RUnlock()
		if !alive {
			return
		}
		resp, err := m.client.Get(url)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				m.mu.Lock()
				if m.cmd == cmd {
					m.state = "running"
					m.message = fmt.Sprintf("opencode 已就绪，端口 %d", port)
					m.lastErr = ""
				}
				m.mu.Unlock()
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	m.setStatus("error", "opencode 启动超时（60s），请查看日志", "health check timeout")
}

func (m *Manager) waitExit(cmd *exec.Cmd) {
	err := cmd.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != cmd {
		return
	}
	m.cmd = nil
	if m.state == "stopped" || m.state == "disabled" {
		return
	}
	m.state = "error"
	m.message = "opencode 进程已退出"
	if err != nil {
		m.lastErr = err.Error()
	}
}

func (m *Manager) consume(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		m.mu.Lock()
		m.logs = append(m.logs, line)
		if len(m.logs) > logLimit {
			m.logs = m.logs[len(m.logs)-logLimit:]
		}
		m.mu.Unlock()
	}
}

func (m *Manager) setStatus(state, message, lastErr string) {
	m.mu.Lock()
	m.state = state
	m.message = message
	if lastErr != "" {
		m.lastErr = lastErr
	}
	m.mu.Unlock()
}

func (m *Manager) resolve(p string) string {
	if strings.TrimSpace(p) == "" {
		return m.cwd
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(m.cwd, p))
}

// resolveBinary 依次尝试：显式配置 → 环境变量 → 程序目录 agent/ → 数据目录 agent/ →
// PATH → npm 全局安装目录。
func (m *Manager) resolveBinary(configured string) (string, error) {
	candidates := make([]string, 0, 8)
	if strings.TrimSpace(configured) != "" {
		candidates = append(candidates, m.resolve(configured))
	}
	if env := strings.TrimSpace(os.Getenv("PIER_OPENCODE_BIN")); env != "" {
		candidates = append(candidates, m.resolve(env))
	}

	exeDir := m.cwd
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	candidates = append(candidates,
		filepath.Join(exeDir, "agent", executableName()),
		filepath.Join(m.dataDir, "agent", executableName()),
	)

	for _, candidate := range candidates {
		if isFile(candidate) {
			return candidate, nil
		}
	}

	// 回退：从内嵌资源解出 opencode.exe 到数据目录，实现“单文件”运行。
	embeddedDest := filepath.Join(m.dataDir, "agent", executableName())
	if path, err := embedded.ExtractOpenCode(embeddedDest); err == nil && isFile(path) {
		return path, nil
	}

	if path, err := exec.LookPath("opencode"); err == nil && isFile(path) &&
		!strings.HasSuffix(strings.ToLower(path), ".cmd") && !strings.HasSuffix(strings.ToLower(path), ".ps1") {
		return path, nil
	}
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		path := filepath.Join(appdata, "npm", "node_modules", "opencode-ai", "bin", executableName())
		if isFile(path) {
			return path, nil
		}
	}
	if nodePath, err := exec.LookPath("node"); err == nil {
		path := filepath.Join(filepath.Dir(nodePath), "node_modules", "opencode-ai", "bin", executableName())
		if isFile(path) {
			return path, nil
		}
	}

	return "", errors.New("未找到 opencode 可执行文件：请把 opencode.exe 放到程序目录的 agent/ 下，" +
		"或在 设置 → 内嵌 Agent 中指定路径（也可设置环境变量 PIER_OPENCODE_BIN）")
}

func (m *Manager) writeOpencodeConfig(path string, cfg config.AgentConfig) error {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return errors.New("托管模式需要填写 baseURL")
	}
	provider := strings.TrimSpace(cfg.Provider)
	if provider == "" {
		provider = "pier"
	}

	modelID := strings.TrimPrefix(strings.TrimSpace(cfg.Model), provider+"/")
	models := append([]string(nil), cfg.Models...)
	if len(models) == 0 && modelID != "" {
		models = []string{modelID}
	}
	if len(models) == 0 {
		return errors.New("请先点击「获取模型」或填写模型名")
	}
	if modelID == "" {
		modelID = models[0]
	}

	modelMap := make(map[string]any, len(models)+1)
	for _, id := range models {
		modelMap[id] = map[string]any{"name": id}
	}
	if _, ok := modelMap[modelID]; !ok {
		modelMap[modelID] = map[string]any{"name": modelID}
	}

	payload := map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"provider": map[string]any{
			provider: map[string]any{
				"npm":  "@ai-sdk/openai-compatible",
				"name": "Pier 局域网模型",
				"options": map[string]any{
					"baseURL": cfg.BaseURL,
					"apiKey":  cfg.APIKey,
				},
				"models": modelMap,
			},
		},
		"model": provider + "/" + modelID,
	}
	if cfg.AutoApprove {
		// 渗透/自动化场景：跳过工具审批，全部允许
		payload["permission"] = "allow"
	}
	if cfg.MCPEnabled {
		// 让 opencode 通过 MCP 直接检索 Pier 的本地知识库与共享笔记
		payload["mcp"] = map[string]any{
			"pier_kb": map[string]any{
				"type":    "remote",
				"url":     "http://127.0.0.1:" + m.pierPort + "/mcp",
				"enabled": true,
			},
		}
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func (m *Manager) effectiveConfigFile() string {
	if strings.TrimSpace(m.cfg.BaseURL) != "" {
		return m.resolve(m.cfg.ConfigFile)
	}
	return globalConfigPath()
}

func globalConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "opencode.json"
	}
	return filepath.Join(home, ".config", "opencode", "opencode.json")
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "opencode.exe"
	}
	return "opencode"
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func findFreePort(start int) int {
	if start <= 0 || start > 65535 {
		start = 4599
	}
	for offset := 0; offset < 40; offset++ {
		port := start + offset
		if port > 65535 {
			break
		}
		listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			_ = listener.Close()
			return port
		}
	}
	return start
}

func killTree(pid int) {
	if runtime.GOOS == "windows" {
		cmd := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
		cmd.SysProcAttr = hiddenWindow()
		if err := cmd.Run(); err == nil {
			return
		}
	}
	if process, err := os.FindProcess(pid); err == nil {
		_ = process.Kill()
	}
}

func matchToken(r *http.Request, token string) bool {
	provided := strings.TrimSpace(r.Header.Get("X-Pier-Token"))
	if provided == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			provided = strings.TrimSpace(auth[len("bearer "):])
		}
	}
	if provided == "" {
		provided = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    status,
		"error":   code,
		"message": message,
	})
}
