<template>
  <view class="fence-page">
    <view id="fence-map-stage" class="map-stage">
      <!-- #ifdef MP-WEIXIN -->
      <map
        v-if="mapStyle"
        id="fence-map"
        class="fence-map"
        :style="mapStyle"
        :latitude="viewport.latitude"
        :longitude="viewport.longitude"
        :scale="viewport.scale"
        :markers="markers"
        :circles="mapCircles"
        :show-location="false"
        :show-scale="true"
        :enable-scroll="!fenceBusy"
        :enable-zoom="!fenceBusy"
        @regionchange="onRegionChange"
      />
      <view v-if="draft && mapStyle" class="center-crosshair" aria-hidden="true" />
      <text v-if="draft && mapStyle" class="center-hint">拖动地图选择围栏中心</text>
      <view v-if="mapStyle" class="zoom-controls" :style="zoomStyle">
        <button class="zoom-button" aria-label="放大地图" :disabled="fenceBusy" @tap="zoomMap(1)">+</button>
        <button class="zoom-button" aria-label="缩小地图" :disabled="fenceBusy" @tap="zoomMap(-1)">−</button>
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
          <text class="header-title">{{ draft ? (fence ? '编辑围栏' : '新建围栏') : '电子围栏' }}</text>
        </view>
      </view>
    </view>

    <view v-if="draft || fence" class="fence-panel">
      <FenceSetupSheet
        v-if="draft"
        :draft="draft"
        :saving="pendingAction === 'save'"
        :clearing="pendingAction === 'clear'"
        :editing="Boolean(fence)"
        @change="updateDraft"
        @cancel="closeSetup"
        @clear="clearSavedFence"
        @confirm="confirmSetup"
      />
      <FenceSavedSheet
        v-else
        :pet-name="petName"
        :pet-avatar="petAvatar"
        :status="fenceReading.status"
        :distance="distanceLabel"
        :address="fence.address"
        :radius="fence.radiusMeters"
        @avatar-error="resetAvatar"
        @edit="openSetup"
      />
    </view>

    <view v-else class="fence-sheet">
      <view class="fence-summary">
        <image class="pet-avatar" :src="petAvatar" mode="aspectFill" aria-hidden="true" @error="resetAvatar" />
        <view class="pet-identity">
          <text class="pet-name">{{ petName || '宠物' }}</text>
          <view class="fence-status">
            <view class="status-dot" aria-hidden="true" />
            <text>围栏未启用</text>
          </view>
        </view>
        <view class="fence-distance">
          <text class="distance-label">距离</text>
          <text class="distance-value">--</text>
        </view>
      </view>

      <view v-if="fenceLoadState !== 'ready'" class="empty-card">
        <text class="empty-title">{{ fenceLoadState === 'loading' ? '正在加载电子围栏' : '暂时无法加载电子围栏' }}</text>
      </view>

      <view v-else class="empty-card">
        <view class="fence-icon" aria-hidden="true"><view class="fence-ring" /></view>
        <text class="empty-title">还没有围栏</text>
        <text class="empty-copy">新建后，{{ petName || '宠物' }}进出围栏时，你会收到提醒。</text>
      </view>

      <button v-if="fenceLoadState === 'error'" class="create-button" @tap="retryFence">重新加载</button>
      <button v-else-if="fenceLoadState === 'ready'" class="create-button" @tap="openSetup">
        <text class="create-plus" aria-hidden="true">+</text>
        <text>新建围栏</text>
      </button>
    </view>
  </view>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { onHide, onLoad, onReady, onResize, onShow, onUnload } from '@dcloudio/uni-app'
import FenceSavedSheet from '../../components/FenceSavedSheet.vue'
import FenceSetupSheet from '../../components/FenceSetupSheet.vue'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { clearGeofence, fetchGeofence, getFenceStatus, saveGeofence } from '../../services/geofence.js'
import { defaultTrackerViewport, fetchTrackerSnapshot, normalizeTrackerSnapshot } from '../../services/location.js'
import { avatarSource, defaultPetAvatar, downloadPetAvatar, findPet } from '../../services/pets.js'
import { getSession, goToLogin, requireSession } from '../../services/session.js'
import { createTrackerMarkerRenderer } from '../../services/trackerMarker.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const fallbackMarker = '/static/pets/tracker-marker.png'
const markerRenderer = createTrackerMarkerRenderer()
const fenceStroke = '#c45228'
const fenceFill = '#c4522826'
const petName = ref('')
const petAvatar = ref(defaultPetAvatar)
const markerIcon = ref(fallbackMarker)
const position = ref(null)
const viewport = ref(defaultTrackerViewport)
const mapStyle = ref('')
const draft = ref(null)
const fence = ref(null)
const fenceLoadState = ref('loading')
const pendingAction = ref('')
const fenceBusy = computed(() => Boolean(pendingAction.value))
let petId = ''
let visible = false
let showSequence = 0
let zoomSequence = 0
let centerSequence = 0
let mapTimer
let trackerTimer
let viewportInitialized = false
let activeMutation = null
let fenceRevision = 0

const zoomStyle = computed(() => ({ top: `calc(${headerTop.value || '0px'} + ${headerHeight.value}px + 42rpx)` }))
const markers = computed(() => position.value ? [{
  id: 1,
  latitude: position.value.latitude,
  longitude: position.value.longitude,
  iconPath: markerIcon.value,
  width: 36,
  height: 42,
  anchor: { x: 0.5, y: 1 },
}] : [])
const fenceReading = computed(() => getFenceStatus(fence.value, position.value))
const distanceLabel = computed(() => {
  const { distance } = fenceReading.value
  if (distance === null) return ''
  return distance < 1000 ? `${Math.round(distance)} 米` : `${(distance / 1000).toFixed(1)} 公里`
})
const mapCircles = computed(() => {
  const boundary = draft.value || fence.value
  const center = boundary || position.value
  if (!center) return []
  return [{
    latitude: center.latitude,
    longitude: center.longitude,
    radius: boundary?.range ?? boundary?.radiusMeters ?? 85,
    strokeWidth: 1,
    color: boundary ? fenceStroke : '#b452343d',
    fillColor: boundary ? fenceFill : '#c7724926',
  }]
})

onLoad((options) => {
  petId = typeof options?.petId === 'string' ? options.petId : ''
})

onShow(() => {
  visible = true
  const request = ++showSequence
  scheduleMapMeasure()
  const session = requireSession()
  if (!session) return
  if (!petId) {
    fenceLoadState.value = 'error'
    return
  }
  void loadPet(session, request)
  void loadFence(session, request)
})

onReady(measureMap)
onResize(scheduleMapMeasure)
const panelState = computed(() => draft.value ? 'setup' : fence.value ? 'saved' : fenceLoadState.value)
watch([panelState, () => fence.value?.address], scheduleMapMeasure)
onHide(hidePage)
onUnload(() => {
  hidePage()
  markerRenderer.dispose()
})

function hidePage() {
  visible = false
  showSequence += 1
  zoomSequence += 1
  centerSequence += 1
  clearTimeout(mapTimer)
  clearTimeout(trackerTimer)
}

function isCurrent(session, request) {
  return visible && request === showSequence && getSession() === session
}

async function loadPet(session, request) {
  try {
    const pet = await findPet(petId, session.accessToken)
    if (!isCurrent(session, request)) return
    if (!pet) {
      petName.value = ''
      resetAvatar()
      position.value = null
      return
    }
    petName.value = pet.name
    if (pet.binding?.deviceId) void pollPosition(pet.binding.deviceId, session, request)
    else position.value = null
    await loadAvatar(pet, session, request)
  } catch (failure) {
    if (isCurrent(session, request) && failure?.code === 'UNAUTHENTICATED') goToLogin()
  }
}

async function pollPosition(deviceId, session, request) {
  if (!isCurrent(session, request)) return
  try {
    const snapshot = await fetchTrackerSnapshot({ deviceId, accessToken: session.accessToken })
    if (isCurrent(session, request)) {
      position.value = normalizeTrackerSnapshot(snapshot).position
      if (!viewportInitialized && position.value && !draft.value && !fence.value) {
        viewportInitialized = true
        resetViewport()
      }
    }
  } catch (failure) {
    if (isCurrent(session, request) && failure?.code === 'UNAUTHENTICATED') goToLogin()
  }
  if (isCurrent(session, request)) {
    trackerTimer = setTimeout(() => void pollPosition(deviceId, session, request), 3000)
  }
}

async function loadFence(session, request) {
  if (activeMutation) await activeMutation
  if (!isCurrent(session, request)) return
  const revision = fenceRevision
  try {
    const saved = await fetchGeofence(petId, session.accessToken)
    if (!isCurrent(session, request) || revision !== fenceRevision) return
    fence.value = saved
    fenceLoadState.value = 'ready'
    if (!draft.value && saved) {
      viewportInitialized = true
      resetViewport()
    }
  } catch (failure) {
    if (!isCurrent(session, request) || revision !== fenceRevision) return
    if (failure?.code === 'UNAUTHENTICATED') goToLogin()
    else if (!fence.value) fenceLoadState.value = 'error'
  }
}

function retryFence() {
  const session = requireSession()
  if (!session || !petId || fenceLoadState.value === 'loading') return
  fenceLoadState.value = 'loading'
  void loadFence(session, showSequence)
}

function resetViewport() {
  zoomSequence += 1
  const center = draft.value || fence.value || position.value
  if (!center) {
    viewport.value = defaultTrackerViewport
    return
  }
  const { latitude, longitude } = center
  const radius = center.range ?? center.radiusMeters
  const scale = radius ? Math.max(14, Math.min(17, Math.floor(15 + Math.log2(500 / radius)))) : 17
  viewport.value = { latitude, longitude, scale }
}

async function loadAvatar(pet, session, request) {
  const immediateAvatar = avatarSource(pet.avatarUrl) || defaultPetAvatar
  petAvatar.value = immediateAvatar
  markerIcon.value = fallbackMarker
  let source = immediateAvatar
  if (pet.avatarUrl === `/v1/pets/${pet.petId}/avatar`) {
    try {
      source = await downloadPetAvatar(pet.petId, session.accessToken)
    } catch (failure) {
      if (failure?.code === 'UNAUTHENTICATED') throw failure
      source = immediateAvatar
    }
  }
  if (!isCurrent(session, request)) return
  petAvatar.value = source || immediateAvatar
  const path = petAvatar.value
  if (path === defaultPetAvatar) return
  const icon = await markerRenderer.render(path)
  if (isCurrent(session, request) && petAvatar.value === path && icon) markerIcon.value = icon
}

function resetAvatar() {
  petAvatar.value = defaultPetAvatar
  markerIcon.value = fallbackMarker
}

function scheduleMapMeasure() {
  clearTimeout(mapTimer)
  if (visible) mapTimer = setTimeout(measureMap, 150)
}

function measureMap() {
  // #ifdef MP-WEIXIN
  if (!visible) return
  const request = showSequence
  const panel = panelState.value
  uni.createSelectorQuery().select('#fence-map-stage').boundingClientRect((rect) => {
    if (!visible || request !== showSequence || panel !== panelState.value || !rect) return
    const width = Math.round(rect.width)
    const height = Math.round(rect.height)
    if (width > 0 && height > 0) mapStyle.value = `width:${width}px;height:${height}px`
  }).exec()
  // #endif
}

function readMapCenter() {
  return new Promise((resolve, reject) => {
    uni.createMapContext('fence-map').getCenterLocation({ success: resolve, fail: reject })
  })
}

function validCenter(center) {
  return Number.isFinite(center?.latitude) && Math.abs(center.latitude) <= 90 &&
    Number.isFinite(center?.longitude) && Math.abs(center.longitude) <= 180
}

async function onRegionChange(event) {
  const { detail } = event
  const type = detail?.type || event.type
  const cause = detail?.causedBy || event.causedBy
  if (!draft.value || fenceBusy.value || type !== 'end' || cause === 'update') return
  const request = ++centerSequence
  try {
    const center = validCenter(detail?.centerLocation) ? detail.centerLocation : await readMapCenter()
    if (visible && request === centerSequence && draft.value && !fenceBusy.value && validCenter(center)) {
      draft.value.latitude = center.latitude
      draft.value.longitude = center.longitude
    }
  } catch {
    // Keep the last valid preview until the map can report its center.
  }
}

function zoomMap(step) {
  // #ifdef MP-WEIXIN
  if (!mapStyle.value || !visible || fenceBusy.value) return
  const request = ++zoomSequence
  const map = uni.createMapContext('fence-map')
  map.getScale({
    success({ scale }) {
      if (!Number.isFinite(scale)) return
      map.getCenterLocation({
        success({ latitude, longitude }) {
          if (visible && request === zoomSequence) {
            viewport.value = { latitude, longitude, scale: Math.max(3, Math.min(20, Math.round(scale) + step)) }
          }
        },
      })
    },
  })
  // #endif
}

function goBack() {
  if (draft.value) {
    closeSetup()
    return
  }
  uni.navigateBack({ fail: () => uni.reLaunch({ url: '/pages/home/index' }) })
}

function openSetup() {
  if (fenceLoadState.value !== 'ready' || fenceBusy.value) return
  centerSequence += 1
  const saved = fence.value
  const { latitude, longitude } = saved || position.value || defaultTrackerViewport
  draft.value = {
    latitude,
    longitude,
    range: saved?.radiusMeters ?? 500,
    notifyEnter: saved?.notifyEnter ?? false,
    notifyExit: saved?.notifyExit ?? true,
  }
  resetViewport()
}

function updateDraft(changes) {
  if (draft.value && !fenceBusy.value) Object.assign(draft.value, changes)
}

function closeSetup() {
  if (fenceBusy.value) return
  centerSequence += 1
  draft.value = null
  resetViewport()
}

function confirmSetup() {
  const setup = draft.value
  if (!setup || fenceBusy.value) return
  if (!mapStyle.value) {
    uni.showToast({ title: '请等地图加载后再保存', icon: 'none' })
    return
  }
  const session = requireSession()
  if (!session) return
  return runFenceMutation('save', () => persistFence(setup, session))
}

function clearSavedFence() {
  if (!draft.value || !fence.value || fenceBusy.value) return
  const session = requireSession()
  if (!session) return
  return runFenceMutation('clear', () => removeFence(session))
}

function runFenceMutation(action, operation) {
  pendingAction.value = action
  fenceRevision += 1
  zoomSequence += 1
  centerSequence += 1
  activeMutation = operation().finally(() => {
    pendingAction.value = ''
    activeMutation = null
  })
  return activeMutation
}

async function removeFence(session) {
  try {
    await clearGeofence(petId, session.accessToken)
    if (getSession() !== session) return
    fence.value = null
    draft.value = null
    fenceLoadState.value = 'ready'
    viewportInitialized = Boolean(position.value)
    resetViewport()
    if (visible) uni.showToast({ title: '围栏已清除', icon: 'success' })
  } catch (failure) {
    if (!visible || getSession() !== session) return
    if (failure?.code === 'UNAUTHENTICATED') goToLogin()
    else uni.showToast({ title: '围栏清除失败，请重试', icon: 'none' })
  }
}

async function persistFence(setup, session) {
  let center
  try {
    center = await readMapCenter()
    if (!validCenter(center)) throw new Error('Invalid map center')
  } catch {
    if (visible && draft.value === setup) uni.showToast({ title: '无法获取地图中心，请重试', icon: 'none' })
    return
  }
  if (getSession() !== session || draft.value !== setup) return
  try {
    const saved = await saveGeofence(petId, {
      latitude: center.latitude,
      longitude: center.longitude,
      radiusMeters: setup.range,
      notifyEnter: setup.notifyEnter,
      notifyExit: setup.notifyExit,
    }, session.accessToken)
    if (getSession() !== session || draft.value !== setup) return
    fence.value = saved
    fenceLoadState.value = 'ready'
    draft.value = null
    viewportInitialized = true
    resetViewport()
    if (visible) uni.showToast({ title: '围栏已保存', icon: 'success' })
  } catch (failure) {
    if (!visible || getSession() !== session || draft.value !== setup) return
    if (failure?.code === 'UNAUTHENTICATED') goToLogin()
    else uni.showToast({ title: '围栏保存失败，请重试', icon: 'none' })
  }
}
</script>

<style scoped>
.fence-page {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  height: 100vh;
  overflow: hidden;
  background: #ede8df;
  color: #30201a;
}

.map-stage {
  position: relative;
  flex: 1 1 0;
  min-height: 0;
  overflow: hidden;
}

.fence-map {
  position: absolute;
  top: 0;
  left: 0;
}

.center-crosshair {
  position: absolute;
  z-index: 1;
  top: 50%;
  left: 50%;
  box-sizing: border-box;
  width: 36rpx;
  height: 36rpx;
  transform: translate(-50%, -50%);
  border: 3rpx solid #c45228;
  border-radius: 50%;
  box-shadow: 0 0 0 4rpx #fff;
  pointer-events: none;
}

.center-crosshair::after {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 8rpx;
  height: 8rpx;
  transform: translate(-50%, -50%);
  border-radius: 50%;
  background: #c45228;
  content: '';
}

.center-hint {
  position: absolute;
  z-index: 1;
  bottom: 64rpx;
  left: 50%;
  padding: 10rpx 22rpx;
  transform: translateX(-50%);
  border-radius: 24rpx;
  background: #fffdfc;
  color: #66473b;
  font-size: 23rpx;
  white-space: nowrap;
  pointer-events: none;
}

.map-unavailable {
  display: grid;
  height: 100%;
  place-items: center;
  color: #775e51;
  font-size: 26rpx;
}

.map-header {
  position: absolute;
  z-index: 2;
  top: 0;
  left: 0;
  right: 0;
}

.header-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
}

.header-title {
  font-size: 34rpx;
  font-weight: 700;
}

.back-button {
  position: absolute;
  left: 44rpx;
  top: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 62rpx;
  height: 62rpx;
  margin: 0;
  padding: 0;
  transform: translateY(-50%);
  border: 0;
  border-radius: 50%;
  background: #fbf2eb;
  color: #30201a;
}

.back-chevron {
  width: 12rpx;
  height: 12rpx;
  border-left: 2rpx solid currentColor;
  border-bottom: 2rpx solid currentColor;
  transform: translateX(2rpx) rotate(45deg);
}

.zoom-controls {
  position: absolute;
  z-index: 2;
  right: 26rpx;
  display: flex;
  flex-direction: column;
  width: 76rpx;
  overflow: hidden;
  border-radius: 22rpx;
  background: #fffdfb;
  box-shadow: 0 6rpx 20rpx #51382b18;
}

.zoom-button {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 72rpx;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: #66473b;
  font-size: 38rpx;
}

.zoom-button + .zoom-button {
  border-top: 1rpx solid #eee1d8;
}

.back-button::after,
.zoom-button::after,
.create-button::after {
  border: 0;
}

.fence-panel,
.fence-sheet {
  position: relative;
  z-index: 3;
  flex: 0 0 auto;
  overflow: hidden;
  border-radius: 40rpx 40rpx 0 0;
}

.fence-panel {
  background: #fffdfc;
}

.fence-sheet {
  box-sizing: border-box;
  padding: 24rpx 52rpx 30rpx;
  padding-bottom: calc(30rpx + env(safe-area-inset-bottom));
  background: #fdf7f2;
}

.fence-summary {
  display: flex;
  align-items: center;
  gap: 18rpx;
  min-height: 94rpx;
  margin-bottom: 20rpx;
}

.pet-avatar {
  flex: 0 0 auto;
  width: 92rpx;
  height: 92rpx;
  border-radius: 50%;
  background: #f6e5da;
}

.pet-identity {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  gap: 16rpx;
  min-width: 0;
}

.pet-name {
  overflow: hidden;
  font-size: 35rpx;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fence-status {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 7rpx;
  padding: 5rpx 13rpx;
  border-radius: 24rpx;
  background: #f0e6dd;
  color: #806658;
  font-size: 20rpx;
  white-space: nowrap;
}

.status-dot {
  width: 8rpx;
  height: 8rpx;
  border-radius: 50%;
  background: #917567;
}

.fence-distance {
  display: flex;
  flex: 0 0 auto;
  flex-direction: column;
  align-items: flex-end;
  gap: 4rpx;
}

.distance-label {
  color: #806658;
  font-size: 21rpx;
}

.distance-value {
  font-size: 27rpx;
  font-weight: 700;
}

.empty-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  min-height: 214rpx;
  padding: 18rpx;
  border: 1rpx solid #f0e0d5;
  border-radius: 30rpx;
  background: #fffdfb;
  text-align: center;
}

.fence-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 73rpx;
  height: 73rpx;
  margin-bottom: 10rpx;
  border-radius: 24rpx;
  background: #f8ece4;
  color: #bc5533;
}

.fence-ring {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  width: 30rpx;
  height: 30rpx;
  border: 2rpx dashed currentColor;
  border-radius: 50%;
}

.fence-ring::after {
  width: 10rpx;
  height: 10rpx;
  border-radius: 50%;
  background: currentColor;
  content: '';
}

.empty-title {
  font-size: 33rpx;
  font-weight: 700;
}

.empty-copy {
  margin-top: 8rpx;
  color: #7d665b;
  font-size: 22rpx;
  line-height: 1.4;
}

.create-button {
  display: flex;
  box-sizing: border-box;
  width: 100%;
  align-items: center;
  justify-content: center;
  gap: 12rpx;
  min-height: 93rpx;
  margin: 20rpx 0 0;
  padding: 0 24rpx;
  border: 0;
  border-radius: 28rpx;
  background: #c45228;
  color: #fff;
  font-size: 31rpx;
  font-weight: 700;
  line-height: 1.2;
}

.create-plus {
  font-size: 32rpx;
}
</style>
