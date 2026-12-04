import { computed, ref } from 'vue'

export function useLocationSheet() {
  const actionsHeight = 264
  const progress = ref(1)
  const dragging = ref(false)
  const actionsAvailable = computed(() => progress.value === 1 && !dragging.value)
  let drag = null
  let ignoreTapUntil = 0

  function startDrag(event) {
    if (drag || event.touches?.length !== 1) return
    const touch = event.touches[0]
    const y = touchY(touch)
    const travel = uni.upx2px(actionsHeight)
    if (!Number.isFinite(y) || !Number.isFinite(travel) || travel <= 0) return
    drag = { id: touch.identifier, y, travel, from: progress.value, startedAt: Date.now(), delta: 0 }
  }

  function moveDrag(event) {
    if (!drag || event.touches?.length !== 1) return
    const touch = event.touches[0]
    if (touch.identifier !== drag.id) return
    const y = touchY(touch)
    if (!Number.isFinite(y)) return
    const delta = y - drag.y
    if (!dragging.value && Math.abs(delta) < 5) return
    dragging.value = true
    drag.delta = delta
    progress.value = Math.max(0, Math.min(1, drag.from - delta / drag.travel))
  }

  function endDrag(event) {
    if (!drag) return
    const touch = Array.from(event.changedTouches || []).find(({ identifier }) => identifier === drag.id)
    if (event.touches?.length && !touch) return
    if (dragging.value) {
      const y = touchY(touch)
      const delta = Number.isFinite(y) ? y - drag.y : drag.delta
      const distance = Math.abs(delta)
      const elapsed = Math.max(1, Date.now() - drag.startedAt)
      const shouldSnap = distance >= drag.travel / 3 || (distance >= 16 && distance / elapsed >= 0.35)
      progress.value = shouldSnap ? Number(delta < 0) : drag.from
      ignoreTapUntil = Date.now() + 350
    }
    dragging.value = false
    drag = null
  }

  function cancelDrag() {
    if (!drag) return
    if (dragging.value) ignoreTapUntil = Date.now() + 350
    progress.value = drag.from
    dragging.value = false
    drag = null
  }

  function toggleActions() {
    if (dragging.value || Date.now() < ignoreTapUntil) return
    progress.value = progress.value ? 0 : 1
  }

  return { actionsHeight, progress, dragging, actionsAvailable, startDrag, moveDrag, endDrag, cancelDrag, toggleActions }
}

function touchY(touch) {
  return touch?.clientY ?? touch?.pageY
}
