<template>
  <view class="device-page">
    <view class="device-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: `${headerHeight}px` }">
        <button class="back-button" aria-label="返回" :disabled="busy" @tap="goBack">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="header-title">管理设备</text>
      </view>
    </view>

    <view v-if="loadState !== 'ready'" class="load-message">
      <text>{{ loadMessages[loadState] }}</text>
      <button v-if="loadState === 'error'" class="retry" @tap="loadPet">重新加载</button>
    </view>

    <view v-else class="content">
      <view v-if="pet.binding" class="summary-card">
        <view class="summary-row">
          <view class="tracker-tile" aria-hidden="true">
            <view class="tracker"><view class="paw" /></view>
          </view>
          <text class="summary-title">宠物定位器</text>
          <view class="status" :class="trackerSummary?.connectionStatus">
            <view class="status-dot" aria-hidden="true" />
            <text>{{ statusLabels[trackerSummary?.connectionStatus] || '状态未知' }}</text>
          </view>
        </view>
        <view class="stats">
          <view class="stat">
            <text class="stat-label">{{ lastKnownBattery ? '上次电量' : '电量' }}</text>
            <view class="battery-reading">
              <view
                v-if="batteryPct !== null"
                class="battery-icon"
                :class="{ muted: lastKnownBattery }"
                role="img"
                :aria-label="`电量 ${batteryPct}%`"
              >
                <view class="battery-fill" :style="{ width: `${batteryPct}%` }" />
              </view>
              <text v-else class="battery-value">未知</text>
            </view>
          </view>
          <view class="stat last-online">
            <text class="stat-label">最后在线</text>
            <text class="date-value">{{ lastSeenLabel(trackerSummary?.lastSeenAt) }}</text>
          </view>
        </view>
      </view>

      <view class="section">
        <view class="section-title">设备信息</view>
        <view class="details-card">
          <view class="details-row">
            <text class="details-label">{{ pet.binding ? '绑定宠物' : '宠物' }}</text>
            <text class="details-value">{{ pet.name }}</text>
          </view>
          <view class="details-row">
            <text class="details-label">{{ pet.binding ? '设备编号' : '设备状态' }}</text>
            <text class="details-value">{{ pet.binding?.deviceSerial || '未绑定' }}</text>
            <button v-if="pet.binding" class="copy-button" :disabled="busy" @tap="copySerial">
              <view class="copy-icon" aria-hidden="true" />
              <text>复制</text>
            </button>
          </view>
        </view>
      </view>

      <view class="section">
        <view class="section-title">绑定管理</view>
        <button class="replace-button" :disabled="busy" @tap="openReplace">
          <view class="replace-icon" aria-hidden="true">⇆</view>
          <view class="replace-label">
            <view class="replace-title">{{ pet.binding ? '更换定位器' : '绑定设备' }}</view>
            <view v-if="pet.binding" class="replace-hint">绑定新设备，保留{{ pet.name }}的档案</view>
          </view>
          <view class="next-chevron" aria-hidden="true" />
        </button>
      </view>
    </view>

    <view v-if="loadState === 'ready' && pet.binding" class="footer">
      <button class="unbind-button" :disabled="busy" @tap="confirmUnbind">解除绑定</button>
    </view>
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { onLoad, onShow, onUnload } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { useTrackerSummaries } from '../../composables/useTrackerSummaries.js'
import { isLocalWeChatDevelopment } from '../../config.js'
import { findPet, unbindPetDevice } from '../../services/pets.js'
import { goToLogin, requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const pet = ref(null)
const loadState = ref('loading')
const busy = ref(false)
const statusLabels = { online: '在线', offline: '离线', shutdown: '已关机' }
const loadMessages = {
  loading: '正在加载设备信息',
  error: '设备信息加载失败',
  missing: '未找到宠物档案',
}
let petId = ''
let active = true
let loadSequence = 0

const trackerId = computed(() => pet.value?.binding?.deviceId)
const { summaryFor } = useTrackerSummaries({
  deviceIds: () => loadState.value === 'ready' && trackerId.value ? [trackerId.value] : [],
  onUnauthenticated: goToLogin,
})
const trackerSummary = computed(() => trackerId.value ? summaryFor(trackerId.value) : undefined)
const batteryPct = computed(() => trackerSummary.value?.batteryPct ?? null)
const lastKnownBattery = computed(() => batteryPct.value !== null && ['offline', 'shutdown'].includes(trackerSummary.value?.connectionStatus))

onLoad((options) => {
  petId = options?.petId || ''
})
onShow(loadPet)
onUnload(() => {
  active = false
})

function staysInSession(session) {
  if (!active) return false
  return requireSession() === session
}

async function loadPet() {
  if (!active || busy.value) return
  const session = requireSession()
  if (!session) return
  if (!petId) {
    loadState.value = 'missing'
    return
  }

  const sequence = ++loadSequence
  if (loadState.value !== 'ready') loadState.value = 'loading'
  try {
    const result = await findPet(petId, session.accessToken)
    if (sequence !== loadSequence || !staysInSession(session)) return
    pet.value = result
    loadState.value = result ? 'ready' : 'missing'
  } catch (failure) {
    if (sequence !== loadSequence || !staysInSession(session)) return
    if (failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
    } else {
      loadState.value = 'error'
    }
  }
}

function lastSeenLabel(raw) {
  if (!raw) return '未知'
  const time = new Date(raw)
  if (Number.isNaN(time.getTime())) return '未知'

  const now = new Date()
  const hours = String(time.getHours()).padStart(2, '0')
  const minutes = String(time.getMinutes()).padStart(2, '0')
  const date = time.toDateString() === now.toDateString()
    ? '今天'
    : `${time.getFullYear()}-${String(time.getMonth() + 1).padStart(2, '0')}-${String(time.getDate()).padStart(2, '0')}`
  return `${date} ${hours}:${minutes}`
}

function copySerial() {
  const serial = pet.value?.binding?.deviceSerial
  if (serial && requireSession()) {
    uni.setClipboardData({ data: serial })
  }
}

function openReplace() {
  if (busy.value || !pet.value || !requireSession()) return
  uni.navigateTo({ url: `/pages/devices/replace?petId=${encodeURIComponent(petId)}` })
}

async function confirmUnbind() {
  if (!active || busy.value || !pet.value?.binding) return
  const session = requireSession()
  if (!session) return

  loadSequence++
  busy.value = true
  try {
    const confirmed = await new Promise((resolve) => {
      uni.showModal({
        title: '解除绑定',
        content: `解除绑定后，${pet.value.name}的档案会保留。`,
        confirmText: '解除绑定',
        confirmColor: '#a84222',
        success: ({ confirm }) => resolve(confirm),
        fail: () => resolve(false),
      })
    })
    if (!confirmed || !staysInSession(session)) return

    await unbindPetDevice(petId, session.accessToken)
    if (!staysInSession(session)) return

    pet.value = { ...pet.value, binding: null, device: null }
    const url = `/pages/home/index?unboundPetId=${encodeURIComponent(petId)}`
    uni.reLaunch({
      url,
      fail: () => {
        if (staysInSession(session)) uni.redirectTo({ url })
      },
    })
  } catch (failure) {
    if (!staysInSession(session)) return
    if (failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
    } else if (failure?.code === 'API_ERROR' && failure.statusCode === 404 && isLocalWeChatDevelopment()) {
      uni.showToast({ title: '请先重启 Go 服务', icon: 'none' })
    } else {
      uni.showToast({ title: '解除绑定失败，请重试', icon: 'none' })
    }
  } finally {
    busy.value = false
  }
}

function goBack() {
  if (!busy.value) {
    uni.navigateBack({ fail: () => uni.reLaunch({ url: '/pages/home/index' }) })
  }
}
</script>

<style scoped src="../../styles/device-details.css"></style>

<style scoped>
.device-page {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  background: #fcf6f0;
  color: #30231c;
}

.content {
  padding: 30rpx 30rpx 0;
}

.summary-card {
  padding: 26rpx;
  border: 1px solid #ede0d7;
  border-radius: 41rpx;
  background: #fffcfa;
  box-shadow: 0 8rpx 22rpx rgba(84, 46, 29, 0.035);
}

.stats {
  display: flex;
  align-items: center;
  min-height: 122rpx;
  margin-top: 18rpx;
  padding: 0 23rpx;
  border-radius: 28rpx;
  background: #f4ede7;
}

.stat {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 6rpx;
  min-width: 0;
}

.stat:first-child {
  flex: 0 0 34%;
}

.stat-label {
  color: #785f51;
  font-size: 23rpx;
}

.battery-reading {
  display: flex;
  align-items: center;
  min-height: 36rpx;
}

.battery-icon {
  position: relative;
  box-sizing: border-box;
  width: 46rpx;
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

.battery-icon.muted {
  color: #897565;
}

.battery-fill {
  height: 100%;
  border-radius: 2rpx;
  background: currentColor;
}

.battery-value,
.date-value {
  font-size: 36rpx;
  font-weight: 750;
  line-height: 1.25;
}

.date-value {
  font-size: 29rpx;
  overflow-wrap: anywhere;
}

.last-online {
  position: relative;
  padding-left: 23rpx;
}

.last-online::before {
  position: absolute;
  top: 8rpx;
  bottom: 8rpx;
  left: 0;
  width: 1px;
  background: #ead8ca;
  content: '';
}

.section {
  margin-top: 28rpx;
}

.section:first-child {
  margin-top: 0;
}

.section-title {
  margin: 0 0 14rpx;
  font-size: 32rpx;
  font-weight: 750;
}

.details-card,
.replace-button {
  border: 1px solid #eddfd5;
  border-radius: 33rpx;
  background: #fffcfa;
}

.details-card {
  padding: 0 24rpx;
}

.details-row {
  display: flex;
  align-items: center;
  gap: 14rpx;
  min-height: 88rpx;
  padding: 12rpx 0;
  box-sizing: border-box;
  font-size: 27rpx;
}

.details-row + .details-row {
  border-top: 1px solid #f0e2d9;
}

.details-label {
  flex-shrink: 0;
}

.details-value {
  min-width: 0;
  margin-left: auto;
  color: #6f5549;
  text-align: right;
  overflow-wrap: anywhere;
}

button::after {
  border: 0;
}

.copy-button {
  box-sizing: border-box;
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  gap: 10rpx;
  width: auto;
  max-width: none;
  height: 56rpx;
  margin: 0;
  padding: 0 22rpx;
  border-radius: 24rpx;
  background: #f7e8df;
  color: #ad4a25;
  font-size: 22rpx;
  font-weight: 700;
  line-height: 1;
  white-space: nowrap;
}

.copy-icon {
  position: relative;
  box-sizing: border-box;
  width: 11rpx;
  height: 14rpx;
  border: 2rpx solid currentColor;
  border-radius: 2rpx;
}

.copy-icon::before {
  position: absolute;
  top: -6rpx;
  left: -6rpx;
  width: 10rpx;
  height: 12rpx;
  border-top: 2rpx solid currentColor;
  border-left: 2rpx solid currentColor;
  border-radius: 2rpx;
  content: '';
}

.replace-button,
.unbind-button {
  box-sizing: border-box;
  width: 100%;
  max-width: none;
}

.replace-button {
  display: flex;
  align-items: center;
  gap: 20rpx;
  min-height: 127rpx;
  margin: 0;
  padding: 20rpx 24rpx;
  color: inherit;
  font-weight: 400;
  text-align: left;
  line-height: 1.35;
}

.replace-icon {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  width: 72rpx;
  height: 72rpx;
  border-radius: 24rpx;
  background: #f7e6dc;
  color: #ad4a25;
  font-size: 36rpx;
}

.replace-label {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}

.replace-title {
  font-size: 29rpx;
  font-weight: 750;
}

.replace-hint {
  margin-top: 5rpx;
  color: #785f51;
  font-size: 23rpx;
  font-weight: 400;
}

.next-chevron {
  flex-shrink: 0;
  width: 11rpx;
  height: 11rpx;
  border-top: 2rpx solid #9a7768;
  border-right: 2rpx solid #9a7768;
  transform: rotate(45deg);
}

.footer {
  margin-top: auto;
  padding: 48rpx 30rpx 74rpx;
  padding-bottom: max(74rpx, calc(6rpx + env(safe-area-inset-bottom)));
}

.unbind-button {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 89rpx;
  margin: 0;
  padding: 0 20rpx;
  border: 1px solid #e9c9bb;
  border-radius: 28rpx;
  background: #fff9f5;
  color: #a84232;
  font-size: 28rpx;
  font-weight: 750;
  line-height: 1;
}

.load-message {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 24rpx;
  padding: 110rpx 30rpx;
  color: #785f51;
  font-size: 28rpx;
}

.retry {
  padding: 0 34rpx;
  border-radius: 20rpx;
  background: #f4e1d7;
  color: #94391e;
  font-size: 26rpx;
}
</style>
