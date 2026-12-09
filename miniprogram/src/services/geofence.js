import { request } from './request.js'

const earthRadiusMeters = 6371008.8
const radiansPerDegree = Math.PI / 180

export async function fetchGeofence(petId, accessToken) {
  return unwrapFence(await request('GET', fencePath(petId), undefined, accessToken))
}

export async function saveGeofence(petId, draft, accessToken) {
  const { latitude, longitude, radiusMeters, notifyEnter, notifyExit } = draft
  const body = { latitude, longitude, radiusMeters, notifyEnter, notifyExit }
  const fence = unwrapFence(await request('PUT', fencePath(petId), body, accessToken))
  if (!fence) throw { code: 'API_ERROR' }
  return fence
}

export async function clearGeofence(petId, accessToken) {
  await request('DELETE', fencePath(petId), undefined, accessToken)
}

// The fence center and the pet's last fix are both expressed in GCJ-02.
export function getFenceStatus(fence, position) {
  if (!hasCoordinates(fence) || !hasCoordinates(position) || !isRadius(fence.radiusMeters)) {
    return { status: 'unknown', distance: null }
  }
  const centerLatitude = fence.latitude * radiansPerDegree
  const petLatitude = position.latitude * radiansPerDegree
  const latitudeDelta = (position.latitude - fence.latitude) * radiansPerDegree
  const longitudeDelta = (position.longitude - fence.longitude) * radiansPerDegree
  const chord = Math.sin(latitudeDelta / 2) ** 2 +
    Math.cos(centerLatitude) * Math.cos(petLatitude) * Math.sin(longitudeDelta / 2) ** 2
  const distance = 2 * earthRadiusMeters * Math.asin(Math.sqrt(Math.min(1, chord)))
  return { status: distance <= fence.radiusMeters ? 'inside' : 'outside', distance }
}

function fencePath(petId) {
  return `/v1/pets/${encodeURIComponent(petId)}/geofence`
}

function unwrapFence(response) {
  const fence = response?.fence
  if (fence === null) return null
  if (!hasCoordinates(fence) || !isRadius(fence.radiusMeters) ||
    typeof fence.notifyEnter !== 'boolean' || typeof fence.notifyExit !== 'boolean') {
    throw { code: 'API_ERROR' }
  }
  const address = typeof fence.address === 'string' ? fence.address.trim() : ''
  return { ...fence, address }
}

function hasCoordinates(point) {
  const { latitude, longitude } = point ?? {}
  return Number.isFinite(latitude) && latitude >= -90 && latitude <= 90 &&
    Number.isFinite(longitude) && longitude >= -180 && longitude <= 180
}

function isRadius(radius) {
  return Number.isFinite(radius) && radius > 0
}
