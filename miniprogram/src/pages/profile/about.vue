<template>
  <view class="about-page">
    <view class="about-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: `${headerHeight}px` }">
        <button class="back-button" aria-label="返回" @tap="goBack">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="header-title">关于我们</text>
      </view>
    </view>

    <view class="brand">
      <view class="brand-art" aria-hidden="true">
        <image class="brand-image" src="/static/login-prototype.png" mode="widthFix" />
      </view>
      <text class="version">版本 v1.0.0</text>
    </view>

    <view class="menu">
      <view v-for="entry in entries" :key="entry" class="menu-row">
        <text>{{ entry }}</text>
        <view class="menu-chevron" aria-hidden="true" />
      </view>
    </view>

    <view class="credits">
      <text>成都宠科互动科技有限公司</text>
      <text>Copyright © 2026. All Rights Reserved</text>
    </view>
  </view>
</template>

<script setup>
import { onShow } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const entries = ['电子说明书', '用户协议', '隐私政策']

onShow(() => { requireSession() })

function goBack() {
  uni.navigateBack({ fail: () => uni.redirectTo({ url: '/pages/profile/index' }) })
}
</script>

<style scoped>
.about-page {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  min-height: 100vh;
  background: #faf5ef;
  color: #30201a;
}

.about-header {
  padding-top: env(safe-area-inset-top);
  padding-bottom: 20rpx;
  border-bottom: 1px solid #f1e7df;
  background: #fffcfa;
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

.back-button {
  position: absolute;
  left: 36rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 60rpx;
  max-width: none;
  height: 60rpx;
  margin: 0;
  padding: 0;
  border-radius: 50%;
  background: #faf0e9;
  color: inherit;
}

.back-button::after {
  border: 0;
}

.back-chevron,
.menu-chevron {
  box-sizing: border-box;
  border-top: 2rpx solid currentColor;
  border-right: 2rpx solid currentColor;
}

.back-chevron {
  width: 14rpx;
  height: 14rpx;
  margin-left: 6rpx;
  transform: rotate(-135deg);
}

.brand {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 52rpx;
  padding-top: 96rpx;
}

.brand-art {
  position: relative;
  width: 172rpx;
  height: 140rpx;
  overflow: hidden;
  /* Keep the mascot and crop away the map from the login illustration. */
  clip-path: polygon(
    19% 0, 51% 0, 61% 6%, 66% 19%, 69% 36%, 67% 48%, 90% 46%,
    90% 74%, 100% 83%, 100% 95%, 90% 100%, 54% 100%, 54% 92%,
    12% 92%, 8% 88%, 8% 76%, 13% 61%, 20% 51%, 7% 52%,
    2% 47%, 0 34%, 1% 21%, 5% 13%, 13% 5%
  );
}

.brand-image {
  position: absolute;
  top: -310rpx;
  left: -101rpx;
  width: 374rpx;
}

.version {
  color: #80695e;
  font-size: 27rpx;
  line-height: 1.35;
}

.menu {
  margin: 60rpx 22rpx 0;
  padding: 0 24rpx;
  border: 1px solid #f0e2d9;
  border-radius: 34rpx;
  background: #fffcfa;
}

.menu-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20rpx;
  box-sizing: border-box;
  min-height: 132rpx;
  padding: 16rpx 12rpx 16rpx 0;
  color: #57433a;
  font-size: 30rpx;
  line-height: 1.35;
}

.menu-row + .menu-row {
  border-top: 1px solid #f3e9e3;
}

.menu-chevron {
  flex: none;
  width: 12rpx;
  height: 12rpx;
  color: #956d5e;
  transform: rotate(45deg);
}

.credits {
  display: flex;
  flex-direction: column;
  align-items: center;
  margin-top: auto;
  padding: 56rpx 24rpx calc(65rpx + env(safe-area-inset-bottom));
  color: #80695e;
  font-size: 24rpx;
  line-height: 1.6;
  text-align: center;
}
</style>
