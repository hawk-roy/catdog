<template>
  <view class="edit-page">
    <view class="edit-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: `${headerHeight}px` }">
        <button class="back-button" aria-label="返回" :disabled="busy" @tap="goBack">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="header-title">编辑资料</text>
      </view>
    </view>

    <view v-if="ready" class="form-card">
      <button class="avatar-row" aria-label="更换头像" :disabled="busy" @tap="chooseAvatar">
        <image
          class="account-avatar outlined"
          :src="selectedPhoto || avatarUrl || defaultAccountAvatar"
          :data-source="selectedPhoto || avatarUrl"
          mode="aspectFill"
          aria-hidden="true"
          @error="handlePreviewError"
        />
        <text class="avatar-label">头像</text>
        <view class="avatar-action"><text>更换头像</text><view class="forward-chevron" aria-hidden="true" /></view>
      </button>

      <view class="nickname-field">
        <text class="nickname-label">昵称</text>
        <input
          v-model="nickname"
          class="nickname-input"
          aria-label="昵称"
          placeholder="请输入昵称"
          placeholder-style="color: #8a6a5f"
          :maxlength="48"
          :disabled="saving"
          confirm-type="done"
        />
      </view>

      <view v-if="error" class="form-error" aria-live="polite">{{ error }}</view>
    </view>

    <view v-if="ready" class="footer">
      <button class="save-button" :loading="saving" :disabled="busy" @tap="save">保存</button>
    </view>
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { onLoad, onShow, onUnload } from '@dcloudio/uni-app'
import { useAccountAvatar } from '../../composables/useAccountAvatar.js'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { isLocalWeChatDevelopment } from '../../config.js'
import { resizeAvatarPhoto, selectAvatarPhoto } from '../../services/photos.js'
import { defaultAccountAvatar, localNickname, saveProfile } from '../../services/profile.js'
import { getSession, goToLogin, requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const { avatarUrl, refreshAvatar, handleAvatarError } = useAccountAvatar()
const ready = ref(false)
const nickname = ref('')
const selectedPhoto = ref('')
const choosing = ref(false)
const saving = ref(false)
const error = ref('')
const busy = computed(() => choosing.value || saving.value)
let active = true
let editingSession = null

const saveErrors = {
  VALIDATION_ERROR: '请输入 1 到 24 个字符作为昵称。',
  INVALID_AVATAR: '无法读取头像，请选择 JPG 或 PNG 图片。',
  AVATAR_TOO_LARGE: '头像不能超过 4 MB，请换一张图片。',
  NETWORK_ERROR: '暂时连不上服务，请重试。',
  API_CONFIGURATION_ERROR: '请配置小程序的 HTTPS 服务地址。',
}

onLoad((options) => {
  const session = requireSession()
  if (!session) return

  editingSession = session
  let fallbackName = options?.fallbackName || '宠物家长'
  try {
    fallbackName = decodeURIComponent(fallbackName)
  } catch {
    // Some runtimes already decode page options.
  }
  const currentName = session.user.nickname || localNickname(session.user.userId) || fallbackName
  nickname.value = currentName
  ready.value = true
  refreshAvatar(session)
})

onShow(() => {
  if (!editingSession) return
  const session = requireSession()
  if (session && session !== editingSession) returnToProfile()
})
onUnload(() => { active = false })

async function chooseAvatar() {
  if (busy.value || !editingSession || requireSession() !== editingSession) return

  choosing.value = true
  try {
    const path = await selectAvatarPhoto()
    if (!path || !active || getSession() !== editingSession) return
    const resized = await resizeAvatarPhoto(path)
    if (active && getSession() === editingSession) {
      selectedPhoto.value = resized
      error.value = ''
    }
  } catch (failure) {
    if (active && getSession() === editingSession && !failure?.errMsg?.includes('cancel')) {
      error.value = '暂时无法选择头像，请重试。'
    }
  } finally {
    choosing.value = false
  }
}

function handlePreviewError(event) {
  const source = event.currentTarget?.dataset?.source
  if (source && source === selectedPhoto.value) {
    selectedPhoto.value = ''
    error.value = '无法预览头像，请选择 JPG 或 PNG 图片。'
  } else {
    handleAvatarError(event)
  }
}

async function save() {
  if (busy.value || !editingSession || requireSession() !== editingSession) return

  const name = nickname.value.trim()
  if (!name || [...name].length > 24 || /[\u0000-\u001f\u007f-\u009f]/.test(name)) {
    error.value = saveErrors.VALIDATION_ERROR
    return
  }

  saving.value = true
  error.value = ''
  try {
    const profile = await saveProfile(name, selectedPhoto.value, editingSession)
    if ((active ? requireSession() : getSession()) !== editingSession) return

    editingSession.user = profile
    if (active) {
      uni.showToast({ title: '已保存', icon: 'success' })
      returnToProfile()
    }
  } catch (failure) {
    if (!active || requireSession() !== editingSession) return
    if (failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
    } else if ([404, 405].includes(failure?.statusCode) && isLocalWeChatDevelopment()) {
      error.value = '请重启 Go 服务后再保存。'
    } else {
      error.value = saveErrors[failure?.code] || '保存失败，请重试。'
    }
  } finally {
    saving.value = false
  }
}

function goBack() {
  if (!busy.value) returnToProfile()
}

function returnToProfile() {
  uni.navigateBack({ fail: () => uni.redirectTo({ url: '/pages/profile/index' }) })
}
</script>

<style scoped src="../../styles/account-avatar.css"></style>

<style scoped>
.edit-page {
  box-sizing: border-box;
  min-height: 100vh;
  padding-bottom: calc(180rpx + env(safe-area-inset-bottom));
  background: #faf2ee;
  color: #30201a;
}

.edit-header {
  padding-top: env(safe-area-inset-top);
  padding-bottom: 24rpx;
  background: #fffdfc;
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
.avatar-row,
.save-button {
  box-sizing: border-box;
  max-width: none;
  margin: 0;
  padding: 0;
  line-height: 1;
}

.back-button::after,
.avatar-row::after,
.save-button::after {
  border: 0;
}

.back-button {
  position: absolute;
  left: 46rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 60rpx;
  height: 60rpx;
  border-radius: 50%;
  background: #faf0e9;
  color: inherit;
}

.back-chevron,
.forward-chevron {
  box-sizing: border-box;
  width: 14rpx;
  height: 14rpx;
  border-top: 3rpx solid currentColor;
  border-right: 3rpx solid currentColor;
}

.back-chevron {
  margin-left: 6rpx;
  transform: rotate(-135deg);
}

.form-card {
  margin: 30rpx 24rpx 0;
  padding: 28rpx;
  border: 1px solid #f2e4dc;
  border-radius: 46rpx;
  background: #fffdfc;
  box-shadow: 0 8rpx 20rpx rgba(84, 46, 29, 0.04);
}

.avatar-row {
  display: flex;
  align-items: center;
  gap: 22rpx;
  width: 100%;
  min-height: 168rpx;
  padding: 18rpx 24rpx 18rpx 18rpx;
  border: 1px solid #f0e3da;
  border-radius: 32rpx;
  background: #faf2ed;
  color: inherit;
  text-align: left;
}

.avatar-label {
  flex: 1;
  min-width: 0;
  font-size: 31rpx;
  font-weight: 700;
}

.avatar-action {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 15rpx;
  color: #a84628;
  font-size: 24rpx;
  font-weight: 700;
}

.forward-chevron {
  width: 11rpx;
  height: 11rpx;
  border-width: 2rpx;
  transform: rotate(45deg);
}

.nickname-field {
  display: flex;
  flex-direction: column;
  gap: 13rpx;
  margin-top: 27rpx;
  padding-top: 32rpx;
  border-top: 1px solid #f3e9e3;
}

.nickname-label {
  font-size: 29rpx;
  font-weight: 700;
  line-height: 1.2;
}

.nickname-input {
  box-sizing: border-box;
  width: 100%;
  height: 80rpx;
  padding: 0 19rpx;
  border: 1px solid #edd3c4;
  border-radius: 24rpx;
  background: #fff9f5;
  color: inherit;
  font-size: 27rpx;
}

.form-error {
  margin-top: 18rpx;
  color: #a32624;
  font-size: 25rpx;
  line-height: 1.4;
}

.footer {
  position: fixed;
  right: 0;
  bottom: 0;
  left: 0;
  padding: 22rpx 46rpx calc(24rpx + env(safe-area-inset-bottom));
  background: #fffdfc;
}

.save-button {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  min-height: 106rpx;
  border-radius: 33rpx;
  background: #c65728;
  color: #fffdfc;
  font-size: 31rpx;
  font-weight: 750;
}

.save-button[disabled] {
  opacity: 0.72;
  background: #c65728;
  color: #fffdfc;
}
</style>
