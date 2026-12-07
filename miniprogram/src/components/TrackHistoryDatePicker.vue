<template>
  <view class="date-overlay">
    <view class="date-mask" @tap="cancel" @touchmove.stop.prevent />
    <view class="date-sheet" role="dialog" aria-label="选择日期" aria-modal="true" @tap.stop>
      <picker-view
        class="date-wheels"
        :value="wheelIndices"
        :indicator-style="indicatorStyle"
        :immediate-change="true"
        @change="changeDate"
        @pickstart="beginScroll"
        @pickend="endScroll"
      >
        <picker-view-column>
          <view v-for="year in years" :key="year" class="date-wheel-row">{{ year }}年</view>
        </picker-view-column>
        <picker-view-column>
          <view v-for="month in months" :key="month" class="date-wheel-row">{{ month }}月</view>
        </picker-view-column>
        <picker-view-column>
          <view v-for="day in days" :key="day" class="date-wheel-row">{{ day }}日</view>
        </picker-view-column>
      </picker-view>

      <view class="date-buttons" @touchmove.stop.prevent>
        <button class="date-button date-cancel" @tap="cancel">取消</button>
        <button class="date-button date-confirm" :disabled="activeScrolls > 0 || settling" @tap="confirm">确定</button>
      </view>
    </view>
  </view>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { beijingToday } from '../services/trackHistory.js'

const props = defineProps({
  value: { type: String, required: true },
  maxDate: { type: String, required: true },
})
const emit = defineEmits(['confirm', 'cancel'])
const indicatorStyle = 'height: 57rpx; border-top: 1px solid #efefef; border-bottom: 1px solid #efefef; box-sizing: border-box;'
const max = computed(() => parseDate(props.maxDate) || parseDate(beijingToday()))
const firstYear = computed(() => Math.min(1900, parseDate(props.value)?.year ?? 1900, max.value.year))
const draft = ref(clampDate(parseDate(props.value) || max.value))
const activeScrolls = ref(0)
const settling = ref(false)
let settleTimer
let closed = false

const years = computed(() => range(firstYear.value, max.value.year))
const months = computed(() => range(1, lastMonth(draft.value.year)))
const days = computed(() => range(1, lastDay(draft.value.year, draft.value.month)))
const wheelIndices = computed(() => [draft.value.year - firstYear.value, draft.value.month - 1, draft.value.day - 1])

watch(() => props.value, (value) => { draft.value = clampDate(parseDate(value) || max.value) })
watch(max, () => { draft.value = clampDate(draft.value) })
onUnmounted(() => clearTimeout(settleTimer))

function range(start, end) {
  return Array.from({ length: end - start + 1 }, (_, index) => start + index)
}

function parseDate(value) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!match) return null
  const [, year, month, day] = match.map(Number)
  if (year < 1 || month < 1 || month > 12 || day < 1 || day > monthLength(year, month)) return null
  return { year, month, day }
}

function monthLength(year, month) {
  const leapYear = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0)
  return [31, leapYear ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][month - 1]
}

function lastMonth(year) {
  return year === max.value.year ? max.value.month : 12
}

function lastDay(year, month) {
  return year === max.value.year && month === max.value.month ? max.value.day : monthLength(year, month)
}

function clampDate(date) {
  const year = Math.max(firstYear.value, Math.min(max.value.year, date.year))
  const month = Math.max(1, Math.min(lastMonth(year), date.month))
  const day = Math.max(1, Math.min(lastDay(year, month), date.day))
  return { year, month, day }
}

function beginScroll() {
  activeScrolls.value++
}

function endScroll() {
  activeScrolls.value = Math.max(0, activeScrolls.value - 1)
  waitForChange()
}

function waitForChange() {
  // The native wheel can report its last change adjacent to the end of scrolling.
  settling.value = true
  clearTimeout(settleTimer)
  settleTimer = setTimeout(() => { settling.value = false }, 40)
}

function changeDate(event) {
  if (closed) return
  const indices = event.detail?.value
  if (!Array.isArray(indices) || indices.length !== 3 || !indices.every(Number.isInteger)) return
  const [yearIndex, monthIndex, dayIndex] = indices
  draft.value = clampDate({ year: firstYear.value + yearIndex, month: monthIndex + 1, day: dayIndex + 1 })
  waitForChange()
}

function cancel() {
  if (closed) return
  closed = true
  emit('cancel')
}

function confirm() {
  if (closed || activeScrolls.value || settling.value) return
  closed = true
  const { year, month, day } = clampDate(draft.value)
  emit('confirm', `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`)
}
</script>

<style scoped>
.date-overlay,
.date-mask {
  position: fixed;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
}

.date-overlay {
  z-index: 50;
  display: flex;
  align-items: flex-end;
}

.date-mask {
  background: rgba(0, 0, 0, 0.31);
}

.date-sheet {
  position: relative;
  box-sizing: border-box;
  width: 100%;
  padding: 62rpx 74rpx calc(52rpx + env(safe-area-inset-bottom));
  overflow: hidden;
  border-radius: 28rpx 28rpx 0 0;
  background: #fff;
  color: #252525;
}

.date-wheels {
  width: 100%;
  height: 285rpx;
}

.date-wheel-row {
  height: 57rpx;
  font-size: 36rpx;
  line-height: 57rpx;
  text-align: center;
  white-space: nowrap;
}

.date-buttons {
  display: flex;
  gap: 31rpx;
  margin: 62rpx 31rpx 0;
}

.date-button {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  min-width: 0;
  height: 81rpx;
  max-width: none;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 16rpx;
  font-size: 32rpx;
  font-weight: 650;
  line-height: 1;
}

.date-button::after {
  border: 0;
}

.date-cancel {
  background: #f2f2f2;
  color: #00863f;
}

.date-confirm {
  background: #06c160;
  color: #fff;
}

.date-confirm[disabled] {
  opacity: 0.68;
}
</style>
