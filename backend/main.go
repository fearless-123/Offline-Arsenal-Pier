package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"pier/agent"
	"pier/config"
	"pier/gitutil"
	"pier/handler"
	"pier/mcp"
	"pier/netutil"
	"pier/router"
	"pier/service"
	"pier/store"
	"pier/web"
)

const version = "1.0.0"

func main() {
	exeDir := executableDir()
	workdir := resolveWorkDir(exeDir)
	if workdir == "" {
		log.Printf("首次运行：请在浏览器中选择工作目录")
		var err error
		workdir, err = runSetup(exeDir)
		if err != nil {
			log.Fatalf("初始化失败: %v", err)
		}
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		log.Fatalf("创建工作目录失败: %v", err)
	}
	if err := os.Chdir(workdir); err != nil {
		log.Fatalf("切换到工作目录失败: %v", err)
	}
	log.Printf("工作目录: %s", workdir)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	app := cfg.Get()
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatalf("获取工作目录失败: %v", err)
	}

	dataDir := cfg.ResolvePath(app.DataDir)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}

	noteStore, err := store.NewNoteStore(filepath.Join(dataDir, "notes"))
	if err != nil {
		log.Fatalf("初始化笔记目录失败: %v", err)
	}

	knowledge := service.New(cfg)
	bootstrapRepos(cfg, dataDir, cwd, knowledge)
	knowledge.Start()

	agentManager := agent.New(app.Agent, dataDir, cwd, app.ServerPort)
	writeAgentGuide(cfg, agentManager, filepath.Join(dataDir, "notes"))
	agentManager.StartAsync()

	entryHandler := handler.NewEntryHandler(knowledge)
	noteHandler := handler.NewNoteHandler(noteStore)
	systemHandler := handler.NewSystemHandler(cfg, knowledge, noteStore, agentManager, version)
	agentHandler := handler.NewAgentHandler(agentManager, cfg)
	reposHandler := handler.NewReposHandler(cfg, knowledge, dataDir)
	assetHandler := handler.NewAssetHandler(filepath.Join(dataDir, "uploads"))
	fileHandler := handler.NewFileHandler(filepath.Join(dataDir, "files"))

	engine := gin.New()
	engine.Use(gin.Logger(), gin.Recovery(), cors())
	router.InitRouter(engine, entryHandler, noteHandler, systemHandler, agentHandler, reposHandler, assetHandler, fileHandler)
	mcp.NewHandler(knowledge, noteStore).Register(engine)
	registerFrontend(engine, cfg, app)

	srv := &http.Server{
		Addr:              net.JoinHostPort(app.Host, app.ServerPort),
		Handler:           engine,
		ReadHeaderTimeout: 20 * time.Second,
	}

	printBanner(app, dataDir, noteStore.Count(), cfg.Path())

	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
		<-quit
		log.Println("正在关闭 Pier ...")
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		agentManager.Stop()
	}()

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("服务启动失败: %v", err)
	}
}

// bootstrapRepos 让知识库可迁移：把三个公开 PoC 仓库克隆到 Pier 数据目录下，
// 并把配置里指向外部（如 E:\）的路径替换为本地克隆目录。
func bootstrapRepos(cfg *config.Store, dataDir, cwd string, kn *service.KnowledgeService) {
	pocsDir := filepath.Join(dataDir, "pocs")
	_ = os.MkdirAll(pocsDir, 0o755)

	// 确保「共享文档」目录存在，否则首次运行时来源注册会因目录缺失而失败，
	// 导致知识库来源只剩一条、PoC 仓库也没被登记。
	sharedDir := filepath.Join(cwd, "knowledge")
	_ = os.MkdirAll(sharedDir, 0o755)
	if entries, _ := os.ReadDir(sharedDir); len(entries) == 0 {
		_ = os.WriteFile(filepath.Join(sharedDir, "README.md"),
			[]byte("# 共享文档\n\n把团队共享的 Markdown / 资料文件放进这个目录，会被自动扫描进知识库。\n"), 0o644)
	}

	type repo struct{ name, url string }
	defaults := []repo{
		{"VulPoc-Platform", "https://github.com/KaGty1/VulPoc-Platform.git"},
		{"Vulnerability-Wiki-PoC", "https://github.com/SourByte05/Vulnerability-Wiki-PoC.git"},
		{"Awesome-POC", "https://github.com/Threekiii/Awesome-POC.git"},
	}

	// 迁移来源：保留 cwd 内的（共享文档等），丢弃外部绝对路径，改用 pocs/ 下的克隆。
	var keep []config.Source
	for _, s := range cfg.ResolvedSources() {
		if withinDir(cwd, s.Path) {
			keep = append(keep, s)
		}
	}
	seen := map[string]struct{}{}
	for _, s := range keep {
		seen[filepath.Clean(s.Path)] = struct{}{}
	}
	for _, d := range defaults {
		p := filepath.Join(pocsDir, d.name)
		// 先建空目录，让 SetSources 的存在性校验通过；之后 clone 会填充内容。
		_ = os.MkdirAll(p, 0o755)
		if _, ok := seen[filepath.Clean(p)]; ok {
			continue
		}
		keep = append(keep, config.Source{Name: d.name, Path: p, Type: "repo"})
	}
	_ = cfg.SetSources(keep)
	ensureGuideSource(cfg, dataDir)

	// 后台克隆缺失仓库，完成一个重建一次索引
	for _, d := range defaults {
		dest := filepath.Join(pocsDir, d.name)
		if repoReady(dest) {
			continue // 已完整克隆，跳过
		}
		r := d
		go func() {
			log.Printf("首次准备知识库：克隆 %s ...", r.url)
			if _, err := gitutil.Clone(r.url, dest, 30*time.Minute); err != nil {
				log.Printf("克隆 %s 失败: %v", r.name, err)
				return
			}
			log.Printf("克隆 %s 完成，重建索引", r.name)
			if r.name == "VulPoc-Platform" {
				ensureGuideSource(cfg, dataDir)
			}
			_ = kn.Rebuild()
		}()
	}
}

// ensureGuideSource 把 VulPoc-Platform 里的「域渗透攻防」子目录登记为「域渗透指南」来源，
// 供「域渗透指南」页浏览。
func ensureGuideSource(cfg *config.Store, dataDir string) {
	guideDir := filepath.Join(dataDir, "pocs", "VulPoc-Platform", "域渗透攻防")
	if info, err := os.Stat(guideDir); err != nil || !info.IsDir() {
		return
	}
	cur := cfg.Get().Sources
	for _, s := range cur {
		if s.Name == "域渗透指南" {
			return
		}
	}
	next := append([]config.Source(nil), cur...)
	next = append(next, config.Source{Name: "域渗透指南", Path: guideDir, Type: "guide"})
	if err := cfg.SetSources(next); err != nil {
		log.Printf("登记域渗透指南失败: %v", err)
	} else {
		log.Printf("已登记知识库来源: 域渗透指南")
	}
}

func withinDir(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// executableDir 返回 pier.exe 所在目录。
func executableDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// repoReady 判断一个克隆目录是否已完整克隆且工作树已检出。
// 直接检查 dest 目录内的 .git 与内容，不用 git 命令（避免向上误判父仓库）。
func repoReady(dest string) bool {
	gitPath := filepath.Join(dest, ".git")
	if info, err := os.Stat(gitPath); err != nil || !info.IsDir() {
		return false
	}
	entries, _ := os.ReadDir(dest)
	for _, e := range entries {
		if e.Name() != ".git" {
			return true
		}
	}
	return false
}

// listDrives 枚举存在的盘符（C:\、D:\ …）。
func listDrives() []string {
	var drives []string
	for c := 'A'; c <= 'Z'; c++ {
		p := string(c) + ":\\"
		if _, err := os.Stat(p); err == nil {
			drives = append(drives, p)
		}
	}
	return drives
}

// listSubdirs 返回给定目录下的子目录绝对路径。
func listSubdirs(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(path, e.Name()))
		}
	}
	return dirs, nil
}

// resolveWorkDir 决定本次运行的工作目录：环境变量 → 指针文件 → 就地安装 → 首次运行。
func resolveWorkDir(exeDir string) string {
	if v := strings.TrimSpace(os.Getenv("PIER_WORKDIR")); v != "" {
		return v
	}
	ptr := filepath.Join(exeDir, "pier-workdir.txt")
	if data, err := os.ReadFile(ptr); err == nil {
		if v := strings.TrimSpace(string(data)); v != "" {
			if info, err := os.Stat(v); err == nil && info.IsDir() {
				return v
			}
		}
	}
	// 兼容：exe 目录本身已有 config/app.json，视为就地安装
	if isFile(filepath.Join(exeDir, "config", "app.json")) {
		return exeDir
	}
	return ""
}

// runSetup 在首次运行时启动一个极简页面，让用户选择工作目录；
// 选择后写入指针文件并返回该目录，随后主流程切换到该目录继续初始化。
func runSetup(exeDir string) (string, error) {
	port := strings.TrimSpace(os.Getenv("PIER_PORT"))
	if port == "" {
		port = "7788"
	}
	chosen := make(chan string, 1)
	errCh := make(chan error, 1)

	engine := gin.New()
	engine.GET("/", func(c *gin.Context) {
		urls := ""
		for i, item := range netutil.Addresses(port) {
			if i > 0 {
				urls += "、"
			}
			urls += item.URL
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(fmt.Sprintf(setupHTML, urls)))
	})
	engine.POST("/api/v1/setup/workdir", func(c *gin.Context) {
		var body struct {
			Path string `json:"path"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Path) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "请输入有效路径"})
			return
		}
		p := strings.TrimSpace(body.Path)
		if !filepath.IsAbs(p) {
			abs, err := filepath.Abs(p)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "路径无法解析"})
				return
			}
			p = abs
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "创建目录失败: " + err.Error()})
			return
		}
		if err := os.WriteFile(filepath.Join(exeDir, "pier-workdir.txt"), []byte(p), 0o644); err != nil {
			log.Printf("写入工作目录标记失败（将继续使用本次选择）: %v", err)
		}
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "已设置，正在初始化…"})
		chosen <- p
	})
	engine.GET("/api/v1/setup/browse", func(c *gin.Context) {
		path := strings.TrimSpace(c.Query("path"))
		var dirs []gin.H
		parent := ""
		if path == "" {
			for _, d := range listDrives() {
				dirs = append(dirs, gin.H{"name": d, "path": d})
			}
		} else {
			subs, err := listSubdirs(path)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "无法读取该目录: " + err.Error()})
				return
			}
			for _, d := range subs {
				dirs = append(dirs, gin.H{"name": filepath.Base(d), "path": d})
			}
			parent = filepath.Dir(path)
			if parent == path {
				parent = ""
			}
		}
		c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"path": path, "parent": parent, "dirs": dirs}})
	})

	srv := &http.Server{Addr: ":" + port, Handler: engine}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	log.Printf("=== Pier first-run setup ===")
	log.Printf("Open this URL in your browser to choose the working directory:")
	log.Printf("  Local: http://127.0.0.1:%s", port)
	for _, item := range netutil.Addresses(port) {
		log.Printf("  LAN:   %s", item.URL)
	}

	select {
	case p := <-chosen:
		_ = srv.Close()
		time.Sleep(300 * time.Millisecond)
		return p, nil
	case err := <-errCh:
		return "", err
	}
}

const setupHTML = `<!doctype html>
<html lang="zh"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Pier 首次初始化</title>
<style>
:root{--bg:#f5f6f8;--card:#ffffff;--accent:#007acc;--fg:#1f2328;--muted:#6a737d;--line:#d0d7de}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font-family:"Segoe UI",system-ui,-apple-system,sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;padding:24px}
.card{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:32px;width:100%;max-width:600px;box-shadow:0 8px 30px rgba(0,0,0,.06)}
h1{font-size:22px;margin:0 0 8px;display:flex;align-items:center;gap:10px}
.logo{width:30px;height:30px;border-radius:8px;background:var(--accent);display:inline-block;position:relative}
.logo::after{content:"";position:absolute;left:7px;right:7px;top:16px;height:3px;background:#fff;border-radius:2px}
.logo::before{content:"";position:absolute;left:9px;top:10px;width:12px;height:10px;border:3px solid #fff;border-bottom:none;border-radius:8px 8px 0 0}
p{color:var(--muted);line-height:1.7;margin:0 0 18px;font-size:14px}
label{font-size:13px;font-weight:600;display:block;margin-bottom:6px}
input{width:100%;padding:12px 14px;border:1px solid var(--line);border-radius:8px;font-size:15px;font-family:inherit}
input:focus{outline:none;border-color:var(--accent);box-shadow:0 0 0 3px rgba(0,122,204,.15)}
button{margin-top:16px;width:100%;padding:12px;border:0;border-radius:8px;background:var(--accent);color:#fff;font-size:15px;font-weight:600;cursor:pointer}
button:disabled{opacity:.6;cursor:default}
#msg{margin-top:12px;font-size:13px;color:var(--muted);min-height:18px}
.hint{font-size:12px;color:var(--muted);margin-top:6px}
.row{display:flex;gap:8px}
.row input{flex:1}
#browse-btn{width:auto;margin-top:0;padding:12px 16px}
.browser{margin-top:10px;border:1px solid var(--line);border-radius:8px;overflow:hidden}
.bcrumb{padding:8px 12px;background:#f0f3f6;font-size:12px;color:var(--muted);border-bottom:1px solid var(--line);word-break:break-all}
.blist{max-height:260px;overflow:auto}
.dentry{padding:10px 14px;border-bottom:1px solid #eef1f4;cursor:pointer;font-size:14px;display:flex;align-items:center;gap:8px}
.dentry:hover{background:#f0f7fd}
.dentry::before{content:"📁";font-size:15px}
.bactions{display:flex;gap:8px;padding:10px}
.bactions button{width:auto;margin-top:0;padding:8px 14px;font-size:13px}
.bactions .ghost{background:#fff;color:var(--fg);border:1px solid var(--line)}
</style></head>
<body><div class="card">
<h1><span class="logo"></span>Pier 首次初始化</h1>
<p>选择 Pier 的<b>工作目录</b>：以后笔记、知识库下载、配置、模型缓存等所有内容都会保存在这个目录里（pier.exe 可以放在任意位置）。</p>
<label for="path">工作目录</label>
<div class="row">
  <input id="path" placeholder="例如 D:\Pier  或  E:\我的资料\Pier" autocomplete="off">
  <button type="button" id="browse-btn" onclick="openBrowser()">浏览…</button>
</div>
<div id="browser" class="browser" style="display:none">
  <div id="bcrumb" class="bcrumb">我的电脑</div>
  <div id="blist" class="blist"></div>
  <div class="bactions">
    <button type="button" onclick="upDir()">上级</button>
    <button type="button" onclick="chooseDir()">选择此目录</button>
    <button type="button" class="ghost" onclick="closeBrowser()">取消</button>
  </div>
</div>
<div class="hint">可填不存在的路径，会自动创建。局域网访问：%s</div>
<button id="btn" onclick="submit()">设置并启动</button>
<div id="msg"></div>
</div>
<script>
let curPath='',curParent='';
async function openBrowser(){document.getElementById('browser').style.display='block';await loadDir('')}
async function loadDir(path){
  try{
    const r=await fetch('/api/v1/setup/browse?path='+encodeURIComponent(path));
    const j=await r.json();
    if(j.code!==200){document.getElementById('bcrumb').textContent=j.msg||'读取失败';return}
    curPath=j.data.path;curParent=j.data.parent;
    document.getElementById('bcrumb').textContent=curPath||'我的电脑';
    const list=document.getElementById('blist');list.innerHTML='';
    if(!j.data.dirs||!j.data.dirs.length){list.innerHTML='<div class="dentry" style="cursor:default;color:#999;justify-content:center">（无子目录）</div>'}
    for(const d of j.data.dirs){const el=document.createElement('div');el.className='dentry';el.textContent=d.name;el.onclick=()=>loadDir(d.path);list.appendChild(el)}
  }catch(e){document.getElementById('bcrumb').textContent='读取失败：'+e}
}
function upDir(){if(curPath!==''){loadDir(curParent)}}
function chooseDir(){if(curPath){document.getElementById('path').value=curPath}closeBrowser()}
function closeBrowser(){document.getElementById('browser').style.display='none'}
async function submit(){
  const path=document.getElementById('path').value.trim();
  if(!path){document.getElementById('msg').textContent='请输入目录路径';return}
  const btn=document.getElementById('btn');btn.disabled=true;btn.textContent='正在初始化…';
  document.getElementById('msg').textContent='正在创建目录并初始化，请稍候…';
  try{
    const r=await fetch('/api/v1/setup/workdir',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({path})});
    const j=await r.json();
    document.getElementById('msg').textContent=j.msg||'';
    if(j.code===200){setTimeout(()=>location.reload(),1200)}
    else{btn.disabled=false;btn.textContent='设置并启动'}
  }catch(e){document.getElementById('msg').textContent='请求失败：'+e;btn.disabled=false;btn.textContent='设置并启动'}
}
</script></body></html>
`

// writeAgentGuide 在 agent 工作目录写入 AGENTS.md，告诉它本地知识库/笔记路径与检索方式，
// 这样即使 MCP 工具未注入，agent 也能用 grep/read 直接查知识库。
func writeAgentGuide(cfg *config.Store, mgr *agent.Manager, notesDir string) {
	workdir := mgr.WorkDir()
	if workdir == "" {
		return
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		return
	}

	var builder strings.Builder
	builder.WriteString("# Pier 知识库使用说明（给 AI 助手）\n\n")
	builder.WriteString("你是 Pier（局域网协作台）内嵌助手，用于离线/局域网安全协作。\n\n")
	builder.WriteString("## 本地知识库目录（可直接用 grep / glob / read 检索）\n")
	for _, source := range cfg.ResolvedSources() {
		builder.WriteString("- " + source.Name + "：`" + source.Path + "`\n")
	}
	builder.WriteString("\n## 共享笔记目录\n- `" + notesDir + "`（Markdown 文件）\n\n")
	builder.WriteString("## 检索建议\n")
	builder.WriteString("查漏洞/PoC 时用 grep 在上面的目录递归搜关键词，例如：\n")
	builder.WriteString("`grep -ril \"fastjson\" <知识库目录>` 定位文件，再用 read 打开命中的 .md。\n")
	builder.WriteString("也可用 MCP 工具（若在工具列表中）：search_knowledge / get_knowledge_entry / search_notes。\n\n")
	builder.WriteString("回答简洁、中文优先、贴合渗透/安全场景。\n")

	path := filepath.Join(workdir, "AGENTS.md")
	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err == nil {
		log.Printf("已写入 agent 使用指南: %s", path)
	}
}

func printBanner(app config.App, dataDir string, notes int, configPath string) {	log.Printf("Pier %s 已启动", version)
	log.Printf("监听地址: %s", net.JoinHostPort(app.Host, app.ServerPort))
	log.Printf("本机访问: http://127.0.0.1:%s", app.ServerPort)
	for _, item := range netutil.Addresses(app.ServerPort) {
		log.Printf("局域网访问: %s  (%s)", item.URL, item.Interface)
	}
	log.Printf("数据目录: %s", dataDir)
	log.Printf("共享笔记: %d 篇", notes)
	log.Printf("配置文件: %s", configPath)
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-Pier-Token, X-Pier-Nick")
		c.Writer.Header().Set("Access-Control-Max-Age", "86400")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func registerFrontend(engine *gin.Engine, cfg *config.Store, app config.App) {
	distDir := cfg.ResolvePath(app.FrontendDist)
	indexPath := filepath.Join(distDir, "index.html")
	if info, err := os.Stat(indexPath); err == nil && !info.IsDir() {
		assetDir := filepath.Join(distDir, "assets")
		if stat, err := os.Stat(assetDir); err == nil && stat.IsDir() {
			engine.Static("/assets", assetDir)
		}
		for _, name := range []string{"favicon.svg", "icons.svg", "hero.png"} {
			if file, err := os.Stat(filepath.Join(distDir, name)); err == nil && !file.IsDir() {
				engine.StaticFile("/"+name, filepath.Join(distDir, name))
			}
		}
		engine.GET("/", func(c *gin.Context) {
			c.File(indexPath)
		})
		engine.NoRoute(func(c *gin.Context) {
			if isBackendPath(c.Request.URL.Path) {
				c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "route not found"})
				return
			}
			c.File(indexPath)
		})
		log.Printf("前端资源: %s", distDir)
		return
	}

	registerEmbeddedFrontend(engine)
}

func registerEmbeddedFrontend(engine *gin.Engine) {
	sub, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatalf("内嵌前端资源不可用: %v", err)
	}
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		log.Fatalf("内嵌前端缺少 index.html，请先执行 build.bat 构建前端: %v", err)
	}
	fileServer := http.FileServer(http.FS(sub))

	serve := func(c *gin.Context) {
		requested := strings.TrimPrefix(c.Request.URL.Path, "/")
		if requested != "" {
			if file, openErr := sub.Open(requested); openErr == nil {
				_ = file.Close()
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	}

	engine.GET("/", serve)
	engine.NoRoute(func(c *gin.Context) {
		if isBackendPath(c.Request.URL.Path) {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "route not found"})
			return
		}
		serve(c)
	})
	log.Printf("前端资源: 已内嵌到二进制")
}

func isBackendPath(path string) bool {
	return strings.HasPrefix(path, "/api/") || path == "/api" || strings.HasPrefix(path, agent.ProxyPrefix)
}
