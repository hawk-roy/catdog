import { logout } from './auth.js'

let currentSession = null

export function setSession(session) {
  currentSession = session
}

export function clearSession() {
  currentSession = null
}

export function getSession() {
  if (currentSession && currentSession.expiresAt <= Date.now()) {
    clearSession()
  }
  return currentSession
}

export function goToLogin() {
  clearSession()
  uni.reLaunch({ url: '/pages/login/index?manual=1' })
}

export function requireSession() {
  const session = getSession()
  if (!session) {
    goToLogin()
  }
  return session
}

export async function endSession() {
  const session = getSession()
  if (!session) {
    return
  }

  try {
    await logout(session.accessToken)
  } catch (failure) {
    if (failure.code !== 'UNAUTHENTICATED') {
      throw failure
    }
  }

  if (currentSession === session) {
    clearSession()
  }
}
