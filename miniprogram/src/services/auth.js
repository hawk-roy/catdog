import { request } from './request.js'

function getWeChatLoginCode() {
  // #ifdef MP-WEIXIN
  return new Promise((resolve, reject) => {
    uni.login({
      success({ code }) {
        if (code) {
          resolve(code)
        } else {
          reject({ code: 'WECHAT_LOGIN_FAILED' })
        }
      },
      fail() {
        reject({ code: 'WECHAT_LOGIN_FAILED' })
      },
    })
  })
  // #endif
  // #ifndef MP-WEIXIN
  return Promise.reject({ code: 'WECHAT_LOGIN_FAILED' })
  // #endif
}

export async function login(fields) {
  const loginCode = await getWeChatLoginCode()
  const session = await request('POST', '/v1/auth/wechat', { loginCode, ...fields })
  if (!session || !session.accessToken || !session.user ||
      !Number.isFinite(session.expiresIn) || session.expiresIn <= 0) {
    throw { code: 'API_ERROR' }
  }
  return { ...session, expiresAt: Date.now() + session.expiresIn * 1000 }
}

export function logout(accessToken) {
  return request('POST', '/v1/auth/logout', undefined, accessToken)
}
