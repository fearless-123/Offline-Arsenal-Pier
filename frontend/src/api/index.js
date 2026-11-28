import axios from 'axios'

const api = axios.create({ baseURL: '/api/v1', timeout: 60000 })
const agentApi = axios.create({ baseURL: '/opencode', timeout: 60000 })

function unwrap(response) {
  return response?.data?.data
}

/* ------------------------------ 知识库 ------------------------------ */

export async function searchEntries(params) {
  const response = await api.get('/entries', { params })
  return { ...(response?.data?.data || {}), index: response?.data?.index || null }
}

export async function fetchEntry(id) {
  return unwrap(await api.get(`/entries/${id}`))
}

export async function fetchSources() {
  return unwrap(await api.get('/sources')) || []
}

export async function fetchTags() {
  return unwrap(await api.get('/tags')) || []
}

export async function fetchStats() {
  const response = await api.get('/stats')
  return { ...(response?.data?.data || {}), index: response?.data?.index || null }
}

export async function fetchIndexStatus() {
  return unwrap(await api.get('/index/status')) || {}
}

/* ------------------------------ 共享笔记 ------------------------------ */

export async function listNotes(params) {
  const data = await unwrap(await api.get('/notes', { params }))
  return data || { list: [], total: 0, tags: [] }
}

export async function getNote(id) {
  return unwrap(await api.get(`/notes/${id}`))
}

export async function createNote(payload) {
  return unwrap(await api.post('/notes', payload))
}

export async function updateNote(id, payload) {
  return unwrap(await api.put(`/notes/${id}`, payload))
}

export async function deleteNote(id) {
  const response = await api.delete(`/notes/${id}`)
  return response?.data
}

export function noteExportUrl(id) {
  return `/api/v1/notes/${id}/export`
}

export async function uploadAsset(file) {
  const form = new FormData()
  form.append('file', file)
  const response = await api.post('/assets/upload', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  if (response?.data?.code !== 200) {
    throw new Error(response?.data?.msg || '上传失败')
  }
  return response.data.data
}

export async function uploadExchangeFile(file) {
  const form = new FormData()
  form.append('file', file)
  const response = await api.post('/files/upload', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  if (response?.data?.code !== 200) {
    throw new Error(response?.data?.msg || '上传失败')
  }
  return response.data.data
}

export async function listExchangeFiles() {
  return unwrap(await api.get('/files')) || []
}

export async function deleteExchangeFile(name) {
  const response = await api.delete(`/files/${encodeURIComponent(name)}`)
  return response?.data
}

/* ------------------------------ 系统与设置 ------------------------------ */

export async function fetchSystemInfo() {
  return unwrap(await api.get('/system/info')) || {}
}

export async function updateSources(sources) {
  const response = await api.put('/system/sources', { sources })
  return response?.data
}

export async function checkDir(path) {
  return unwrap(await api.get('/system/check-dir', { params: { path } })) || { exists: false }
}

export async function rebuildIndex() {
  const response = await api.post('/system/reindex')
  return response?.data
}

/* ------------------------------ POC 仓库 ------------------------------ */

function repoResult(response, fallback) {
  const body = response?.data
  if (body?.code && body.code !== 200) {
    throw new Error(body.msg || fallback)
  }
  return body?.data
}

export async function fetchRepos() {
  return repoResult(await api.get('/repos'), '获取仓库列表失败') || []
}

export async function addRepo(payload) {
  return repoResult(await api.post('/repos/add', payload), '添加仓库失败')
}

export async function updateRepo(path) {
  return repoResult(await api.post('/repos/update', { path }), '更新失败')
}

export async function updateAllRepos() {
  return repoResult(await api.post('/repos/update-all'), '更新失败') || []
}

export async function fetchRepoPresets() {
  return repoResult(await api.get('/repos/presets'), '获取预设失败') || []
}

/* ------------------------------ 内嵌 Agent ------------------------------ */

export async function fetchAgentStatus() {
  return unwrap(await api.get('/agent/status')) || {}
}

export async function fetchAgentConfig() {
  return unwrap(await api.get('/agent/config')) || {}
}

export async function updateAgentConfig(payload) {
  const response = await api.post('/agent/config', payload)
  return response?.data
}

export async function fetchProviderModels(payload) {
  const response = await api.post('/agent/models', payload)
  if (response?.data?.code !== 200) {
    throw new Error(response?.data?.msg || '获取模型失败')
  }
  return response.data.data
}

export async function testProviderModel(payload) {
  const response = await api.post('/agent/test-model', payload)
  if (response?.data?.code !== 200) {
    throw new Error(response?.data?.msg || '测试失败')
  }
  return response.data.data
}

export async function setSessionModel(id, modelRef) {
  await agentApi.post(`/api/session/${id}/model`, { model: modelRef })
}

export async function listPermissions(id) {
  const data = await unwrap(await agentApi.get(`/api/session/${id}/permission`))
  return data || []
}

export async function replyPermission(id, requestID, reply) {
  await agentApi.post(`/api/session/${id}/permission/${requestID}/reply`, { reply })
}

export async function restartAgent() {
  const response = await api.post('/agent/restart')
  return response?.data
}

/* ------------------------- opencode harness 原始 API ------------------------- */

export async function listSessions() {
  const data = await unwrap(await agentApi.get('/api/session', { params: { limit: 50 } }))
  return data || []
}

export async function createSession(payload = {}) {
  const data = await unwrap(await agentApi.post('/api/session', payload))
  return data
}

export async function deleteSession(id) {
  await agentApi.delete(`/session/${id}`)
}

export async function listMessages(id) {
  const data = await unwrap(await agentApi.get(`/api/session/${id}/message`))
  return data || []
}

export async function sendPrompt(id, text) {
  return unwrap(await agentApi.post(`/api/session/${id}/prompt`, { prompt: { text } }))
}

export async function interruptSession(id) {
  await agentApi.post(`/api/session/${id}/interrupt`)
}

export async function listModels() {
  const data = await unwrap(await agentApi.get('/api/model'))
  return data || []
}

export async function listAgents() {
  const data = await unwrap(await agentApi.get('/api/agent'))
  return data || []
}

export function agentEventUrl() {
  return '/opencode/api/event'
}

export { api, agentApi }
