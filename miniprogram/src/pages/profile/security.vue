<template>
  <view class="security-page">
    <view class="security-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: `${headerHeight}px` }">
        <button class="back-button" aria-label="返回" :disabled="pending" @tap="goBack">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="header-title">账号安全</text>
      </view>
    </view>

    <template v-if="account">
      <view class="security-card">
        <text>绑定手机号</text>
        <text class="phone-number">{{ account.phoneMasked || '未绑定' }}</text>
      </view>

      <view class="security-footer">
        <button class="logout-button" :disabled="pending" :loading="pending" @tap="signOut">
          退出当前账号
        </button>
      </view>
    </template>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { onShow, onUnload } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { endSession, getSession, goToLogin, requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const account = ref(null)
const pending = ref(false)
let active = true

onShow(() => {
  account.value = requireSession()?.user ?? null
})

onUnload(() => { active = false })

function goBack() {
  if (pending.value) return
  uni.navigateBack({ fail: () => uni.redirectTo({ url: '/pages/profile/index' }) })
}

async function signOut() {
  if (pending.value) return
  const session = requireSession()
  if (!session) return

  pending.value = true
  try {
    const confirmed = await new Promise((resolve) => {
      uni.showModal({
        title: '退出当前账号？',
        content: '退出后可重新登录，资料和设备绑定会保留。',
        confirmText: '退出登录',
        confirmColor: '#b74625',
        success: ({ confirm }) => resolve(confirm),
        fail: () => resolve(false),
      })
    })
    if (!confirmed || !active || requireSession() !== session) return

    await endSession()
    if (!getSession()) goToLogin()
  } catch {
    if (active && requireSession() === session) {
      uni.showToast({ title: '退出登录失败，请重试', icon: 'none' })
    }
  } finally {
    pending.value = false
  }
}
</script>

<style scoped>
.security-page {
  min-height: 100vh;
  box-sizing: border-box;
  padding-bottom: calc(136rpx + env(safe-area-inset-bottom));
  background: #faf5ef;
  color: #30201a;
}

.security-header {
  padding-top: env(safe-area-inset-top);
  padding-bottom: 20rpx;
  border-bottom: 1px solid #f1e7df;
  background: #fffcfa;
}

.header-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
}

.header-title {
  font-size: 34rpx;
  font-weight: 750;
}

.back-button {
  position: absolute;
  left: 40rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 60rpx;
  max-width: none;
  height: 60rpx;
  margin: 0;
  padding: 0;
  border-radius: 50%;
  background: #faf0e9;
  color: inherit;
}

.back-button::after,
.logout-button::after {
  border: 0;
}

.back-chevron {
  box-sizing: border-box;
  width: 14rpx;
  height: 14rpx;
  margin-left: 6rpx;
  border-top: 2rpx solid currentColor;
  border-right: 2rpx solid currentColor;
  transform: rotate(-135deg);
}

.security-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16rpx;
  box-sizing: border-box;
  min-height: 105rpx;
  margin: 24rpx 34rpx 0;
  padding: 16rpx 28rpx;
  border: 1px solid #f0e2d9;
  border-radius: 32rpx;
  background: #fffcfa;
  color: #57433a;
  font-size: 30rpx;
}

.phone-number {
  color: #80695e;
  text-align: right;
}

.security-footer {
  position: fixed;
  right: 0;
  bottom: 0;
  left: 0;
  padding: 0 34rpx calc(16rpx + env(safe-area-inset-bottom));
  background: #faf5ef;
}

.logout-button {
  display: flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  width: 100%;
  max-width: none;
  min-height: 106rpx;
  margin: 0;
  padding: 0 24rpx;
  border-radius: 32rpx;
  background: #b74625;
  color: #fffdfc;
  font-size: 30rpx;
  font-weight: 700;
  line-height: 1.3;
}
</style>
