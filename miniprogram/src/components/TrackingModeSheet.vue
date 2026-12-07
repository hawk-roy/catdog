<template>
  <view v-if="visible" class="mode-overlay">
    <view class="mode-mask" @tap="requestClose" @touchmove.stop.prevent />
    <view class="mode-sheet" role="dialog" aria-label="定位模式" aria-modal="true" @tap.stop>
      <view class="mode-header" @touchmove.stop.prevent>
        <button class="mode-back" aria-label="返回" :disabled="pending" @tap="requestClose">
          <view class="back-chevron" aria-hidden="true" />
        </button>
        <text class="mode-title">定位模式</text>
        <text v-if="petName" class="mode-pet-name">{{ petName }}</text>
      </view>

      <scroll-view class="mode-scroll" scroll-y enhanced :bounces="false" :show-scrollbar="false">
        <view class="mode-options" role="radiogroup" aria-label="定位模式选项">
          <button
            v-for="mode in modes"
            :key="mode.id"
            class="mode-option"
            :class="{ selected: mode.id === selectedMode }"
            role="radio"
            :aria-checked="mode.id === selectedMode"
            :disabled="pending"
            @tap="emit('select', mode.id)"
          >
            <view class="mode-icon" aria-hidden="true">
              <view class="mode-symbol" :class="`icon-${mode.icon}`" />
            </view>
            <view class="mode-copy">
              <view class="mode-option-heading">
                <text class="mode-option-label">{{ mode.label }}</text>
                <text v-if="mode.limited" class="mode-limit">限时 5 分钟</text>
              </view>
              <text class="mode-description">{{ mode.description }}</text>
            </view>
            <view class="mode-rate">
              <text class="mode-interval">{{ mode.intervalLabel }}</text>
              <text class="mode-rate-caption">定位刷新</text>
            </view>
            <view class="mode-radio" aria-hidden="true" />
          </button>
        </view>
      </scroll-view>

      <view class="mode-footer" @touchmove.stop.prevent>
        <view class="mode-note">
          <text class="mode-note-icon" aria-hidden="true">i</text>
          <text>紧急模式持续 5 分钟，结束后自动恢复之前的定位模式。</text>
        </view>
        <button class="mode-confirm" :disabled="!selectedMode || pending" :loading="pending" @tap="emit('confirm')">
          {{ pending ? '正在切换' : '确认使用' }}
        </button>
      </view>
    </view>
  </view>
</template>

<script setup>
const props = defineProps({
  visible: Boolean,
  modes: { type: Array, default: () => [] },
  petName: { type: String, default: '' },
  selectedMode: { type: String, default: '' },
  pending: Boolean,
})
const emit = defineEmits(['select', 'confirm', 'close'])

function requestClose() {
  if (!props.pending) emit('close')
}
</script>

<style scoped>
.mode-overlay,
.mode-mask {
  position: fixed;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
}

.mode-overlay {
  z-index: 30;
  display: flex;
  align-items: flex-end;
}

.mode-mask {
  background: rgba(38, 29, 23, 0.21);
}

.mode-sheet {
  position: relative;
  width: 100%;
  max-height: 90vh;
  overflow: hidden;
  border-radius: 40rpx 40rpx 0 0;
  background: #fffdfc;
  color: #30201a;
  box-shadow: 0 -10rpx 42rpx rgba(61, 35, 23, 0.11);
}

.mode-header {
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 18rpx;
  min-width: 0;
  height: 140rpx;
  padding: 20rpx 30rpx 16rpx 20rpx;
}

.mode-back,
.mode-option,
.mode-confirm {
  box-sizing: border-box;
  display: flex;
  align-items: center;
  max-width: none;
  margin: 0;
  padding: 0;
  border: 0;
  line-height: 1.3;
}

.mode-back::after,
.mode-option::after,
.mode-confirm::after {
  border: 0;
}

.mode-back {
  flex: 0 0 58rpx;
  justify-content: center;
  width: 58rpx;
  height: 58rpx;
  border-radius: 50%;
  background: #f8eee7;
  color: #442b20;
}

.back-chevron {
  width: 13rpx;
  height: 13rpx;
  margin-left: 5rpx;
  border-bottom: 2rpx solid currentColor;
  border-left: 2rpx solid currentColor;
  transform: rotate(45deg);
}

.mode-title {
  flex-shrink: 0;
  font-size: 38rpx;
  font-weight: 750;
}

.mode-pet-name {
  min-width: 0;
  margin-left: auto;
  overflow: hidden;
  color: #8a6c60;
  font-size: 24rpx;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mode-scroll {
  height: 538rpx;
  max-height: calc(90vh - 358rpx - env(safe-area-inset-bottom));
  overscroll-behavior: contain;
}

.mode-options {
  margin: 0 20rpx;
  overflow: hidden;
  border: 1px solid #f3ebe6;
  border-radius: 26rpx;
  background: #fdfbf9;
}

.mode-option {
  gap: 17rpx;
  width: 100%;
  min-height: 133rpx;
  padding: 17rpx 22rpx;
  background: transparent;
  color: #35221b;
  text-align: left;
}

.mode-option + .mode-option {
  border-top: 1px solid #f3ebe6;
}

.mode-option.selected {
  background: #f9ede4;
}

.mode-icon {
  flex: 0 0 64rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 64rpx;
  height: 64rpx;
  border-radius: 18rpx;
  background: #f7ede7;
  color: #a7492d;
}

.mode-option.selected .mode-icon {
  background: #f7e0d3;
}

.mode-symbol {
  position: relative;
  box-sizing: border-box;
}

.icon-leaf {
  width: 15rpx;
  height: 21rpx;
  border: 2rpx solid currentColor;
  border-radius: 80% 6% 76% 43%;
  transform: rotate(33deg);
}

.icon-leaf::before {
  position: absolute;
  top: 5rpx;
  left: 5rpx;
  width: 2rpx;
  height: 15rpx;
  background: currentColor;
  content: '';
}

.icon-clock {
  width: 23rpx;
  height: 23rpx;
  border: 2rpx solid currentColor;
  border-radius: 50%;
}

.icon-clock::before {
  position: absolute;
  top: 4rpx;
  left: 8rpx;
  width: 5rpx;
  height: 6rpx;
  border-bottom: 2rpx solid currentColor;
  border-left: 2rpx solid currentColor;
  content: '';
}

.icon-bolt {
  width: 20rpx;
  height: 25rpx;
  background: currentColor;
  clip-path: polygon(58% 0, 6% 55%, 44% 55%, 35% 100%, 94% 38%, 55% 38%);
}

.icon-alarm {
  width: 16rpx;
  height: 17rpx;
  margin-top: 3rpx;
  border: 2rpx solid currentColor;
  border-radius: 70% 70% 18% 18%;
}

.icon-alarm::before {
  position: absolute;
  top: -7rpx;
  left: 4rpx;
  width: 4rpx;
  height: 4rpx;
  border-radius: 50%;
  background: currentColor;
  box-shadow: -9rpx 6rpx currentColor, 9rpx 6rpx currentColor;
  content: '';
}

.icon-alarm::after {
  position: absolute;
  bottom: -3rpx;
  left: -4rpx;
  width: 20rpx;
  height: 2rpx;
  border-radius: 2rpx;
  background: currentColor;
  content: '';
}

.mode-copy,
.mode-rate {
  display: flex;
  flex-direction: column;
  gap: 5rpx;
}

.mode-copy {
  flex: 1;
  min-width: 0;
}

.mode-option-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 8rpx;
}

.mode-option-label {
  font-size: 30rpx;
  font-weight: 750;
}

.mode-limit {
  padding: 1rpx 8rpx;
  border-radius: 14rpx;
  background: #f7e6db;
  color: #a3482e;
  font-size: 19rpx;
  white-space: nowrap;
}

.mode-description,
.mode-rate-caption {
  color: #806356;
  font-size: 22rpx;
  line-height: 1.35;
}

.mode-rate {
  flex-shrink: 0;
  text-align: right;
  white-space: nowrap;
}

.mode-interval {
  font-size: 29rpx;
  font-weight: 750;
}

.mode-option.selected .mode-interval {
  color: #a64225;
}

.mode-radio {
  box-sizing: border-box;
  flex: 0 0 35rpx;
  display: grid;
  place-items: center;
  width: 35rpx;
  height: 35rpx;
  border: 2rpx solid #bca499;
  border-radius: 50%;
  background: #fffdfb;
}

.mode-option.selected .mode-radio {
  border-color: #b34d2c;
}

.mode-option.selected .mode-radio::after {
  width: 19rpx;
  height: 19rpx;
  border-radius: 50%;
  background: #b34d2c;
  content: '';
}

.mode-footer {
  padding: 22rpx 20rpx calc(15rpx + env(safe-area-inset-bottom));
}

.mode-note {
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 13rpx;
  min-height: 71rpx;
  margin-bottom: 23rpx;
  padding: 11rpx 22rpx;
  border-radius: 20rpx;
  background: #f9efe8;
  color: #785b4e;
  font-size: 22rpx;
  line-height: 1.35;
}

.mode-note-icon {
  box-sizing: border-box;
  flex: 0 0 21rpx;
  width: 21rpx;
  height: 21rpx;
  border: 2rpx solid currentColor;
  border-radius: 50%;
  color: #a3482e;
  font-size: 15rpx;
  font-weight: 700;
  line-height: 17rpx;
  text-align: center;
}

.mode-confirm {
  justify-content: center;
  width: 100%;
  height: 96rpx;
  border-radius: 28rpx;
  background: #c65328;
  color: #fffdfb;
  font-size: 33rpx;
  font-weight: 750;
}

.mode-option[disabled],
.mode-back[disabled],
.mode-confirm[disabled] {
  opacity: 0.78;
}
</style>
