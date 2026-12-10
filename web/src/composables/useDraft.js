const PREFIX = 'bt:draft:'

export function saveDraft(key, data) {
  if (!key) return
  try {
    sessionStorage.setItem(PREFIX + key, JSON.stringify({ v: 1, savedAt: Date.now(), data }))
  } catch {
    /* ignore quota errors */
  }
}

export function loadDraft(key) {
  if (!key) return null
  try {
    const raw = sessionStorage.getItem(PREFIX + key)
    if (!raw) return null
    const parsed = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object') return null
    return parsed
  } catch {
    return null
  }
}

export function clearDraft(key) {
  if (!key) return
  try {
    sessionStorage.removeItem(PREFIX + key)
  } catch {
    /* ignore */
  }
}

export function snapshotJson(value) {
  try {
    return JSON.stringify(value)
  } catch {
    return ''
  }
}
