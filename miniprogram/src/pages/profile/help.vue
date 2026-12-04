<template>
  <view class="help-page">
    <view class="help-header" :style="{ paddingTop: headerTop }">
      <view class="header-row" :style="{ height: `${headerHeight}px` }">
        <button class="back-button" aria-label="返回" @tap="goBack">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="header-title">帮助与建议</text>
      </view>
    </view>

    <view class="faq-section">
      <view class="section-title">常见问题</view>
      <view class="faq-card">
        <view v-for="question in questions" :key="question" class="faq-row">
          <text>{{ question }}</text>
          <view class="faq-chevron" aria-hidden="true" />
        </view>
      </view>
    </view>

    <view class="help-footer">
      <view class="footer-entry">提建议</view>
      <view class="footer-entry primary-entry">联系客服</view>
    </view>
  </view>
</template>

<script setup>
import { onShow } from '@dcloudio/uni-app'
import { useCapsuleLayout } from '../../composables/useCapsuleLayout.js'
import { requireSession } from '../../services/session.js'

const { top: headerTop, height: headerHeight } = useCapsuleLayout()
const questions = ['麦酷拉全方位电子使用说明书', '定位器模式说明', '资费终生免费', '是否防水']

onShow(() => { requireSession() })

function goBack() {
  uni.navigateBack({ fail: () => uni.redirectTo({ url: '/pages/profile/index' }) })
}
</script>

<style scoped>
.help-page {
  min-height: 100vh;
  box-sizing: border-box;
  padding-bottom: calc(155rpx + env(safe-area-inset-bottom));
  background: #faf5ef;
  color: #30201a;
}

.help-header {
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
  left: 46rpx;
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
.faq-chevron {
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

.faq-section {
  padding: 34rpx 30rpx 0;
}

.section-title {
  margin-bottom: 20rpx;
  font-size: 32rpx;
  font-weight: 700;
  line-height: 1.25;
}

.faq-card {
  padding: 0 25rpx;
  border: 1px solid #f0e2d9;
  border-radius: 42rpx;
  background: #fffcfa;
}

.faq-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20rpx;
  box-sizing: border-box;
  min-height: 104rpx;
  padding: 16rpx 8rpx 16rpx 0;
  color: #57433a;
  font-size: 28rpx;
  line-height: 1.4;
}

.faq-row + .faq-row {
  border-top: 1px solid #f3e9e3;
}

.faq-chevron {
  flex: none;
  width: 12rpx;
  height: 12rpx;
  color: #956d5e;
  transform: rotate(45deg);
}

.help-footer {
  position: fixed;
  right: 0;
  bottom: 0;
  left: 0;
  display: flex;
  gap: 20rpx;
  padding: 22rpx 30rpx calc(16rpx + env(safe-area-inset-bottom));
  border-top: 1px solid #f2e8df;
  background: #fffcfa;
}

.footer-entry {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  min-height: 92rpx;
  border: 1px solid #b74625;
  border-radius: 30rpx;
  color: #a94123;
  font-size: 28rpx;
  font-weight: 700;
}

.primary-entry {
  background: #b74625;
  color: #fffdfc;
}
</style>
