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

<style scoped src="../styles/app-navigation.css"></style>
