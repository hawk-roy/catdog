import { listPets } from './pets.js'
import { request } from './request.js'
import { getSession, goToLogin, requireSession } from './session.js'

/**
 * @typedef {Object} TrackerSnapshot
 * @property {number | null} batteryPct Battery percentage (0–100).
 * @property {number | null} signalBars Signal bars (0–4).
 * @property {{ latitude: number, longitude: number, address: string | null, recordedAt: string | null } | null} position
 *   Last device fix in GCJ-02. recordedAt is an ISO 8601 timestamp.
 * @property {'online' | 'offline' | 'shutdown' | null} status
 * @property {'power-saving' | 'normal' | 'search' | 'emergency' | null} mode
 * @property {number | null} modeProtocol
 */

export const defaultTrackerViewport = Object.freeze({
  latitude: 30.5728,
  longitude: 104.0668,
  scale: 12,
})

export const trackerModes = [
  { id: 'power-saving', label: '省电', description: '耗电较低，延长续航', intervalLabel: '30 分钟/次', icon: 'leaf' },
  { id: 'normal', label: '日常', description: '兼顾定位频率与续航', intervalLabel: '10 分钟/次', icon: 'clock' },
  { id: 'search', label: '极速', description: '更频繁刷新，耗电较快', intervalLabel: '2 分钟/次', icon: 'bolt' },
  { id: 'emergency', label: '紧急', description: '走失时快速定位，耗电最高', intervalLabel: '10 秒/次', icon: 'alarm', limited: true },
]

function lastViewedPetKey(userId) {
  return `catdog:last-viewed-pet:${userId}`
}

export function rememberLastViewedPet(userId, petId) {
  if (!userId || !petId) return
  try {
    uni.setStorageSync(lastViewedPetKey(userId), petId)
  } catch {
    // Viewing the pet still works if local storage is unavailable.
  }
}

export function getLastViewedPet(userId) {
  if (!userId) return ''
  try {
    const petId = uni.getStorageSync(lastViewedPetKey(userId))
    return typeof petId === 'string' ? petId : ''
  } catch {
    return ''
  }
}

let openingLocationTab = false

export async function openLocationTab() {
  if (openingLocationTab) return
  const session = requireSession()
  if (!session) return

  const page = currentPage()
  openingLocationTab = true
  try {
    const pets = await listPets(session.accessToken)
    if (getSession() !== session || currentPage() !== page) return
    const boundPets = pets.filter((pet) => pet.binding?.deviceId)
    if (!boundPets.length) {
      await showNoTrackers()
      return
    }
    const lastViewedPetId = getLastViewedPet(session.user.userId)
    if (!boundPets.some((pet) => pet.petId === lastViewedPetId)) {
      await showChoosePet()
      return
    }
    await uni.navigateTo({ url: '/pages/location/index' })
  } catch (failure) {
    if (getSession() !== session || currentPage() !== page) return
    if (failure?.code === 'UNAUTHENTICATED') {
      goToLogin()
    } else {
      uni.showToast({ title: '暂时无法打开定位，请重试', icon: 'none' })
    }
  } finally {
    openingLocationTab = false
  }
}

export function showNoTrackers() {
  return showLocationPrompt('还没有添加任何定位器', '请先在首页添加或绑定定位器。')
}

export function showChoosePet() {
  return showLocationPrompt('请选择要查看的宠物', '请先在首页的宠物卡片上点「查看位置」。')
}

function showLocationPrompt(title, content) {
  return uni.showModal({
    title,
    content,
    showCancel: false,
    confirmText: '知道了',
    confirmColor: '#b64b2a',
  })
}

function currentPage() {
  const pages = getCurrentPages()
  return pages[pages.length - 1]
}

/**
 * @param {{ deviceId: string, accessToken: string }} tracker
 * @returns {Promise<TrackerSnapshot>}
 */
export function fetchTrackerSnapshot({ deviceId, accessToken }) {
  return request('GET', `/v1/devices/${encodeURIComponent(deviceId)}/telemetry`, undefined, accessToken)
}

export function sendTrackerCommand({ deviceId, accessToken }, command) {
  return request('POST', `/v1/devices/${encodeURIComponent(deviceId)}/commands`, command, accessToken)
}

export function normalizeTrackerSnapshot(snapshot) {
  const { batteryPct, signalBars, position, status, mode, modeProtocol } = snapshot ?? {}
  const hasFix = isInRange(position?.latitude, -90, 90) && isInRange(position?.longitude, -180, 180)
  return {
    status: ['online', 'offline', 'shutdown'].includes(status) ? status : null,
    mode: trackerModes.some((item) => item.id === mode) ? mode : null,
    modeProtocol: Number.isInteger(modeProtocol) && modeProtocol >= 0 ? modeProtocol : null,
    batteryPct: isInRange(batteryPct, 0, 100) ? Math.round(batteryPct) : null,
    signalBars: Number.isInteger(signalBars) && isInRange(signalBars, 0, 4) ? signalBars : null,
    position: hasFix ? {
      latitude: position.latitude,
      longitude: position.longitude,
      address: typeof position.address === 'string' ? position.address.trim() : '',
      recordedAt: typeof position.recordedAt === 'string' ? position.recordedAt : null,
    } : null,
  }
}

function isInRange(value, min, max) {
  return Number.isFinite(value) && value >= min && value <= max
}
