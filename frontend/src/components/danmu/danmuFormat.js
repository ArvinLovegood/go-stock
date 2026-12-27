const AVATAR_COLORS = ['#36cfc9', '#1677ff', '#722ed1', '#eb2f96', '#fa8c16', '#52c41a', '#f97316', '#13c2c2']

export function formatTime(ts) {
  const d = ts instanceof Date ? ts : new Date(Number(ts) || Date.now())
  const p = (n) => String(n).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}`
}

export function avatarChar(name) {
  const s = String(name || '').trim()
  return s ? s[0].toUpperCase() : '?'
}

export function avatarColor(name) {
  const s = String(name || '')
  let h = 0
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) >>> 0
  return AVATAR_COLORS[h % AVATAR_COLORS.length]
}
