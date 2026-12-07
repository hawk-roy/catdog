<template>
  <view class="history-page">
    <view id="history-map-stage" class="map-stage">
      <!-- #ifdef MP-WEIXIN -->
      <map
        v-if="mapStyle"
        id="history-map"
        class="track-map"
        :style="mapStyle"
        :latitude="viewport.latitude"
        :longitude="viewport.longitude"
        :scale="viewport.scale"
        :markers="markers"
        :polyline="polylines"
        :show-location="false"
      />
      <view v-if="mapStyle" class="zoom-controls">
        <button class="zoom-button" aria-label="放大地图" @tap="zoomMap(1)">+</button>
        <button class="zoom-button" aria-label="缩小地图" @tap="zoomMap(-1)">−</button>
      </view>
      <!-- #endif -->
      <!-- #ifndef MP-WEIXIN -->
      <view class="map-unavailable">请在微信小程序中查看地图</view>
      <!-- #endif -->

      <view class="map-header" :style="{ paddingTop: headerTop }">
        <view class="header-row" :style="{ height: `${headerHeight}px` }">
          <button class="history-back" aria-label="返回" @tap="goBack">
            <view class="back-chevron" aria-hidden="true" />
          </button>
          <text class="header-title">历史轨迹</text>
        </view>
        <button class="date-control" hover-class="none" :aria-label="'选择日期，' + dateLabel" @tap="openDatePicker">
          <view class="calendar-badge" aria-hidden="true"><view class="calendar-icon" /></view>
          <text class="date-label">{{ dateLabel }}</text>
          <text class="week-label">{{ weekLabel }}</text>
          <view class="date-chevron" aria-hidden="true" />
        </button>
      </view>
    </view>

    <view class="playback-sheet">
      <view class="playback-summary">
        <image class="pet-avatar" :src="petAvatar" mode="aspectFill" aria-hidden="true" @error="resetAvatar" />
        <view class="pet-details">
          <view class="pet-name">{{ petName || '宠物定位' }}</view>
          <view class="summary-caption">轨迹回放</view>
        </view>
        <view v-if="currentPoint" class="point-details">
          <view class="current-time">{{ formatBeijingTime(currentPoint.recordedAt) }}</view>
          <view class="summary-caption">定位点 {{ pointNumber }} / {{ points.length }}</view>
        </view>
      </view>

      <view v-if="loadState === 'ready' && points.length" class="playback-controls">
        <button
          class="play-button"
          :disabled="points.length < 2"
          :aria-label="playing ? '暂停轨迹回放' : '播放历史轨迹'"
          @tap="togglePlayback"
        >
          <view class="play-symbol" :class="{ paused: playing }" aria-hidden="true" />
        </button>
        <view class="playback-timeline">
          <slider
            class="track-slider"
            :min="0"
            :max="Math.max(lastPointIndex, 1)"
            :value="pointIndex"
            :step="1"
            :disabled="points.length < 2"
            :block-size="12"
            block-color="#b74a29"
            active-color="#b74a29"
            background-color="#ead9d0"
            aria-label="轨迹回放进度"
            @changing="seek"
            @change="seek"
          />
          <view class="time-range">
            <text>起点 {{ startTime }}</text>
            <text v-if="points.length > 1">终点 {{ endTime }}</text>
          </view>
        </view>
      </view>
      <view v-else class="playback-message" aria-live="polite">
        <text>{{ statusMessage }}</text>
        <button v-if="loadState === 'error'" class="retry-button" @tap="refreshHistory">重试</button>
      </view>
      <view v-if="truncated" class="limit-message">轨迹点较多，已显示当天最早的 {{ points.length }} 个定位点</view>
    </view>
  </view>

  <view v-if="datePickerOpen" class="date-picker-layer">
    <TrackHistoryDatePicker
      :value="date"
      :max-date="latestDate"
      @confirm="selectDate"
      @cancel="datePickerOpen = false"
    />
  </view>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { onHide, onLoad, onReady, onResize, onShow, onUnload } from '@dcloudio/uni-app'
import TrackHistoryDatePicker from '../../components/TrackHistoryDatePicker.vue'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { isLocalWeChatDevelopment } from '../../config.js'
import { defaultTrackerViewport } from '../../services/location.js'
import { avatarSource, defaultPetAvatar, downloadPetAvatar, listPets } from '../../services/pets.js'
import { getSession, goToLogin, requireSession } from '../../services/session.js'
import { beijingToday, fetchTrackHistory, formatBeijingTime } from '../../services/trackHistory.js'
import { createTrackerMarkerRenderer } from '../../services/trackerMarker.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const markerRenderer = createTrackerMarkerRenderer()
const fallbackMarker = '/static/pets/tracker-marker.png'
const startIcon = '/static/pets/track-start.png'
const endIcon = '/static/pets/track-end.png'
const maxProgressPolylinePoints = 1000
const latestDate = ref(beijingToday())
const date = ref(latestDate.value)
const datePickerOpen = ref(false)
const petName = ref('')
const petAvatar = ref(defaultPetAvatar)
const markerIcon = ref(fallbackMarker)
const points = ref([])
const truncated = ref(false)
const loadState = ref('loading')
const errorMessage = ref('')
const pointIndex = ref(0)
const playing = ref(false)
const mapStyle = ref('')
const viewport = ref(defaultTrackerViewport)
let petId = ''
let visible = false
let pageSession = null
let identityLoaded = false
let requestSequence = 0
let visibilitySequence = 0
let zoomSequence = 0
let mapSize = { width: 0, height: 0 }
let mapTimer
let playbackTimer

const dateLabel = computed(() => {
  const [year, month, day] = date.value.split('-')
  return `${year}年${Number(month)}月${Number(day)}日`
})
const weekLabel = computed(() => `周${'日一二三四五六'[new Date(`${date.value}T00:00:00Z`).getUTCDay()]}`)
const currentPoint = computed(() => points.value[pointIndex.value])
const lastPointIndex = computed(() => points.value.length - 1)
const pointNumber = computed(() => String(pointIndex.value + 1).padStart(2, '0'))
const startTime = computed(() => formatBeijingTime(points.value[0]?.recordedAt, false))
const endTime = computed(() => formatBeijingTime(points.value[lastPointIndex.value]?.recordedAt, false))
const statusMessage = computed(() => {
  if (loadState.value === 'loading') return '正在读取历史轨迹'
  if (loadState.value === 'error') return errorMessage.value
  return '当天暂无定位记录'
})

const markers = computed(() => {
  const fix = currentPoint.value
  if (!fix) return []
  const start = points.value[0]
  const end = points.value[lastPointIndex.value]
  const sameEndpoint = lastPointIndex.value > 0 && start.latitude === end.latitude && start.longitude === end.longitude
  const result = [
    {
      id: 1, latitude: start.latitude, longitude: start.longitude, iconPath: startIcon,
      width: 22, height: 22, anchor: { x: sameEndpoint ? 1 : 0.5, y: 0.5 },
    },
  ]
  if (lastPointIndex.value > 0) {
    result.push({
      id: 2, latitude: end.latitude, longitude: end.longitude, iconPath: endIcon,
      width: 22, height: 22, anchor: { x: sameEndpoint ? 0 : 0.5, y: 0.5 },
    })
  }
  result.push({
    id: 3, latitude: fix.latitude, longitude: fix.longitude, iconPath: markerIcon.value,
    width: 36, height: 42, anchor: { x: 0.5, y: 1 }, zIndex: 2,
  })
  return result
})

const routePoints = computed(() => points.value.map(({ latitude, longitude }) => ({ latitude, longitude })))
const polylines = computed(() => {
  if (routePoints.value.length < 2) return []
  const line = { points: routePoints.value, color: '#C1765AFF', width: 5, borderColor: '#FFF9F5FF', borderWidth: 2 }
  if (routePoints.value.length > maxProgressPolylinePoints) return [line]
  return pointIndex.value > 0 ? [line, {
    ...line, points: routePoints.value.slice(0, pointIndex.value + 1), color: '#AB4123FF',
  }] : [line]
})

onLoad((options) => { petId = options?.petId || '' })
onShow(() => {
  visible = true
  latestDate.value = beijingToday()
  const session = requireSession()
  if (!session) return
  if (pageSession !== session) {
    pageSession = session
    identityLoaded = false
    petName.value = ''
    resetAvatar()
    loadState.value = 'loading'
  }
  if (petId && !identityLoaded) readPet(session)
  if (loadState.value !== 'ready') refreshHistory()
  scheduleMapMeasure()
})
onReady(measureMap)
onResize(scheduleMapMeasure)
watch([loadState, lastPointIndex, truncated], scheduleMapMeasure)
onHide(hidePage)
onUnload(() => {
  hidePage()
  markerRenderer.dispose()
})

function hidePage() {
  visible = false
  datePickerOpen.value = false
  requestSequence++
  visibilitySequence++
  zoomSequence++
  clearTimeout(mapTimer)
  pausePlayback()
}

function resetAvatar() {
  petAvatar.value = defaultPetAvatar
  markerIcon.value = fallbackMarker
}

function checkSession(session) {
  return visible && getSession() === session
}

async function readPet(session) {
  const request = visibilitySequence
  try {
    const pets = await listPets(session.accessToken)
    if (request !== visibilitySequence || !checkSession(session)) return
    const pet = pets.find((item) => item.petId === petId)
    if (!pet) {
      identityLoaded = true
      return
    }
    petName.value = pet.name
    const privateAvatar = pet.avatarUrl === `/v1/pets/${petId}/avatar`
    const path = privateAvatar ? await downloadPetAvatar(petId, session.accessToken) : avatarSource(pet.avatarUrl)
    if (request !== visibilitySequence || !checkSession(session)) return
    if (!path || path === defaultPetAvatar) {
      identityLoaded = true
      return
    }
    petAvatar.value = path
    const marker = await markerRenderer.render(path)
    if (request === visibilitySequence && checkSession(session) && petAvatar.value === path) {
      markerIcon.value = marker || fallbackMarker
      identityLoaded = true
    }
  } catch (failure) {
    if (request === visibilitySequence && checkSession(session) && failure?.code === 'UNAUTHENTICATED') goToLogin()
  }
}

function openDatePicker() {
  latestDate.value = beijingToday()
  datePickerOpen.value = true
}

function selectDate(nextDate) {
  datePickerOpen.value = false
  if (!nextDate || nextDate === date.value || nextDate > latestDate.value) return
  date.value = nextDate
  refreshHistory()
}

async function refreshHistory() {
  const session = requireSession()
  if (!session || !visible) return
  const request = ++requestSequence
  const requestedDate = date.value
  zoomSequence++
  pausePlayback()
  pointIndex.value = 0
  points.value = []
  truncated.value = false
  viewport.value = defaultTrackerViewport
  loadState.value = 'loading'
  if (!petId) {
    loadState.value = 'unavailable'
    return
  }

  try {
    const result = await fetchTrackHistory({ petId, date: requestedDate, accessToken: session.accessToken })
    if (request !== requestSequence || !checkSession(session)) return
    points.value = result.points
    truncated.value = result.truncated
    loadState.value = 'ready'
    fitRoute()
  } catch (failure) {
    if (request !== requestSequence || !checkSession(session)) return
    if (failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
      return
    }
    if (failure?.code === 'NOT_FOUND') {
      loadState.value = 'unavailable'
      return
    }
    loadState.value = 'error'
    errorMessage.value = failure?.code === 'API_ERROR' && failure.statusCode === 404 && isLocalWeChatDevelopment()
      ? '请先重启新版 Go 服务' : '历史轨迹加载失败'
  }
}

function pausePlayback() {
  clearInterval(playbackTimer)
  playbackTimer = undefined
  playing.value = false
}

function togglePlayback() {
  if (playing.value) {
    pausePlayback()
    return
  }
  if (!visible || lastPointIndex.value < 1) return
  if (pointIndex.value === lastPointIndex.value) pointIndex.value = 0
  playing.value = true
  playbackTimer = setInterval(() => {
    if (!checkSession(pageSession)) {
      pausePlayback()
      return
    }
    pointIndex.value++
    if (pointIndex.value >= lastPointIndex.value) pausePlayback()
  }, 1000)
}

function seek(event) {
  const index = Number(event.detail.value)
  if (!Number.isInteger(index) || lastPointIndex.value < 1) return
  pausePlayback()
  pointIndex.value = Math.max(0, Math.min(lastPointIndex.value, index))
}

function scheduleMapMeasure() {
  clearTimeout(mapTimer)
  if (visible) mapTimer = setTimeout(measureMap, 150)
}

function measureMap() {
  // #ifdef MP-WEIXIN
  if (!visible) return
  const request = visibilitySequence
  uni.createSelectorQuery().select('#history-map-stage').boundingClientRect((rect) => {
    if (!visible || request !== visibilitySequence || !rect) return
    const width = Math.round(rect.width)
    const height = Math.round(rect.height)
    if (!(width > 0 && height > 0)) return
    if (width === mapSize.width && height === mapSize.height) return
    mapSize = { width, height }
    mapStyle.value = `width:${width}px;height:${height}px`
    fitRoute()
  }).exec()
  // #endif
}

function fitRoute() {
  const first = points.value[0]
  if (!first) return
  if (!mapSize.width) {
    viewport.value = { latitude: first.latitude, longitude: first.longitude, scale: 16 }
    return
  }

  // Fit in Web Mercator units, leaving space above the route for the date control.
  const originX = (first.longitude + 180) / 360
  let left = originX
  let right = originX
  let top = 1
  let bottom = 0
  for (const { latitude, longitude } of points.value) {
    const x = (longitude + 180) / 360
    const unwrappedX = x - Math.round(x - originX)
    const clampedLatitude = Math.max(-85.0511, Math.min(85.0511, latitude))
    const y = (1 - Math.asinh(Math.tan(clampedLatitude * Math.PI / 180)) / Math.PI) / 2
    left = Math.min(left, unwrappedX)
    right = Math.max(right, unwrappedX)
    top = Math.min(top, y)
    bottom = Math.max(bottom, y)
  }

  const paddingTop = Math.min(mapSize.height * 0.32, (parseFloat(headerTop.value) || 0) + headerHeight.value + 70)
  const paddingBottom = Math.min(50, mapSize.height * 0.14)
  const width = mapSize.width * 0.74
  const height = Math.max(1, mapSize.height - paddingTop - paddingBottom)
  const fitScale = Math.floor(Math.log2(Math.min(width / (256 * (right - left)), height / (256 * (bottom - top)))))
  const scale = Number.isFinite(fitScale) ? Math.max(3, Math.min(19, fitScale)) : 16
  const worldSize = 256 * 2 ** scale
  const x = ((left + right) / 2 + 1) % 1
  const y = Math.max(0, Math.min(1, (top + bottom) / 2 + (paddingBottom - paddingTop) / (2 * worldSize)))
  viewport.value = {
    latitude: Math.atan(Math.sinh(Math.PI * (1 - 2 * y))) * 180 / Math.PI,
    longitude: x * 360 - 180,
    scale,
  }
}

function zoomMap(step) {
  // #ifdef MP-WEIXIN
  if (!mapStyle.value || !visible) return
  const request = ++zoomSequence
  const map = uni.createMapContext('history-map')
  map.getScale({
    success({ scale }) {
      if (!Number.isFinite(scale)) return
      const next = Math.max(3, Math.min(20, Math.round(scale) + step))
      map.getCenterLocation({
        success({ latitude, longitude }) {
          if (visible && request === zoomSequence) viewport.value = { latitude, longitude, scale: next }
        },
      })
    },
  })
  // #endif
}

function goBack() {
  hidePage()
  uni.navigateBack({ fail: () => uni.reLaunch({ url: '/pages/home/index' }) })
}
</script>

<style scoped>
.history-page {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  height: 100vh;
  overflow: hidden;
  background: #faf2eb;
  color: #30201a;
}

.map-stage {
  position: relative;
  order: 0;
  flex: 1 1 0;
  min-height: 0;
  overflow: hidden;
  background: #f3ede4;
}

.track-map {
  position: absolute;
  top: 0;
  left: 0;
  display: block;
}

.map-unavailable {
  display: grid;
  height: 100%;
  place-items: center;
  color: #785b50;
  font-size: 26rpx;
}

.map-header {
  position: absolute;
  top: 0;
  right: 0;
  left: 0;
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
  font-size: 36rpx;
  font-weight: 750;
}

.history-back,
.zoom-button,
.play-button,
.retry-button {
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: center;
  max-width: none;
  margin: 0;
  padding: 0;
  line-height: 1;
}

.history-back::after,
.date-control::after,
.zoom-button::after,
.play-button::after,
.retry-button::after {
  border: 0;
}

.history-back {
  position: absolute;
  left: 42rpx;
  width: 60rpx;
  height: 60rpx;
  border-radius: 50%;
  background: #fff9f3;
  color: #42291f;
  pointer-events: auto;
}

.back-chevron {
  width: 13rpx;
  height: 13rpx;
  margin-left: 5rpx;
  border-bottom: 2rpx solid currentColor;
  border-left: 2rpx solid currentColor;
  transform: rotate(45deg);
}

.date-control {
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 15rpx;
  width: calc(100% - 84rpx);
  max-width: none;
  min-height: 93rpx;
  margin: 21rpx 42rpx 0;
  padding: 0 28rpx 0 21rpx;
  border-radius: 27rpx;
  background: #fffdfc;
  color: inherit;
  line-height: 1.4;
  text-align: left;
  box-shadow: 0 6rpx 20rpx #69453818;
  pointer-events: auto;
}

.date-picker-layer {
  position: fixed;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 30;
}

.calendar-badge {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 54rpx;
  height: 54rpx;
  border-radius: 15rpx;
  background: #f8e9df;
  color: #a94728;
}

.calendar-icon {
  position: relative;
  width: 20rpx;
  height: 18rpx;
  border: 2rpx solid currentColor;
  border-radius: 5rpx;
}

.calendar-icon::before {
  position: absolute;
  top: 5rpx;
  right: 0;
  left: 0;
  border-top: 2rpx solid currentColor;
  content: '';
}

.calendar-icon::after {
  position: absolute;
  top: -5rpx;
  left: 4rpx;
  width: 2rpx;
  height: 6rpx;
  background: currentColor;
  box-shadow: 10rpx 0 currentColor;
  content: '';
}

.date-label {
  font-size: 29rpx;
  font-weight: 750;
}

.week-label {
  color: #846a5e;
  font-size: 22rpx;
}

.date-chevron {
  width: 12rpx;
  height: 12rpx;
  margin: -5rpx 0 0 auto;
  border-right: 2rpx solid #785b50;
  border-bottom: 2rpx solid #785b50;
  transform: rotate(45deg);
}

.zoom-controls {
  position: absolute;
  right: 44rpx;
  bottom: 108rpx;
  overflow: hidden;
  border-radius: 22rpx;
  background: #fffdfc;
  box-shadow: 0 5rpx 18rpx #69453818;
}

.zoom-button {
  width: 76rpx;
  height: 73rpx;
  border-radius: 0;
  background: transparent;
  color: #62473d;
  font-size: 40rpx;
}

.zoom-button + .zoom-button {
  border-top: 1px solid #f0e0d9;
}

.playback-sheet {
  position: relative;
  z-index: 1;
  order: 1;
  flex: 0 0 auto;
  box-sizing: border-box;
  min-height: calc(301rpx + env(safe-area-inset-bottom));
  padding: 30rpx 42rpx calc(20rpx + env(safe-area-inset-bottom));
  border-radius: 35rpx 35rpx 0 0;
  background: #fff8f3;
  box-shadow: 0 -7rpx 28rpx #5f362018;
}

.playback-summary {
  display: flex;
  align-items: center;
  gap: 19rpx;
}

.pet-avatar {
  flex: 0 0 86rpx;
  width: 86rpx;
  height: 86rpx;
  border-radius: 50%;
  background: #f8e3d8;
}

.pet-details {
  flex: 1;
  min-width: 0;
}

.pet-name {
  overflow: hidden;
  font-size: 34rpx;
  font-weight: 750;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.point-details {
  flex-shrink: 0;
  text-align: right;
}

.current-time {
  font-size: 37rpx;
  font-weight: 750;
  font-variant-numeric: tabular-nums;
}

.summary-caption {
  color: #846a5e;
  font-size: 23rpx;
}

.playback-controls {
  display: flex;
  align-items: center;
  gap: 30rpx;
  margin-top: 28rpx;
}

.play-button {
  flex: 0 0 91rpx;
  width: 91rpx;
  height: 91rpx;
  border-radius: 50%;
  background: #b74a29;
  color: #fff9f4;
  box-shadow: 0 4rpx 13rpx #78382028;
}

.play-button[disabled] {
  opacity: 0.55;
}

.play-symbol {
  width: 0;
  height: 0;
  margin-left: 7rpx;
  border-top: 13rpx solid transparent;
  border-bottom: 13rpx solid transparent;
  border-left: 21rpx solid currentColor;
}

.play-symbol.paused {
  box-sizing: border-box;
  width: 21rpx;
  height: 26rpx;
  margin-left: 0;
  border: 0;
  border-right: 7rpx solid currentColor;
  border-left: 7rpx solid currentColor;
}

.playback-timeline {
  flex: 1;
  min-width: 0;
}

.track-slider {
  margin: 0;
}

.time-range {
  display: flex;
  justify-content: space-between;
  gap: 12rpx;
  padding: 0 10rpx;
  color: #846a5e;
  font-size: 21rpx;
}

.playback-message {
  display: flex;
  align-items: center;
  gap: 14rpx;
  margin-top: 29rpx;
  color: #785b50;
  font-size: 26rpx;
}

.retry-button {
  padding: 12rpx 18rpx;
  border-radius: 15rpx;
  background: #fae9df;
  color: #a94728;
  font-size: 24rpx;
}

.limit-message {
  margin-top: 15rpx;
  color: #846a5e;
  font-size: 21rpx;
}
</style>
