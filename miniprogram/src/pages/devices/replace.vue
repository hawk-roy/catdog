<template>
  <view class="device-page">
    <view class="device-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: `${headerHeight}px` }">
        <button class="back-button" aria-label="返回" :disabled="busy" @tap="goBack">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="header-title">{{ pageTitle }}</text>
      </view>
    </view>

    <view v-if="loadState !== 'ready'" class="load-message">
      <text>{{ loadMessages[loadState] }}</text>
      <button v-if="loadState === 'error'" class="retry" @tap="loadPet">重新加载</button>
    </view>

    <view v-else class="content">
      <view v-if="pet.binding" class="current-card">
        <view class="summary-row">
          <view class="tracker-tile" aria-hidden="true">
            <view class="tracker"><view class="paw" /></view>
          </view>
          <view class="summary-label">
            <view class="summary-title">当前定位器</view>
            <view class="serial">设备编号 {{ pet.binding.deviceSerial }}</view>
          </view>
          <view class="status" :class="{ online: pet.device?.connectionStatus === 'online' }">
            <view class="status-dot" aria-hidden="true" />
            <text>{{ statusLabels[pet.device?.connectionStatus] || '状态未知' }}</text>
          </view>
        </view>
        <view class="current-note">新设备绑定成功后才会切换，{{ pet.name }}的档案会保留。</view>
      </view>

      <view class="section-title">添加新定位器</view>
      <button class="scan-card" :disabled="busy" @tap="scanDevice">
        <view class="scan-label">
          <text>扫码添加</text>
          <view class="next-chevron" aria-hidden="true" />
        </view>
        <view class="scan-icon" aria-hidden="true">
          <view class="barcode">
            <view class="barcode-frame" />
            <view class="barcode-frame barcode-frame-bottom" />
            <view class="barcode-bars" />
          </view>
        </view>
      </button>
    </view>
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { onLoad, onShow, onUnload } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { isLocalWeChatDevelopment } from '../../config.js'
import { bindPetDevice, findPet, scanDeviceCode } from '../../services/pets.js'
import { goToLogin, requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const pet = ref(null)
const loadState = ref('loading')
const busy = ref(false)
const pageTitle = computed(() => pet.value && !pet.value.binding ? '绑定设备' : '更换定位器')
const statusLabels = { online: '在线', offline: '离线' }
const loadMessages = {
  loading: '正在加载设备信息',
  error: '设备信息加载失败',
  missing: '未找到宠物档案',
}
let petId = ''
let active = true
let loadSequence = 0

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

async function scanDevice() {
  if (!active || busy.value || !pet.value) return
  const session = requireSession()
  if (!session) return
  const previousBinding = pet.value.binding

  loadSequence++
  busy.value = true
  try {
    const deviceCode = await scanDeviceCode()
    if (!deviceCode || !staysInSession(session)) return

    const binding = await bindPetDevice(petId, deviceCode, session.accessToken)
    if (!staysInSession(session) || binding.deviceId === previousBinding?.deviceId) return

    pet.value = { ...pet.value, binding, device: null }
    const url = previousBinding ? '/pages/home/index?replaced=1' : '/pages/home/index?bound=1'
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
<style scoped src="../../styles/device-scan.css"></style>

<style scoped>
.device-page {
  min-height: 100vh;
  background: #fcf6f0;
  color: #30231c;
}

.content {
  padding: 30rpx 30rpx 74rpx;
  padding-bottom: max(74rpx, calc(28rpx + env(safe-area-inset-bottom)));
}

.current-card {
  margin-bottom: 33rpx;
  padding: 24rpx;
  border: 1px solid #eddfd5;
  border-radius: 36rpx;
  background: #fffcfa;
}

.current-card .tracker-tile {
  flex-basis: 81rpx;
  height: 81rpx;
  border-radius: 24rpx;
}

.summary-label {
  flex: 1;
  min-width: 0;
}

.current-card .summary-title {
  font-size: 32rpx;
}

.serial {
  margin-top: 4rpx;
  color: #785f51;
  font-size: 24rpx;
  overflow-wrap: anywhere;
}

.current-note {
  margin-top: 20rpx;
  padding-top: 20rpx;
  border-top: 1px solid #f0e1d8;
  color: #6f5549;
  font-size: 25rpx;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.section-title {
  margin-bottom: 20rpx;
  font-size: 32rpx;
  font-weight: 750;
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

.retry::after {
  border: 0;
}
</style>
