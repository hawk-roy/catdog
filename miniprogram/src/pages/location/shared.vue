<template>
  <view class="shared-page">
    <view class="shared-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: headerHeight + 'px' }">
        <button v-if="canGoBack" class="back-button" aria-label="返回" @tap="goBack">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="header-title">宠物位置</text>
      </view>
    </view>

    <view id="shared-map-stage" class="map-stage">
      <!-- #ifdef MP-WEIXIN -->
      <map
        v-if="position && mapStyle"
        id="shared-pet-map"
        class="shared-map"
        :style="mapStyle"
        :latitude="mapCenter.latitude"
        :longitude="mapCenter.longitude"
        :scale="16"
        :markers="markers"
        :show-scale="true"
      />
      <button
        v-if="position && mapStyle"
        class="center-button"
        aria-label="回到宠物位置"
        @tap="centerOnPet"
      >
        <view class="center-icon" aria-hidden="true" />
      </button>
      <!-- #endif -->
      <!-- #ifndef MP-WEIXIN -->
      <view v-if="position" class="empty-content">请在微信小程序中查看地图</view>
      <!-- #endif -->

      <view v-if="!position" class="empty-content">
        <text class="empty-title">{{ emptyTitle }}</text>
        <text v-if="unavailable" class="empty-detail">请让对方重新分享宠物位置。</text>
        <button v-else-if="!sharedLocation && refreshFailed" class="retry-button" :disabled="refreshing" @tap="refreshLocation">
          {{ refreshing ? '正在重试' : '重新加载' }}
        </button>
      </view>
    </view>

    <view v-if="sharedLocation" class="details">
      <view class="pet-row">
        <view class="pet-heading">
          <text class="pet-name">{{ petName }}</text>
          <text class="pet-status" :class="{ online: sharedLocation.status === 'online' && !refreshFailed }">
            {{ statusLabel }}
          </text>
        </view>
        <view v-if="battery !== null || signal !== null" class="telemetry" :class="{ inactive: sharedLocation.status !== 'online' || refreshFailed }">
          <view v-if="battery !== null" class="battery" :aria-label="'电量 ' + battery + '%'">
            <view class="battery-fill" :style="{ width: battery + '%' }" aria-hidden="true" />
          </view>
          <view v-if="signal !== null" class="signal" :aria-label="'信号 ' + signal + ' 格'">
            <view
              v-for="bar in 4"
              :key="bar"
              class="signal-bar"
              :class="{ received: bar <= signal }"
              :style="{ height: (6 + bar * 4) + 'rpx' }"
              aria-hidden="true"
            />
          </view>
        </view>
      </view>

      <text class="address">{{ addressLabel }}</text>
      <text v-if="recordedAt" class="recorded-at">定位于 {{ recordedAt }}</text>
      <text v-if="refreshFailed" class="refresh-message" role="status">
        {{ position ? '刷新失败，当前显示上次成功读取的位置' : '暂时无法刷新位置' }}
      </text>

      <view class="actions">
        <button class="refresh-button" :disabled="refreshing" @tap="refreshLocation">
          {{ refreshing ? '刷新中' : '立即刷新' }}
        </button>
        <button class="navigation-button" :disabled="!position" @tap="navigateToPet">
          导航到此处
        </button>
      </view>
      <view class="refresh-detail">
        <text>每 30 秒自动刷新</text>
        <text>有效至 {{ expiryLabel }}</text>
      </view>
    </view>
  </view>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { onHide, onLoad, onReady, onResize, onShow, onUnload } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { demoTrackerAddress } from '../../services/demoTrackerAddress.js'
import { normalizeTrackerSnapshot } from '../../services/location.js'
import { fetchSharedLocation } from '../../services/locationShare.js'

const refreshInterval = 30_000
const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const sharedLocation = ref(null)
const canGoBack = ref(false)
const unavailable = ref(false)
const refreshing = ref(false)
const refreshFailed = ref(false)
const mapCenter = ref(null)
const mapStyle = ref('')
let token = ''
let visible = false
let showSequence = 0
let refreshTimer

const position = computed(() => sharedLocation.value?.position)
const petName = computed(() => sharedLocation.value?.petName || '宠物位置')
const battery = computed(() => sharedLocation.value?.batteryPct ?? null)
const signal = computed(() => sharedLocation.value?.signalBars ?? null)
const markers = computed(() => {
  const fix = position.value
  if (!fix) return []
  return [{
    id: 1,
    latitude: fix.latitude,
    longitude: fix.longitude,
    iconPath: '/static/pets/tracker-marker.png',
    width: 36,
    height: 42,
    anchor: { x: 0.5, y: 1 },
  }]
})
const address = computed(() => {
  const fix = position.value
  return fix ? fix.address || demoTrackerAddress(fix) : ''
})
const addressLabel = computed(() => address.value || (position.value ? '暂无详细地址' : '等待定位器上报位置'))
const recordedAt = computed(() => formatTimestamp(position.value?.recordedAt))
const expiryLabel = computed(() => formatTimestamp(sharedLocation.value?.expiresAt))
const statusLabel = computed(() => {
  if (refreshFailed.value) return '状态未更新'
  return { online: '在线', offline: '离线', shutdown: '已关机' }[sharedLocation.value?.status] || '状态未知'
})
const emptyTitle = computed(() => {
  if (unavailable.value) return '位置分享已失效'
  if (sharedLocation.value) return '暂无宠物定位'
  if (refreshFailed.value) return '暂时无法加载宠物位置'
  return '正在加载宠物位置'
})

onLoad((options) => {
  const value = options?.token
  token = typeof value === 'string' ? value : ''
  unavailable.value = !token
  canGoBack.value = getCurrentPages().length > 1
})

onShow(() => {
  visible = true
  refreshLocation()
  measureMap()
})
onReady(measureMap)
onResize(measureMap)
onHide(stopRefreshing)
onUnload(stopRefreshing)
watch([sharedLocation, refreshFailed], measureMap, { flush: 'post' })

function stopRefreshing() {
  visible = false
  showSequence++
  refreshing.value = false
  clearTimeout(refreshTimer)
}

function invalidateShare() {
  clearTimeout(refreshTimer)
  unavailable.value = true
  refreshFailed.value = false
  sharedLocation.value = null
  mapCenter.value = null
}

function hasExpired() {
  return sharedLocation.value && Date.parse(sharedLocation.value.expiresAt) <= Date.now()
}

function scheduleRefresh() {
  const expiresAt = Date.parse(sharedLocation.value?.expiresAt)
  const nextRefresh = Number.isFinite(expiresAt) ? Math.min(refreshInterval, expiresAt - Date.now()) : refreshInterval
  refreshTimer = setTimeout(refreshLocation, Math.max(0, nextRefresh))
}

async function refreshLocation() {
  if (!visible || unavailable.value || refreshing.value) return
  if (hasExpired()) {
    invalidateShare()
    return
  }

  clearTimeout(refreshTimer)
  const sequence = showSequence
  refreshing.value = true
  try {
    const result = await fetchSharedLocation(token)
    if (!visible || sequence !== showSequence) return

    const expiry = Date.parse(result?.expiresAt)
    if (!Number.isFinite(expiry)) throw new Error('Missing share expiry')
    if (expiry <= Date.now()) {
      invalidateShare()
      return
    }
    const snapshot = normalizeTrackerSnapshot(result)
    if (snapshot.position && !mapCenter.value) {
      const { latitude, longitude } = snapshot.position
      mapCenter.value = { latitude, longitude }
    }
    sharedLocation.value = {
      ...snapshot,
      petName: typeof result.petName === 'string' ? result.petName.trim() : '',
      expiresAt: result.expiresAt,
    }
    refreshFailed.value = false
  } catch (failure) {
    if (!visible || sequence !== showSequence) return
    if (failure?.code === 'SHARE_NOT_FOUND' || hasExpired()) {
      invalidateShare()
    } else {
      refreshFailed.value = true
    }
  } finally {
    if (visible && sequence === showSequence) {
      refreshing.value = false
      if (!unavailable.value) scheduleRefresh()
    }
  }
}

function measureMap() {
  // #ifdef MP-WEIXIN
  if (!visible) return
  const sequence = showSequence
  uni.createSelectorQuery().select('#shared-map-stage').boundingClientRect((rect) => {
    if (visible && sequence === showSequence && rect?.width > 0 && rect.height > 0) {
      mapStyle.value = `width:${Math.round(rect.width)}px;height:${Math.round(rect.height)}px`
    }
  }).exec()
  // #endif
}

function centerOnPet() {
  const fix = position.value
  if (!fix || !mapStyle.value) return
  const { latitude, longitude } = fix
  uni.createMapContext('shared-pet-map').includePoints({ points: [{ latitude, longitude }] })
}

function navigateToPet() {
  if (hasExpired()) {
    invalidateShare()
    return
  }
  const fix = position.value
  if (!fix) return
  const { latitude, longitude } = fix
  const name = petName.value
  const addressText = address.value
  const openLocation = () => uni.openLocation({
    latitude,
    longitude,
    name,
    address: addressText,
    scale: 17,
    fail: () => uni.showToast({ title: '暂时无法打开地图', icon: 'none' }),
  })

  // #ifdef MP-WEIXIN
  const map = mapStyle.value ? wx.createMapContext('shared-pet-map') : null
  if (typeof map?.openMapApp === 'function') {
    const sequence = showSequence
    map.openMapApp({
      latitude,
      longitude,
      destination: name,
      fail(error) {
        if (visible && sequence === showSequence && position.value && !hasExpired() && !/cancel|取消/i.test(error?.errMsg || '')) {
          openLocation()
        }
      },
    })
    return
  }
  // #endif

  openLocation()
}

function formatTimestamp(raw) {
  const time = new Date(raw)
  if (!raw || !Number.isFinite(time.getTime())) return ''
  const pad = (value) => String(value).padStart(2, '0')
  return `${time.getMonth() + 1}月${time.getDate()}日 ${pad(time.getHours())}:${pad(time.getMinutes())}`
}

function goBack() {
  uni.navigateBack()
}
</script>

<style scoped>
.shared-page {
  display: flex;
  flex-direction: column;
  height: 100vh;
  overflow: hidden;
  color: #30201a;
  background: #fbf6f0;
}

.shared-header {
  flex: none;
  min-height: 48rpx;
  padding: 20rpx 24rpx 18rpx;
  border-bottom: 1rpx solid #ead9ce;
  background: #fffaf6;
}

.header-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
}

.header-title {
  font-size: 32rpx;
  font-weight: 700;
}

.back-button,
.center-button {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 64rpx;
  height: 64rpx;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: #f7ede5;
}

.back-button {
  position: absolute;
  left: 0;
}

.back-chevron {
  width: 13rpx;
  height: 13rpx;
  margin-left: 5rpx;
  transform: rotate(45deg);
  border-bottom: 2rpx solid #54392d;
  border-left: 2rpx solid #54392d;
}

.map-stage {
  position: relative;
  flex: 1 1 0;
  min-height: 0;
  overflow: hidden;
  background: #f0ece5;
}

.shared-map {
  position: absolute;
  top: 0;
  left: 0;
}

.center-button {
  position: absolute;
  top: 24rpx;
  right: 24rpx;
  z-index: 1;
  width: 76rpx;
  height: 76rpx;
  border-radius: 24rpx;
  background: #fffaf6;
  box-shadow: 0 6rpx 20rpx #523c2921;
}

.center-icon {
  width: 22rpx;
  height: 22rpx;
  border: 3rpx solid #9d4a32;
  border-radius: 50%;
  background: radial-gradient(circle, #9d4a32 0 32%, transparent 34%);
}

.empty-content {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  height: 100%;
  padding: 30rpx;
  gap: 14rpx;
  color: #755c4f;
  text-align: center;
}

.empty-title {
  color: #30201a;
  font-size: 32rpx;
  font-weight: 650;
}

.empty-detail {
  font-size: 26rpx;
}

.details {
  position: relative;
  flex: none;
  padding: 28rpx 32rpx 22rpx;
  padding-bottom: calc(22rpx + env(safe-area-inset-bottom));
  border-radius: 34rpx 34rpx 0 0;
  background: #fffbf8;
  box-shadow: 0 -8rpx 26rpx #67412e12;
}

.pet-row,
.pet-heading,
.telemetry,
.actions,
.refresh-detail {
  display: flex;
  align-items: center;
}

.pet-row,
.refresh-detail {
  justify-content: space-between;
  gap: 16rpx;
}

.pet-heading {
  min-width: 0;
  gap: 12rpx;
}

.pet-name {
  overflow: hidden;
  font-size: 36rpx;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pet-status {
  flex: none;
  padding: 5rpx 12rpx;
  border-radius: 20rpx;
  color: #755c4f;
  background: #f1e8e0;
  font-size: 22rpx;
}

.pet-status.online {
  color: #31654d;
  background: #e5f1e7;
}

.telemetry {
  gap: 16rpx;
  color: #4b775d;
}

.telemetry.inactive {
  color: #82695a;
}

.battery {
  position: relative;
  box-sizing: border-box;
  width: 38rpx;
  height: 19rpx;
  padding: 2rpx;
  border: 2rpx solid currentColor;
  border-radius: 5rpx;
}

.battery::after {
  position: absolute;
  top: 3rpx;
  right: -6rpx;
  width: 2rpx;
  height: 8rpx;
  border-radius: 2rpx;
  background: currentColor;
  content: '';
}

.battery-fill,
.signal-bar.received {
  background: currentColor;
}

.battery-fill {
  height: 100%;
  border-radius: 2rpx;
}

.signal {
  display: flex;
  align-items: flex-end;
  gap: 3rpx;
}

.signal-bar {
  width: 4rpx;
  border-radius: 4rpx;
  background: #e8ddd4;
}

.address,
.recorded-at,
.refresh-message {
  display: block;
  line-height: 1.55;
}

.address {
  margin-top: 16rpx;
  color: #5c453a;
  font-size: 28rpx;
  overflow-wrap: anywhere;
}

.recorded-at,
.refresh-detail {
  color: #7b6355;
  font-size: 22rpx;
}

.refresh-message {
  color: #9f4229;
  font-size: 23rpx;
}

.actions {
  gap: 16rpx;
  margin-top: 22rpx;
}

.refresh-button,
.navigation-button,
.retry-button {
  display: flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  min-height: 80rpx;
  margin: 0;
  padding: 0 22rpx;
  border-radius: 22rpx;
  font-size: 28rpx;
  font-weight: 650;
}

.refresh-button,
.retry-button {
  flex: 0 0 auto;
  border: 1rpx solid #eed8ca;
  color: #733e2b;
  background: #f7ede5;
}

.navigation-button {
  flex: 1 1 auto;
  border: 1rpx solid #ad4727;
  color: #fff;
  background: #ad4727;
}

.refresh-button[disabled],
.navigation-button[disabled],
.retry-button[disabled] {
  border-color: #eaded7;
  color: #82695a;
  background: #f2ebe5;
}

.refresh-detail {
  margin-top: 16rpx;
}

button::after {
  border: none;
}
</style>
