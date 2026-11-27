import { ref, watch } from 'vue'

const STORAGE_KEY = 'pier.nick'

function randomNick() {
  return `成员${Math.floor(1000 + Math.random() * 9000)}`
}

function readNick() {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved && saved.trim()) {
      return saved.trim()
    }
  } catch (error) {
    // localStorage 不可用时退回随机昵称
  }
  const generated = randomNick()
  try {
    localStorage.setItem(STORAGE_KEY, generated)
  } catch (error) {
    // 忽略
  }
  return generated
}

const nick = ref(readNick())

watch(nick, (value) => {
  const cleaned = String(value || '').trim()
  if (!cleaned) {
    return
  }
  try {
    localStorage.setItem(STORAGE_KEY, cleaned)
  } catch (error) {
    // 忽略
  }
})

export function useIdentity() {
  return { nick }
}
