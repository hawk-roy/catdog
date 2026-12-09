<template>
  <view class="saved-fence-sheet" aria-label="围栏详情">
    <view class="pet-summary">
      <image class="pet-avatar" :src="petAvatar" mode="aspectFill" aria-hidden="true" @error="emit('avatar-error')" />
      <view class="pet-identity">
        <text class="pet-name">{{ petName || '宠物' }}</text>
        <view class="location-status" :class="status" aria-live="polite">
          <view class="status-dot" aria-hidden="true" />
          <text>{{ statusLabels[status] }}</text>
        </view>
      </view>
      <view class="center-distance">
        <text class="distance-label">距围栏中心</text>
        <text class="distance-value">{{ distance || '--' }}</text>
      </view>
    </view>

    <view class="fence-location">
      <view class="location-icon" aria-hidden="true"><view class="location-pin" /></view>
      <view class="location-copy">
        <text class="location-label">围栏中心位置</text>
        <text class="location-address">{{ address || '暂无地址' }}</text>
      </view>
    </view>

    <button class="fence-card" aria-label="编辑当前围栏" @tap="emit('edit')">
      <view class="fence-card-copy">
        <view class="fence-card-heading">
          <text class="fence-name">围栏范围</text>
          <text class="active-label">当前使用</text>
        </view>
        <text v-if="radius > 0" class="radius-label">半径 {{ radius }} 米</text>
      </view>
      <view class="edit-icon" aria-hidden="true"><view class="pencil" /></view>
    </button>
  </view>
</template>

<script setup>
import { defaultPetAvatar } from '../services/pets.js'

defineProps({
  petName: { type: String, default: '' },
  petAvatar: { type: String, default: defaultPetAvatar },
  status: { type: String, default: 'unknown' },
  distance: { type: String, default: '' },
  address: { type: String, default: '' },
  radius: { type: Number, default: 0 },
})
const emit = defineEmits(['avatar-error', 'edit'])

const statusLabels = {
  inside: '围栏内',
  outside: '围栏外',
  unknown: '暂无定位',
}
</script>

<style scoped>
.saved-fence-sheet {
  box-sizing: border-box;
  width: 100%;
  padding: 26rpx 52rpx calc(32rpx + env(safe-area-inset-bottom));
  background: #fdf7f2;
  color: #30201a;
}

.pet-summary,
.pet-identity,
.location-status,
.fence-card,
.fence-card-heading {
  display: flex;
  align-items: center;
}

.pet-summary {
  min-height: 92rpx;
  gap: 16rpx;
}

.pet-avatar {
  flex: 0 0 auto;
  width: 92rpx;
  height: 92rpx;
  border-radius: 50%;
  background: #f6e5da;
}

.pet-identity {
  flex: 1 1 auto;
  min-width: 0;
  gap: 13rpx;
}

.pet-name {
  overflow: hidden;
  font-size: 35rpx;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.location-status {
  flex: 0 0 auto;
  gap: 6rpx;
  padding: 5rpx 12rpx;
  border-radius: 22rpx;
  background: #f4ece5;
  color: #755d51;
  font-size: 20rpx;
  font-weight: 600;
  white-space: nowrap;
}

.location-status.inside {
  background: #e6f2eb;
  color: #315f48;
}

.location-status.outside {
  background: #fbe8e4;
  color: #9c3028;
}

.status-dot {
  width: 8rpx;
  height: 8rpx;
  border-radius: 50%;
  background: currentColor;
}

.center-distance {
  flex: 0 0 auto;
  display: flex;
  align-items: baseline;
  gap: 6rpx;
  color: #755d51;
  font-size: 22rpx;
  white-space: nowrap;
}

.distance-value {
  color: #574034;
  font-weight: 600;
}

.fence-location {
  display: flex;
  align-items: flex-start;
  gap: 14rpx;
  margin-top: 23rpx;
}

.location-icon,
.edit-icon {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #f7ebe1;
  color: #a15a43;
}

.location-icon {
  width: 53rpx;
  height: 53rpx;
  border-radius: 19rpx;
}

.location-pin {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 20rpx;
  height: 20rpx;
  border-radius: 50% 50% 4rpx 50%;
  background: currentColor;
  transform: translateY(-2rpx) rotate(45deg);
}

.location-pin::after {
  width: 7rpx;
  height: 7rpx;
  border-radius: 50%;
  background: #f7ebe1;
  content: '';
}

.location-copy,
.fence-card-copy {
  flex: 1 1 auto;
  min-width: 0;
}

.location-label,
.location-address,
.radius-label {
  display: block;
  line-height: 1.4;
}

.location-label {
  color: #755d51;
  font-size: 22rpx;
}

.location-address {
  margin-top: 3rpx;
  color: #574034;
  font-size: 26rpx;
  overflow-wrap: anywhere;
}

.fence-card {
  box-sizing: border-box;
  width: 100%;
  min-height: 122rpx;
  gap: 14rpx;
  margin: 22rpx 0 0;
  padding: 15rpx 22rpx;
  border: 1rpx solid #efdfd5;
  border-radius: 24rpx;
  background: #fffdfc;
  color: #30201a;
  text-align: left;
  line-height: 1.35;
}

.fence-card::after {
  border: 0;
}

.fence-card-heading {
  gap: 12rpx;
}

.fence-name {
  font-size: 33rpx;
  font-weight: 700;
}

.active-label {
  padding: 3rpx 10rpx;
  border-radius: 18rpx;
  background: #fae9df;
  color: #9f4327;
  font-size: 19rpx;
  font-weight: 600;
  white-space: nowrap;
}

.radius-label {
  margin-top: 5rpx;
  color: #755d51;
  font-size: 23rpx;
}

.edit-icon {
  width: 70rpx;
  height: 70rpx;
  border-radius: 50%;
}

.pencil {
  position: relative;
  box-sizing: border-box;
  width: 24rpx;
  height: 10rpx;
  border: 2rpx solid currentColor;
  border-radius: 2rpx;
  transform: translateX(2rpx) rotate(-45deg);
}

.pencil::before {
  position: absolute;
  top: -2rpx;
  left: -8rpx;
  width: 0;
  height: 0;
  border-top: 5rpx solid transparent;
  border-bottom: 5rpx solid transparent;
  border-right: 6rpx solid currentColor;
  content: '';
}
</style>
