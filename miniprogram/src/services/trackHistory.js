import { request } from './request.js'

const beijingOffset = 8 * 60 * 60 * 1000

export async function fetchTrackHistory({ petId, date, accessToken }) {
  const path = `/v1/pets/${encodeURIComponent(petId)}/track-history?date=${encodeURIComponent(date)}`
  const history = await request('GET', path, undefined, accessToken)
  if (history?.date !== date || !Array.isArray(history.points) || !history.points.every(isTrackPoint)) {
    throw { code: 'API_ERROR' }
  }
  return { date, points: history.points, truncated: history.truncated === true }
}

export function beijingToday() {
  return new Date(Date.now() + beijingOffset).toISOString().slice(0, 10)
}

export function formatBeijingTime(raw, withSeconds = true) {
  const time = typeof raw === 'string' ? Date.parse(raw) : NaN
  return Number.isFinite(time)
    ? new Date(time + beijingOffset).toISOString().slice(11, withSeconds ? 19 : 16)
    : ''
}

function isTrackPoint(point) {
  const { latitude, longitude, recordedAt } = point ?? {}
  return Number.isFinite(latitude) && latitude >= -90 && latitude <= 90 &&
    Number.isFinite(longitude) && longitude >= -180 && longitude <= 180 &&
    typeof recordedAt === 'string' && Number.isFinite(Date.parse(recordedAt))
}
