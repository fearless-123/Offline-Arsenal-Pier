const MINUTE = 60 * 1000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

export function fromNow(value) {
  if (!value) {
    return '刚刚'
  }
  const time = new Date(value).getTime()
  if (Number.isNaN(time)) {
    return value
  }
  const diff = Date.now() - time
  if (diff < MINUTE) {
    return '刚刚'
  }
  if (diff < HOUR) {
    return `${Math.floor(diff / MINUTE)} 分钟前`
  }
  if (diff < DAY) {
    return `${Math.floor(diff / HOUR)} 小时前`
  }
  if (diff < 7 * DAY) {
    return `${Math.floor(diff / DAY)} 天前`
  }
  return formatDateTime(value)
}

export function formatDateTime(value) {
  if (!value) {
    return '-'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  const pad = (n) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function formatDuration(seconds) {
  const total = Number(seconds) || 0
  if (total < 60) {
    return `${total} 秒`
  }
  if (total < 3600) {
    return `${Math.floor(total / 60)} 分钟`
  }
  const hours = Math.floor(total / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  return `${hours} 小时 ${minutes} 分钟`
}

export function formatNumber(value) {
  return new Intl.NumberFormat('zh-CN').format(Number(value) || 0)
}
