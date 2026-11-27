# Pier · 局域网协作台

基于 [VulPoc-Platform](https://github.com/KaGty1/VulPoc-Platform) 二次开发的**局域网单机服务**：一个 `pier.exe` 起服务，同一网段成员用浏览器访问同一个地址，即可共享 Markdown 笔记、检索本地漏洞知识库、调用内嵌的 opencode Agent。

> 全程**无需登录、无需数据库**。数据就是磁盘上的文件：笔记是 `.md`，会话与索引在数据目录下。**单文件分发**：前端、opencode harness、图标都已内嵌进 `pier.exe`。

---

## 功能

| 模块 | 说明 |
| --- | --- |
| 共享笔记 | Markdown 编辑 + 双栏/预览 + 图片粘贴上传 + 标签 + 搜索；保存在 `数据目录/data/notes/*.md`；轮询同步他人改动 |
| 知识库 | 复用 VulPoc-Platform 的 parser / ingest / 倒排索引，检索 CVE、产品、标签、来源；首次启动自动 clone 三个公开 PoC 仓库 |
| 域渗透指南 | 按章节浏览 PDF 指南（自动登记 `域渗透攻防` 子目录） |
| 内嵌 Agent | 拉起**完整 opencode harness**（`opencode serve`），网页内对话；直接消费 opencode 的 SSE 事件（`session.next.text.delta` / `reasoning.delta`），逐字输出、实时展示思考过程与工具调用；完整 HTTP API 以 `/opencode/*` 暴露给局域网 |
| MCP | 内置 `/mcp` 端点，暴露 `search_knowledge` / `get_knowledge_entry` / `search_notes`，供 Agent 检索知识库与笔记 |
| 设置 | 局域网地址一览、知识库目录增删（可把「自己的笔记目录」扫进知识库）、POC 仓库一键更新/添加、内嵌 Agent 配置与日志 |

界面为 VS Code 浅色工作台风格。

## 快速开始（推荐）

1. 双击 `pier.exe`。
2. **首次运行**：浏览器会打开「Pier 首次初始化」页，输入一个**工作目录**（不存在的路径会自动创建）。之后笔记、知识库下载、配置、模型缓存等全部落在这个目录里。
3. 窗口打印「局域网访问」地址，把它发给同一网段的同事，浏览器打开即可协作。

```
Pier 1.0.0 已启动
本机访问: http://127.0.0.1:7788
局域网访问: http://192.168.x.x:7788  (WLAN)
```

首次运行自动：

- 生成 `config/app.json`、`data/`、`knowledge/`；
- 后台 clone 三个公开 PoC 仓库到 `data/pocs/`（`KaGty1/VulPoc-Platform`、`SourByte05/Vulnerability-Wiki-PoC`、`Threekiii/Awesome-POC`），完成后自动重建索引；
- 把 `VulPoc-Platform/域渗透攻防` 登记为「域渗透指南」来源；
- 解出内嵌的 `opencode.exe` 到 `data/agent/`。

> 工作目录选择会被记住（`pier-workdir.txt`，在 exe 旁边）；也支持环境变量 `PIER_WORKDIR` 覆盖。若 exe 目录里已有 `config/app.json`（就地安装），则跳过初始化页。

## 目录结构

```
pier/
├── backend/                 Go + Gin 服务
│   ├── agent/               opencode 进程管理与反向代理（SSE）
│   ├── embedded/            内嵌 opencode.exe（构建时放入，见「开发与构建」）
│   ├── parser/ ingest/      复用自 VulPoc-Platform 的解析与导入
│   ├── indexer/ service/    倒排索引与检索
│   ├── mcp/                 MCP 知识库工具
│   ├── gitutil/             git 操作（POC 仓库一键更新）
│   ├── handler/ router/     业务与路由
│   ├── assets/pier.ico + app.rc + rsrc.syso   图标资源
│   └── web/dist             内嵌前端产物（构建时生成）
├── frontend/                Vue 3 + Vite + Element Plus
├── build.bat                一键构建单文件 pier.exe
├── screenshots/             界面预览
└── dist/                    发布产物（不入库，构建时生成）
```

## 配置说明

`config/app.json`（位于工作目录或 exe 目录）：

```json
{
  "server_port": "7788",
  "host": "0.0.0.0",
  "data_dir": "data",
  "sources": [
    { "name": "共享文档", "path": "knowledge", "type": "repo" }
  ],
  "agent": {
    "enabled": true,
    "port": 4599,
    "config_file": "data/agent/opencode.json",
    "provider_name": "pier",
    "base_url": "http://192.168.5.190:8080/v1",
    "api_key": "bl-xxxxxxxx",
    "models": ["你的模型 id"],
    "model": "你的模型 id",
    "auto_approve": true,
    "mcp_enabled": true
  }
}
```

- `sources`：知识库目录；也可在「设置 → 知识库目录」里输入**自己的笔记目录**并扫描进知识库（自动重建索引）。
- 模型服务最省事的填法是在 **Agent 页 → 模型服务**：填 `baseURL` + `API Key` → 点「获取模型」→ 点「测试模型」→ 点「保存并重启」。
- `agent.auto_approve`：自动批准工具调用（渗透场景）；`agent.mcp_enabled`：是否接入本地知识库 MCP。

环境变量覆盖：`PIER_WORKDIR`、`PIER_PORT`、`PIER_HOST`、`PIER_DATA_DIR`、`PIER_CONFIG`、`PIER_OPENCODE_BIN`、`PIER_SOURCE_DIRS`。

## 局域网 Agent API

内嵌 opencode 的**全部** HTTP 接口都在 `/opencode/*` 下：

```bash
curl http://<主机IP>:7788/opencode/doc          # OpenAPI
curl http://<主机IP>:7788/opencode/api/session
curl http://<主机IP>:7788/opencode/api/model
curl http://<主机IP>:7788/opencode/api/agent
curl -N http://<主机IP>:7788/opencode/api/event # SSE 事件流
```

Pier 自有接口：

```
GET    /api/v1/notes            笔记列表
POST   /api/v1/notes            新建
GET    /api/v1/notes/{id}       读取
PUT    /api/v1/notes/{id}       覆盖保存
DELETE /api/v1/notes/{id}       删除
POST   /api/v1/assets/upload    笔记图片上传
GET    /api/v1/assets/{name}    笔记图片读取
GET    /api/v1/entries          知识库检索
GET    /api/v1/stats
GET    /api/v1/system/info      运行信息
PUT    /api/v1/system/sources   设置知识库目录
POST   /api/v1/system/reindex   重建索引
GET    /api/v1/repos            知识库仓库列表
POST   /api/v1/repos/add        添加/clone GitHub 仓库
POST   /api/v1/repos/update     单仓库 git pull
POST   /api/v1/repos/update-all 全部 git pull
GET    /api/v1/agent/status     内嵌 Agent 状态
POST   /api/v1/agent/config     更新 Agent 配置（重启 opencode）
```

## 开发与构建

```bash
# 开发模式
cd frontend && npm install && npm run dev
cd backend  && go run .
```

生产构建（`build.bat`）：

1. 把 `opencode.exe` 放到 `backend/embedded/opencode.exe`（或 `dist/agent/opencode.exe`，构建脚本会自动拷贝）；`opencode` 来自 `npm i -g opencode-ai`，其可执行文件即 `opencode.exe`。
2. 运行 `build.bat`：安装前端依赖 → 构建前端 → 内嵌进后端 → `go build` 编译出单文件 `dist/pier.exe`（前端 + opencode + 图标都已内嵌）。

图标资源：`backend/assets/pier.ico` + `app.rc`，经 `windres` 生成 `rsrc.syso` 后由 Go 链接进 exe。

## 从 VulPoc-Platform 二开的部分

- 复用：`parser/`、`ingest/`、`indexer/`、`utils/`、数据模型 `model.Entry`。
- 改造：索引改为后台异步重建、来源目录运行时增删、前端重写为 VS Code 浅色工作台、新增共享笔记 + 图片上传 + 内嵌 Agent + MCP + POC 仓库一键更新 + 首次运行工作目录向导。

## 安全说明

- 服务监听 `0.0.0.0`，**同一局域网内任何人**都能读写笔记、调用 Agent。
- 内嵌 opencode 具备**读写文件、执行命令**能力，请只在可信网络使用。

## 已知限制

- 索引在内存中，条目多时启动后需等待若干秒（后台构建）。
- 共享笔记为「轮询 + 最后写入生效」，冲突时前端提示载入最新版本，不做自动合并。
- `pier.exe` 因内嵌 opencode 约 200MB；GitHub 单文件上限 100MB，故 `dist/pier.exe` 与 `backend/embedded/opencode.exe` 不入库，请在本地构建或走 GitHub Release 分发。
