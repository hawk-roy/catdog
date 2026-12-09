import { request } from './request.js'

const shareTokenPattern = /^[A-Za-z0-9_-]{43}$/

export async function createLocationShare(petId, accessToken) {
  const link = await request('POST', `/v1/pets/${encodeURIComponent(petId)}/location-share`, {}, accessToken)
  const expiresAt = Date.parse(link?.expiresAt)
  if (!isShareToken(link?.token) || !Number.isFinite(expiresAt) || expiresAt <= Date.now()) {
    throw { code: 'API_ERROR' }
  }
  return { token: link.token, expiresAt }
}

export function fetchSharedLocation(token) {
  if (!isShareToken(token)) return Promise.reject({ code: 'SHARE_NOT_FOUND' })
  return request('GET', `/v1/pets/location-shares/${token}/position`)
}

function isShareToken(token) {
  return typeof token === 'string' && shareTokenPattern.test(token)
}
