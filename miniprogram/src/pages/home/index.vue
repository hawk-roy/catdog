<template>
  <view class="home">
    <view class="brand-header" :style="{ paddingTop: brandTop }">
      <view class="brand-row" :style="{ height: `${brandHeight}px` }">
        <text class="brand-title">喵汪科学</text>
      </view>
    </view>

    <view v-if="loadState === 'loading'" class="message">
      <text>正在加载宠物</text>
    </view>

    <view v-else-if="loadState === 'error'" class="message">
      <text>宠物列表加载失败</text>
      <button class="retry" @tap="refreshPets">重新加载</button>
    </view>

    <view v-else-if="pets.length === 0" class="empty">
      <image class="empty-art" src="/static/pets/empty-home.png" mode="widthFix" />
      <view class="empty-title">还没有添加任何设备</view>
      <view class="empty-hint">点击右下角的「+」添加设备</view>
    </view>

    <view v-else class="pet-list">
      <view v-for="pet in pets" :key="pet.petId" class="pet-card" :class="{ 'unbound-card': !pet.binding }">
        <view class="pet-header">
          <image
            v-if="petAvatarSource(pet)"
            class="pet-avatar"
            :src="petAvatarSource(pet)"
            mode="aspectFill"
            @error="handleAvatarError(pet)"
          />
          <view v-else class="pet-avatar pet-initial">{{ Array.from(pet.name)[0] }}</view>
          <text class="pet-name">{{ pet.name }}</text>
          <button v-if="pet.binding" class="manage-device" @tap="openDeviceManagement(pet)">
            <text>管理设备</text>
            <view class="manage-chevron" />
          </button>
          <view v-else class="unbound-actions">
            <text class="unbound-badge">未绑定设备</text>
            <button class="pet-actions" aria-label="移除宠物" :disabled="!!removingPetId" @tap="confirmRemovePet(pet)">
              <view class="pet-actions-icon" aria-hidden="true">
                <view class="pet-action-dot" />
                <view class="pet-action-dot" />
                <view class="pet-action-dot" />
              </view>
            </button>
          </view>
        </view>

        <view v-if="pet.binding" class="device">
          <view class="device-icon">
            <view class="tracker-shape"><view class="tracker-paw" /></view>
          </view>
          <view class="device-info">
            <text class="device-name">宠物定位器</text>
            <view class="connection" :class="pet.device?.connectionStatus">
              <view class="status-dot" />
              <text>{{ connectionLabel(pet.device) }}</text>
            </view>
          </view>
          <view class="device-battery">
            <text>电量</text>
            <view class="battery-reading">
              <view v-if="pet.device?.batteryPct != null" class="battery-icon" aria-hidden="true">
                <view class="battery-fill" :style="{ width: `${pet.device.batteryPct}%` }" />
              </view>
              <text class="battery-value">{{ batteryLabel(pet.device) }}</text>
            </view>
          </view>
        </view>
        <button v-if="pet.binding" class="view-location" @tap="openLocation">
          <view class="location-icon" />
          <text>查看位置</text>
        </button>
        <button v-else class="view-location bind-device" :disabled="removingPetId === pet.petId" @tap="openDeviceBinding(pet)">绑定设备</button>
      </view>
    </view>

    <button class="add-device" aria-label="添加设备" @tap="addDevice">
      <view class="plus-icon" />
    </button>

    <view v-if="showUnbindNotice" class="unbind-notice" aria-live="polite">
      <view class="unbind-check" aria-hidden="true" />
      <text>已解除绑定</text>
    </view>

    <view class="navigation">
      <button class="navigation-button active" aria-label="首页" @tap="backToTop">
        <view class="navigation-badge"><view class="house-icon" /></view>
        <text>首页</text>
      </button>
      <button class="navigation-button" @tap="openLocation">
        <view class="navigation-badge"><view class="location-icon" /></view>
        <text>定位</text>
      </button>
      <button class="navigation-button" :disabled="loggingOut" @tap="openAccountMenu">
        <view class="navigation-badge"><view class="profile-icon" /></view>
        <text>{{ loggingOut ? '正在退出' : '我的' }}</text>
      </button>
    </view>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { onLoad, onPullDownRefresh, onShow, onUnload } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { isLocalWeChatDevelopment } from '../../config.js'
import { avatarSource, downloadPetAvatar, listPets, removePetFromHome } from '../../services/pets.js'
import { endSession, getSession, goToLogin, requireSession } from '../../services/session.js'

const pets = ref([])
const failedAvatars = ref({})
const avatarFiles = ref({})
const loadState = ref('loading')
const loggingOut = ref(false)
const showUnbindNotice = ref(false)
const removingPetId = ref('')
const { top: brandTop, height: brandHeight } = useCapsuleLayout()
const statusLabels = { online: '在线', offline: '离线' }
const avatarDownloads = new Map()
let avatarSession = null
let active = true
let requestSequence = 0
let bindingNotice = ''
let unboundPetId = ''
let unbindNoticeTimer

onLoad((options) => {
  if (options?.unboundPetId) unboundPetId = options.unboundPetId
  else if (options?.replaced === '1') bindingNotice = '已更换定位器'
  else if (options?.bound === '1') bindingNotice = '已绑定设备'
})

function hasPrivateAvatar(pet) {
  return pet.avatarUrl === `/v1/pets/${pet.petId}/avatar`
}

function petAvatarSource(pet) {
  if (hasPrivateAvatar(pet)) {
    return avatarFiles.value[pet.petId] || ''
  }
  return failedAvatars.value[pet.petId] ? '' : avatarSource(pet.avatarUrl)
}

function handleAvatarError(pet) {
  if (hasPrivateAvatar(pet)) {
    delete avatarFiles.value[pet.petId]
  } else {
    failedAvatars.value[pet.petId] = true
  }
}

function clearAvatarState() {
  avatarSession = null
  avatarFiles.value = {}
  failedAvatars.value = {}
  avatarDownloads.clear()
}

async function loadAvatarFile(petId, session) {
  const download = downloadPetAvatar(petId, session.accessToken)
  avatarDownloads.set(petId, download)
  try {
    const path = await download
    if (avatarDownloads.get(petId) === download && getSession() === session) {
      avatarFiles.value[petId] = path
    }
  } catch {
    // The name initial remains visible and the next list refresh retries the photo.
  } finally {
    if (avatarDownloads.get(petId) === download) {
      avatarDownloads.delete(petId)
    }
  }
}

function refreshAvatarFiles(pets, session) {
  const privateIds = new Set(pets.filter(hasPrivateAvatar).map((pet) => pet.petId))
  for (const petId of Object.keys(avatarFiles.value)) {
    if (!privateIds.has(petId)) {
      delete avatarFiles.value[petId]
    }
  }
  for (const petId of avatarDownloads.keys()) {
    if (!privateIds.has(petId)) {
      avatarDownloads.delete(petId)
    }
  }
  for (const petId of privateIds) {
    if (!avatarFiles.value[petId] && !avatarDownloads.has(petId)) {
      loadAvatarFile(petId, session)
    }
  }
}

async function refreshPets() {
  const session = requireSession()
  if (!session) {
    clearAvatarState()
    return
  }

  if (avatarSession !== session) {
    clearAvatarState()
    avatarSession = session
    loadState.value = 'loading'
  }
  const sequence = ++requestSequence
  if (loadState.value !== 'ready') {
    loadState.value = 'loading'
  }

  try {
    const result = await listPets(session.accessToken)
    if (sequence !== requestSequence) {
      return
    }
    const activeSession = getSession()
    if (!activeSession) {
      clearAvatarState()
      goToLogin()
      return
    }
    if (activeSession !== session) {
      return
    }
    pets.value = result
    failedAvatars.value = {}
    loadState.value = 'ready'
    refreshAvatarFiles(result, session)
    if (unboundPetId) {
      const confirmedUnbound = result.some((pet) => pet.petId === unboundPetId && pet.binding === null)
      unboundPetId = ''
      if (confirmedUnbound) {
        showUnbindNotice.value = true
        unbindNoticeTimer = setTimeout(() => { showUnbindNotice.value = false }, 1800)
      }
    }
    if (bindingNotice) {
      uni.showToast({ title: bindingNotice, icon: 'success' })
      bindingNotice = ''
    }
  } catch (failure) {
    if (sequence !== requestSequence) {
      return
    }
    const activeSession = getSession()
    if (activeSession && activeSession !== session) {
      return
    }
    if (!activeSession || failure.code === 'UNAUTHENTICATED') {
      clearAvatarState()
      goToLogin()
      return
    }
    loadState.value = 'error'
  }
}

onShow(refreshPets)

onUnload(() => {
  active = false
  requestSequence++
  clearAvatarState()
  clearTimeout(unbindNoticeTimer)
})

onPullDownRefresh(async () => {
  try {
    await refreshPets()
  } finally {
    uni.stopPullDownRefresh()
  }
})

function addDevice() {
  uni.navigateTo({ url: '/pages/pets/add' })
}

function backToTop() {
  uni.pageScrollTo({ scrollTop: 0, duration: 200 })
}

function openLocation() {
  const needsDevice = loadState.value === 'ready' && !pets.value.some((pet) => pet.binding)
  uni.showToast({ title: needsDevice ? '请先添加设备' : '定位功能暂未开放', icon: 'none' })
}

function connectionLabel(device) {
  return statusLabels[device?.connectionStatus] || '状态未知'
}

function batteryLabel(device) {
  return device?.batteryPct == null ? '未知' : `${device.batteryPct}%`
}

function openDeviceManagement(pet) {
  uni.navigateTo({ url: `/pages/devices/manage?petId=${encodeURIComponent(pet.petId)}` })
}

function openDeviceBinding(pet) {
  uni.navigateTo({ url: `/pages/devices/replace?petId=${encodeURIComponent(pet.petId)}` })
}

function staysInSession(session) {
  return active && getSession() === session
}

async function confirmRemovePet(pet) {
  if (!active || removingPetId.value || pet.binding) return
  const session = requireSession()
  if (!session) return

  removingPetId.value = pet.petId
  try {
    const confirmed = await new Promise((resolve) => {
      uni.showModal({
        title: `移除${pet.name}？`,
        content: `确认后，${pet.name}的卡片将从首页移除。`,
        cancelText: '取消',
        confirmText: '移除',
        confirmColor: '#e64340',
        success: ({ confirm }) => resolve(confirm),
        fail: () => resolve(false),
      })
    })
    if (!confirmed || !staysInSession(session)) return

    await removePetFromHome(pet.petId, session.accessToken)
    if (!staysInSession(session)) return

    requestSequence++
    pets.value = pets.value.filter((item) => item.petId !== pet.petId)
    delete failedAvatars.value[pet.petId]
    loadState.value = 'ready'
    refreshAvatarFiles(pets.value, session)
  } catch (failure) {
    if (!staysInSession(session)) return
    if (failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
    } else if (failure?.code === 'PET_STILL_BOUND') {
      uni.showToast({ title: '请先解除设备绑定', icon: 'none' })
      await refreshPets()
    } else if (failure?.code === 'API_ERROR' && failure.statusCode === 404 && isLocalWeChatDevelopment()) {
      uni.showToast({ title: '请先重启 Go 服务', icon: 'none' })
    } else {
      uni.showToast({ title: '移除失败，请重试', icon: 'none' })
    }
  } finally {
    removingPetId.value = ''
  }
}

function openAccountMenu() {
  uni.showActionSheet({
    itemList: ['退出登录'],
    success: signOut,
  })
}

async function signOut() {
  if (loggingOut.value) {
    return
  }
  loggingOut.value = true
  try {
    await endSession()
    requestSequence++
    clearAvatarState()
    goToLogin()
  } catch {
    uni.showToast({ title: '退出登录失败，请重试', icon: 'none' })
  } finally {
    loggingOut.value = false
  }
}
</script>

<style scoped>
.home {
  --page-background: #fbf3f0;
  --text: #30201a;
  --muted: #785b50;
  --nav-height: 112rpx;
  box-sizing: border-box;
  min-height: 100vh;
  padding: 0 46rpx calc(215rpx + env(safe-area-inset-bottom));
  background: var(--page-background);
  color: var(--text);
}

.brand-header {
  padding-top: env(safe-area-inset-top);
  margin: 0 0 42rpx 8rpx;
}

.brand-row {
  display: flex;
  align-items: center;
}

.brand-title {
  font-size: 35rpx;
  font-weight: 750;
  line-height: 1.25;
}

button {
  box-sizing: border-box;
  margin: 0;
  padding: 0;
  line-height: 1;
}

button::after {
  border: 0;
}

.empty {
  padding-top: 190rpx;
  padding-top: clamp(112rpx, calc(27vh - 42rpx), 282rpx);
  text-align: center;
}

.empty-art {
  display: block;
  width: 413rpx;
  max-width: 100%;
  margin: 0 auto 28rpx;
}

.empty-title {
  font-size: 34rpx;
  font-weight: 700;
  line-height: 1.35;
}

.empty-hint {
  margin-top: 9rpx;
  color: var(--muted);
  font-size: 24rpx;
  line-height: 1.4;
}

.message {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 24rpx;
  padding: 160rpx 0 0;
  color: var(--muted);
  font-size: 29rpx;
}

.retry {
  padding: 22rpx 34rpx;
  border-radius: 20rpx;
  background: #f4e1d7;
  color: #94391e;
  font-size: 26rpx;
  font-weight: 600;
}

.pet-list {
  display: flex;
  flex-direction: column;
  gap: 24rpx;
}

.pet-card {
  padding: 33rpx;
  border: 1px solid #eccfbf;
  border-radius: 40rpx;
  background: #fffdfc;
  box-shadow: 0 8rpx 20rpx rgba(84, 46, 29, 0.05);
}

.unbound-card {
  padding: 29rpx 30rpx;
}

.unbound-card .pet-name {
  font-size: 34rpx;
}

.pet-header {
  display: flex;
  align-items: center;
  gap: 18rpx;
}

.pet-avatar {
  flex-shrink: 0;
  width: 92rpx;
  height: 92rpx;
  border-radius: 50%;
  background: #f7e3d8;
}

.pet-initial {
  display: flex;
  align-items: center;
  justify-content: center;
  color: #8a3f27;
  font-size: 37rpx;
  font-weight: 700;
}

.pet-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  font-size: 46rpx;
  font-weight: 750;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.manage-device {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: flex-end;
  gap: 15rpx;
  width: auto;
  max-width: none;
  min-height: 68rpx;
  margin-left: auto;
  padding: 0 12rpx;
  background: transparent;
  color: #a84222;
  font-size: 28rpx;
  font-weight: 700;
  white-space: nowrap;
}

.manage-chevron {
  box-sizing: border-box;
  width: 12rpx;
  height: 12rpx;
  border: 3rpx solid currentColor;
  border-bottom: 0;
  border-left: 0;
  transform: rotate(45deg);
}

.unbound-actions {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 18rpx;
  margin-left: auto;
}

.unbound-badge {
  padding: 10rpx 15rpx;
  border-radius: 24rpx;
  background: #f5eae4;
  color: var(--muted);
  font-size: 23rpx;
  line-height: 1.2;
  white-space: nowrap;
}

.pet-actions {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 56rpx;
  max-width: none;
  height: 56rpx;
  border-radius: 20rpx;
  background: #f7ede7;
  color: var(--muted);
}

.pet-actions-icon {
  display: flex;
  flex: 0 0 28rpx;
  align-items: center;
  justify-content: space-between;
}

.pet-action-dot {
  flex: 0 0 6rpx;
  height: 6rpx;
  border-radius: 50%;
  background: currentColor;
}

.device {
  display: flex;
  align-items: center;
  gap: 17rpx;
  box-sizing: border-box;
  min-height: 128rpx;
  margin-top: 28rpx;
  padding: 20rpx 24rpx;
  border-radius: 28rpx;
  background: #f5efeb;
}

.device-icon {
  display: flex;
  flex: 0 0 62rpx;
  align-items: center;
  justify-content: center;
  height: 62rpx;
}

.tracker-shape {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 46rpx;
  height: 40rpx;
  border-radius: 9rpx;
  background: #292522;
}

.tracker-shape::before,
.tracker-shape::after {
  position: absolute;
  top: 10rpx;
  width: 11rpx;
  height: 20rpx;
  border-radius: 4rpx;
  background: inherit;
  content: '';
}

.tracker-shape::before {
  left: -8rpx;
}

.tracker-shape::after {
  right: -8rpx;
}

.tracker-paw {
  position: relative;
  width: 16rpx;
  height: 12rpx;
  margin-top: 9rpx;
  border-radius: 65% 65% 42% 42%;
  background: #fffdfc;
}

.tracker-paw::before {
  position: absolute;
  top: -9rpx;
  left: 1rpx;
  width: 5rpx;
  height: 7rpx;
  border-radius: 50%;
  background: #fffdfc;
  box-shadow: -7rpx 4rpx #fffdfc, 8rpx 0 #fffdfc, 15rpx 4rpx #fffdfc;
  content: '';
}

.device-info {
  display: flex;
  flex-direction: column;
  gap: 7rpx;
  min-width: 0;
}

.device-name {
  font-size: 29rpx;
  font-weight: 700;
}

.connection {
  display: flex;
  align-self: flex-start;
  align-items: center;
  gap: 8rpx;
  padding: 4rpx 12rpx;
  border-radius: 18rpx;
  background: #ebe1db;
  color: var(--muted);
  font-size: 22rpx;
  line-height: 1.2;
}

.connection.online {
  background: #eaf5ec;
  color: #276749;
}

.status-dot {
  width: 9rpx;
  height: 9rpx;
  border-radius: 50%;
  background: currentColor;
}

.device-battery {
  display: flex;
  flex-shrink: 0;
  flex-direction: column;
  align-items: flex-end;
  gap: 5rpx;
  margin-left: auto;
  color: var(--muted);
  font-size: 23rpx;
}

.battery-reading {
  display: flex;
  align-items: center;
  gap: 12rpx;
}

.battery-icon {
  position: relative;
  box-sizing: border-box;
  width: 44rpx;
  height: 23rpx;
  padding: 3rpx;
  border: 2rpx solid currentColor;
  border-radius: 6rpx;
  color: #4d8363;
}

.battery-icon::after {
  position: absolute;
  top: 4rpx;
  right: -6rpx;
  width: 4rpx;
  height: 11rpx;
  border-radius: 0 3rpx 3rpx 0;
  background: currentColor;
  content: '';
}

.battery-fill {
  height: 100%;
  border-radius: 2rpx;
  background: currentColor;
}

.battery-value {
  color: var(--text);
  font-size: 30rpx;
  font-weight: 700;
}

.view-location {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 22rpx;
  width: 100%;
  max-width: none;
  min-height: 96rpx;
  margin-top: 24rpx;
  border-radius: 25rpx;
  background: #b9502e;
  color: #fffdfc;
  font-size: 32rpx;
  font-weight: 750;
}

.bind-device {
  margin-top: 30rpx;
  border-radius: 29rpx;
  background: #b54a28;
}

.unbind-notice {
  position: fixed;
  z-index: 3;
  top: 50%;
  left: 50%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 28rpx;
  width: 224rpx;
  height: 224rpx;
  border-radius: 31rpx;
  background: #3d302a;
  box-shadow: 0 8rpx 23rpx #45302330;
  color: #fff;
  font-size: 24rpx;
  font-weight: 600;
  pointer-events: none;
  transform: translate(-50%, -50%);
}

.unbind-check {
  width: 48rpx;
  height: 25rpx;
  border-bottom: 6rpx solid currentColor;
  border-left: 6rpx solid currentColor;
  border-radius: 3rpx;
  transform: rotate(-45deg);
}

.add-device {
  position: fixed;
  z-index: 2;
  right: 30rpx;
  bottom: calc(var(--nav-height) + 29rpx + env(safe-area-inset-bottom));
  display: flex;
  align-items: center;
  justify-content: center;
  width: 91rpx;
  height: 91rpx;
  border-radius: 50%;
  background: #c75725;
  box-shadow: 0 7rpx 18rpx rgba(118, 52, 25, 0.19);
  color: #fffdfc;
}

.plus-icon,
.plus-icon::after {
  width: 32rpx;
  height: 4rpx;
  border-radius: 4rpx;
  background: currentColor;
}

.plus-icon {
  position: relative;
}

.plus-icon::after {
  position: absolute;
  top: 0;
  left: 0;
  transform: rotate(90deg);
  content: '';
}

.navigation {
  position: fixed;
  z-index: 1;
  right: 0;
  bottom: 0;
  left: 0;
  display: flex;
  padding: 0 30rpx env(safe-area-inset-bottom);
  border-top: 1px solid #ebd5ca;
  background: #fff9f5;
}

.navigation-button {
  display: flex;
  flex: 1;
  min-width: 0;
  height: var(--nav-height);
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6rpx;
  border-radius: 0;
  background: transparent;
  color: var(--muted);
  font-size: 21rpx;
}

.navigation-button.active {
  color: #ae4524;
  font-weight: 650;
}

.navigation-badge {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 72rpx;
  height: 45rpx;
  border-radius: 24rpx;
}

.active .navigation-badge {
  background: #f7ddcf;
}

.house-icon {
  position: relative;
  box-sizing: border-box;
  width: 22rpx;
  height: 17rpx;
  margin-top: 7rpx;
  border: 2rpx solid currentColor;
  border-top: 0;
  border-radius: 3rpx;
}

.house-icon::before {
  position: absolute;
  top: -10rpx;
  left: 0;
  box-sizing: border-box;
  width: 18rpx;
  height: 18rpx;
  border: 2rpx solid currentColor;
  border-right: 0;
  border-bottom: 0;
  border-radius: 2rpx;
  transform: rotate(45deg);
  content: '';
}

.location-icon {
  position: relative;
  box-sizing: border-box;
  width: 20rpx;
  height: 20rpx;
  margin-top: -4rpx;
  border: 2rpx solid currentColor;
  border-radius: 50% 50% 50% 0;
  transform: rotate(-45deg);
}

.location-icon::after {
  position: absolute;
  top: 4rpx;
  left: 4rpx;
  width: 8rpx;
  height: 8rpx;
  border-radius: 50%;
  background: currentColor;
  content: '';
}

.profile-icon {
  position: relative;
  box-sizing: border-box;
  width: 19rpx;
  height: 11rpx;
  margin-top: 12rpx;
  border: 2rpx solid currentColor;
  border-bottom: 0;
  border-radius: 11rpx 11rpx 0 0;
}

.profile-icon::before {
  position: absolute;
  top: -16rpx;
  left: 2rpx;
  box-sizing: border-box;
  width: 11rpx;
  height: 11rpx;
  border: 2rpx solid currentColor;
  border-radius: 50%;
  content: '';
}
</style>
