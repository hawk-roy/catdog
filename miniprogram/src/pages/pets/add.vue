<template>
  <view class="screen" :class="{ 'binding-step': isBinding }">
    <view class="wizard-header" :style="{ paddingTop: headerTop }">
      <view class="wizard-nav" :style="{ height: `${headerHeight}px` }">
        <button class="back-button" aria-label="返回" :disabled="busy" @tap="goBack">
          <view class="chevron back-chevron" aria-hidden="true" />
        </button>
      </view>
    </view>

    <view class="progress" :aria-label="isBinding ? '第 2 步，共 2 步' : '第 1 步，共 2 步'">
      <view class="progress-segment complete" />
      <view class="progress-segment" :class="{ complete: isBinding }" />
    </view>

    <view class="step-title">{{ isBinding ? '绑定宠物' : '添加设备' }}</view>

    <button v-if="!isBinding" class="scan-card" :disabled="busy" @tap="scanDevice">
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

    <view v-else class="profile-card">
      <button class="avatar-row" aria-label="选择宠物头像" :disabled="busy" @tap="chooseAvatar">
        <view class="avatar-circle" aria-hidden="true">
          <image v-if="avatarPath" class="avatar" :src="avatarPath" mode="aspectFill" />
          <view v-else class="camera-icon" />
          <view class="avatar-add" />
        </view>
        <view class="field-label">宠物头像</view>
      </button>

      <view class="name-field">
        <view class="field-label">宠物名字</view>
        <input
          v-model="name"
          class="name-input"
          aria-label="宠物名字"
          placeholder="例如豆豆"
          placeholder-style="color: #8a6a5f"
          :maxlength="100"
          :disabled="busy"
          confirm-type="done"
          @confirm="bindPet"
        />
      </view>
    </view>

    <view v-if="isBinding && error" class="error" aria-live="polite">{{ error }}</view>

    <view v-if="isBinding" class="binding-actions">
      <button class="button previous" :disabled="busy" @tap="goBack">上一步</button>
      <button class="button complete-binding" :disabled="busy" :loading="busy" @tap="bindPet">完成绑定</button>
    </view>
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { onShow, onUnload } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { isLocalWeChatDevelopment } from '../../config.js'
import { checkDevice, createPet, defaultPetAvatar, scanDeviceCode } from '../../services/pets.js'
import { getSession, goToLogin, requireSession } from '../../services/session.js'

const deviceCode = ref('')
const isBinding = computed(() => deviceCode.value !== '')
const name = ref('')
const avatarPath = ref('')
const busy = ref(false)
const error = ref('')
const { top: headerTop, height: headerHeight } = useCapsuleLayout()
let submission = null
let active = true

const errors = {
  NOT_FOUND: '这个绑定码无效，请核对定位器上的绑定码。',
  DEVICE_ALREADY_BOUND: '此定位器已绑定，请更换设备。',
  IDEMPOTENCY_CONFLICT: '本次提交与上次不同，请核对资料后重试。',
  VALIDATION_ERROR: '绑定资料校验未通过，请检查宠物名字后重试。',
  INVALID_AVATAR: '无法读取这张照片，请选一张 JPG 或 PNG 图片。',
  AVATAR_TOO_LARGE: '头像图片太大，请换一张照片。',
  NETWORK_ERROR: '暂时连不上服务，请重试。',
  API_CONFIGURATION_ERROR: '请配置小程序的 HTTPS 服务地址。',
}

onShow(() => {
  requireSession()
})
onUnload(() => {
  active = false
})

async function scanDevice() {
  if (busy.value || deviceCode.value) return
  const session = requireSession()
  if (!session) return

  busy.value = true
  try {
    const code = await scanDeviceCode()
    if (!code || !active || requireSession() !== session) return

    const checked = await checkDevice(code, session.accessToken)
    if (active && requireSession() === session && checked?.deviceId) {
      deviceCode.value = code
    }
  } catch (failure) {
    if (active && failure?.code === 'UNAUTHENTICATED' && getSession() === session) {
      goToLogin()
    }
  } finally {
    busy.value = false
  }
}

function changeDevice() {
  deviceCode.value = ''
  error.value = ''
  submission = null
}

function goBack() {
  if (busy.value) return
  if (deviceCode.value) {
    changeDevice()
  } else {
    returnToHome()
  }
}

function returnToHome() {
  uni.navigateBack({ fail: () => uni.reLaunch({ url: '/pages/home/index' }) })
}

function selectAvatarPhoto() {
  return new Promise((resolve, reject) => {
    const options = { count: 1, sourceType: ['album'], sizeType: ['compressed'], fail: reject }
    // #ifdef MP-WEIXIN
    uni.chooseMedia({
      ...options,
      mediaType: ['image'],
      success: ({ tempFiles }) => resolve(tempFiles?.[0]?.tempFilePath),
    })
    // #endif
    // #ifndef MP-WEIXIN
    uni.chooseImage({
      ...options,
      success: ({ tempFilePaths }) => resolve(tempFilePaths?.[0]),
    })
    // #endif
  })
}

function resizeAvatarPhoto(path) {
  if (typeof uni.getImageInfo !== 'function' || typeof uni.compressImage !== 'function') {
    return path
  }

  return new Promise((resolve) => {
    uni.getImageInfo({
      src: path,
      success: ({ width, height }) => {
        if (Math.max(width, height) <= 1024) {
          resolve(path)
          return
        }
        const dimensions = width >= height ? { compressedWidth: 1024 } : { compressedHeight: 1024 }
        uni.compressImage({
          ...dimensions,
          src: path,
          quality: 86,
          success: ({ tempFilePath }) => resolve(tempFilePath || path),
          fail: () => resolve(path),
        })
      },
      fail: () => resolve(path),
    })
  })
}

async function chooseAvatar() {
  if (busy.value || !isBinding.value) return
  const session = requireSession()
  if (!session) return

  busy.value = true
  try {
    const path = await selectAvatarPhoto()
    if (!path || !active || requireSession() !== session) return
    const resized = await resizeAvatarPhoto(path)
    if (active && requireSession() === session) {
      avatarPath.value = resized
      error.value = ''
    }
  } catch (failure) {
    if (active && requireSession() === session && !failure?.errMsg?.includes('cancel')) {
      error.value = '暂时无法选择照片，请检查相册授权后重试。'
    }
  } finally {
    busy.value = false
  }
}

async function bindPet() {
  if (busy.value || !deviceCode.value) return
  const session = requireSession()
  if (!session) return

  const petName = name.value.trim()
  if (!petName || [...petName].length > 50 || /[\u0000-\u001f\u007f-\u009f]/.test(petName)) {
    error.value = '请输入 1 到 50 个字符的宠物名字。'
    return
  }

  const selectedPhoto = avatarPath.value
  const fields = { name: petName, avatarUrl: selectedPhoto ? null : defaultPetAvatar, binding: { deviceCode: deviceCode.value } }
  const payload = JSON.stringify(fields)
  if (submission?.payload !== payload || submission.avatarPath !== selectedPhoto) {
    submission = { payload, avatarPath: selectedPhoto, key: `pet-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}` }
  }

  busy.value = true
  error.value = ''
  try {
    await createPet(fields, session.accessToken, submission.key, selectedPhoto)
    if (!active || requireSession() !== session) return
    uni.showToast({ title: '绑定成功', icon: 'success' })
    uni.reLaunch({ url: '/pages/home/index', fail: returnToHome })
  } catch (failure) {
    if (failure.code === 'IDEMPOTENCY_CONFLICT') submission = null
    showBindingFailure(failure, session)
  } finally {
    busy.value = false
  }
}

function showBindingFailure(failure, session) {
  if (!active) return
  const current = getSession()
  if (!current || (failure.code === 'UNAUTHENTICATED' && current === session)) {
    goToLogin()
  } else if (current === session) {
    if (failure.code === 'VALIDATION_ERROR' && avatarPath.value && isLocalWeChatDevelopment()) {
      error.value = '照片提交未通过。请确认 Go 服务已更新，再点「完成绑定」。'
    } else {
      error.value = errors[failure.code] || '暂时无法绑定设备，请重试。'
    }
  }
}
</script>

<style scoped src="../../styles/device-scan.css"></style>

<style scoped>
.screen {
  box-sizing: border-box;
  min-height: 100vh;
  padding: 0 46rpx calc(64rpx + env(safe-area-inset-bottom));
  background: #fbf3f0;
  color: #302019;
}

.binding-step {
  display: flex;
  flex-direction: column;
  padding-bottom: 69rpx;
  padding-bottom: max(69rpx, calc(12rpx + env(safe-area-inset-bottom)));
}

.wizard-header {
  padding-top: env(safe-area-inset-top);
}

.wizard-nav {
  display: flex;
  align-items: center;
}

.back-button {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 58rpx;
  height: 58rpx;
  margin: 0;
  padding: 0;
  border-radius: 50%;
  background: #fcf1eb;
  color: #302019;
}

.chevron {
  box-sizing: border-box;
  flex-shrink: 0;
  width: 14rpx;
  height: 14rpx;
  border: 3rpx solid currentColor;
  border-top: 0;
  border-left: 0;
  border-radius: 2rpx;
}

.back-chevron {
  margin-left: 5rpx;
  transform: rotate(135deg);
}

.progress {
  display: flex;
  gap: 14rpx;
  margin-top: 36rpx;
}

.progress-segment {
  flex: 1;
  height: 8rpx;
  border-radius: 4rpx;
  background: #ead7cd;
}

.progress-segment.complete {
  background: #ca5927;
}

.step-title {
  margin: 60rpx 0 56rpx;
  font-size: 57rpx;
  font-weight: 800;
  line-height: 79rpx;
}

.binding-step .step-title {
  margin-bottom: 51rpx;
  font-size: 55rpx;
  line-height: 76rpx;
}

.button {
  box-sizing: border-box;
  margin: 24rpx 0 0;
  padding: 20rpx 24rpx;
  border-radius: 20rpx;
  font-size: 30rpx;
  font-weight: 650;
  line-height: 1.45;
}

.button::after,
.avatar-row::after,
.back-button::after {
  border: 0;
}

.profile-card {
  padding: 30rpx;
  border: 1px solid #f0d9ce;
  border-radius: 37rpx;
  background: #fffdfc;
  box-shadow: 0 12rpx 30rpx #6e381210;
}

.avatar-row {
  display: flex;
  align-items: center;
  gap: 30rpx;
  margin: 0;
  padding: 0;
  overflow: visible;
  border-radius: 0;
  background: transparent;
  color: inherit;
  text-align: left;
}

.field-label {
  font-size: 30rpx;
  font-weight: 700;
  line-height: 1.4;
}

.avatar-circle {
  position: relative;
  box-sizing: border-box;
  display: flex;
  flex: 0 0 104rpx;
  align-items: center;
  justify-content: center;
  width: 104rpx;
  height: 104rpx;
  border: 1px solid #efd4c5;
  border-radius: 50%;
  background: #f7e3d8;
  color: #a74b29;
}

.avatar {
  width: 100%;
  height: 100%;
  border-radius: 50%;
}

.camera-icon {
  position: relative;
  box-sizing: border-box;
  width: 34rpx;
  height: 23rpx;
  margin-top: 4rpx;
  border: 3rpx solid currentColor;
  border-radius: 4rpx;
}

.camera-icon::before {
  position: absolute;
  top: -7rpx;
  left: 6rpx;
  width: 14rpx;
  height: 5rpx;
  border: 3rpx solid currentColor;
  border-bottom: 0;
  border-radius: 4rpx 4rpx 0 0;
  box-sizing: border-box;
  background: #f7e3d8;
  content: '';
}

.camera-icon::after {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 10rpx;
  height: 10rpx;
  border: 3rpx solid currentColor;
  border-radius: 50%;
  transform: translate(-50%, -50%);
  content: '';
}

.avatar-add {
  position: absolute;
  right: -5rpx;
  bottom: -5rpx;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 35rpx;
  height: 35rpx;
  border: 2rpx solid #fffdfc;
  border-radius: 50%;
  background: #b54c25;
}

.avatar-add::before,
.avatar-add::after {
  position: absolute;
  width: 13rpx;
  height: 2rpx;
  border-radius: 2rpx;
  background: #fffdfc;
  content: '';
}

.avatar-add::after {
  transform: rotate(90deg);
}

.name-field {
  margin-top: 31rpx;
  padding-top: 31rpx;
  border-top: 1px solid #f1e2d9;
}

.name-input {
  box-sizing: border-box;
  height: 104rpx;
  margin-top: 16rpx;
  padding: 0 26rpx;
  border: 1px solid #ddc3b6;
  border-radius: 23rpx;
  background: #fff8f4;
  color: #302019;
  font-size: 27rpx;
}

.binding-actions {
  display: flex;
  gap: 15rpx;
  margin-top: auto;
  padding-top: 40rpx;
}

.binding-actions .button {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  min-width: 0;
  min-height: 104rpx;
  margin: 0;
  border-radius: 28rpx;
  font-size: 32rpx;
  font-weight: 750;
}

.previous {
  border: 1px solid #dfc4b8;
  background: #fffdfc;
  color: #302019;
}

.complete-binding {
  background: #ca5927;
  box-shadow: 0 7rpx 16rpx #893b2826;
  color: #fff;
}

.error {
  margin-top: 20rpx;
  padding: 0 8rpx;
  color: #983423;
  font-size: 27rpx;
  line-height: 1.5;
}
</style>
