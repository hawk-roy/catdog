import { apiUrl, request } from './request.js'

export const accountAvatarPath = '/v1/account/avatar'
export const defaultAccountAvatar = '/static/default-account-avatar.png'
const profilePath = '/v1/account/profile'

export function localNickname(userId) {
  try {
    const nickname = uni.getStorageSync(`catdog:profile-nickname:${userId}`)
    return typeof nickname === 'string' ? nickname : ''
  } catch {
    return ''
  }
}

export async function saveProfile(nickname, avatarPath, session) {
  const profile = avatarPath
    ? await uploadProfile(nickname, avatarPath, session.accessToken)
    : await request('POST', profilePath, { nickname }, session.accessToken)
  if (profile?.userId !== session.user.userId || typeof profile.nickname !== 'string') {
    throw { code: 'API_ERROR' }
  }
  return profile
}

function uploadProfile(nickname, filePath, accessToken) {
  return new Promise((resolve, reject) => {
    uni.uploadFile({
      url: apiUrl(profilePath),
      filePath,
      name: 'avatar',
      formData: { nickname },
      header: { Authorization: `Bearer ${accessToken}` },
      timeout: 20000,
      success({ statusCode, data }) {
        let body = data
        if (typeof body === 'string') {
          try {
            body = JSON.parse(body)
          } catch {
            body = null
          }
        }
        if (statusCode === 200) {
          resolve(body)
          return
        }
        const code = { 401: 'UNAUTHENTICATED', 413: 'AVATAR_TOO_LARGE' }[statusCode] || 'API_ERROR'
        reject(body?.error || { code, statusCode })
      },
      fail: () => reject({ code: 'NETWORK_ERROR' }),
    })
  })
}

export function downloadAccountAvatar(accessToken) {
  return new Promise((resolve, reject) => {
    uni.downloadFile({
      url: apiUrl(accountAvatarPath),
      header: { Authorization: `Bearer ${accessToken}` },
      timeout: 10000,
      success({ statusCode, tempFilePath }) {
        if (statusCode === 200 && tempFilePath) {
          resolve(tempFilePath)
        } else {
          reject({ code: statusCode === 401 ? 'UNAUTHENTICATED' : 'API_ERROR' })
        }
      },
      fail: () => reject({ code: 'NETWORK_ERROR' }),
    })
  })
}
