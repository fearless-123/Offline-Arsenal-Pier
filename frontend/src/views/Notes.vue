<template>
  <div class="notes-layout">
    <aside class="notes-sidebar">
      <div class="sidebar__head">
        <span>共享笔记</span>
        <div class="sidebar__actions">
          <el-tooltip content="新建笔记" placement="bottom" :show-after="300">
            <button type="button" class="icon-btn" @click="createNote">＋</button>
          </el-tooltip>
          <el-tooltip content="刷新列表" placement="bottom" :show-after="300">
            <button type="button" class="icon-btn" @click="loadList()">⟳</button>
          </el-tooltip>
        </div>
      </div>

      <div class="sidebar__body">
        <el-input v-model="keyword" size="small" clearable placeholder="搜索标题 / 正文 / 标签" @input="debouncedLoad" />

        <div v-if="tags.length" class="quick-tags">
          <button
            v-for="item in tags"
            :key="item.name"
            type="button"
            class="tag-chip"
            :class="{ 'tag-chip--active': activeTag === item.name }"
            @click="toggleTag(item.name)"
          >
            #{{ item.name }} {{ item.count }}
          </button>
        </div>

        <div class="note-list">
          <button
            v-for="item in notes"
            :key="item.id"
            type="button"
            class="note-card"
            :class="{ 'note-card--active': item.id === selectedId }"
            @click="openNote(item.id)"
          >
            <strong>{{ item.title }}</strong>
            <p>{{ item.excerpt || '（空白笔记）' }}</p>
            <div class="note-card__meta">
              <span>{{ item.editor || item.author || '匿名' }}</span>
              <span>{{ fromNow(item.updated_at) }}</span>
            </div>
            <div v-if="item.tags?.length" class="note-card__tags">
              <span v-for="tag in item.tags.slice(0, 3)" :key="tag" class="tag-chip tag-chip--soft">#{{ tag }}</span>
            </div>
          </button>
        </div>

        <div v-if="!notes.length" class="sidebar__empty">
          {{ loading ? '正在加载笔记…' : '还没有笔记。点击右上角 ＋ 新建，局域网成员会立刻看到。' }}
        </div>
      </div>
    </aside>

    <section class="notes-editor">
      <div class="tabbar">
        <div class="tab tab--active">
          <span>{{ selectedId ? draft.title : '欢迎' }}</span>
          <span v-if="selectedId" class="tab__meta">{{ dirty ? '● 未保存' : '' }}</span>
        </div>
        <div class="tabbar__right">
          <el-button v-if="selectedId" size="small" :loading="saving" type="primary" @click="saveNote">保存</el-button>
        </div>
      </div>

      <template v-if="selectedId">
        <div class="breadcrumb">
          <span>data/notes</span>
          <span>›</span>
          <span>{{ selectedId }}.md</span>
        </div>

        <div class="notes-editor__head">
          <el-input v-model="draft.title" class="notes-editor__title" placeholder="笔记标题" @input="markDirty" />
          <el-input v-model="draft.tagsText" class="notes-editor__tags" placeholder="标签，逗号分隔" @input="markDirty" />
        </div>

        <div class="editor-toolbar">
          <div class="toolbar-group">
            <button type="button" class="toolbar-btn" title="加粗" @click="wrapSelection('**', '**', '粗体')">B</button>
            <button type="button" class="toolbar-btn" title="斜体" @click="wrapSelection('*', '*', '斜体')">I</button>
            <button type="button" class="toolbar-btn" title="行内代码" @click="wrapSelection('`', '`', 'code')">`</button>
            <button type="button" class="toolbar-btn" title="一级标题" @click="insertLinePrefix('# ')">H1</button>
            <button type="button" class="toolbar-btn" title="二级标题" @click="insertLinePrefix('## ')">H2</button>
            <button type="button" class="toolbar-btn" title="无序列表" @click="insertLinePrefix('- ')">≡</button>
            <button type="button" class="toolbar-btn" title="引用" @click="insertLinePrefix('> ')">❝</button>
            <button type="button" class="toolbar-btn" title="链接" @click="insertLink">↗</button>
            <button type="button" class="toolbar-btn" title="代码块" @click="insertCodeBlock">{ }</button>
            <button type="button" class="toolbar-btn" title="插入图片" @click="pickImage">🖼</button>
            <button type="button" class="toolbar-btn" title="表格" @click="insertTable">▦</button>
          </div>

          <div class="toolbar-group">
            <el-radio-group v-model="previewMode" size="small">
              <el-radio-button value="edit">编辑</el-radio-button>
              <el-radio-button value="split">双栏</el-radio-button>
              <el-radio-button value="preview">预览</el-radio-button>
            </el-radio-group>
            <button type="button" class="toolbar-btn" @click="exportNote">导出</button>
            <button type="button" class="toolbar-btn" @click="removeNote">删除</button>
          </div>
        </div>

        <div v-if="conflict" class="state-box state-box--warn" style="margin: 8px 14px 0">
          <span>「{{ draft.title }}」已被 {{ conflict.editor }} 更新（{{ fromNow(conflict.updatedAt) }}），你的改动还未保存。</span>
          <el-button size="small" @click="reloadLatest">载入最新</el-button>
          <el-button size="small" text @click="conflict = null">保留我的版本</el-button>
        </div>

        <div class="editor-body" :class="`editor-body--${previewMode}`">
          <textarea
            v-if="previewMode !== 'preview'"
            ref="textareaRef"
            v-model="draft.content"
            class="note-textarea"
            spellcheck="false"
            placeholder="# 标题&#10;&#10;开始写 Markdown…"
            @input="markDirty"
            @keyup="updateCursor"
            @click="updateCursor"
            @paste="onPaste"
          ></textarea>
          <div v-if="previewMode !== 'edit'" class="markdown-body note-preview" v-html="previewHtml"></div>
          <input
            ref="fileInputRef"
            type="file"
            accept="image/png,image/jpeg,image/gif,image/webp"
            style="display: none"
            @change="onFileChange"
          />
        </div>

        <div class="editor-status">
          <div class="editor-status__left">
            <span>行 {{ cursor.line }}, 列 {{ cursor.col }}</span>
            <span>{{ draft.content.length }} 字符</span>
            <span>{{ lineCount }} 行</span>
            <span>创建 {{ meta.author || '-' }}</span>
            <span>最后编辑 {{ meta.editor || '-' }} · {{ fromNow(meta.updatedAt) }}</span>
          </div>
          <div class="editor-status__right">
            <span class="badge" :class="dirty ? 'badge--warn' : 'badge--ok'">{{ dirty ? '未保存' : '已保存' }}</span>
            <span>Markdown</span>
            <span>UTF-8</span>
          </div>
        </div>
      </template>

      <div v-else class="notes-welcome">
        <h2>Pier 共享笔记</h2>
        <p>
          所有笔记以 Markdown 文件保存在主机 <code>data/notes</code> 目录，<br />
          局域网成员打开同一地址即可共同查看与编辑，无需登录。
        </p>
        <el-button type="primary" @click="createNote">新建笔记</el-button>
        <p v-if="notes.length" class="muted">{{ notes.length }} 篇笔记 · {{ tags.length }} 个标签 · 快捷键 Ctrl+S 保存</p>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  createNote as apiCreateNote,
  deleteNote as apiDeleteNote,
  getNote,
  listNotes,
  noteExportUrl,
  updateNote,
  uploadAsset,
} from '../api'
import { useIdentity } from '../composables/useIdentity'
import { fromNow } from '../utils/time'
import { renderMarkdown } from '../utils/markdown'

const { nick } = useIdentity()
const route = useRoute()
const router = useRouter()

const notes = ref([])
const tags = ref([])
const keyword = ref('')
const activeTag = ref('')
const selectedId = ref('')
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const conflict = ref(null)
const previewMode = ref('split')
const textareaRef = ref(null)
const fileInputRef = ref(null)
const cursor = reactive({ line: 1, col: 1 })

const draft = reactive({ title: '', tagsText: '', content: '' })
const meta = reactive({ author: '', editor: '', createdAt: '', updatedAt: '' })

const previewHtml = computed(() => renderMarkdown(draft.content))
const lineCount = computed(() => draft.content.split('\n').length)

let pollTimer = null
let loadTimer = null

function splitTags(text) {
  return String(text || '')
    .split(/[,，;；]/)
    .map((item) => item.trim().replace(/^#/, ''))
    .filter(Boolean)
}

function errorMessage(error) {
  return error?.response?.data?.msg || error?.response?.data?.message || error?.message || '未知错误'
}

function updateCursor() {
  const element = textareaRef.value
  if (!element) {
    return
  }
  const position = element.selectionStart || 0
  const before = draft.content.slice(0, position)
  const lines = before.split('\n')
  cursor.line = lines.length
  cursor.col = lines[lines.length - 1].length + 1
}

async function loadList(silent = false) {
  if (!silent) {
    loading.value = true
  }
  try {
    const data = await listNotes({ keyword: keyword.value.trim(), tag: activeTag.value })
    notes.value = data.list || []
    tags.value = data.tags || []
  } catch (error) {
    if (!silent) {
      ElMessage.error(`加载笔记失败：${errorMessage(error)}`)
    }
  } finally {
    loading.value = false
  }
}

function debouncedLoad() {
  clearTimeout(loadTimer)
  loadTimer = setTimeout(() => loadList(true), 260)
}

function toggleTag(name) {
  activeTag.value = activeTag.value === name ? '' : name
  loadList(true)
}

function syncQuery(id) {
  const query = { ...route.query }
  if (id) {
    query.note = id
  } else {
    delete query.note
  }
  router.replace({ path: route.path, query })
}

function applyNote(note) {
  selectedId.value = note.id
  draft.title = note.title || ''
  draft.tagsText = (note.tags || []).join(', ')
  draft.content = note.content || ''
  meta.author = note.author || ''
  meta.editor = note.editor || ''
  meta.createdAt = note.created_at || ''
  meta.updatedAt = note.updated_at || ''
  dirty.value = false
  conflict.value = null
  cursor.line = 1
  cursor.col = 1
}

async function loadNote(id) {
  try {
    const note = await getNote(id)
    applyNote(note)
  } catch (error) {
    selectedId.value = ''
    ElMessage.error(`打开笔记失败：${errorMessage(error)}`)
  }
}

async function openNote(id) {
  if (id === selectedId.value) {
    return
  }
  if (dirty.value) {
    try {
      await ElMessageBox.confirm('当前笔记有未保存的修改，切换后会丢失，是否继续？', '提示', {
        confirmButtonText: '继续切换',
        cancelButtonText: '取消',
        type: 'warning',
      })
    } catch (error) {
      return
    }
  }
  await loadNote(id)
  syncQuery(id)
}

async function createNote() {
  try {
    const note = await apiCreateNote({
      title: '未命名笔记',
      author: nick.value,
      tags: [],
      content: '## 小标题\n\n在这里写内容，支持 **Markdown** 与 `代码`。\n',
    })
    await loadList(true)
    applyNote(note)
    syncQuery(note.id)
    ElMessage.success('已新建笔记')
    await nextTick()
    textareaRef.value?.focus()
  } catch (error) {
    ElMessage.error(`新建失败：${errorMessage(error)}`)
  }
}

function markDirty() {
  dirty.value = true
}

async function saveNote() {
  if (!selectedId.value) {
    return
  }
  saving.value = true
  try {
    const note = await updateNote(selectedId.value, {
      title: draft.title.trim() || '未命名笔记',
      tags: splitTags(draft.tagsText),
      content: draft.content,
      author: nick.value,
    })
    meta.author = note.author || meta.author
    meta.editor = note.editor || nick.value
    meta.createdAt = note.created_at || meta.createdAt
    meta.updatedAt = note.updated_at || meta.updatedAt
    draft.title = note.title
    draft.tagsText = (note.tags || []).join(', ')
    dirty.value = false
    conflict.value = null
    await loadList(true)
    ElMessage.success('已保存')
  } catch (error) {
    ElMessage.error(`保存失败：${errorMessage(error)}`)
  } finally {
    saving.value = false
  }
}

async function removeNote() {
  if (!selectedId.value) {
    return
  }
  try {
    await ElMessageBox.confirm(`确定删除「${draft.title}」？删除后无法恢复。`, '删除笔记', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch (error) {
    return
  }
  try {
    await apiDeleteNote(selectedId.value)
    selectedId.value = ''
    draft.title = ''
    draft.tagsText = ''
    draft.content = ''
    dirty.value = false
    syncQuery('')
    await loadList(true)
    ElMessage.success('已删除')
  } catch (error) {
    ElMessage.error(`删除失败：${errorMessage(error)}`)
  }
}

function exportNote() {
  if (!selectedId.value) {
    return
  }
  window.open(noteExportUrl(selectedId.value), '_blank')
}

async function reloadLatest() {
  if (!selectedId.value) {
    return
  }
  await loadNote(selectedId.value)
  ElMessage.success('已载入最新内容')
}

function wrapSelection(before, after, placeholder) {
  const element = textareaRef.value
  if (!element) {
    return
  }
  const start = element.selectionStart
  const end = element.selectionEnd
  const selected = draft.content.slice(start, end) || placeholder
  draft.content = draft.content.slice(0, start) + before + selected + after + draft.content.slice(end)
  markDirty()
  nextTick(() => {
    element.focus()
    element.setSelectionRange(start + before.length, start + before.length + selected.length)
    updateCursor()
  })
}

function insertLinePrefix(prefix) {
  const element = textareaRef.value
  if (!element) {
    return
  }
  const start = element.selectionStart
  const lineStart = draft.content.lastIndexOf('\n', start - 1) + 1
  draft.content = draft.content.slice(0, lineStart) + prefix + draft.content.slice(lineStart)
  markDirty()
  nextTick(() => {
    element.focus()
    element.setSelectionRange(start + prefix.length, start + prefix.length)
    updateCursor()
  })
}

function insertLink() {
  wrapSelection('[', '](https://)', '链接文字')
}

function insertCodeBlock() {
  const element = textareaRef.value
  if (!element) {
    return
  }
  const start = element.selectionStart
  const block = '\n```bash\n# 命令\n```\n'
  draft.content = draft.content.slice(0, start) + block + draft.content.slice(start)
  markDirty()
  nextTick(() => {
    element.focus()
    element.setSelectionRange(start + block.length, start + block.length)
    updateCursor()
  })
}

function insertTable() {
  const element = textareaRef.value
  if (!element) {
    return
  }
  const start = element.selectionStart
  const table = '\n| 列 1 | 列 2 |\n| --- | --- |\n| 内容 | 内容 |\n'
  draft.content = draft.content.slice(0, start) + table + draft.content.slice(start)
  markDirty()
  nextTick(() => {
    element.focus()
    element.setSelectionRange(start + table.length, start + table.length)
    updateCursor()
  })
}

function pickImage() {
  fileInputRef.value?.click()
}

function onFileChange(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (file) {
    uploadAndInsertImage(file)
  }
}

function onPaste(event) {
  const items = event.clipboardData?.items
  if (!items) {
    return
  }
  for (const item of items) {
    if (item.type && item.type.startsWith('image/')) {
      const file = item.getAsFile()
      if (file) {
        event.preventDefault()
        uploadAndInsertImage(file)
        return
      }
    }
  }
}

async function uploadAndInsertImage(file) {
  try {
    const data = await uploadAsset(file)
    insertImage(data.url)
    ElMessage.success('图片已插入')
  } catch (error) {
    ElMessage.error(`图片上传失败：${errorMessage(error)}`)
  }
}

function insertImage(url) {
  const markdown = `![图片](${url})`
  const element = textareaRef.value
  if (!element) {
    draft.content = draft.content ? `${draft.content}\n${markdown}\n` : `${markdown}\n`
    markDirty()
    return
  }
  const start = element.selectionStart
  draft.content = draft.content.slice(0, start) + markdown + draft.content.slice(start)
  markDirty()
  nextTick(() => {
    element.focus()
    element.setSelectionRange(start + markdown.length, start + markdown.length)
    updateCursor()
  })
}

function onKeydown(event) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
    event.preventDefault()
    if (selectedId.value) {
      saveNote()
    }
  }
}

async function pollChanges() {
  if (saving.value) {
    return
  }
  try {
    const data = await listNotes({ keyword: keyword.value.trim(), tag: activeTag.value })
    notes.value = data.list || []
    tags.value = data.tags || []
    if (!selectedId.value) {
      return
    }
    const current = (data.list || []).find((item) => item.id === selectedId.value)
    if (!current || !current.updated_at) {
      return
    }
    if (current.updated_at === meta.updatedAt) {
      return
    }
    if (!dirty.value) {
      await loadNote(selectedId.value)
      ElMessage.info(`${current.editor || current.author || '其他成员'} 更新了这篇笔记，已同步`)
    } else {
      conflict.value = { editor: current.editor || current.author || '其他成员', updatedAt: current.updated_at }
    }
  } catch (error) {
    // 轮询失败静默处理
  }
}

onMounted(async () => {
  await loadList()
  const initial = typeof route.query.note === 'string' ? route.query.note : ''
  if (initial) {
    await loadNote(initial)
    if (!selectedId.value) {
      syncQuery('')
    }
  }
  pollTimer = setInterval(pollChanges, 5000)
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  clearInterval(pollTimer)
  clearTimeout(loadTimer)
  window.removeEventListener('keydown', onKeydown)
})
</script>
