<template>
  <section class="page-stack">
    <section class="panel">
      <div class="page-head">
        <div>
          <h1>文件交换</h1>
          <p>局域网内可信成员上传/下载任意文件，不校验内容，保存在 <code>{{ filesDir }}</code>。支持图片 / PDF / 文本 / 音视频预览。</p>
        </div>
        <div class="page-head__stats">
          <span>{{ files.length }} 个文件</span>
          <span>{{ formatBytes(totalSize) }}</span>
        </div>
      </div>

      <div class="files-actions">
        <input
          ref="fileInputRef"
          type="file"
          multiple
          style="display: none"
          @change="onFilesChosen"
        />
        <el-button type="primary" :loading="uploading" @click="pickFiles">上传文件</el-button>
        <el-button @click="loadFiles">刷新</el-button>
        <span v-if="uploading" class="muted">正在上传…</span>
      </div>
    </section>

    <section class="panel">
      <div class="list-head">
        <div>
          <h2>文件列表</h2>
          <p>{{ loading ? '加载中…' : `共 ${files.length} 个文件` }}</p>
        </div>
      </div>

      <div v-if="!loading && !files.length" class="state-box">
        还没有文件，点「上传文件」开始交换。
      </div>

      <div v-else class="file-list">
        <div v-for="item in files" :key="item.name" class="file-row">
          <div class="file-row__main">
            <span class="file-row__icon">📄</span>
            <div>
              <div class="file-row__name mono">{{ item.name }}</div>
              <div class="muted">{{ item.uploaded_at }} · {{ formatBytes(item.size) }}</div>
            </div>
          </div>
          <div class="file-row__actions">
            <button v-if="previewType(item.name)" class="toolbar-btn" type="button" @click="openPreview(item)">预览</button>
            <a class="toolbar-btn" :href="item.url" :download="item.name" title="下载">下载</a>
            <el-button size="small" type="danger" text @click="removeFile(item)">删除</el-button>
          </div>
        </div>
      </div>
    </section>

    <el-dialog
      v-model="preview.show"
      :title="preview.name || '预览'"
      width="80%"
      top="5vh"
      :append-to-body="true"
    >
      <div class="preview-body">
        <img v-if="preview.type === 'image'" :src="preview.url" :alt="preview.name" class="preview-img" />
        <iframe v-else-if="preview.type === 'pdf'" :src="preview.url" class="preview-frame" />
        <video v-else-if="preview.type === 'video'" :src="preview.url" controls class="preview-media" />
        <audio v-else-if="preview.type === 'audio'" :src="preview.url" controls class="preview-audio" />
        <pre v-else-if="preview.type === 'text'" class="preview-text">{{ preview.text }}</pre>
        <div v-else class="state-box">该类型暂不支持预览，请下载后查看。</div>
      </div>
    </el-dialog>
  </section>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { listExchangeFiles, uploadExchangeFile, deleteExchangeFile } from '../api'

const files = ref([])
const loading = ref(false)
const uploading = ref(false)
const fileInputRef = ref(null)
const filesDir = '/data/files'

const preview = ref({ show: false, type: '', name: '', url: '', text: '' })

const totalSize = computed(() => files.value.reduce((sum, item) => sum + (item.size || 0), 0))

const IMAGE_EXT = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'bmp', 'ico']
const VIDEO_EXT = ['mp4', 'webm', 'mov', 'm4v']
const AUDIO_EXT = ['mp3', 'wav', 'ogg', 'flac', 'm4a']
const TEXT_EXT = ['txt', 'md', 'markdown', 'json', 'log', 'csv', 'xml', 'html', 'htm', 'css', 'js', 'ts', 'py', 'go', 'c', 'cpp', 'h', 'java', 'sh', 'bat', 'ps1', 'yml', 'yaml', 'ini', 'conf', 'sql']

function previewType(name = '') {
  const ext = (name.split('.').pop() || '').toLowerCase()
  if (IMAGE_EXT.includes(ext)) return 'image'
  if (VIDEO_EXT.includes(ext)) return 'video'
  if (AUDIO_EXT.includes(ext)) return 'audio'
  if (ext === 'pdf') return 'pdf'
  if (TEXT_EXT.includes(ext)) return 'text'
  return ''
}

function formatBytes(bytes = 0) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`
}

async function loadFiles() {
  loading.value = true
  try {
    files.value = (await listExchangeFiles()) || []
  } catch (error) {
    ElMessage.error(`加载失败：${error?.message || error}`)
  } finally {
    loading.value = false
  }
}

function pickFiles() {
  fileInputRef.value?.click()
}

async function onFilesChosen(event) {
  const list = event.target.files
  event.target.value = ''
  if (!list || !list.length) return
  uploading.value = true
  let ok = 0
  for (const file of list) {
    try {
      await uploadExchangeFile(file)
      ok += 1
    } catch (error) {
      ElMessage.error(`${file.name} 上传失败：${error?.message || error}`)
    }
  }
  uploading.value = false
  if (ok) ElMessage.success(`已上传 ${ok} 个文件`)
  await loadFiles()
}

async function openPreview(item) {
  const type = previewType(item.name)
  preview.value = { show: true, type, name: item.name, url: `${item.url}?inline=1`, text: '' }
  if (type === 'text') {
    try {
      const resp = await fetch(preview.value.url)
      const text = await resp.text()
      preview.value.text = text.length > 500000 ? `${text.slice(0, 500000)}\n…（内容过长，已截断）` : text
    } catch (error) {
      preview.value.text = `加载失败：${error}`
    }
  }
}

async function removeFile(item) {
  try {
    await ElMessageBox.confirm(`确定删除「${item.name}」？`, '删除文件', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    await deleteExchangeFile(item.name)
    ElMessage.success('已删除')
    await loadFiles()
  } catch (error) {
    ElMessage.error(`删除失败：${error?.message || error}`)
  }
}

onMounted(loadFiles)
</script>

<style scoped>
.files-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}
.file-list {
  display: flex;
  flex-direction: column;
}
.file-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 4px;
  border-bottom: 1px solid var(--line, #e5e7eb);
}
.file-row:last-child {
  border-bottom: 0;
}
.file-row__main {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.file-row__icon {
  font-size: 20px;
}
.file-row__name {
  font-size: 14px;
  font-weight: 600;
  word-break: break-all;
}
.file-row__actions {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-shrink: 0;
}
.file-row__actions a {
  color: var(--accent, #007acc);
  text-decoration: none;
  font-size: 13px;
}
.file-row__actions a:hover {
  text-decoration: underline;
}
.toolbar-btn {
  border: 0;
  background: transparent;
  color: var(--accent, #007acc);
  font-size: 13px;
  cursor: pointer;
  padding: 0;
}
.toolbar-btn:hover {
  text-decoration: underline;
}
.preview-body {
  display: flex;
  justify-content: center;
  min-height: 320px;
  max-height: 72vh;
  overflow: auto;
  background: #f8f9fa;
  border-radius: 6px;
}
.preview-img {
  max-width: 100%;
  max-height: 70vh;
  object-fit: contain;
}
.preview-frame {
  width: 100%;
  height: 72vh;
  border: 0;
}
.preview-media {
  max-width: 100%;
  max-height: 70vh;
}
.preview-audio {
  margin: auto;
  width: 100%;
  max-width: 480px;
}
.preview-text {
  width: 100%;
  margin: 0;
  padding: 16px;
  font-family: Consolas, "Courier New", monospace;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
  color: #1f2328;
}
</style>
