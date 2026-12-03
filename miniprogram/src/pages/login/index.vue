<template>
  <view class="screen" :style="{ paddingTop: `${topInset}px` }">
    <view class="brand">
      <text class="wordmark">CATDOG</text>
      <text class="brand-name">喵汪科学</text>
    </view>

    <view class="illustration" aria-hidden="true">
      <image class="illustration-source" src="/static/login-prototype.png" mode="widthFix" />
    </view>

    <view class="card">
      <view class="card-title">{{ mode === 'signedIn' ? '已登录' : '欢迎登录' }}</view>
      <!-- #ifdef MP-WEIXIN -->
      <view v-if="mode === 'signedIn'">
        <view v-if="displayName" class="profile-name">{{ displayName }}</view>
        <button class="button secondary" :loading="busy" :disabled="busy" @tap="endSession">退出登录</button>
      </view>
      <template v-else>
        <button class="button login-button" :loading="busy" :disabled="busy" @tap="submitLogin">
          <view v-if="!busy" class="wechat-mark" aria-hidden="true">
            <view class="wechat-bubble wechat-bubble-large" />
            <view class="wechat-bubble wechat-bubble-small" />
          </view>
          <text>微信一键登录</text>
        </button>
      </template>
      <template v-if="!consentDialogVisible">
        <view v-if="error" class="error" aria-live="polite">{{ error }}</view>
        <view v-if="requestId" class="request-id">请求编号 {{ requestId }}</view>
      </template>
      <!-- #endif -->
      <!-- #ifndef MP-WEIXIN -->
      <view class="profile-name">当前请在微信小程序中登录。</view>
      <!-- #endif -->
    </view>

    <view class="footer-art" aria-hidden="true">
      <view class="footer-art-crop">
        <image class="footer-art-source" src="/static/login-prototype.png" mode="widthFix" />
      </view>
    </view>

    <!-- #ifdef MP-WEIXIN -->
    <view v-if="consentDialogVisible" class="consent-overlay">
      <view class="consent-dialog" role="dialog" aria-label="登录前请确认">
        <view class="card-title">登录前请确认</view>
        <view class="consent-description">
          <text>请阅读</text>
          <text v-if="localConsent" class="policy" role="link" @tap="openLocalConsent">《本地联调说明》</text>
          <template v-else>
            <text class="policy" role="link" @tap="openAgreement">《用户协议》</text>
            <text>和</text>
            <text class="policy" role="link" @tap="openPrivacyPolicy">《隐私政策》</text>
          </template>
          <text>，同意后即可登录。</text>
        </view>
        <view v-if="!policyAvailable" class="error">协议暂不可用，请稍后重试。</view>
        <view v-if="error" class="error" aria-live="polite">{{ error }}</view>
        <view v-if="requestId" class="request-id">请求编号 {{ requestId }}</view>
        <view class="consent-actions">
          <button class="button secondary" :disabled="busy" @tap="dismissConsent">暂不同意</button>
          <button class="button login-button" :loading="busy" :disabled="busy || !policyAvailable" @tap="confirmConsent">同意并登录</button>
        </view>
      </view>
    </view>
    <!-- #endif -->
  </view>
</template>

<script setup>
import { ref } from 'vue'

// #ifdef MP-WEIXIN
import { onLoad, onShow } from '@dcloudio/uni-app'
import { agreementVersion, isLocalWeChatDevelopment, privacyVersion, userAgreementUrl } from '../../config'
import { login } from '../../services/auth'
import { endSession as endCurrentSession, getSession, goToLogin, setSession } from '../../services/session'
// #endif

const topInset = ref(72)
const mode = ref('returning')

// #ifdef MP-WEIXIN
const errors = {
  API_CONFIGURATION_ERROR: '请配置小程序的 HTTPS 服务地址。',
  NETWORK_ERROR: '暂时连不上服务，请重试。',
  WECHAT_CODE_INVALID: '微信授权已失效，请重新登录。',
  WECHAT_LOGIN_FAILED: '微信登录暂时不可用，请重试。',
  CONSENT_REQUIRED: '协议版本已更新，请刷新后重试。',
}

const localConsent = ref(false)
const policyAvailable = ref(false)
const consentDialogVisible = ref(false)
const busy = ref(false)
const error = ref('')
const requestId = ref('')
const displayName = ref('')
onLoad((options) => {
  const capsule = wx.getMenuButtonBoundingClientRect()
  if (capsule.bottom) {
    topInset.value = capsule.bottom + 24
  }
  loadConsentOptions()
  if (options?.manual !== '1') {
    signIn({})
  }
})

onShow(() => {
  if (mode.value === 'signedIn' && !getSession()) {
    mode.value = 'returning'
    displayName.value = ''
    signIn({})
  }
})

function loadConsentOptions() {
  if (!agreementVersion || !privacyVersion) {
    return
  }

  const useLocalConsent = () => {
    if (isLocalWeChatDevelopment()) {
      localConsent.value = true
      policyAvailable.value = true
    }
  }
  if (!userAgreementUrl.startsWith('https://') ||
      typeof wx.openPrivacyContract !== 'function' || typeof wx.getPrivacySetting !== 'function') {
    useLocalConsent()
    return
  }
  wx.getPrivacySetting({
    success: ({ privacyContractName }) => {
      if (privacyContractName) {
        policyAvailable.value = true
      } else {
        useLocalConsent()
      }
    },
    fail: useLocalConsent,
  })
}

function openAgreement() {
  if (!userAgreementUrl.startsWith('https://')) {
    showNotice('用户协议待发布。')
    return
  }
  uni.navigateTo({ url: '/pages/agreement/index' })
}

function openPrivacyPolicy() {
  if (typeof wx.openPrivacyContract !== 'function') {
    showNotice('请更新微信后查看隐私政策。')
    return
  }
  wx.openPrivacyContract({
    fail: () => showNotice('暂时无法打开隐私政策。'),
  })
}

function openLocalConsent() {
  uni.showModal({
    title: '本地联调说明',
    content: '此入口用于本机联调。登录时，本机 Go 服务会用微信提供的账号标识识别你，在本地数据库保存测试账号、说明确认记录和会话。',
    showCancel: false,
    confirmText: '知道了',
  })
}

function submitLogin() {
  if (mode.value === 'consent') {
    showNotice('')
    consentDialogVisible.value = true
    return
  }

  return signIn({}, true)
}

function dismissConsent() {
  if (!busy.value) {
    consentDialogVisible.value = false
    showNotice('')
  }
}

function confirmConsent() {
  if (!consentDialogVisible.value || !policyAvailable.value) {
    return
  }

  const prefix = localConsent.value ? 'dev-' : ''
  return signIn({ agreementVersion: prefix + agreementVersion, privacyVersion: prefix + privacyVersion })
}

async function signIn(fields, promptForConsent = false) {
  if (busy.value) {
    return
  }

  busy.value = true
  showNotice('')

  try {
    const session = await login(fields)
    setSession(session)
    mode.value = 'signedIn'
    consentDialogVisible.value = false
    displayName.value = session.user.nickname || ''
    uni.reLaunch({ url: '/pages/home/index' })
  } catch (failure) {
    if (failure.code === 'CONSENT_REQUIRED' && !fields.agreementVersion) {
      mode.value = 'consent'
      consentDialogVisible.value = promptForConsent
    } else {
      showNotice(errors[failure.code] || '登录失败，请重试。', failure.requestId)
    }
  } finally {
    busy.value = false
  }
}

async function endSession() {
  if (busy.value) {
    return
  }

  busy.value = true
  showNotice('')

  try {
    await endCurrentSession()
    goToLogin()
  } catch (failure) {
    showNotice(errors[failure.code] || '退出登录失败，请重试。', failure.requestId)
  } finally {
    busy.value = false
  }
}

function showNotice(message, id = '') {
  error.value = message
  requestId.value = id
}
// #endif
</script>

<style scoped>
.screen {
  position: relative;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  max-width: 640px;
  margin: 0 auto;
  min-height: 100vh;
  padding: 0 54rpx 174rpx;
  padding-bottom: calc(174rpx + env(safe-area-inset-bottom));
  background: #fbf3f0;
  color: #302019;
}

.brand {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
}

.wordmark {
  color: #a44322;
  font-size: 23rpx;
  font-weight: 700;
  letter-spacing: 6rpx;
}

.brand-name {
  margin-top: 14rpx;
  font-size: 78rpx;
  font-weight: 800;
  line-height: 1.15;
}

.illustration {
  position: relative;
  align-self: center;
  width: 640rpx;
  height: 456rpx;
  margin-top: 115rpx;
  margin-bottom: 144rpx;
  flex: 0 0 auto;
  overflow: hidden;
}

/* Show the illustration region from the exported CATDOG login frame. */
.illustration-source {
  position: absolute;
  left: -55rpx;
  top: -452rpx;
  width: 750rpx;
  height: auto;
  display: block;
}

.card {
  box-sizing: border-box;
  padding: 29rpx;
  border: 1px solid #efdbd0;
  border-radius: 40rpx;
  background: #fffdfc;
  box-shadow: 0 12rpx 32rpx #6e381214;
}

.card-title {
  margin-bottom: 20rpx;
  font-size: 39rpx;
  line-height: 1.3;
  font-weight: 750;
}

.policy {
  color: #a44322;
}

.button {
  box-sizing: border-box;
  margin: 0;
  padding: 24rpx 20rpx;
  border-radius: 27rpx;
  color: #fff;
  background-color: #b94b22;
  font-size: 33rpx;
  font-weight: 700;
  line-height: 1.4;
}

.login-button {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  background-color: #087a46;
}

.button::after {
  border: 0;
}

.button[disabled] {
  color: #fff;
  background-color: #985d47;
}

.login-button[disabled] {
  background-color: #4c9270;
}

.wechat-mark {
  position: relative;
  width: 36rpx;
  height: 32rpx;
  margin-right: 16rpx;
}

.wechat-bubble {
  position: absolute;
  border-radius: 50%;
  background-color: #fff;
}

.wechat-bubble::before {
  position: absolute;
  top: 6rpx;
  left: 6rpx;
  width: 4rpx;
  height: 4rpx;
  border-radius: 50%;
  background-color: #087a46;
  box-shadow: 8rpx 0 #087a46;
  content: '';
}

.wechat-bubble::after {
  position: absolute;
  bottom: -3rpx;
  border-top: 7rpx solid #fff;
  content: '';
}

.wechat-bubble-large {
  top: 1rpx;
  left: 0;
  width: 26rpx;
  height: 21rpx;
}

.wechat-bubble-large::after {
  left: 4rpx;
  border-right: 7rpx solid transparent;
}

.wechat-bubble-small {
  right: 0;
  bottom: 1rpx;
  width: 21rpx;
  height: 17rpx;
  box-shadow: 0 0 0 2rpx #087a46;
}

.wechat-bubble-small::before {
  top: 5rpx;
  left: 5rpx;
  width: 3rpx;
  height: 3rpx;
  box-shadow: 7rpx 0 #087a46;
}

.wechat-bubble-small::after {
  right: 3rpx;
  border-left: 6rpx solid transparent;
}

.secondary {
  background-color: #f3e5dd;
  color: #81331b;
}

.consent-overlay {
  position: fixed;
  z-index: 10;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 40rpx;
  background: #30201972;
}

.consent-dialog {
  box-sizing: border-box;
  width: 100%;
  max-width: 620rpx;
  padding: 36rpx;
  border-radius: 32rpx;
  background: #fffdfc;
  box-shadow: 0 12rpx 44rpx #30201928;
}

.consent-description {
  color: #775b50;
  font-size: 29rpx;
  line-height: 1.6;
}

.consent-actions {
  display: flex;
  gap: 16rpx;
  margin-top: 32rpx;
}

.consent-actions .button {
  flex: 1;
  width: auto;
  padding: 20rpx 12rpx;
  font-size: 28rpx;
}

.profile-name {
  margin-bottom: 20rpx;
  color: #775b50;
  font-size: 29rpx;
}

.error {
  margin-top: 18rpx;
  color: #983423;
  font-size: 25rpx;
}

.request-id {
  margin-top: 7rpx;
  color: #775b50;
  font-size: 20rpx;
  overflow-wrap: anywhere;
}

.footer-art {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  height: 156rpx;
  background-color: #f7e7de;
  pointer-events: none;
}

/* Copy the wave and branch strip without the prototype's home indicator. */
.footer-art-crop {
  position: relative;
  height: 122rpx;
  overflow: hidden;
  background-color: #fbf3f0;
}

.footer-art-source {
  position: absolute;
  top: -1455rpx;
  left: 50%;
  width: 750rpx;
  transform: translateX(-50%);
}

@media (max-height: 700px) {
  .illustration {
    margin-top: 65rpx;
    margin-bottom: 76rpx;
  }
}
</style>
