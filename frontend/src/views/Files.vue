<template>
  <section class="page-stack">
    <section class="panel">
      <div class="page-head">
        <div>
          <h1>文件交换</h1>
          <p>局域网内可信成员上传/下载任意文件，不校验内容，保存在 <code>{{ filesDir }}</code>。</p>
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
            <a class="toolbar-btn" :href="item.url" :download="item.name" title="下载">⬇ 下载</a>
            <el-button size="small" type="danger" text @click="removeFile(item)">删除</el-button>
          </div>
        </div>
      </div>
    </section>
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

const totalSize = computed(() => files.value.reduce((sum, item) => sum + (item.size || 0), 0))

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
</style>
