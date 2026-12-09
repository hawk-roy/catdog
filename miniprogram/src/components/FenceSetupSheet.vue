<template>
  <view class="fence-setup" aria-label="围栏设置">
    <view class="setup-header">
      <text class="setup-title">围栏设置</text>
      <button class="close-button" aria-label="关闭围栏设置" :disabled="pending" @tap="emit('cancel')">×</button>
    </view>

    <view class="setup-field">
      <view class="range-heading">
        <text class="field-label">范围设置</text>
        <text class="range-value">{{ draft.range }} 米</text>
      </view>
      <slider
        class="range-slider"
        :value="draft.range"
        :min="100"
        :max="1000"
        :step="50"
        active-color="#c6532e"
        background-color="#ecd9ce"
        block-color="#fffdfc"
        :block-size="15"
        :disabled="pending"
        aria-label="围栏范围（米）"
        @changing="changeRange"
        @change="changeRange"
      />
    </view>

    <view class="setup-field">
      <text class="field-label">提醒设置</text>
      <view class="reminder-options">
        <button
          v-for="reminder in reminders"
          :key="reminder.key"
          class="reminder-button"
          role="checkbox"
          :aria-checked="draft[reminder.key]"
          :disabled="pending"
          @tap="emit('change', { [reminder.key]: !draft[reminder.key] })"
        >
          <view class="checkbox-icon" :class="{ checked: draft[reminder.key] }" aria-hidden="true" />
          <text>{{ reminder.label }}</text>
        </button>
      </view>
    </view>

    <view class="setup-actions">
      <button
        class="action-button cancel-button"
        :class="{ 'clear-button': editing }"
        :disabled="pending"
        @tap="emit(editing ? 'clear' : 'cancel')"
      >
        {{ editing ? (clearing ? '清除中…' : '清除围栏') : '取消' }}
      </button>
      <button class="action-button confirm-button" :disabled="pending" @tap="emit('confirm')">
        {{ saving ? '正在保存' : editing ? '保存修改' : '添加围栏' }}
      </button>
    </view>
  </view>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  draft: { type: Object, required: true },
  saving: Boolean,
  clearing: Boolean,
  editing: Boolean,
})
const emit = defineEmits(['change', 'cancel', 'clear', 'confirm'])
const pending = computed(() => props.saving || props.clearing)

const reminders = [
  { key: 'notifyEnter', label: '进入提醒' },
  { key: 'notifyExit', label: '离开提醒' },
]

function changeRange(event) {
  const range = event.detail.value
  if (!pending.value && range !== props.draft.range) emit('change', { range })
}
</script>

<style scoped>
.fence-setup {
  box-sizing: border-box;
  width: 100%;
  padding: 30rpx 53rpx 22rpx;
  padding-bottom: calc(22rpx + env(safe-area-inset-bottom));
  background: #fffdfc;
  color: #30201a;
}

.setup-header,
.range-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.setup-header {
  margin-bottom: 24rpx;
}

.setup-title {
  font-size: 38rpx;
  font-weight: 700;
  line-height: 1.35;
}

.close-button,
.reminder-button,
.action-button {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  min-width: 0;
  max-width: none;
  margin: 0;
  padding: 0;
  border: 0;
  line-height: 1.25;
}

.close-button::after,
.reminder-button::after,
.action-button::after {
  border: 0;
}

.close-button {
  flex: 0 0 56rpx;
  justify-content: center;
  width: 56rpx;
  height: 56rpx;
  border-radius: 50%;
  background: #f7ede6;
  color: #845341;
  font-size: 36rpx;
}

.setup-field + .setup-field {
  margin-top: 20rpx;
}

.field-label {
  display: block;
  font-size: 27rpx;
  font-weight: 700;
  line-height: 34rpx;
}

.reminder-options,
.setup-actions {
  display: flex;
  gap: 16rpx;
}

.reminder-options {
  margin-top: 9rpx;
}

.setup-actions {
  margin-top: 26rpx;
}

.reminder-button,
.action-button {
  flex: 1 1 0;
  width: 0;
}

.range-value {
  color: #84685b;
  font-size: 25rpx;
}

.range-slider {
  height: 56rpx;
  margin: 0;
}

.reminder-button {
  justify-content: flex-start;
  gap: 11rpx;
  height: 48rpx;
  background: transparent;
  color: #654a3e;
  font-size: 26rpx;
  text-align: left;
}

.checkbox-icon {
  display: flex;
  flex: 0 0 36rpx;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  height: 36rpx;
  border: 1px solid #c3846c;
  border-radius: 9rpx;
}

.checkbox-icon.checked {
  border-color: #c6532e;
  background: #c6532e;
}

.checkbox-icon.checked::after {
  width: 15rpx;
  height: 8rpx;
  transform: translateY(-2rpx) rotate(-45deg);
  border-bottom: 2rpx solid #fff;
  border-left: 2rpx solid #fff;
  content: '';
}

.action-button {
  justify-content: center;
  min-height: 95rpx;
  border-radius: 27rpx;
  font-size: 31rpx;
  font-weight: 700;
}

.cancel-button {
  border: 1px solid #e9cec0;
  background: #fffdfc;
  color: #30201a;
}

.clear-button {
  color: #ab4424;
}

.confirm-button {
  background: #c6532e;
  color: #fff;
}
</style>
