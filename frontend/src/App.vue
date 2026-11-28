<template>
  <div class="vscode">
    <header class="titlebar">
      <button class="titlebar__brand" type="button" @click="router.push('/')">
        <span class="titlebar__mark" aria-hidden="true">
          <svg viewBox="0 0 32 32" width="16" height="16">
            <rect width="32" height="32" rx="7.5" fill="#007acc" />
            <path d="M5.5 20.5h21" fill="none" stroke="#ffffff" stroke-width="2.4" stroke-linecap="round" />
            <path
              d="M9.5 20.5a6.5 6.5 0 0 1 13 0"
              fill="none"
              stroke="#ffffff"
              stroke-width="2.2"
              stroke-linecap="round"
            />
            <path d="M9.5 20.5v5" fill="none" stroke="#ffffff" stroke-width="2.4" stroke-linecap="round" />
            <path d="M22.5 20.5v5" fill="none" stroke="#ffffff" stroke-width="2.4" stroke-linecap="round" />
            <circle cx="16" cy="9.4" r="1.9" fill="#ffffff" />
          </svg>
        </span>
        <span>Pier</span>
      </button>

      <div class="titlebar__center">{{ pageTitle }} — 局域网协作台</div>

      <div class="titlebar__right">
        <span class="titlebar__state">
          <span class="dot" :class="agentDot"></span>
          Agent {{ agentState }}
        </span>
        <span>昵称</span>
        <el-input v-model="nick" size="small" class="titlebar__nick" maxlength="24" placeholder="昵称" />
      </div>
    </header>

    <div class="workbench">
      <aside class="activitybar">
        <el-tooltip
          v-for="item in mainNav"
          :key="item.path"
          :content="item.label"
          placement="right"
          :show-after="300"
        >
          <button
            type="button"
            class="activitybar__item"
            :class="{ 'is-active': item.match.includes(route.name) }"
            @click="router.push(item.path)"
          >
            <el-icon><component :is="item.icon" /></el-icon>
          </button>
        </el-tooltip>

        <div class="activitybar__spacer"></div>

        <el-tooltip content="设置" placement="right" :show-after="300">
          <button
            type="button"
            class="activitybar__item"
            :class="{ 'is-active': route.name === 'settings' }"
            @click="router.push('/settings')"
          >
            <el-icon><Setting /></el-icon>
          </button>
        </el-tooltip>
      </aside>

      <main class="editor-area">
        <router-view />
      </main>
    </div>

    <footer class="statusbar">
      <div class="statusbar__left">
        <span class="statusbar__item">● {{ pageTitle }}</span>
        <span class="statusbar__item">{{ formatNumber(info.data?.notes) }} 篇笔记</span>
        <span class="statusbar__item statusbar__truncate">{{ info.data?.notes_dir || 'data/notes' }}</span>
      </div>
      <div class="statusbar__right">
        <span class="statusbar__item">知识库 {{ formatNumber(info.knowledge?.total_entries) }} 条</span>
        <span class="statusbar__item">知识索引 {{ indexLabel }}</span>
        <span class="statusbar__item statusbar__item--desktop">
          <a :href="primaryUrl" target="_blank" rel="noreferrer">{{ primaryUrl }}</a>
        </span>
        <span class="statusbar__item">v{{ info.app?.version || '1.0.0' }}</span>
      </div>
    </footer>
  </div>
</template>

<script setup>
import { computed, markRaw, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Collection, Compass, Cpu, DataLine, FolderOpened, Notebook, Setting } from '@element-plus/icons-vue'
import { fetchSystemInfo } from './api'
import { useIdentity } from './composables/useIdentity'
import { formatNumber } from './utils/time'

const route = useRoute()
const router = useRouter()
const { nick } = useIdentity()

const info = ref({})
let timer = null

const mainNav = [
  { path: '/', label: '共享笔记', icon: markRaw(Notebook), match: ['notes'] },
  { path: '/knowledge', label: '知识库', icon: markRaw(Collection), match: ['knowledge', 'detail'] },
  { path: '/domain-guide', label: '域渗透指南', icon: markRaw(Compass), match: ['domain-guide'] },
  { path: '/agent', label: '内嵌 Agent', icon: markRaw(Cpu), match: ['agent'] },
  { path: '/files', label: '文件交换', icon: markRaw(FolderOpened), match: ['files'] },
  { path: '/stats', label: '统计', icon: markRaw(DataLine), match: ['stats'] },
]

const pageTitle = computed(() => {
  const map = {
    notes: '共享笔记',
    knowledge: '知识库',
    detail: '知识库 · 详情',
    'domain-guide': '域渗透指南',
    agent: '内嵌 Agent',
    files: '文件交换',
    stats: '统计',
    settings: '设置',
  }
  return map[route.name] || 'Pier'
})

const agentState = computed(() => info.value.agent?.state || 'unknown')
const agentDot = computed(() => {
  const state = agentState.value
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

const indexLabel = computed(() => {
  const state = info.value.knowledge?.status?.state
  const map = { ready: '就绪', indexing: '构建中', error: '失败', idle: '等待' }
  return map[state] || '未知'
})

const primaryUrl = computed(() => info.value.lan?.primary || `http://127.0.0.1:${info.value.app?.port || 7788}`)

async function loadInfo() {
  try {
    info.value = await fetchSystemInfo()
  } catch (error) {
    // 状态栏信息失败不打断使用
  }
}

onMounted(() => {
  loadInfo()
  timer = setInterval(loadInfo, 30000)
})

onBeforeUnmount(() => {
  clearInterval(timer)
})
</script>
