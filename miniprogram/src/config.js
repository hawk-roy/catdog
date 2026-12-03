export const apiBaseUrl = 'http://127.0.0.1:8080'
export const agreementVersion = 'v1'
export const privacyVersion = 'v1'
export const userAgreementUrl = ''

const localApiOrigin = /^http:\/\/(?:127\.0\.0\.1|localhost|\[::1\])(?::\d{1,5})?\/?$/i

export function isLocalWeChatDevelopment() {
  // #ifdef MP-WEIXIN
  return localApiOrigin.test(apiBaseUrl) && uni.getAccountInfoSync?.()?.miniProgram?.envVersion === 'develop'
  // #endif
  // #ifndef MP-WEIXIN
  return false
  // #endif
}
