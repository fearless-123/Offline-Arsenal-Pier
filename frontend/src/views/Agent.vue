<template>
  <div class="agent-layout">
    <aside class="agent-sidebar">
      <div class="sidebar__head">
        <span>会话</span>
        <div class="sidebar__actions">
          <el-tooltip content="新建会话" placement="bottom" :show-after="300">
            <button type="button" class="icon-btn" :disabled="!ready" @click="createSession">＋</button>
          </el-tooltip>
          <el-tooltip content="刷新" placement="bottom" :show-after="300">
            <button type="button" class="icon-btn" @click="refreshAll">⟳</button>
          </el-tooltip>
        </div>
      </div>

      <div class="agent-sidebar__filters">
        <div class="model-config">
          <div class="model-config__head">
            <span class="sidebar__section">模型服务</span>
            <span class="model-config__hint">{{ modelForm.base_url ? '已配置' : '未配置' }}</span>
          </div>

          <div class="model-config__row model-config__row--url">
            <el-input
              v-model="modelForm.base_url"
              size="small"
              placeholder="baseURL，例如 http://192.168.5.190:8080/v1"
            />
            <el-button size="small" :loading="fetchingModels" @click="loadProviderModels">获取模型</el-button>
          </div>
          <el-input
            v-model="modelForm.api_key"
            size="small"
            type="password"
            show-password
            :placeholder="modelForm.api_key_set ? 'API Key 已保存（留空沿用）' : 'API Key（可留空）'"
          />
          <el-select
            v-model="modelForm.model"
            size="small"
            filterable
            allow-create
            default-first-option
            :placeholder="
              modelForm.models.length
                ? `选择模型（已获取 ${modelForm.models.length} 个）`
                : '先点「获取模型」，或直接输入模型名'
            "
          >
            <el-option v-for="id in modelForm.models" :key="id" :label="id" :value="id" />
          </el-select>
          <p v-if="modelFetchMessage" class="model-config__hint">{{ modelFetchMessage }}</p>
          <p v-if="modelTestMessage" class="model-config__hint">{{ modelTestMessage }}</p>
          <div class="model-config__auto">
            <el-switch v-model="modelForm.auto_approve" size="small" />
            <span class="model-config__hint">自动批准工具调用（渗透 / 自动化场景）</span>
          </div>
          <div class="model-config__auto">
            <el-switch v-model="modelForm.mcp_enabled" size="small" />
            <span class="model-config__hint">接入本地知识库（MCP：search_knowledge / search_notes）</span>
          </div>
          <div class="model-config__actions">
            <el-button size="small" :loading="testingModel" @click="runModelTest">测试模型</el-button>
            <el-button size="small" type="primary" :loading="savingModel" @click="saveModelConfig">保存并重启</el-button>
          </div>
        </div>

        <el-select
          v-model="selectedModel"
          size="small"
          clearable
          filterable
          allow-create
          default-first-option
          placeholder="模型（默认）"
        >
          <el-option v-for="item in modelOptions" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <div v-if="!modelOptions.length" class="model-config__hint">
          未获取到模型列表，请检查模型服务地址，或点右上角 ⟳ 刷新。
        </div>
        <el-select v-model="selectedAgent" size="small" clearable placeholder="Agent（默认 build）">
          <el-option v-for="item in agentOptions" :key="item.id" :label="item.label" :value="item.id" />
        </el-select>
      </div>

      <div class="agent-session-list">
        <div
          v-for="item in sessions"
          :key="item.id"
          class="agent-session"
          :class="{ 'agent-session--active': item.id === selectedSession }"
        >
          <button type="button" class="agent-session__body" @click="selectSession(item.id)">
            <strong>{{ item.title || '未命名会话' }}</strong>
            <span>{{ fromNow(timestampOf(item)) }} · {{ item.id.slice(-6) }}</span>
          </button>
          <button
            type="button"
            class="agent-session__del"
            title="删除会话"
            @click.stop="removeSession(item.id)"
          >
            ×
          </button>
        </div>
        <div v-if="!sessions.length" class="sidebar__empty">
          {{ loadingSessions ? '正在加载会话…' : '还没有会话，点击右上角 ＋ 新建。' }}
        </div>
        <div v-else class="sidebar__empty" style="padding-top: 6px">
          会话保存在 opencode 本地库，重启后仍在；点会话可继续，悬停点 × 可删除。
        </div>
      </div>
    </aside>

    <section class="agent-main">
      <div class="tabbar">
        <div class="tab tab--active">{{ currentSessionTitle }}</div>
        <div class="tabbar__right">
          <span class="titlebar__state">
            <span class="dot" :class="statusDot"></span>
            {{ statusLabel }}
          </span>
          <button type="button" class="toolbar-btn" @click="restart">重启</button>
          <a class="toolbar-btn" href="/opencode/doc" target="_blank" rel="noreferrer">API 文档</a>
          <a class="toolbar-btn" href="/opencode/" target="_blank" rel="noreferrer">原生界面</a>
        </div>
      </div>

      <div class="breadcrumb">
        <span>opencode</span>
        <span>›</span>
        <span>{{ status.binary ? fileName(status.binary) : '未定位二进制' }}</span>
        <span>›</span>
        <span>127.0.0.1:{{ status.port || '—' }}</span>
        <span>›</span>
        <span>{{ status.workdir || 'data/agent/workspace' }}</span>
        <span>›</span>
        <span>模型 {{ selectedModel || '默认' }}</span>
      </div>

      <div v-if="!ready" class="state-box state-box--warn" style="margin: 12px 16px 0">
        <div>
          <strong>{{ status.message || '内嵌 opencode 尚未就绪' }}</strong>
          <p v-if="status.last_error" class="mono">{{ status.last_error }}</p>
          <p>
            请把 <code>opencode.exe</code> 放到程序目录的 <code>agent/</code> 下，或在
            <router-link class="link" to="/settings">设置</router-link> 中指定可执行文件路径。
          </p>
        </div>
        <pre v-if="status.logs?.length" class="agent-log">{{ status.logs.slice(-30).join('\n') }}</pre>
      </div>

      <div v-if="!selectedSession" class="notes-welcome">
        <h2>内嵌 opencode harness</h2>
        <p>
          左侧选择或新建会话。Agent 在 <code>data/agent/workspace</code> 中工作，<br />
          可读写文件、执行命令；局域网内其它程序可直接调用 <code>/opencode/api/*</code>。
        </p>
        <el-button type="primary" :disabled="!ready" @click="createSession">新建会话</el-button>
      </div>

      <template v-else>
        <div ref="messagesRef" class="agent-messages" @scroll="onMessagesScroll">
          <div
            v-for="message in visibleMessages"
            :key="message.id"
            class="agent-msg"
            :class="{ 'agent-msg--user': message.type === 'user', 'agent-msg--failed': message.failed }"
          >
            <div class="agent-msg__role">
              <span>{{ message.type === 'user' ? '你' : assistantRole(message) }}</span>
              <span v-if="message.type === 'assistant' && message.model" class="muted">
                {{ message.model.providerID }}/{{ message.model.id }}
              </span>
              <span class="muted">{{ fromNow(timestampOf(message)) }}</span>
            </div>

            <div class="agent-msg__body">
              <template v-for="(part, index) in partsOf(message)" :key="part.id || index">                <div v-if="part.type === 'text'" class="markdown-body" v-html="renderMarkdown(part.text)"></div>

                <details v-else-if="part.type === 'reasoning'" class="agent-part" open>
                  <summary class="muted">思考过程</summary>
                  <div class="markdown-body" v-html="renderMarkdown(part.text)"></div>
                </details>

                <div v-else-if="part.type === 'tool'" class="agent-tool agent-part">
                  <div class="agent-tool__head">
                    <span>{{ part.name || part.tool }}</span>
                    <span class="badge" :class="toolBadgeClass(part.state?.status)">{{ part.state?.status || 'pending' }}</span>
                  </div>
                  <pre v-if="part.state?.input">{{ prettyJSON(part.state.input) }}</pre>
                  <pre v-if="part.state?.output">{{ truncate(part.state.output, 20000) }}</pre>
                  <pre v-else-if="part.state?.metadata?.output">{{ truncate(part.state.metadata.output, 20000) }}</pre>
                  <pre v-if="part.state?.error" class="agent-msg__error">{{ part.state.error }}</pre>
                </div>

                <pre v-else class="agent-part">{{ prettyJSON(part) }}</pre>
              </template>
            </div>

            <div v-if="message.error" class="agent-msg__error">{{ message.error.message }}</div>
            <div v-if="message.failed" class="agent-msg__error">未送达服务器（可点上方「重试」）</div>
          </div>

          <div v-if="showLive" class="agent-msg agent-msg--live">
            <div class="agent-msg__role">
              <span>Agent · 输出中</span>
              <span class="muted">{{ liveSeconds }}s</span>
              <span v-if="streamConnected" class="badge badge--ok">流式</span>
            </div>
            <div v-if="live.reasoning" class="agent-reasoning">
              <div class="agent-reasoning__label">思考过程</div>
              <div class="agent-reasoning__body">{{ live.reasoning }}</div>
            </div>
            <div v-if="live.text" class="markdown-body" v-html="renderMarkdown(live.text)"></div>
            <div v-else class="agent-thinking">
              <span class="agent-thinking__dot"></span>
              {{ live.reasoning ? '正在生成回答…' : '等待模型响应…' }}
            </div>
          </div>

          <div v-if="!visibleMessages.length && !showLive" class="sidebar__empty">会话已创建，发送第一条消息开始。</div>
        </div>

        <button v-if="!atBottom" type="button" class="agent-scroll-bottom" @click="scrollToBottom(true)">
          ↓ 最新输出
        </button>

        <div class="agent-composer">
          <div v-for="item in permissions" :key="item.id" class="permission-card">
            <div class="permission-card__head">
              <span class="badge badge--warn">需要授权</span>
              <span class="mono">{{ item.action }}</span>
            </div>
            <div class="permission-card__resource mono">{{ (item.resources || []).join('\n') }}</div>
            <div class="permission-card__actions">
              <el-button size="small" type="primary" @click="replyPerm(item, 'once')">允许一次</el-button>
              <el-button size="small" @click="replyPerm(item, 'always')">总是允许</el-button>
              <el-button size="small" type="danger" plain @click="replyPerm(item, 'reject')">拒绝</el-button>
            </div>
          </div>
          <div v-if="sendError" class="state-box state-box--error" style="margin: 0 0 8px">
            发送失败：{{ sendError }}
            <el-button size="small" text @click="retrySend">重试</el-button>
          </div>
          <div v-if="lastError" class="state-box state-box--error" style="margin: 0 0 8px">
            模型调用失败：{{ lastError }}
          </div>
          <textarea
            v-model="input"
            placeholder="描述你的任务，例如：整理知识库里 fastjson 相关 PoC 并写一篇笔记。Enter 发送，Shift+Enter 换行。"
            @keydown="onComposerKeydown"
          ></textarea>
          <div class="agent-composer__actions">
            <span class="muted">
              harness: opencode · {{ status.binary ? fileName(status.binary) : '未定位二进制' }}
            </span>
            <div class="toolbar-group">
              <el-button v-if="running" plain @click="interrupt">中止</el-button>
              <el-button type="primary" :loading="sending" :disabled="!ready" @click="send">发送</el-button>
            </div>
          </div>
        </div>
      </template>
    </section>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  agentEventUrl,
  createSession as apiCreateSession,
  deleteSession,
  fetchAgentConfig,
  fetchAgentStatus,
  fetchProviderModels,
  interruptSession,
  listAgents,
  listMessages,
  listModels,
  listPermissions,
  listSessions,
  replyPermission,
  restartAgent,
  sendPrompt,
  setSessionModel,
  testProviderModel,
  updateAgentConfig,
} from '../api'
import { fromNow } from '../utils/time'
import { renderMarkdown } from '../utils/markdown'

const status = ref({})
const route = useRoute()
const router = useRouter()
const sessions = ref([])
const models = ref([])
const agents = ref([])
const messages = ref([])
const selectedSession = ref('')
const selectedModel = ref('')
const selectedAgent = ref('')
const input = ref('')
const sending = ref(false)
const autoRecreating = ref(false)
const creating = ref(false)
const restarting = ref(false)
const loadingSessions = ref(false)
const running = ref(false)
const messagesRef = ref(null)
const savedConfig = ref({})
const savingModel = ref(false)
const fetchingModels = ref(false)
const testingModel = ref(false)
const sendError = ref('')
const permissions = ref([])
const streamConnected = ref(false)
const nowTick = ref(Date.now())
const atBottom = ref(true)
const live = reactive({ active: false, messageID: '', reasoning: '', text: '', startedAt: 0, lastDeltaAt: 0 })
const modelFetchMessage = ref('')
const modelTestMessage = ref('')
const modelForm = reactive({
  provider: 'pier',
  base_url: '',
  model: '',
  models: [],
  api_key: '',
  api_key_set: false,
  auto_approve: true,
  mcp_enabled: true,
})

let eventSource = null
let pollTimer = null
let refreshTimer = null
let tickTimer = null

watch(selectedModel, async (value) => {
  if (!selectedSession.value || !value) {
    return
  }
  const ref = buildModelRef(value)
  if (!ref) {
    return
  }
  try {
    await setSessionModel(selectedSession.value, ref)
    ElMessage.info(`当前会话模型已切换为 ${ref.id}`)
  } catch (error) {
    // 会话尚未就绪时忽略
  }
})

const ready = computed(() => status.value?.state === 'running')

const liveSeconds = computed(() =>
  live.startedAt ? Math.max(0, Math.floor((nowTick.value - live.startedAt) / 1000)) : 0,
)

function messageTextLength(message) {
  if (!Array.isArray(message?.content)) {
    return 0
  }
  return message.content.reduce(
    (total, part) => total + (part?.type === 'text' ? String(part.text || '').length : 0),
    0,
  )
}

const showLive = computed(() => {
  if (!live.active) {
    return false
  }
  if (!live.messageID) {
    return true
  }
  const materialized = messages.value.find((item) => item.id === live.messageID)
  if (!materialized) {
    return true
  }
  return messageTextLength(materialized) < live.text.length
})

const visibleMessages = computed(() =>
  messages.value.filter(
    (message) =>
      !(
        showLive.value &&
        message.type === 'assistant' &&
        message.id === live.messageID &&
        messageTextLength(message) < live.text.length
      ),
  ),
)

const statusLabel = computed(() => {
  const map = {
    running: '已就绪',
    starting: '启动中',
    missing: '缺少 opencode',
    error: '异常',
    stopped: '未启动',
    disabled: '已禁用',
  }
  return map[status.value?.state] || '未知'
})

const statusDot = computed(() => {
  const state = status.value?.state
  if (state === 'running') {
    return 'dot--ok'
  }
  if (state === 'starting') {
    return 'dot--warn'
  }
  if (state === 'error' || state === 'missing') {
    return 'dot--danger'
  }
  return ''
})

const currentSessionTitle = computed(() => {
  const target = sessions.value.find((item) => item.id === selectedSession.value)
  return target?.title || (selectedSession.value ? '会话' : 'Agent 工作区')
})

function savedModelRef() {
  const provider = String(savedConfig.value?.provider || 'pier')
  const raw = String(savedConfig.value?.model || '')
  const id = raw.startsWith(`${provider}/`) ? raw.slice(provider.length + 1) : raw
  if (!id) {
    return null
  }
  return { providerID: provider, id }
}

function buildModelRef(value) {
  const text = String(value || '')
  const index = text.indexOf('/')
  if (index <= 0) {
    return null
  }
  return { providerID: text.slice(0, index), id: text.slice(index + 1) }
}

const modelOptions = computed(() => {
  const usable = models.value.filter((item) => item?.id && item?.providerID)
  const preferred = usable.filter((item) => item.providerID !== 'opencode')
  const fallback = usable.filter((item) => item.providerID === 'opencode')
  const options = [...preferred, ...fallback].map((item) => ({
    label: `${item.providerID} / ${item.name || item.id}`,
    value: `${item.providerID}/${item.id}`,
  }))

  const ref = savedModelRef()
  if (ref) {
    const value = `${ref.providerID}/${ref.id}`
    if (!options.some((item) => item.value === value)) {
      options.unshift({ label: `${value}（当前配置）`, value })
    }
  }
  return options.slice(0, 400)
})

const lastError = computed(() => {
  const list = messages.value
  for (let index = list.length - 1; index >= 0; index -= 1) {
    const message = list[index]
    if (message?.error?.message) {
      return String(message.error.message).slice(0, 300)
    }
  }
  return ''
})

const agentOptions = computed(() =>
  agents.value
    .filter((item) => item && !item.hidden && (item.mode === 'primary' || !item.mode))
    .map((item) => ({ id: item.id, label: item.id })),
)

function timestampOf(item) {
  const value = item?.time?.updated || item?.time?.created || item?.time_updated || item?.updated_at
  if (!value) {
    return ''
  }
  return new Date(Number(value)).toISOString()
}

function partsOf(message) {
  if (message?.type === 'user') {
    return [{ type: 'text', text: message.text || '' }]
  }
  return Array.isArray(message?.content) ? message.content : []
}

function assistantRole(message) {
  return message?.agent ? `Agent · ${message.agent}` : 'Agent'
}

function toolBadgeClass(state) {
  if (state === 'completed') {
    return 'badge--ok'
  }
  if (state === 'error') {
    return 'badge--danger'
  }
  if (state === 'running') {
    return 'badge--warn'
  }
  return 'badge--muted'
}

function prettyJSON(value) {
  try {
    if (typeof value === 'string') {
      return value
    }
    return JSON.stringify(value, null, 2)
  } catch (error) {
    return String(value)
  }
}

function truncate(text, limit) {
  const value = String(text || '')
  return value.length > limit ? `${value.slice(0, limit)}\n…（已截断）` : value
}

function fileName(path) {
  return String(path || '').split(/[\\/]/).pop()
}

function errorMessage(error) {
  return error?.response?.data?.message || error?.response?.data?.msg || error?.message || '未知错误'
}

function isSessionMissing(error) {
  if (error?.response?.status === 404) {
    return true
  }
  const message = errorMessage(error)
  return /not found|session|404/i.test(message)
}

async function loadStatus() {
  try {
    status.value = await fetchAgentStatus()
  } catch (error) {
    status.value = { state: 'error', message: errorMessage(error) }
  }
}

async function loadSessions() {
  loadingSessions.value = true
  try {
    sessions.value = await listSessions()
  } catch (error) {
    sessions.value = []
  } finally {
    loadingSessions.value = false
  }
}

async function loadAgentConfig() {
  try {
    const data = await fetchAgentConfig()
    savedConfig.value = data || {}
    modelForm.provider = data?.provider || 'pier'
    modelForm.base_url = data?.base_url || ''
    modelForm.model = String(data?.model || '')
    modelForm.models = Array.isArray(data?.models) ? data.models : []
    modelForm.api_key = ''
    modelForm.api_key_set = Boolean(data?.api_key_set)
    modelForm.auto_approve = data?.auto_approve !== false
    modelForm.mcp_enabled = data?.mcp_enabled !== false
  } catch (error) {
    // 配置读取失败不影响对话
  }
}

async function loadProviderModels() {
  const baseURL = modelForm.base_url.trim()
  if (!baseURL) {
    ElMessage.warning('请先填写 baseURL')
    return
  }
  fetchingModels.value = true
  modelFetchMessage.value = ''
  try {
    const data = await fetchProviderModels({
      base_url: baseURL,
      api_key: modelForm.api_key.trim(),
    })
    modelForm.models = data.models || []
    if (!modelForm.models.includes(modelForm.model)) {
      modelForm.model = modelForm.models[0] || ''
    }
    modelFetchMessage.value = `已获取 ${data.count} 个模型（${data.latency_ms} ms，${data.url}）`
    ElMessage.success(`已获取 ${data.count} 个模型`)
  } catch (error) {
    modelFetchMessage.value = `获取失败：${errorMessage(error)}`
    ElMessage.error(`获取模型失败：${errorMessage(error)}`)
  } finally {
    fetchingModels.value = false
  }
}

async function runModelTest() {
  testingModel.value = true
  modelTestMessage.value = ''
  try {
    const ref = buildModelRef(selectedModel.value) || savedModelRef()
    const model = modelForm.model.trim() || (ref ? ref.id : '')
    if (!model) {
      throw new Error('请先选择或填写模型名')
    }
    const data = await testProviderModel({
      base_url: modelForm.base_url.trim(),
      api_key: modelForm.api_key.trim(),
      model,
    })
    if (data.ok) {
      const reply = String(data.reply || '').slice(0, 80)
      modelTestMessage.value = `模型可用（${data.latency_ms} ms）：${reply}`
      ElMessage.success('模型可用')
    } else {
      modelTestMessage.value = `模型不可用：${data.error || '未知错误'}`
      ElMessage.error('模型不可用，详见下方提示')
    }
  } catch (error) {
    modelTestMessage.value = `测试失败：${errorMessage(error)}`
    ElMessage.error(`测试失败：${errorMessage(error)}`)
  } finally {
    testingModel.value = false
  }
}

async function saveModelConfig() {
  savingModel.value = true
  try {
    const provider = modelForm.provider.trim() || savedConfig.value?.provider || 'pier'
    const rawModel = modelForm.model.trim()
    if (!rawModel) {
      throw new Error('请先选择或填写模型名')
    }
    const payload = {
      provider_name: provider,
      base_url: modelForm.base_url.trim(),
      models: modelForm.models,
      model: rawModel,
      auto_approve: modelForm.auto_approve,
      mcp_enabled: modelForm.mcp_enabled,
    }
    if (modelForm.api_key.trim()) {
      payload.api_key = modelForm.api_key.trim()
    }
    const response = await updateAgentConfig(payload)
    if (response?.code !== 200) {
      throw new Error(response?.msg || '保存失败')
    }
    ElMessage.success('已保存，正在重启内嵌 opencode')
    modelForm.api_key = ''
    await waitReadyAndReload()
    await loadAgentConfig()
    if (selectedSession.value) {
      const ref = buildModelRef(selectedModel.value) || savedModelRef()
      if (ref) {
        await setSessionModel(selectedSession.value, ref).catch(() => {})
      }
    }
  } catch (error) {
    ElMessage.error(`保存模型配置失败：${errorMessage(error)}`)
  } finally {
    savingModel.value = false
  }
}

async function waitReadyAndReload() {
  for (let attempt = 0; attempt < 24; attempt += 1) {
    await new Promise((resolve) => setTimeout(resolve, 1500))
    await loadStatus()
    if (ready.value) {
      await Promise.all([loadSessions(), loadCatalog()])
      return
    }
  }
}

async function loadCatalog() {
  try {
    const [modelList, agentList] = await Promise.all([listModels(), listAgents()])
    models.value = modelList || []
    agents.value = agentList || []
    if (!selectedModel.value) {
      const saved = savedModelRef()
      const savedValue = saved ? `${saved.providerID}/${saved.id}` : ''
      const preferred = (modelList || []).find(
        (item) => item?.providerID && item?.id && item.providerID !== 'opencode',
      )
      if (savedValue && modelOptions.value.some((item) => item.value === savedValue)) {
        selectedModel.value = savedValue
      } else if (preferred) {
        selectedModel.value = `${preferred.providerID}/${preferred.id}`
      } else if (savedValue) {
        selectedModel.value = savedValue
      }
    }
  } catch (error) {
    models.value = []
    agents.value = []
  }
}

async function loadMessages(silent = false) {
  if (!selectedSession.value) {
    return
  }
  try {
    const list = await listMessages(selectedSession.value)
    // opencode 返回的是“最新在前”，这里按时间升序排成“一问一答”的顺序
    const serverList = (list || []).slice().sort((a, b) => {
      const ta = Number(a?.time?.created ?? a?.time?.updated ?? 0)
      const tb = Number(b?.time?.created ?? b?.time?.updated ?? 0)
      return ta - tb
    })
    // 保留尚未落库的本地回显（发送中/发送失败），避免消息闪没
    const locals = messages.value.filter(
      (item) =>
        item.local &&
        !serverList.some(
          (remote) => remote.type === 'user' && remote.text === item.text && remote.id !== item.id,
        ),
    )
    messages.value = [...serverList, ...locals]
    if (serverList.some((item) => item.type === 'user')) {
      sendError.value = ''
    }
    const last = messages.value[messages.value.length - 1]
    running.value = Boolean(last && last.type === 'assistant' && !last.time?.completed && !last.finish)
    if (!silent) {
      scrollToBottom()
    }
  } catch (error) {
    if (isSessionMissing(error)) {
      selectedSession.value = ''
      messages.value = []
      live.active = false
      live.messageID = ''
      live.reasoning = ''
      live.text = ''
      live.startedAt = 0
      syncQuery('')
      sendError.value = ''
      if (!silent) {
        ElMessage.warning('该会话已失效（服务可能刚重启），请点右上角 ＋ 新建会话')
      }
      return
    }
    if (!silent) {
      ElMessage.error(`加载消息失败：${errorMessage(error)}`)
    }
  }
}

function onMessagesScroll() {
  const element = messagesRef.value
  if (!element) {
    return
  }
  atBottom.value = element.scrollHeight - element.scrollTop - element.clientHeight < 120
}

function scrollToBottom(force = false) {
  nextTick(() => {
    const element = messagesRef.value
    if (!element) {
      return
    }
    const nearBottom = element.scrollHeight - element.scrollTop - element.clientHeight < 180
    if (force || nearBottom) {
      element.scrollTop = element.scrollHeight
      atBottom.value = true
    }
  })
}

async function refreshAll() {
  await loadStatus()
  if (!ready.value) {
    return
  }
  await Promise.all([loadSessions(), loadCatalog()])
}

function syncQuery(id) {
  const query = { ...route.query }
  if (id) {
    query.session = id
  } else {
    delete query.session
  }
  router.replace({ path: route.path, query })
}

async function loadPermissions() {
  if (!selectedSession.value) {
    permissions.value = []
    return
  }
  try {
    permissions.value = (await listPermissions(selectedSession.value)) || []
    if (permissions.value.length && modelForm.auto_approve) {
      for (const item of permissions.value) {
        await replyPermission(selectedSession.value, item.id, 'always').catch(() => {})
      }
      permissions.value = []
      setTimeout(() => loadMessages(true).then(syncLive), 300)
    }
  } catch (error) {
    // 权限列表拉取失败时保持旧值
  }
}

async function replyPerm(item, reply) {  try {
    await replyPermission(selectedSession.value, item.id, reply)
    permissions.value = permissions.value.filter((entry) => entry.id !== item.id)
    ElMessage.success(reply === 'reject' ? '已拒绝该操作' : '已允许该操作')
    setTimeout(() => loadMessages(true).then(syncLive), 400)
  } catch (error) {
    ElMessage.error(`授权失败：${errorMessage(error)}`)
  }
}

async function removeSession(id) {
  try {
    await ElMessageBox.confirm('确定删除这个会话？删除后无法恢复。', '删除会话', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch (error) {
    return
  }
  try {
    await deleteSession(id)
    if (selectedSession.value === id) {
      selectedSession.value = ''
      messages.value = []
      live.active = false
      live.text = ''
      live.reasoning = ''
      live.messageID = ''
      syncQuery('')
    }
    await loadSessions()
    ElMessage.success('已删除')
  } catch (error) {
    ElMessage.error(`删除失败：${errorMessage(error)}`)
  }
}

async function selectSession(id) {
  selectedSession.value = id
  syncQuery(id)
  permissions.value = []
  live.active = false
  live.messageID = ''
  live.reasoning = ''
  live.text = ''
  live.startedAt = 0
  await loadMessages()
  syncLive()
  await loadPermissions()
  startEventStream()
}

async function createSession() {
  creating.value = true
  try {
    const payload = {}
    const ref = buildModelRef(selectedModel.value) || savedModelRef()
    if (ref) {
      payload.model = { providerID: ref.providerID, id: ref.id }
    }
    if (selectedAgent.value) {
      payload.agent = selectedAgent.value
    }
    const session = await apiCreateSession(payload)
    const created = session?.data || session
    const id = created?.id
    if (id && !created?.model && ref) {
      // 服务端没带上模型时补一次，避免会话跑默认模型
      await setSessionModel(id, ref).catch(() => {})
    }
    await loadSessions()
    if (id) {
      if (!sessions.value.some((item) => item.id === id)) {
        await new Promise((resolve) => setTimeout(resolve, 600))
        await loadSessions()
      }
      await selectSession(id)
    }
    if (ref) {
      selectedModel.value = `${ref.providerID}/${ref.id}`
    }
    ElMessage.success('已新建会话')
  } catch (error) {
    ElMessage.error(`新建会话失败：${errorMessage(error)}`)
  } finally {
    creating.value = false
  }
}

async function send() {
  const text = (input.value || '').trim()
  if (!text) {
    return
  }
  if (!selectedSession.value) {
    ElMessage.warning('请先新建会话')
    return
  }

  // 立即把用户消息回显到对话区，避免“点了没反应”的观感
  const localId = `local-${Date.now()}`
  messages.value = [
    ...messages.value,
    { id: localId, type: 'user', text, local: true, time: { created: Date.now() } },
  ]
  input.value = ''
  sendError.value = ''
  sending.value = true
  running.value = true
  live.active = true
  live.messageID = ''
  live.reasoning = ''
  live.text = ''
  live.startedAt = Date.now()
  live.lastDeltaAt = Date.now()
  startEventStream()
  scrollToBottom(true)

  try {
    await sendPrompt(selectedSession.value, text)
    await loadMessages(true)
    if (!messages.value.some((item) => item.type === 'user' && item.text === text)) {
      // 服务端还没落库时保留本地回显
      messages.value = messages.value.length ? messages.value : []
    }
    ;[600, 1500, 3000, 6000].forEach((delay) => {
      setTimeout(() => loadMessages(true), delay)
    })
    scrollToBottom()
  } catch (error) {
    const message = errorMessage(error)
    // 失败时立刻清掉“输出中”的假象
    live.active = false
    live.messageID = ''
    live.reasoning = ''
    live.text = ''
    live.startedAt = 0

    if (isSessionMissing(error) && !autoRecreating.value) {
      // 会话失效（服务重启导致存储变化）：自动新建一个会话再重发一次
      autoRecreating.value = true
      input.value = text
      try {
        await createSession()
        if (selectedSession.value) {
          input.value = text
          await send()
        }
      } finally {
        autoRecreating.value = false
      }
      return
    }

    sendError.value = message
    messages.value = messages.value.map((item) =>
      item.id === localId ? { ...item, failed: true } : item,
    )
    input.value = text
    ElMessage.error(`发送失败：${message}`)
  } finally {
    sending.value = false
  }
}

function retrySend() {
  if (!input.value.trim()) {
    return
  }
  sendError.value = ''
  send()
}

async function interrupt() {
  try {
    await interruptSession(selectedSession.value)
    running.value = false
    ElMessage.info('已发送中止请求')
  } catch (error) {
    ElMessage.error(`中止失败：${errorMessage(error)}`)
  }
}

function onComposerKeydown(event) {
  if (event.key === 'Enter' && !event.shiftKey) {
    event.preventDefault()
    send()
  }
}

function scheduleRefresh() {
  if (refreshTimer) {
    return
  }
  refreshTimer = setTimeout(() => {
    refreshTimer = null
    loadMessages(true).then(syncLive)
    loadSessions()
  }, 600)
}

function syncLive() {
  const lastAssistant = [...messages.value].reverse().find((item) => item.type === 'assistant')
  if (!lastAssistant) {
    return
  }
  if (lastAssistant.finish || lastAssistant.time?.completed) {
    live.active = false
    live.messageID = ''
    live.reasoning = ''
    live.text = ''
    live.startedAt = 0
    running.value = false
  }
}

function handleAgentEvent(payload) {
  const type = String(payload?.type || '')
  const data = payload?.data || {}

  if (type === 'server.connected') {
    streamConnected.value = true
    return
  }
  if (!type.startsWith('session.')) {
    return
  }
  if (data.sessionID && selectedSession.value && data.sessionID !== selectedSession.value) {
    return
  }

  if (data.assistantMessageID) {
    live.messageID = data.assistantMessageID
  }

  switch (type) {
    case 'session.next.step.started':
      live.active = true
      live.startedAt = live.startedAt || Date.now()
      running.value = true
      return
    case 'session.next.prompt.admitted':
    case 'session.next.prompted':
      live.active = true
      live.startedAt = live.startedAt || Date.now()
      return
    case 'session.next.reasoning.started':
      live.active = true
      running.value = true
      return
    case 'session.next.reasoning.delta':
      if (typeof data.delta === 'string') {
        live.reasoning += data.delta
      }
      live.lastDeltaAt = Date.now()
      running.value = true
      return
    case 'session.next.text.started':
      live.active = true
      running.value = true
      return
    case 'session.next.text.delta':
      if (typeof data.delta === 'string') {
        live.text += data.delta
      }
      live.lastDeltaAt = Date.now()
      running.value = true
      return
    case 'session.next.text.ended':
      if (typeof data.text === 'string' && data.text) {
        live.text = data.text
      }
      return
    case 'session.next.reasoning.ended':
      if (typeof data.text === 'string' && data.text) {
        live.reasoning = data.text
      }
      return
    case 'session.next.step.ended':
    case 'session.next.step.failed':
      running.value = false
      setTimeout(() => loadMessages(true).then(syncLive), 500)
      return
    default:
      scheduleRefresh()
  }
}

function startEventStream() {
  if (eventSource) {
    return
  }
  try {
    eventSource = new EventSource(agentEventUrl())
    eventSource.onopen = () => {
      streamConnected.value = true
    }
    eventSource.onmessage = (event) => {
      if (!event.data) {
        return
      }
      let payload = null
      try {
        payload = JSON.parse(event.data)
      } catch (error) {
        return
      }
      handleAgentEvent(payload)
    }
    eventSource.onerror = () => {
      streamConnected.value = false
      if (eventSource) {
        eventSource.close()
        eventSource = null
      }
      setTimeout(() => {
        if (ready.value) {
          startEventStream()
        }
      }, 3000)
    }
  } catch (error) {
    eventSource = null
  }
}

function stopEventStream() {
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
}

async function restart() {
  restarting.value = true
  try {
    await restartAgent()
    ElMessage.success('已触发重启')
    setTimeout(async () => {
      await loadStatus()
      if (ready.value) {
        await refreshAll()
      }
    }, 2500)
  } catch (error) {
    ElMessage.error(`重启失败：${errorMessage(error)}`)
  } finally {
    restarting.value = false
  }
}

onMounted(async () => {
  await loadStatus()
  await loadAgentConfig()
  if (ready.value) {
    await Promise.all([loadSessions(), loadCatalog()])
  }
  const initial = typeof route.query.session === 'string' ? route.query.session : ''
  if (initial) {
    await selectSession(initial)
  }

  let wasReady = ready.value
  tickTimer = setInterval(() => {
    nowTick.value = Date.now()
  }, 500)

  pollTimer = setInterval(async () => {
    await loadStatus()
    if (!wasReady && ready.value) {
      // opencode 刚从重启中恢复：补齐会话与模型列表
      await Promise.all([loadSessions(), loadCatalog()])
    }
    wasReady = ready.value
    if (ready.value && selectedSession.value) {
      loadMessages(true).then(syncLive)
      loadPermissions()
    }
    // 事件丢失兜底：连续一段时间没有新增量，就主动拉一次并清理运行态
    if (live.active && Date.now() - (live.lastDeltaAt || live.startedAt) > 12000) {
      loadMessages(true).then(syncLive)
    }
  }, 2000)
})

onBeforeUnmount(() => {
  clearInterval(pollTimer)
  clearInterval(tickTimer)
  clearTimeout(refreshTimer)
  stopEventStream()
})
</script>
