import { apiBaseUrl, isLocalWeChatDevelopment } from '../config.js'

export function apiUrl(path) {
  if (!apiBaseUrl.startsWith('https://') && !isLocalWeChatDevelopment()) {
    throw { code: 'API_CONFIGURATION_ERROR' }
  }
  return `${apiBaseUrl.replace(/\/+$/, '')}${path}`
}

export function request(method, path, data, accessToken, headers = {}) {
  return new Promise((resolve, reject) => {
    const header = { 'content-type': 'application/json', ...headers }
    if (accessToken) {
      header.Authorization = `Bearer ${accessToken}`
    }
    uni.request({
      url: apiUrl(path),
      method,
      header,
      data,
      timeout: 10000,
      success(response) {
        if (response.statusCode >= 200 && response.statusCode < 300) {
          resolve(response.data)
          return
        }
        reject(response.data?.error || { code: 'API_ERROR', statusCode: response.statusCode })
      },
      fail() {
        reject({ code: 'NETWORK_ERROR' })
      },
    })
  })
}
