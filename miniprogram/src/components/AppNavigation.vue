<template>
  <view class="navigation" :class="{ floating }">
    <button
      v-for="tab in tabs"
      :key="tab.id"
      class="navigation-button"
      :class="{ active: activeTab === tab.id }"
      :aria-label="tab.label"
      @tap="$emit('select', tab.id)"
    >
      <view class="navigation-badge" aria-hidden="true"><view :class="`${tab.id}-icon`" /></view>
      <text>{{ tab.label }}</text>
    </button>
  </view>
</template>

<script setup>
defineProps({
  activeTab: { type: String, required: true },
  floating: Boolean,
})
defineEmits(['select'])

const tabs = [
  { id: 'home', label: '首页' },
  { id: 'location', label: '定位' },
  { id: 'profile', label: '我的' },
]
</script>

<style scoped>
.navigation {
  position: fixed;
  z-index: 1;
  right: 0;
  bottom: 0;
  left: 0;
  display: flex;
  padding: 0 30rpx env(safe-area-inset-bottom);
  border-top: 1px solid #ebd5ca;
  background: #fff9f5;
}

.navigation.floating {
  right: 24rpx;
  bottom: calc(12rpx + env(safe-area-inset-bottom));
  left: 24rpx;
  padding: 0 16rpx;
  border: 1px solid #f0e2db;
  border-radius: 60rpx;
  background: #fff8f3;
  box-shadow: 0 8rpx 20rpx rgba(84, 46, 29, 0.07);
}

.navigation-button {
  display: flex;
  box-sizing: border-box;
  flex: 1;
  min-width: 0;
  height: 112rpx;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6rpx;
  margin: 0;
  padding: 0;
  border-radius: 0;
  background: transparent;
  color: #785b50;
  font-size: 21rpx;
  line-height: 1;
}

.navigation-button::after {
  border: 0;
}

.floating .navigation-button {
  height: 98rpx;
}

.navigation-button.active {
  color: #ae4524;
  font-weight: 650;
}

.navigation-badge {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 72rpx;
  height: 45rpx;
  border-radius: 24rpx;
}

.active .navigation-badge {
  background: #f7ddcf;
}

.home-icon {
  position: relative;
  box-sizing: border-box;
  width: 22rpx;
  height: 17rpx;
  margin-top: 7rpx;
  border: 2rpx solid currentColor;
  border-top: 0;
  border-radius: 3rpx;
}

.home-icon::before {
  position: absolute;
  top: -10rpx;
  left: 0;
  box-sizing: border-box;
  width: 18rpx;
  height: 18rpx;
  border: 2rpx solid currentColor;
  border-right: 0;
  border-bottom: 0;
  border-radius: 2rpx;
  transform: rotate(45deg);
  content: '';
}

.location-icon {
  position: relative;
  box-sizing: border-box;
  width: 20rpx;
  height: 20rpx;
  margin-top: -4rpx;
  border: 2rpx solid currentColor;
  border-radius: 50% 50% 50% 0;
  transform: rotate(-45deg);
}

.location-icon::after {
  position: absolute;
  top: 4rpx;
  left: 4rpx;
  width: 8rpx;
  height: 8rpx;
  border-radius: 50%;
  background: currentColor;
  content: '';
}

.profile-icon {
  position: relative;
  box-sizing: border-box;
  width: 19rpx;
  height: 11rpx;
  margin-top: 12rpx;
  border: 2rpx solid currentColor;
  border-bottom: 0;
  border-radius: 11rpx 11rpx 0 0;
}

.profile-icon::before {
  position: absolute;
  top: -16rpx;
  left: 2rpx;
  box-sizing: border-box;
  width: 11rpx;
  height: 11rpx;
  border: 2rpx solid currentColor;
  border-radius: 50%;
  content: '';
}

.floating .active .profile-icon,
.floating .active .profile-icon::before {
  background: currentColor;
}
</style>
