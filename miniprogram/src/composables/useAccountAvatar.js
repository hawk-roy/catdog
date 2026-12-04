import { ref } from 'vue'
import { onUnload } from '@dcloudio/uni-app'
import { accountAvatarPath, downloadAccountAvatar } from '../services/profile.js'
import { getSession } from '../services/session.js'

export function useAccountAvatar() {
  const avatarUrl = ref('')
  let account = null
  let requestId = 0

  async function refreshAvatar(session) {
    const user = session.user
    const id = ++requestId
    if (account !== user) {
      account = user
      avatarUrl.value = ''
    }

    const url = user.avatarUrl
    if (url !== accountAvatarPath) {
      avatarUrl.value = typeof url === 'string' && url.startsWith('https://') ? url : ''
      return
    }
    if (avatarUrl.value) return

    try {
      const file = await downloadAccountAvatar(session.accessToken)
      if (id === requestId && getSession() === session && session.user === user) {
        avatarUrl.value = file
      }
    } catch {
      // Keep the default avatar visible. The next visit can retry the download.
    }
  }

  function clearAvatar() {
    requestId++
    account = null
    avatarUrl.value = ''
  }

  function handleAvatarError(event) {
    const source = event.currentTarget?.dataset?.source
    if (source && source === avatarUrl.value) avatarUrl.value = ''
  }

  onUnload(clearAvatar)
  return { avatarUrl, refreshAvatar, clearAvatar, handleAvatarError }
}
