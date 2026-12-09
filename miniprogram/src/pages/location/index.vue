<template>
  <view class="location-page">
    <view id="tracker-map-stage" class="map-stage">
      <!-- #ifdef MP-WEIXIN -->
      <map
        v-if="mapStyle"
        id="tracker-map"
        class="tracker-map"
        :style="mapStyle"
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
          <image class="pet-avatar" :src="petAvatar" mode="aspectFill" aria-hidden="true" @error="resetPetAvatar" />
          <view class="pet-details">
            <view class="pet-name">{{ pet?.name || '宠物定位' }}</view>
            <view v-if="trackerState" class="tracker-state" :class="{ online: trackerOnline }">{{ trackerState }}</view>
          </view>
          <view class="telemetry" :class="{ inactive: !trackerOnline }">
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
              :disabled="commandPending && (action.id === 'sound' || action.id === 'mode')"
              @tap="handleAction(action.id)"
            >
              <text class="action-icon" :class="`icon-${action.id}`" aria-hidden="true">{{ action.icon }}</text>
              <text>{{ action.label }}</text>
            </button>
          </view>
          <view class="quick-actions">
            <button
              v-for="action in quickActions"
              :key="action.id"
              class="quick-action"
              :open-type="action.id === 'share' && shareReady ? 'share' : ''"
              :data-action="action.id"
              :disabled="commandPending && action.id === 'shutdown'"
              @tap="handleAction(action.id)"
            >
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

  <view v-if="modeSheetVisible" class="mode-layer">
    <TrackingModeSheet
      :visible="true"
      :modes="trackerModes"
      :selected-mode="selectedMode"
      :pending="commandPending"
      @select="selectedMode = $event"
      @confirm="confirmMode"
      @close="closeModeSheet"
    />
  </view>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { onHide, onLoad, onReady, onResize, onShow, onUnload } from '@dcloudio/uni-app'
// #ifdef MP-WEIXIN
import { onShareAppMessage } from '@dcloudio/uni-app'
// #endif
import TrackingModeSheet from '../../components/TrackingModeSheet.vue'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { useLocationSheet } from '../../composables/useLocationSheet.js'
import { isLocalWeChatDevelopment } from '../../config.js'
import {
  defaultTrackerViewport, fetchTrackerSnapshot, getLastViewedPet, normalizeTrackerSnapshot, sendTrackerCommand,
  showChoosePet, showNoTrackers, trackerModes,
} from '../../services/location.js'
import { demoTrackerAddress } from '../../services/demoTrackerAddress.js'
// #ifdef MP-WEIXIN
import { createLocationShare } from '../../services/locationShare.js'
// #endif
import { avatarSource, defaultPetAvatar, downloadPetAvatar, listPets } from '../../services/pets.js'
import { getSession, goToLogin, requireSession } from '../../services/session.js'
import { createTrackerMarkerRenderer } from '../../services/trackerMarker.js'

const fallbackMarker = '/static/pets/tracker-marker.png'
const markerRenderer = createTrackerMarkerRenderer()
const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const { actionsHeight, progress, dragging, actionsAvailable, startDrag, moveDrag, endDrag, cancelDrag, toggleActions } = useLocationSheet()
const pet = ref(null)
const petAvatar = ref(defaultPetAvatar)
const markerIcon = ref('')
const mapStyle = ref('')
const snapshot = ref(normalizeTrackerSnapshot(null))
const loadState = ref('loading')
const showTraffic = ref(false)
const commandPending = ref(false)
const modeSheetVisible = ref(false)
const selectedMode = ref('normal')
const preparedShare = ref(null)
let petId = ''
let pageVisible = false
let sequence = 0
let tracker = null
let pollTimer
let mapMeasureTimer
let activeRead = null
let snapshotRevision = 0
let shareInFlight = null
let nextShareAttempt = 0

const primaryActions = [
  { id: 'navigate', label: '导航寻宠', icon: '➤' },
  { id: 'sound', label: '声音寻宠', icon: '◖))' },
  { id: 'mode', label: '定位模式', icon: '☷' },
]
const quickActions = [
  { id: 'history', label: '历史轨迹', icon: '↝' },
  { id: 'fence', label: '电子围栏', icon: '◎' },
  { id: 'shutdown', label: '远程关机', icon: '⏻' },
  { id: 'share', label: '分享位置', icon: '↗' },
]
const navigationTabs = [
  { id: 'home', label: '首页' },
  { id: 'location', label: '定位' },
  { id: 'profile', label: '我的' },
]
const commandErrors = {
  DEVICE_OFFLINE: '定位器已离线，请开机后重试',
  DEVICE_BUSY: '定位器正在处理上一条指令，请稍后重试',
  DEVICE_UPDATE_REQUIRED: '请先换用支持四档模式的定位器',
  COMMAND_REJECTED: '定位器拒绝了指令',
  COMMAND_TIMEOUT: '设备未确认，执行结果未知',
  NETWORK_ERROR: '连接中断，执行结果未知',
  NOT_FOUND: '定位器已解绑或不存在',
  VALIDATION_ERROR: '指令无效，请重试',
}

const battery = computed(() => snapshot.value.batteryPct)
const signal = computed(() => snapshot.value.signalBars)
const batteryLabel = computed(() => battery.value === null ? '电量未知' : `电量 ${battery.value}%`)
const signalLabel = computed(() => signal.value === null ? '信号未知' : `信号 ${signal.value} 格`)
const trackerOnline = computed(() => snapshot.value.status === 'online' && loadState.value !== 'error')
const trackerState = computed(() => {
  const { status, mode, modeProtocol } = snapshot.value
  if (status && loadState.value === 'error') return '状态暂不可用'
  const state = { online: '在线', offline: '离线', shutdown: '已关机' }[status]
  const label = modeProtocol >= 2 ? trackerModes.find((item) => item.id === mode)?.label : null
  return state && label ? `${state} · ${label}模式` : state || ''
})

const latestPosition = computed(() => snapshot.value.position)
const shareReady = computed(() => actionsAvailable.value && !!latestPosition.value && !!preparedShare.value)
const viewport = computed(() => {
  const fix = latestPosition.value
  return fix ? { latitude: fix.latitude, longitude: fix.longitude, scale: 16 } : defaultTrackerViewport
})
const markers = computed(() => {
  const fix = latestPosition.value
  return fix && markerIcon.value ? [{
    id: 1,
    latitude: fix.latitude,
    longitude: fix.longitude,
    iconPath: markerIcon.value,
    width: 36,
    height: 42,
    anchor: { x: 0.5, y: 1 },
  }] : []
})
const resolvedAddress = computed(() => {
  const fix = latestPosition.value
  return fix ? fix.address || demoTrackerAddress(fix) : ''
})
const latestAddress = computed(() => {
  if (!latestPosition.value) return {
    loading: '正在读取定位器',
    error: '暂时无法读取定位',
  }[loadState.value] || '暂无定位数据'
  return resolvedAddress.value || '暂无详细地址'
})
const updatedAt = computed(() => formatFixTime(latestPosition.value?.recordedAt))

onLoad((options) => { petId = options?.petId || '' })
onShow(() => {
  pageVisible = true
  scheduleMapMeasure()
  loadTracker()
})
onReady(measureMap)
onResize(scheduleMapMeasure)
onHide(stopPolling)
onUnload(() => {
  stopPolling()
  markerRenderer.dispose()
})

// #ifdef MP-WEIXIN
onShareAppMessage(({ from, target }) => {
  const imageUrl = '/static/pets/empty-home.png'
  if (from !== 'button' || target?.dataset?.action !== 'share') {
    return { title: '喵汪科学', path: '/pages/login/index', imageUrl }
  }

  const share = preparedShare.value
  if (!shareReady.value || !tracker || tracker.session !== getSession() || share.expiresAt <= Date.now()) {
    return { title: '宠物位置暂不可用', path: '/pages/location/shared', imageUrl }
  }
  return {
    title: `${pet.value.name}的实时定位`,
    path: `/pages/location/shared?token=${share.token}`,
    imageUrl,
  }
})
// #endif

function stopPolling() {
  pageVisible = false
  modeSheetVisible.value = false
  sequence++
  clearTimeout(pollTimer)
  clearTimeout(mapMeasureTimer)
}

// The map needs a concrete viewport after the drawer has finished changing height.
watch([progress, dragging, latestAddress, trackerState], scheduleMapMeasure)

function scheduleMapMeasure() {
  clearTimeout(mapMeasureTimer)
  if (pageVisible && !dragging.value) mapMeasureTimer = setTimeout(measureMap, 220)
}

function measureMap() {
  // #ifdef MP-WEIXIN
  if (!pageVisible) return
  uni.createSelectorQuery().select('#tracker-map-stage').boundingClientRect((rect) => {
    if (pageVisible && rect?.width > 0 && rect.height > 0) {
      mapStyle.value = `width:${Math.round(rect.width)}px;height:${Math.round(rect.height)}px`
    }
  }).exec()
  // #endif
}

function clearTracker() {
  tracker = null
  preparedShare.value = null
  shareInFlight = null
  nextShareAttempt = 0
  modeSheetVisible.value = false
  pet.value = null
  petAvatar.value = defaultPetAvatar
  markerIcon.value = ''
  snapshot.value = normalizeTrackerSnapshot(null)
}

function resetPetAvatar() {
  petAvatar.value = defaultPetAvatar
  markerIcon.value = fallbackMarker
}

async function loadTracker() {
  if (!pageVisible) return
  const session = requireSession()
  if (tracker?.session !== session) clearTracker()
  if (!session) return

  const request = ++sequence
  clearTimeout(pollTimer)
  loadState.value = 'loading'

  try {
    const pets = await listPets(session.accessToken)
    if (!checkCurrentRequest(request, session)) return

    const boundPets = pets.filter((item) => item.binding?.deviceId)
    const selectedId = petId || getLastViewedPet(session.user.userId)
    const selectedPet = boundPets.find((item) => item.petId === selectedId)
    if (!selectedPet) {
      clearTracker()
      const showPrompt = boundPets.length ? showChoosePet : showNoTrackers
      uni.navigateBack({
        success: showPrompt,
        fail: () => uni.reLaunch({ url: '/pages/home/index', success: showPrompt }),
      })
      return
    }

    const { bindingId, deviceId } = selectedPet.binding
    if (pet.value?.binding?.bindingId !== bindingId || pet.value?.petId !== selectedPet.petId) clearTracker()
    tracker = { sequence: request, session, deviceId, accessToken: session.accessToken }
    pet.value = selectedPet
    loadPetAvatar(selectedPet, session, request)
    await pollTracker(tracker)
  } catch (failure) {
    if (!checkCurrentRequest(request, session)) return
    handleReadFailure(failure)
  }
}

function checkCurrentRequest(request, session) {
  if (!pageVisible || request !== sequence) return false
  const currentSession = getSession()
  if (currentSession === session) return true

  clearTracker()
  if (currentSession) loadTracker()
  else goToLogin()
  return false
}

function checkCurrentTracker(current) {
  return current && current === tracker && checkCurrentRequest(current.sequence, current.session)
}

async function pollTracker(current) {
  if (activeRead) await activeRead
  if (!checkCurrentTracker(current)) return

  const read = readTracker(current, snapshotRevision)
  activeRead = read
  await read
  if (activeRead === read) activeRead = null
  if (checkCurrentTracker(current)) pollTimer = setTimeout(() => pollTracker(current), 3000)
}

async function readTracker(current, revision) {
  try {
    const result = await fetchTrackerSnapshot(current)
    if (!checkCurrentTracker(current) || revision !== snapshotRevision) return
    const next = normalizeTrackerSnapshot(result)
    if (!next.position && (next.status === 'offline' || next.status === 'shutdown')) {
      next.position = snapshot.value.position
    }
    snapshot.value = next
    loadState.value = 'ready'
    // #ifdef MP-WEIXIN
    prepareLocationShare(current)
    // #endif
  } catch (failure) {
    if (checkCurrentTracker(current)) handleReadFailure(failure)
  }
}

// #ifdef MP-WEIXIN
async function prepareLocationShare(current = tracker, retry = false) {
  const now = Date.now()
  if (!latestPosition.value || shareInFlight || (!retry && now < nextShareAttempt) || !checkCurrentTracker(current)) return

  const expiresAt = preparedShare.value?.expiresAt || 0
  if (expiresAt > now + 60_000) return
  if (expiresAt <= now) preparedShare.value = null

  // The native share button needs a valid card before it opens the chat picker.
  const request = createLocationShare(pet.value.petId, current.accessToken)
  shareInFlight = request
  nextShareAttempt = now + 30_000
  try {
    const link = await request
    if (shareInFlight === request && checkCurrentTracker(current)) preparedShare.value = link
  } catch {
    // A later tracker refresh or a user tap can retry preparation.
  } finally {
    if (shareInFlight === request) shareInFlight = null
  }
}
// #endif

function handleReadFailure(failure) {
  if (failure?.code === 'UNAUTHENTICATED') {
    clearTracker()
    goToLogin()
  } else {
    loadState.value = 'error'
  }
}

async function loadPetAvatar(selectedPet, session, request) {
  const url = selectedPet.avatarUrl
  let path = avatarSource(url) || defaultPetAvatar
  if (url === `/v1/pets/${selectedPet.petId}/avatar`) {
    try {
      path = await downloadPetAvatar(selectedPet.petId, session.accessToken)
    } catch {
      // Retain the bundled avatar when the uploaded photo is unavailable.
    }
  }

  if (!checkCurrentRequest(request, session)) return
  petAvatar.value = path
  if (path === defaultPetAvatar) {
    markerIcon.value = fallbackMarker
    return
  }

  const icon = await markerRenderer.render(path)
  if (petAvatar.value === path && checkCurrentRequest(request, session)) {
    markerIcon.value = icon || fallbackMarker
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
  if (!mapStyle.value) return
  uni.createMapContext('tracker-map').includePoints({
    points: [{ latitude: fix.latitude, longitude: fix.longitude }],
  })
}

function handleAction(action) {
  if (!actionsAvailable.value || !requireSession()) return
  if (action === 'history' || action === 'fence') {
    if (pet.value?.petId) {
      uni.navigateTo({ url: `/pages/location/${action}?petId=${encodeURIComponent(pet.value.petId)}` })
    }
    return
  }
  if (action === 'mode') {
    openModeSheet()
    return
  }
  if (action === 'sound' || action === 'shutdown') {
    controlTracker({ action })
    return
  }
  if (action === 'share') {
    if (!latestPosition.value) {
      uni.showToast({ title: '暂无可分享的定位', icon: 'none' })
      return
    }
    // #ifdef MP-WEIXIN
    if (preparedShare.value?.expiresAt > Date.now()) return
    const wasPreparing = !!shareInFlight
    const retrying = !wasPreparing && nextShareAttempt > 0
    prepareLocationShare(tracker, true)
    uni.showToast({ title: retrying ? '正在重试，请稍后再点' : '正在准备分享，请稍后再点', icon: 'none' })
    // #endif
    // #ifndef MP-WEIXIN
    uni.showToast({ title: '请在微信小程序中分享位置', icon: 'none' })
    // #endif
    return
  }
  if (action === 'navigate') navigateToPet()
}

function navigateToPet() {
  const fix = latestPosition.value
  if (!fix) {
    uni.showToast({ title: '暂无定位数据', icon: 'none' })
    return
  }
  const { latitude, longitude } = fix
  const name = pet.value?.name || '宠物位置'
  const address = resolvedAddress.value
  const openLocation = () => uni.openLocation({
    latitude,
    longitude,
    name,
    address,
    scale: 17,
    fail: () => uni.showToast({ title: '暂时无法打开地图', icon: 'none' }),
  })

  // #ifdef MP-WEIXIN
  const map = mapStyle.value ? wx.createMapContext('tracker-map') : null
  if (typeof map?.openMapApp === 'function') {
    const request = sequence
    map.openMapApp({
      latitude,
      longitude,
      destination: name,
      fail(error) {
        if (pageVisible && request === sequence && !/cancel|取消/i.test(error?.errMsg || '')) {
          openLocation()
        }
      },
    })
    return
  }
  // #endif

  openLocation()
}

function openModeSheet() {
  if (commandPending.value) return
  if (!checkCurrentTracker(tracker)) {
    uni.showToast({ title: '暂时无法连接定位器，请重试', icon: 'none' })
    return
  }
  const { mode, modeProtocol } = snapshot.value
  selectedMode.value = modeProtocol >= 2 && mode ? mode : 'normal'
  modeSheetVisible.value = true
}

function closeModeSheet() {
  if (!commandPending.value) modeSheetVisible.value = false
}

async function confirmMode() {
  if (!modeSheetVisible.value) return
  const { status, modeProtocol } = snapshot.value
  if (!status) {
    uni.showToast({ title: '正在读取定位器，请稍后重试', icon: 'none' })
    return
  }
  if (modeProtocol === null) {
    const title = isLocalWeChatDevelopment() ? '请先重启新版 Go 服务' : '定位服务需更新后才能切换模式'
    uni.showToast({ title, icon: 'none' })
    return
  }
  if (status === 'online' && modeProtocol === 1) {
    const title = isLocalWeChatDevelopment() ? '请关闭旧模拟器，打开新版' : commandErrors.DEVICE_UPDATE_REQUIRED
    uni.showToast({ title, icon: 'none' })
    return
  }
  if (await controlTracker({ action: 'set-mode', mode: selectedMode.value })) closeModeSheet()
}

async function confirmShutdown() {
  try {
    const { confirm } = await uni.showModal({
      title: '远程关机',
      content: '定位器关机后将停止上报。需要按设备上的开机键才能恢复运行。',
      confirmText: '关机',
      confirmColor: '#b64b2a',
    })
    return confirm
  } catch {
    return false
  }
}

async function controlTracker(command) {
  if (commandPending.value) return false
  const current = tracker
  if (!checkCurrentTracker(current)) {
    uni.showToast({ title: '暂时无法连接定位器，请重试', icon: 'none' })
    return false
  }

  commandPending.value = true
  try {
    if (command.action === 'shutdown' && !await confirmShutdown()) return false
    if (!checkCurrentTracker(current)) return false
    const result = await sendTrackerCommand(current, command)
    if (!checkCurrentTracker(current)) return false
    if (result?.status !== 'acknowledged') throw { code: 'COMMAND_TIMEOUT' }

    if (command.action === 'set-mode' || command.action === 'shutdown') {
      snapshotRevision++
      snapshot.value = {
        ...snapshot.value,
        status: command.action === 'shutdown' ? 'shutdown' : snapshot.value.status,
        mode: command.mode ?? snapshot.value.mode,
      }
    }
    const titles = { sound: '定位器已开始响铃', 'set-mode': '定位模式已切换', shutdown: '定位器已关机' }
    uni.showToast({ title: titles[command.action], icon: 'none' })
    return true
  } catch (failure) {
    if (!checkCurrentTracker(current)) return false
    if (failure?.code === 'UNAUTHENTICATED') {
      clearTracker()
      goToLogin()
      return false
    }
    uni.showToast({ title: commandErrors[failure?.code] ?? '暂时无法确认指令执行结果', icon: 'none' })
    return false
  } finally {
    commandPending.value = false
  }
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
  order: 0;
  flex: 1 1 0;
  min-height: 0;
  overflow: hidden;
  background: #f3ede4;
}

.tracker-map {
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
  font-size: 27rpx;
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

.location-sheet {
  order: 1;
}

.navigation.location-nav {
  position: relative;
  order: 2;
  flex-shrink: 0;
}

.mode-layer {
  position: fixed;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 30;
}

</style>
