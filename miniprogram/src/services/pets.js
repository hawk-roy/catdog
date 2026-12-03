import { apiUrl, request } from './request.js'

export const defaultPetAvatar = '/static/pets/cat.png'
const builtInAvatarPaths = [defaultPetAvatar, '/static/pets/dog.png']

export function avatarSource(url) {
  if (url && (builtInAvatarPaths.includes(url) || url.startsWith('https://'))) {
    return url
  }
  return ''
}

export async function listPets(accessToken) {
  const result = await request('GET', '/v1/pets', undefined, accessToken)
  return result.pets
}

export async function findPet(petId, accessToken) {
  const pets = await listPets(accessToken)
  return pets.find((pet) => pet.petId === petId) || null
}

export function scanDeviceCode() {
  return new Promise((resolve) => {
    uni.scanCode({
      scanType: ['qrCode', 'barCode'],
      success({ result }) {
        const code = typeof result === 'string' ? result.trim() : ''
        resolve(/^[!-~]{1,256}$/.test(code) ? code : '')
      },
      fail: () => resolve(''),
    })
  })
}

export function checkDevice(deviceCode, accessToken) {
  return request('POST', '/v1/devices/claim-check', { deviceCode }, accessToken)
}

export async function bindPetDevice(petId, deviceCode, accessToken) {
  const binding = await request('PUT', `/v1/pets/${encodeURIComponent(petId)}/binding`, { deviceCode }, accessToken)
  if (![binding?.bindingId, binding?.deviceId, binding?.deviceSerial].every((value) => typeof value === 'string' && value !== '')) {
    throw { code: 'API_ERROR' }
  }
  return binding
}

export function unbindPetDevice(petId, accessToken) {
  return request('DELETE', `/v1/pets/${encodeURIComponent(petId)}/binding`, undefined, accessToken)
}

export function removePetFromHome(petId, accessToken) {
  return request('PUT', `/v1/pets/${encodeURIComponent(petId)}/home-visibility`, { visibleOnHome: false }, accessToken)
}

export function createPet(fields, accessToken, requestKey, avatarPath) {
  const headers = { 'Idempotency-Key': requestKey }
  if (!avatarPath) {
    return request('POST', '/v1/pets', fields, accessToken, headers)
  }

  return new Promise((resolve, reject) => {
    uni.uploadFile({
      url: apiUrl('/v1/pets'),
      filePath: avatarPath,
      name: 'avatar',
      formData: { pet: JSON.stringify(fields) },
      header: { ...headers, Authorization: `Bearer ${accessToken}` },
      timeout: 20000,
      success({ statusCode, data }) {
        let body = data
        if (typeof data === 'string') {
          try {
            body = JSON.parse(data)
          } catch {
            body = null
          }
        }
        if (statusCode === 201 && body?.petId) {
          resolve(body)
          return
        }
        const fallbackCode = { 401: 'UNAUTHENTICATED', 413: 'AVATAR_TOO_LARGE' }[statusCode] || 'API_ERROR'
        reject(body?.error || { code: fallbackCode })
      },
      fail: () => reject({ code: 'NETWORK_ERROR' }),
    })
  })
}

export function downloadPetAvatar(petId, accessToken) {
  return new Promise((resolve, reject) => {
    uni.downloadFile({
      url: apiUrl(`/v1/pets/${encodeURIComponent(petId)}/avatar`),
      header: { Authorization: `Bearer ${accessToken}` },
      timeout: 10000,
      success({ statusCode, tempFilePath }) {
        if (statusCode === 200 && tempFilePath) {
          resolve(tempFilePath)
        } else {
          reject({ code: statusCode === 401 ? 'UNAUTHENTICATED' : 'API_ERROR' })
        }
      },
      fail: () => reject({ code: 'NETWORK_ERROR' }),
    })
  })
}
