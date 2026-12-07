import { reactive, watch } from 'vue'
import { onHide, onShow, onUnload } from '@dcloudio/uni-app'
import { fetchTrackerSnapshot, normalizeTrackerSnapshot } from '../services/location.js'
import { getSession } from '../services/session.js'

const refreshInterval = 5000

export function useTrackerSummaries({ deviceIds, onUnauthenticated }) {
  const summaries = reactive(new Map())
  let visible = false
  let refreshing = false
  let version = 0
  let timer
  let summarySession = null

  function stop() {
    visible = false
    version++
    clearTimeout(timer)
    summaries.clear()
    summarySession = null
  }

  async function refresh() {
    if (!visible || refreshing) return
    clearTimeout(timer)
    const session = getSession()
    if (session !== summarySession) {
      summaries.clear()
      summarySession = session
    }
    if (!session) return

    const ids = [...new Set(deviceIds().filter(Boolean))]
    if (!ids.length) return
    const requestVersion = version
    const isCurrent = () => visible && version === requestVersion && getSession() === session
    refreshing = true
    try {
      await Promise.all(ids.map(async (deviceId) => {
        try {
          const result = await fetchTrackerSnapshot({ deviceId, accessToken: session.accessToken })
          if (!isCurrent()) return
          const { status, batteryPct, position } = normalizeTrackerSnapshot(result)
          if (status) {
            summaries.set(deviceId, { connectionStatus: status, batteryPct, lastSeenAt: position?.recordedAt ?? null })
          } else {
            summaries.delete(deviceId)
          }
        } catch (failure) {
          if (!isCurrent()) return
          summaries.delete(deviceId)
          if (failure?.code === 'UNAUTHENTICATED') {
            stop()
            onUnauthenticated()
          }
        }
      }))
    } finally {
      refreshing = false
      if (visible) {
        timer = setTimeout(refresh, isCurrent() ? refreshInterval : 0)
      }
    }
  }

  watch(deviceIds, (ids) => {
    version++
    clearTimeout(timer)
    const currentIds = new Set(ids)
    for (const id of summaries.keys()) {
      if (!currentIds.has(id)) summaries.delete(id)
    }
    refresh()
  })
  onShow(() => {
    visible = true
    refresh()
  })
  onHide(stop)
  onUnload(stop)

  function summaryFor(deviceId) {
    return summarySession === getSession() ? summaries.get(deviceId) : undefined
  }

  return { summaryFor }
}
