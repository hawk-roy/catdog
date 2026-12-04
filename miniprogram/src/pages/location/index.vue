<template>
  <view class="location-page">
    <view class="map-stage">
      <!-- #ifdef MP-WEIXIN -->
      <map
        id="tracker-map"
        class="tracker-map"
        :latitude="viewport.latitude"
        :longitude="viewport.longitude"
        :scale="viewport.scale"
        :markers="markers"
        :show-location="false"
        :show-scale="false"
        :enable-traffic="showTraffic"
      />

      <view class="map-tools">
        <button
          class="map-tool"
          :class="{ 'active-tool': showTraffic }"
          :aria-label="showTraffic ? '关闭实时路况' : '开启实时路况'"
          @tap="showTraffic = !showTraffic"
        >
          <view class="road-icon" aria-hidden="true"><view class="road-layer" /></view>
          <text>道路</text>
        </button>
        <button class="map-tool find-tool" @tap="focusOnPet">
          <view class="paw-icon" aria-hidden="true" />
          <text>寻宠</text>
        </button>
      </view>
      <!-- #endif -->
      <!-- #ifndef MP-WEIXIN -->
      <view class="map-unavailable">请在微信小程序中查看地图</view>
      <!-- #endif -->

      <view class="map-header" :style="{ paddingTop: headerTop }">
        <view class="header-row" :style="{ height: `${headerHeight}px` }">
          <button class="back-button" aria-label="返回" @tap="goBack">
            <view class="back-chevron" aria-hidden="true" />
          </button>
          <text class="header-title">定位</text>
        </view>
      </view>

      <button v-if="loadState === 'error'" class="reload-button" @tap="loadTracker">重新加载</button>
    </view>

    <view class="location-sheet">
      <view
        class="summary"
        @touchstart="startDrag"
        @touchmove.stop.prevent="moveDrag"
        @touchend="endDrag"
        @touchcancel="cancelDrag"
      >
        <button class="grabber" :aria-label="progress > 0 ? '折叠操作区' : '展开操作区'" @tap="toggleActions">
          <view class="grabber-line" aria-hidden="true" />
        </button>

        <view class="identity">
          <image class="pet-avatar" :src="petAvatar" mode="aspectFill" aria-hidden="true" @error="petAvatar = defaultPetAvatar" />
          <text class="pet-name">{{ pet?.name || '宠物定位' }}</text>
          <view class="telemetry">
            <view class="battery-status" :class="{ unknown: battery === null }" :aria-label="batteryLabel">
              <view class="battery-icon" aria-hidden="true">
                <view v-if="battery !== null" class="battery-fill" :style="{ width: battery + '%' }" />
              </view>
            </view>
            <view class="signal-status" :aria-label="signalLabel">
              <view
                v-for="bar in 4"
                :key="bar"
                class="signal-bar"
                :class="{ received: signal !== null && bar <= signal }"
                :style="{ height: (5 + bar * 4) + 'rpx' }"
                aria-hidden="true"
              />
            </view>
          </view>
        </view>

        <view class="latest-location">
          <view class="address-pin" aria-hidden="true" />
          <view class="location-text">
            <view>{{ latestAddress }}</view>
            <view class="updated-at">{{ updatedAt ? '更新于 ' + updatedAt : '暂无更新时间' }}</view>
          </view>
        </view>
      </view>

      <view
        class="actions-viewport"
        :class="{ dragging, inert: !actionsAvailable }"
        :style="{ height: (progress * actionsHeight) + 'rpx' }"
        :aria-hidden="!actionsAvailable"
      >
        <view class="actions" :style="{ height: actionsHeight + 'rpx' }">
          <view class="primary-actions">
            <button
              v-for="action in primaryActions"
              :key="action.id"
              class="primary-action"
              :class="{ accent: action.id === 'navigate' }"
              @tap="handleAction(action.id)"
            >
              <text class="action-icon" :class="`icon-${action.id}`" aria-hidden="true">{{ action.icon }}</text>
              <text>{{ action.label }}</text>
            </button>
          </view>
          <view class="quick-actions">
            <button v-for="action in quickActions" :key="action.id" class="quick-action" @tap="handleAction(action.id)">
              <text class="action-icon" aria-hidden="true">{{ action.icon }}</text>
              <text>{{ action.label }}</text>
            </button>
          </view>
        </view>
      </view>
    </view>

    <view class="navigation location-nav">
      <button
        v-for="tab in navigationTabs"
        :key="tab.id"
        class="navigation-button"
        :class="{ active: tab.id === 'location' }"
        :aria-label="tab.label"
        @tap="selectTab(tab.id)"
      >
        <view class="navigation-badge" aria-hidden="true"><view :class="`${tab.id}-icon`" /></view>
        <text>{{ tab.label }}</text>
      </button>
    </view>
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { onLoad, onShow, onUnload } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { useLocationSheet } from '../../composables/useLocationSheet.js'
import { defaultTrackerViewport, fetchTrackerSnapshot, getLastViewedPet, normalizeTrackerSnapshot, showChoosePet, showNoTrackers } from '../../services/location.js'
import { avatarSource, defaultPetAvatar, downloadPetAvatar, listPets } from '../../services/pets.js'
import { getSession, goToLogin, requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const { actionsHeight, progress, dragging, actionsAvailable, startDrag, moveDrag, endDrag, cancelDrag, toggleActions } = useLocationSheet()
const pet = ref(null)
const petAvatar = ref(defaultPetAvatar)
const snapshot = ref(normalizeTrackerSnapshot(null))
const loadState = ref('loading')
const showTraffic = ref(false)
let petId = ''
let sequence = 0

const primaryActions = [
  { id: 'navigate', label: '导航寻宠', icon: '➤' },
  { id: 'sound', label: '声音寻宠', icon: '◖))' },
  { id: 'mode', label: '定位模式', icon: '☷' },
]
const quickActions = [
  { id: 'history', label: '历史轨迹', icon: '↝' },
  { id: 'fence', label: '电子围栏', icon: '◎' },
  { id: 'power', label: '远程开机', icon: '⏻' },
  { id: 'share', label: '分享位置', icon: '↗' },
]
const navigationTabs = [
  { id: 'home', label: '首页' },
  { id: 'location', label: '定位' },
  { id: 'profile', label: '我的' },
]

const battery = computed(() => snapshot.value.batteryPct)
const signal = computed(() => snapshot.value.signalBars)
const batteryLabel = computed(() => battery.value === null ? '电量未知' : `电量 ${battery.value}%`)
const signalLabel = computed(() => signal.value === null ? '信号未知' : `信号 ${signal.value} 格`)

const latestPosition = computed(() => snapshot.value.position)
const viewport = computed(() => {
  const fix = latestPosition.value
  return fix ? { latitude: fix.latitude, longitude: fix.longitude, scale: 16 } : defaultTrackerViewport
})
const markers = computed(() => {
  const fix = latestPosition.value
  return fix ? [{
    id: 1,
    latitude: fix.latitude,
    longitude: fix.longitude,
    iconPath: petAvatar.value.startsWith('/static/') ? petAvatar.value : defaultPetAvatar,
    width: 42,
    height: 42,
    anchor: { x: 0.5, y: 0.5 },
  }] : []
})
const latestAddress = computed(() => {
  const fix = latestPosition.value
  if (!fix) return {
    loading: '正在读取定位器',
    error: '暂时无法读取定位',
  }[loadState.value] || '暂无定位数据'
  return fix.address || `${fix.latitude.toFixed(5)}, ${fix.longitude.toFixed(5)}`
})
const updatedAt = computed(() => formatFixTime(latestPosition.value?.recordedAt))

onLoad((options) => { petId = options?.petId || '' })
onShow(loadTracker)
onUnload(() => { sequence++ })

async function loadTracker() {
  const session = requireSession()
  if (!session) return

  const request = ++sequence
  pet.value = null
  petAvatar.value = defaultPetAvatar
  snapshot.value = normalizeTrackerSnapshot(null)
  loadState.value = 'loading'

  try {
    const pets = await listPets(session.accessToken)
    if (!isCurrentRequest(request, session)) return

    const boundPets = pets.filter((item) => item.binding?.deviceId)
    const selectedId = petId || getLastViewedPet(session.user.userId)
    const selectedPet = boundPets.find((item) => item.petId === selectedId)
    if (!selectedPet) {
      const showPrompt = boundPets.length ? showChoosePet : showNoTrackers
      uni.navigateBack({
        success: showPrompt,
        fail: () => uni.reLaunch({ url: '/pages/home/index', success: showPrompt }),
      })
      return
    }

    pet.value = selectedPet
    loadPetAvatar(selectedPet, session, request)
    const result = await fetchTrackerSnapshot({
      deviceId: selectedPet.binding.deviceId,
      accessToken: session.accessToken,
    })
    if (!isCurrentRequest(request, session)) return
    snapshot.value = normalizeTrackerSnapshot(result)
    loadState.value = 'ready'
  } catch (failure) {
    if (!isCurrentRequest(request, session)) return
    if (failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
    } else {
      loadState.value = 'error'
    }
  }
}

function isCurrentRequest(request, session) {
  return request === sequence && getSession() === session
}

async function loadPetAvatar(selectedPet, session, request) {
  const url = selectedPet.avatarUrl
  if (url !== `/v1/pets/${selectedPet.petId}/avatar`) {
    petAvatar.value = avatarSource(url) || defaultPetAvatar
    return
  }

  try {
    const path = await downloadPetAvatar(selectedPet.petId, session.accessToken)
    if (isCurrentRequest(request, session)) petAvatar.value = path
  } catch {
    // The default avatar remains visible if the photo cannot be downloaded.
  }
}

function formatFixTime(raw) {
  if (!raw) return ''
  const time = new Date(raw)
  if (!Number.isFinite(time.getTime())) return ''
  const pad = (value) => String(value).padStart(2, '0')
  return `${time.getFullYear()}-${pad(time.getMonth() + 1)}-${pad(time.getDate())} ${pad(time.getHours())}:${pad(time.getMinutes())}`
}

function focusOnPet() {
  const fix = latestPosition.value
  if (!fix) {
    uni.showToast({ title: '暂无定位数据', icon: 'none' })
    return
  }
  uni.createMapContext('tracker-map').includePoints({
    points: [{ latitude: fix.latitude, longitude: fix.longitude }],
  })
}

function handleAction(action) {
  if (!actionsAvailable.value || !requireSession()) return
  if (action !== 'navigate') {
    uni.showToast({ title: '该功能待接入', icon: 'none' })
    return
  }

  const fix = latestPosition.value
  if (!fix) {
    uni.showToast({ title: '暂无定位数据', icon: 'none' })
    return
  }
  uni.openLocation({
    latitude: fix.latitude,
    longitude: fix.longitude,
    name: pet.value?.name || '宠物位置',
    address: fix.address,
    scale: 17,
    fail: () => uni.showToast({ title: '暂时无法打开地图', icon: 'none' }),
  })
}

function goBack() {
  uni.navigateBack({ fail: () => uni.reLaunch({ url: '/pages/home/index' }) })
}

function selectTab(tab) {
  if (tab === 'location' || !requireSession()) return
  const url = tab === 'home' ? '/pages/home/index' : '/pages/profile/index'
  const stack = getCurrentPages()
  if (stack[stack.length - 2]?.route === url.slice(1)) {
    uni.navigateBack({ fail: () => uni.reLaunch({ url }) })
  } else {
    uni.reLaunch({ url })
  }
}
</script>

<style scoped src="../../styles/location-sheet.css"></style>
<style scoped src="../../styles/app-navigation.css"></style>

<style scoped>
.location-page {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  height: 100vh;
  overflow: hidden;
  background: #faf2ee;
  color: #30201a;
}

.map-stage {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow: hidden;
  background: #f3ede4;
}

.tracker-map {
  position: absolute;
  top: 0;
  left: 0;
  width: 750rpx;
  height: 100%;
}

.map-unavailable {
  display: grid;
  height: 100%;
  place-items: center;
  color: #785b50;
  font-size: 27rpx;
}

.map-header {
  position: relative;
  padding-top: env(safe-area-inset-top);
  pointer-events: none;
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

.back-button,
.map-tool,
.reload-button {
  max-width: none;
  margin: 0;
  padding: 0;
  line-height: 1;
}

.back-button::after,
.map-tool::after,
.reload-button::after {
  border: 0;
}

.back-button {
  position: absolute;
  left: 36rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 62rpx;
  height: 62rpx;
  border-radius: 50%;
  background: #fff9f3;
  color: inherit;
  pointer-events: auto;
}

.back-chevron {
  box-sizing: border-box;
  width: 14rpx;
  height: 14rpx;
  margin-left: 6rpx;
  border-top: 3rpx solid currentColor;
  border-right: 3rpx solid currentColor;
  transform: rotate(-135deg);
}

.map-tools {
  position: absolute;
  right: 28rpx;
  bottom: 112rpx;
  display: flex;
  flex-direction: column;
  padding: 4rpx;
  border: 1px solid #f0e4db;
  border-radius: 40rpx;
  background: #fffdfb;
  box-shadow: 0 7rpx 20rpx rgba(84, 46, 29, 0.11);
}

.map-tool {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8rpx;
  width: 74rpx;
  height: 76rpx;
  border-radius: 38rpx;
  background: transparent;
  color: #785b50;
  font-size: 20rpx;
}

.map-tool.active-tool,
.find-tool {
  background: #f8ebe3;
  color: #ad4624;
}

.road-icon {
  position: relative;
  width: 28rpx;
  height: 26rpx;
}

.road-layer,
.road-icon::before,
.road-icon::after {
  position: absolute;
  left: 6rpx;
  box-sizing: border-box;
  width: 16rpx;
  height: 16rpx;
  border: 2rpx solid currentColor;
  border-radius: 3rpx;
  transform: scaleY(0.65) rotate(45deg);
}

.road-layer {
  top: 1rpx;
}

.road-icon::before,
.road-icon::after {
  border-top: 0;
  border-left: 0;
  content: '';
}

.road-icon::before {
  top: 6rpx;
}

.road-icon::after {
  top: 11rpx;
}

.paw-icon {
  position: relative;
  width: 18rpx;
  height: 13rpx;
  margin-top: 8rpx;
  border-radius: 65% 65% 42% 42%;
  background: currentColor;
}

.paw-icon::before {
  position: absolute;
  top: -9rpx;
  left: 6rpx;
  width: 6rpx;
  height: 7rpx;
  border-radius: 50%;
  background: currentColor;
  box-shadow: -9rpx 4rpx currentColor, 9rpx 4rpx currentColor;
  content: '';
}

.reload-button {
  position: absolute;
  top: 26%;
  left: 50%;
  padding: 20rpx 28rpx;
  border-radius: 28rpx;
  background: #fff9f3;
  color: #a84628;
  font-size: 25rpx;
  transform: translateX(-50%);
}

.navigation.location-nav {
  position: relative;
  flex-shrink: 0;
}

</style>
