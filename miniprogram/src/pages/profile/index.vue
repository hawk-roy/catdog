<template>
  <view class="profile-page">
    <view class="profile-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: `${headerHeight}px` }">我的</view>
    </view>

    <view v-if="user" class="profile-content">
      <view class="account-card">
        <image
          class="account-avatar"
          :src="avatarUrl || defaultAccountAvatar"
          :data-source="avatarUrl"
          mode="aspectFill"
          aria-hidden="true"
          @error="handleAvatarError"
        />
        <view class="account-name">{{ displayName }}</view>
        <button class="edit-button" aria-label="编辑资料" @tap="openEditProfile">
          <view class="edit-label"><text>编辑</text><view class="chevron" aria-hidden="true" /></view>
        </button>
      </view>

      <view class="settings-card">
        <button class="settings-row" @tap="openHelp">
          <view class="settings-icon help-icon" aria-hidden="true"><view class="help-bubble">?</view></view>
          <view class="settings-label"><text>帮助与建议</text><view class="chevron" aria-hidden="true" /></view>
        </button>
        <button class="settings-row" @tap="openAbout">
          <view class="settings-icon about-icon" aria-hidden="true"><view class="info-symbol">i</view></view>
          <view class="settings-label"><text>关于我们</text><view class="chevron" aria-hidden="true" /></view>
        </button>
        <button class="settings-row" @tap="openSecurity">
          <view class="settings-icon security-icon" aria-hidden="true"><view class="shield" /></view>
          <view class="settings-label"><text>账号安全</text><view class="chevron" aria-hidden="true" /></view>
        </button>
      </view>
    </view>

    <AppNavigation v-if="user" active-tab="profile" floating @select="selectTab" />
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { onShow, onUnload } from '@dcloudio/uni-app'
import AppNavigation from '../../components/AppNavigation.vue'
import { useAccountAvatar } from '../../composables/useAccountAvatar.js'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { listPets } from '../../services/pets.js'
import { defaultAccountAvatar, localNickname } from '../../services/profile.js'
import { getSession, goToLogin, requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const user = ref(null)
const pets = ref(null)
const savedNickname = ref('')
const { avatarUrl, refreshAvatar, clearAvatar, handleAvatarError } = useAccountAvatar()
let active = true
let refreshSequence = 0

const displayName = computed(() => {
  const petName = pets.value?.[0]?.name
  return user.value?.nickname || savedNickname.value || (petName ? `${petName}的家长` : '宠物家长')
})

onShow(refreshProfile)
onUnload(() => { active = false })

async function refreshProfile() {
  const session = requireSession()
  if (!session) {
    clearAvatar()
    return
  }

  if (user.value?.userId !== session.user.userId) {
    pets.value = null
    savedNickname.value = localNickname(session.user.userId)
  }
  user.value = session.user
  refreshAvatar(session)

  const sequence = ++refreshSequence
  try {
    const result = await listPets(session.accessToken)
    if (active && sequence === refreshSequence && getSession() === session) pets.value = result
  } catch (failure) {
    if (active && sequence === refreshSequence && getSession() === session && failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
    }
  }
}

function openEditProfile() {
  if (!requireSession()) return

  const fallbackName = encodeURIComponent(displayName.value)
  uni.navigateTo({ url: `/pages/profile/edit?fallbackName=${fallbackName}` })
}

function openHelp() {
  if (!requireSession()) return
  uni.navigateTo({ url: '/pages/profile/help' })
}

function openAbout() {
  if (!requireSession()) return
  uni.navigateTo({ url: '/pages/profile/about' })
}

function openSecurity() {
  if (!requireSession()) return
  uni.navigateTo({ url: '/pages/profile/security' })
}

function selectTab(tab) {
  if (!requireSession()) return
  if (tab === 'home') {
    uni.navigateBack({ fail: () => uni.reLaunch({ url: '/pages/home/index' }) })
  } else if (tab === 'location') {
    const needsDevice = pets.value && !pets.value.some((pet) => pet.binding)
    uni.showToast({ title: needsDevice ? '请先添加设备' : '定位功能暂未开放', icon: 'none' })
  }
}
</script>

<style scoped src="../../styles/account-avatar.css"></style>

<style scoped>
.profile-page {
  box-sizing: border-box;
  min-height: 100vh;
  padding-bottom: calc(132rpx + env(safe-area-inset-bottom));
  background: #faf2ee;
  color: #30201a;
}

.profile-header {
  padding-top: env(safe-area-inset-top);
  padding-bottom: 24rpx;
  background: #fffdfc;
}

.header-row {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 34rpx;
  font-weight: 700;
}

.profile-content {
  padding: 30rpx 24rpx 0;
}

.account-card,
.settings-card {
  box-sizing: border-box;
  overflow: hidden;
  border-radius: 46rpx;
  background: #fffdfc;
}

.account-card {
  display: flex;
  align-items: center;
  gap: 25rpx;
  min-height: 165rpx;
  padding: 17rpx 24rpx 17rpx 27rpx;
  border: 1px solid #f2e4dc;
}

.account-name {
  flex: 1 1 0%;
  min-width: 0;
  overflow: hidden;
  font-size: 44rpx;
  font-weight: 750;
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.edit-button,
.settings-row {
  box-sizing: border-box;
  margin: 0;
  padding: 0;
  border-radius: 0;
  background: transparent;
  line-height: 1;
}

.edit-button::after,
.settings-row::after {
  border: 0;
}

.edit-button {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 110rpx;
  max-width: none;
  min-height: 92rpx;
  color: #a84628;
}

.edit-label {
  display: flex;
  align-items: center;
  gap: 12rpx;
  padding: 14rpx 20rpx;
  border-radius: 30rpx;
  background: #f8e7dd;
  font-size: 22rpx;
  font-weight: 700;
}

.settings-card {
  margin-top: 30rpx;
  box-shadow: 0 8rpx 18rpx rgba(84, 46, 29, 0.04);
}

.settings-row {
  display: flex;
  align-items: center;
  gap: 22rpx;
  width: 100%;
  padding: 0 29rpx;
  color: inherit;
  text-align: left;
}

.settings-label {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: space-between;
  min-height: 138rpx;
  padding-right: 9rpx;
  font-size: 30rpx;
  font-weight: 700;
}

.settings-row + .settings-row .settings-label {
  border-top: 1px solid #f7eeea;
}

.chevron {
  box-sizing: border-box;
  flex-shrink: 0;
  width: 11rpx;
  height: 11rpx;
  border-top: 2rpx solid currentColor;
  border-right: 2rpx solid currentColor;
  transform: rotate(45deg);
}

.settings-label .chevron {
  color: #a88676;
}

.settings-icon {
  display: flex;
  flex: 0 0 68rpx;
  align-items: center;
  justify-content: center;
  height: 68rpx;
  border-radius: 50%;
}

.help-icon {
  background: #f8e6dc;
  color: #b95031;
}

.help-bubble,
.info-symbol,
.shield {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  width: 28rpx;
  height: 28rpx;
  border: 2rpx solid currentColor;
  font-weight: 650;
  line-height: 1;
}

.help-bubble {
  height: 22rpx;
  border-radius: 5rpx;
  font-size: 16rpx;
}

.help-bubble::after {
  position: absolute;
  bottom: -6rpx;
  left: 4rpx;
  width: 5rpx;
  height: 7rpx;
  border-left: 2rpx solid currentColor;
  background: #f8e6dc;
  content: '';
  transform: skewY(-35deg);
}

.about-icon {
  background: #f5e8de;
  color: #a47962;
}

.info-symbol {
  border-radius: 50%;
  font-size: 18rpx;
}

.security-icon {
  background: #e5eee5;
  color: #4e8164;
}

.shield {
  width: 25rpx;
  border-radius: 42% 42% 62% 62% / 25% 25% 74% 74%;
}

.shield::after {
  width: 9rpx;
  height: 5rpx;
  margin-top: -3rpx;
  border-bottom: 2rpx solid currentColor;
  border-left: 2rpx solid currentColor;
  content: '';
  transform: rotate(-45deg);
}
</style>
