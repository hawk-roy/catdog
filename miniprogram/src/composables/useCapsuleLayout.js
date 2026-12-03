import { ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'

export function useCapsuleLayout() {
  const top = ref(undefined)
  const height = ref(44)

  onLoad(() => {
    // #ifdef MP-WEIXIN
    const capsule = wx.getMenuButtonBoundingClientRect?.()
    if (capsule?.top > 0 && capsule.height > 0) {
      top.value = `${capsule.top}px`
      height.value = capsule.height
      return
    }
    // #endif

    const statusBarHeight = uni.getWindowInfo?.()?.statusBarHeight
    if (statusBarHeight > 0) {
      top.value = `${statusBarHeight}px`
    }
  })

  return { top, height }
}
