<template>
  <section class="page-stack">
    <section class="panel">
      <div class="page-head">
        <div>
          <h1>设置</h1>
          <p>查看运行状态、管理知识库目录、配置内嵌 opencode harness。配置保存在主机 <code>config/app.json</code>。</p>
        </div>
        <div class="page-head__stats">
          <span v-if="info.app">v{{ info.app.version }}</span>
          <el-button size="small" :loading="loading" @click="reload">刷新</el-button>
        </div>
      </div>
    </section>

    <div class="settings-grid">
      <section class="panel">
        <div class="list-head">
          <div>
            <h2>运行信息</h2>
            <p>局域网成员通过下列地址访问本服务。</p>
          </div>
        </div>
        <div class="kv-list">
          <div class="kv-row">
            <span class="kv-row__key">主机名</span>
            <span class="kv-row__value">{{ info.app?.hostname || '-' }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">监听地址</span>
            <span class="kv-row__value mono">{{ info.app?.host }}:{{ info.app?.port }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">已运行</span>
            <span class="kv-row__value">{{ formatDuration(info.app?.uptime_sec) }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">数据目录</span>
            <span class="kv-row__value mono">{{ info.data?.dir || '-' }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">笔记目录</span>
            <span class="kv-row__value mono">{{ info.data?.notes_dir || '-' }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">共享笔记</span>
            <span class="kv-row__value">{{ formatNumber(info.data?.notes) }} 篇</span>
          </div>
        </div>

        <div v-if="info.lan?.urls?.length" class="lan-list">
          <div v-for="item in info.lan.urls" :key="item.ip" class="lan-item">
            <a class="link" :href="item.url" target="_blank" rel="noreferrer">{{ item.url }}</a>
            <span class="muted">{{ item.interface }}</span>
            <el-button size="small" text @click="copy(item.url)">复制</el-button>
          </div>
        </div>
      </section>

      <section class="panel">
        <div class="list-head">
          <div>
            <h2>知识库索引</h2>
            <p>{{ knowledgeHint }}</p>
          </div>
          <el-button size="small" :loading="reindexing" @click="reindex">重建索引</el-button>
        </div>
        <div class="simple-metrics">
          <div class="simple-metrics__item">
            <span>条目</span>
            <strong>{{ formatNumber(info.knowledge?.total_entries) }}</strong>
          </div>
          <div class="simple-metrics__item">
            <span>来源</span>
            <strong>{{ formatNumber(info.knowledge?.source_count) }}</strong>
          </div>
          <div class="simple-metrics__item">
            <span>扫描文件</span>
            <strong>{{ formatNumber(info.knowledge?.status?.files_scanned) }}</strong>
          </div>
          <div class="simple-metrics__item">
            <span>耗时</span>
            <strong>{{ formatNumber(info.knowledge?.status?.elapsed_ms) }} ms</strong>
          </div>
        </div>
      </section>

      <section class="panel panel--wide">
        <div class="list-head">
          <div>
            <h2>知识库目录</h2>
            <p>每个目录会被递归扫描，支持 Markdown / README / PDF / JSON / YAML / HTML / 脚本 等格式。可把「自己的笔记/资料目录」填进去，.md 文件会被扫进知识库并支持检索。</p>
          </div>
          <el-button size="small" @click="reindex">重建索引</el-button>
        </div>

        <div class="source-row" v-for="(item, index) in sources" :key="item.path">
          <div>
            <strong>{{ item.name }}</strong>
            <div class="source-row__path">{{ item.path }}</div>
          </div>
          <div class="muted">
            {{ item.exists ? `${formatNumber(item.entries)} 条 / ${formatNumber(item.files_scanned)} 文件` : '目录不存在' }}
          </div>
          <span class="badge" :class="item.exists ? 'badge--ok' : 'badge--danger'">
            {{ item.type }}
          </span>
          <el-button size="small" type="danger" text @click="removeSource(index)">移除</el-button>
        </div>

        <div class="settings-actions">
          <el-input v-model="newDir.name" placeholder="名称（可选）" style="width: 180px" />
          <el-input v-model="newDir.path" placeholder="目录绝对路径，例如 D:\\我的笔记" style="width: 380px" />
          <el-button @click="checkPath">检查</el-button>
          <el-button type="primary" :loading="savingSources" @click="addSource">添加目录并扫描</el-button>
          <span v-if="dirCheck" class="muted">{{ dirCheck }}</span>
        </div>
      </section>

      <section class="panel panel--wide">
        <div class="list-head">
          <div>
            <h2>知识库 POC 仓库</h2>
            <p>可 git pull 一键更新已添加的 POC 仓库；也可粘贴 GitHub 公开仓库地址一键 clone 添加并自动重建索引。</p>
          </div>
          <el-button size="small" type="primary" :loading="updatingAll" @click="updateAll">一键更新全部</el-button>
        </div>

        <div v-if="repos.length" class="repo-list">
          <div v-for="item in repos" :key="item.path" class="repo-row">
            <div class="repo-row__main">
              <strong>{{ item.name }}</strong>
              <div class="repo-row__path mono">{{ item.path }}</div>
              <div class="repo-row__meta">
                <span v-if="item.is_git" class="badge badge--ok">git</span>
                <span v-else class="badge badge--muted">目录</span>
                <span v-if="item.remote" class="muted mono">{{ item.remote }}</span>
                <span v-if="item.branch" class="muted mono">{{ item.branch }}</span>
                <span v-if="item.last_commit" class="muted mono">{{ item.last_commit }}</span>
                <span v-if="item.dirty" class="badge badge--warn">有改动</span>
                <span v-if="item.status" class="muted">{{ item.status }}</span>
              </div>
            </div>
            <el-button
              v-if="item.is_git"
              size="small"
              :loading="updating === item.path"
              @click="updateOne(item)"
            >
              更新
            </el-button>
          </div>
        </div>
        <div v-else class="state-box">还没有添加 POC 仓库，可在下方粘贴地址，或点预设一键添加。</div>

        <div class="settings-actions">
          <el-input
            v-model="repoForm.url"
            placeholder="GitHub 仓库地址，如 https://github.com/xxx/xxx"
            style="width: 380px"
          />
          <el-input v-model="repoForm.name" placeholder="名称（可选）" style="width: 180px" />
          <el-button type="primary" :loading="adding" @click="addRepo">添加并重建索引</el-button>
        </div>

        <div v-if="presets.length" class="repo-presets">
          <span class="muted">热门公开 POC 仓库：</span>
          <button
            v-for="preset in presets"
            :key="preset.url"
            type="button"
            class="preset-chip"
            @click="addPreset(preset)"
          >
            {{ preset.name }}
          </button>
        </div>
      </section>

      <section class="panel panel--wide">
        <div class="list-head">
          <div>
            <h2>内嵌 Agent（opencode harness）</h2>
            <p>
              完整 opencode 由 Pier 拉起，仅监听 127.0.0.1，通过 <code>/opencode/*</code> 暴露给局域网。
              默认沿用本机 <code>~/.config/opencode/opencode.json</code> 的 provider 配置。
            </p>
          </div>
          <span class="badge" :class="agentBadgeClass">{{ agentStatus.state || '未知' }}</span>
        </div>

        <div class="settings-form">
          <div class="settings-form__row">
            <span class="settings-form__label">启用内嵌 Agent</span>
            <el-switch v-model="agentForm.enabled" />
          </div>
          <div class="settings-form__row">
            <span class="settings-form__label">opencode 可执行文件（留空自动探测 agent/opencode.exe）</span>
            <el-input v-model="agentForm.binary" placeholder="自动探测" />
          </div>
          <div class="settings-form__row">
            <span class="settings-form__label">内部端口</span>
            <el-input v-model.number="agentForm.port" placeholder="4599" />
          </div>
          <div class="settings-form__row">
            <span class="settings-form__label">工作目录</span>
            <el-input v-model="agentForm.workdir" placeholder="data/agent/workspace" />
          </div>
          <div class="settings-form__row">
            <span class="settings-form__label">模型配置</span>
            <span class="muted">启动时自动从本机 opencode 配置导入；也可在 Agent 页或此处覆盖</span>
          </div>
          <div class="settings-form__row">
            <span class="settings-form__label">默认模型（provider/model）</span>
            <el-input v-model="agentForm.model" placeholder="例如 pier/qwen3" />
          </div>

          <template v-if="agentForm.config_mode === 'custom'">
            <div class="settings-form__row">
              <span class="settings-form__label">Provider 名称</span>
              <el-input v-model="agentForm.provider" placeholder="pier" />
            </div>
            <div class="settings-form__row">
              <span class="settings-form__label">baseURL（OpenAI 兼容）</span>
              <el-input v-model="agentForm.base_url" placeholder="http://192.168.1.10:8080/v1" />
            </div>
            <div class="settings-form__row">
              <span class="settings-form__label">API Key{{ agentForm.api_key_set ? '（已设置，留空保持不变）' : '' }}</span>
              <el-input v-model="agentForm.api_key" type="password" show-password placeholder="sk-..." />
            </div>
          </template>

          <div class="settings-form__row">
            <span class="settings-form__label">访问口令（可选，留空则局域网免鉴权）</span>
            <el-input v-model="agentForm.token" placeholder="留空表示不校验" />
          </div>
        </div>

        <div class="settings-actions">
          <el-button type="primary" :loading="savingAgent" @click="saveAgent">保存并重启 Agent</el-button>
          <el-button :loading="restarting" @click="doRestartAgent">仅重启</el-button>
          <el-button text @click="loadAgentConfig">重新读取配置</el-button>
          <span class="muted">{{ agentStatus.message }}</span>
        </div>

        <div class="kv-list">
          <div class="kv-row">
            <span class="kv-row__key">实际二进制</span>
            <span class="kv-row__value mono">{{ agentStatus.binary || '未定位' }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">内部端口</span>
            <span class="kv-row__value mono">{{ agentStatus.port || agentForm.port }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">工作目录</span>
            <span class="kv-row__value mono">{{ agentStatus.workdir || agentForm.workdir }}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">API 前缀</span>
            <span class="kv-row__value mono">/opencode/api · /opencode/doc · /opencode/event</span>
          </div>
        </div>

        <pre v-if="agentStatus.logs?.length" class="agent-log">{{ agentStatus.logs.slice(-30).join('\n') }}</pre>
      </section>

      <section class="panel panel--wide">
        <div class="list-head">
          <div>
            <h2>接口速查</h2>
            <p>局域网内的程序可以直接调用以下接口（无需鉴权）。</p>
          </div>
        </div>
        <div class="kv-list">
          <div class="kv-row">
            <span class="kv-row__key">笔记列表</span>
            <span class="kv-row__value mono">GET /api/v1/notes</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">新增 / 修改</span>
            <span class="kv-row__value mono">POST /api/v1/notes · PUT /api/v1/notes/{id}</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">知识库检索</span>
            <span class="kv-row__value mono">GET /api/v1/entries?keyword=&amp;cve=&amp;tag=</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">Agent 会话</span>
            <span class="kv-row__value mono">POST /opencode/api/session · POST /opencode/api/session/{id}/prompt</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">Agent 事件流</span>
            <span class="kv-row__value mono">GET /opencode/api/event (SSE)</span>
          </div>
          <div class="kv-row">
            <span class="kv-row__key">完整 OpenAPI</span>
            <span class="kv-row__value"><a class="link" href="/opencode/doc" target="_blank" rel="noreferrer">/opencode/doc</a></span>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  addRepo as apiAddRepo,
  checkDir,
  fetchAgentConfig,
  fetchAgentStatus,
  fetchRepoPresets,
  fetchRepos,
  fetchSystemInfo,
  rebuildIndex,
  restartAgent,
  updateAgentConfig,
  updateAllRepos,
  updateRepo,
  updateSources,
} from '../api'
import { formatDuration, formatNumber } from '../utils/time'

const info = ref({})
const sources = ref([])
const agentStatus = ref({})
const loading = ref(false)
const savingSources = ref(false)
const savingAgent = ref(false)
const reindexing = ref(false)
const restarting = ref(false)
const dirCheck = ref('')

const newDir = reactive({ name: '', path: '' })
const repoForm = reactive({ url: '', name: '' })
const repos = ref([])
const presets = ref([])
const adding = ref(false)
const updating = ref('')
const updatingAll = ref(false)
const agentForm = reactive({
  enabled: true,
  binary: '',
  port: 4599,
  workdir: '',
  config_mode: 'custom',
  model: '',
  provider: 'pier',
  base_url: '',
  api_key: '',
  api_key_set: false,
  token: '',
})

const knowledgeHint = computed(() => {
  const status = info.value.knowledge?.status || {}
  if (status.state === 'indexing') {
    return '正在扫描本地目录，完成后自动生效。'
  }
  if (status.state === 'error') {
    return status.message || '索引失败'
  }
  if (status.state === 'ready') {
    return `已就绪，耗时 ${status.elapsed_ms || 0} ms`
  }
  return status.message || '等待索引'
})

const agentBadgeClass = computed(() => {
  const state = agentStatus.value?.state
  if (state === 'running') {
    return 'badge--ok'
  }
  if (state === 'starting') {
    return 'badge--warn'
  }
  if (state === 'error' || state === 'missing') {
    return 'badge--danger'
  }
  return 'badge--muted'
})

function errorMessage(error) {
  return error?.response?.data?.msg || error?.response?.data?.message || error?.message || '未知错误'
}

async function loadInfo() {
  info.value = await fetchSystemInfo()
  sources.value = info.value.sources || []
  agentStatus.value = info.value.agent || {}
}

async function loadAgentStatus() {
  try {
    agentStatus.value = await fetchAgentStatus()
  } catch (error) {
    agentStatus.value = { state: 'error', message: errorMessage(error) }
  }
}

async function loadAgentConfig() {
  try {
    const data = await fetchAgentConfig()
    Object.assign(agentForm, {
      enabled: Boolean(data.enabled),
      binary: data.binary || '',
      port: data.port || 4599,
      workdir: data.workdir || '',
      config_mode: data.config_mode || 'inherit',
      model: data.model || '',
      provider: data.provider || 'pier',
      base_url: data.base_url || '',
      api_key: '',
      api_key_set: Boolean(data.api_key_set),
      token: '',
    })
  } catch (error) {
    ElMessage.error(`读取 Agent 配置失败：${errorMessage(error)}`)
  }
}

async function reload() {
  loading.value = true
  try {
    await loadInfo()
    await loadAgentConfig()
    await loadRepos()
  } catch (error) {
    ElMessage.error(`刷新失败：${errorMessage(error)}`)
  } finally {
    loading.value = false
  }
}

async function loadRepos() {
  try {
    const [repoList, presetList] = await Promise.all([fetchRepos(), fetchRepoPresets()])
    repos.value = repoList || []
    presets.value = presetList || []
  } catch (error) {
    // 后端接口尚未实现时静默，避免阻塞设置页
  }
}

async function addRepo() {
  const url = repoForm.url.trim()
  if (!url) {
    ElMessage.warning('请填写仓库地址')
    return
  }
  adding.value = true
  try {
    const name = repoForm.name.trim() || undefined
    const data = await apiAddRepo({ url, name })
    ElMessage.success(`已添加 ${data?.name || url}，正在重建索引`)
    repoForm.url = ''
    repoForm.name = ''
    await loadRepos()
    await reindex()
    await loadInfo()
  } catch (error) {
    ElMessage.error(`添加失败：${errorMessage(error)}`)
  } finally {
    adding.value = false
  }
}

async function addPreset(preset) {
  adding.value = true
  try {
    const data = await apiAddRepo({ url: preset.url, name: preset.name })
    ElMessage.success(`已添加 ${data?.name || preset.name}，正在重建索引`)
    await loadRepos()
    await reindex()
    await loadInfo()
  } catch (error) {
    ElMessage.error(`添加失败：${errorMessage(error)}`)
  } finally {
    adding.value = false
  }
}

async function updateOne(item) {
  updating.value = item.path
  try {
    const data = await updateRepo(item.path)
    if (data?.ok === false) {
      ElMessage.warning(`更新 ${item.name} 失败：${data.output || data.message || ''}`)
    } else {
      ElMessage.success(`已更新 ${item.name}`)
    }
    await loadRepos()
    await loadInfo()
  } catch (error) {
    ElMessage.error(`更新失败：${errorMessage(error)}`)
  } finally {
    updating.value = ''
  }
}

async function updateAll() {
  updatingAll.value = true
  try {
    const results = (await updateAllRepos()) || []
    const okCount = results.filter((item) => item.ok !== false).length
    const failCount = results.length - okCount
    ElMessage.success(`更新完成：${okCount} 成功${failCount ? `，${failCount} 失败` : ''}`)
    await loadRepos()
    await reindex()
    await loadInfo()
  } catch (error) {
    ElMessage.error(`更新失败：${errorMessage(error)}`)
  } finally {
    updatingAll.value = false
  }
}

async function checkPath() {
  if (!newDir.path.trim()) {
    dirCheck.value = '请先填写目录路径'
    return
  }
  try {
    const result = await checkDir(newDir.path.trim())
    dirCheck.value = result.exists ? `目录存在：${result.path}` : `目录不存在：${result.path}`
  } catch (error) {
    dirCheck.value = `检查失败：${errorMessage(error)}`
  }
}

async function saveSources(next) {
  savingSources.value = true
  try {
    const response = await updateSources(
      next.map((item) => ({ name: item.name, path: item.path, type: item.type || 'repo' })),
    )
    if (response?.code !== 200) {
      throw new Error(response?.msg || '保存失败')
    }
    ElMessage.success(response.msg || '已保存')
    await loadInfo()
  } catch (error) {
    ElMessage.error(`保存目录失败：${errorMessage(error)}`)
  } finally {
    savingSources.value = false
  }
}

async function addSource() {
  const path = newDir.path.trim()
  if (!path) {
    ElMessage.warning('请填写目录路径')
    return
  }
  const checked = await checkDir(path)
  if (!checked.exists) {
    ElMessage.error('目录不存在或不可读')
    return
  }
  if (sources.value.some((item) => item.path === checked.path)) {
    ElMessage.warning('该目录已在列表中')
    return
  }
  const name = newDir.name.trim() || checked.path.split(/[\\/]/).filter(Boolean).pop() || '知识库'
  const next = [...sources.value, { name, path: checked.path, type: 'repo', exists: true }]
  await saveSources(next)
  newDir.name = ''
  newDir.path = ''
  dirCheck.value = ''
}

async function removeSource(index) {
  const target = sources.value[index]
  try {
    await ElMessageBox.confirm(`确定移除知识库目录「${target.name}」？仅从索引中移除，不删除文件。`, '移除目录', {
      confirmButtonText: '移除',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch (error) {
    return
  }
  const next = sources.value.filter((_, position) => position !== index)
  await saveSources(next)
}

async function reindex() {
  reindexing.value = true
  try {
    const response = await rebuildIndex()
    ElMessage.success(response?.msg || '已开始重建索引')
    setTimeout(loadInfo, 1500)
  } catch (error) {
    ElMessage.error(`重建失败：${errorMessage(error)}`)
  } finally {
    reindexing.value = false
  }
}

async function saveAgent() {
  savingAgent.value = true
  try {
    const payload = {
      enabled: agentForm.enabled,
      binary: agentForm.binary,
      port: Number(agentForm.port) || 4599,
      workdir: agentForm.workdir,
      config_mode: agentForm.config_mode,
      model: agentForm.model,
      provider: agentForm.provider,
      base_url: agentForm.base_url,
    }
    if (agentForm.api_key.trim()) {
      payload.api_key = agentForm.api_key.trim()
    }
    if (agentForm.token.trim()) {
      payload.token = agentForm.token.trim()
    }
    const response = await updateAgentConfig(payload)
    if (response?.code !== 200) {
      throw new Error(response?.msg || '保存失败')
    }
    agentForm.api_key = ''
    ElMessage.success(response.msg || '已保存')
    setTimeout(async () => {
      await loadAgentStatus()
      await loadInfo()
    }, 2500)
  } catch (error) {
    ElMessage.error(`保存失败：${errorMessage(error)}`)
  } finally {
    savingAgent.value = false
  }
}

async function doRestartAgent() {
  restarting.value = true
  try {
    await restartAgent()
    ElMessage.success('已触发重启')
    setTimeout(loadAgentStatus, 2500)
  } catch (error) {
    ElMessage.error(`重启失败：${errorMessage(error)}`)
  } finally {
    restarting.value = false
  }
}

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制')
  } catch (error) {
    ElMessage.warning(`复制失败，请手动复制：${text}`)
  }
}

onMounted(async () => {
  await reload()
})
</script>
