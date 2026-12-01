import { computed, shallowRef } from 'vue'
import { ApiError, request } from './api'

interface Session {
  accessToken: string
  refreshToken: string
}

const accessToken = sessionStorage.getItem('redb.access')
const refreshToken = sessionStorage.getItem('redb.refresh')
const session = shallowRef<Session | null>(
  accessToken && refreshToken ? { accessToken, refreshToken } : null,
)
let refreshing: { previous: Session; result: Promise<Session | null> } | undefined

export const signedIn = computed(() => session.value !== null)
export const currentUserId = computed<number | null>(() => {
  const payload = session.value?.accessToken.split('.')[1]
  if (!payload) return null
  // JWT 中的 ID 只决定界面归属，受保护请求仍交给后端鉴权。
  try {
    const base64 = payload.replace(/-/g, '+').replace(/_/g, '/')
    const bytes = Uint8Array.from(atob(base64), char => char.charCodeAt(0))
    const id: unknown = JSON.parse(new TextDecoder().decode(bytes)).user_id
    return typeof id === 'number' && Number.isSafeInteger(id) && id > 0 ? id : null
  } catch {
    return null
  }
})

function save(value: Session | null) {
  session.value = value
  if (value) {
    sessionStorage.setItem('redb.access', value.accessToken)
    sessionStorage.setItem('redb.refresh', value.refreshToken)
  } else {
    sessionStorage.removeItem('redb.access')
    sessionStorage.removeItem('redb.refresh')
  }
}

export async function login(username: string, password: string) {
  const result = await request<{ access_token: string; refresh_token: string }>(
    '/user/login',
    { username, password },
  )
  save({ accessToken: result.access_token, refreshToken: result.refresh_token })
}

export async function register(username: string, password: string) {
  await request('/user/register', { username, password })
}

async function refresh(expired: Session): Promise<Session | null> {
  const current = session.value
  if (!current || current.refreshToken !== expired.refreshToken) return null
  if (current !== expired) return current
  if (refreshing?.previous === expired) return refreshing.result

  const result = (async () => {
    try {
      const tokens = await request<{ access_token: string }>(
        '/user/refresh',
        { refresh_token: expired.refreshToken },
      )
      if (session.value !== expired) return null
      const renewed = { ...expired, accessToken: tokens.access_token }
      save(renewed)
      return renewed
    } catch (error) {
      if (!(error instanceof ApiError) || error.status !== 401) throw error
      if (session.value === expired) save(null)
      return null
    }
  })()

  refreshing = { previous: expired, result }
  try {
    return await result
  } finally {
    if (refreshing?.result === result) refreshing = undefined
  }
}

export async function authenticated<T>(path: string, body?: unknown): Promise<T> {
  const current = session.value
  if (!current) throw new ApiError(401, '请先登录')
  try {
    return await request<T>(path, body, current.accessToken)
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 401 || error.usernameUpdated) throw error
    const renewed = await refresh(current)
    if (!renewed || session.value !== renewed) throw error
    return request<T>(path, body, renewed.accessToken)
  }
}

export async function renameAccount(newUsername: string) {
  const current = session.value
  if (!current) throw new ApiError(401, '请先登录')
  try {
    const result = await authenticated<{ access_token: string }>('/user/rename', { new_username: newUsername })
    if (session.value?.refreshToken !== current.refreshToken) throw new ApiError(401, '会话已变更，请重新登录')
    save({ ...current, accessToken: result.access_token })
  } catch (error) {
    if (error instanceof ApiError && error.usernameUpdated && session.value?.refreshToken === current.refreshToken) {
      save(null)
    }
    throw error
  }
}

export async function changePassword(username: string, oldPassword: string, newPassword: string, confirmPassword: string) {
  const current = session.value
  await request('/user/changePassword', {
    username,
    old_password: oldPassword,
    new_password: newPassword,
    confirm_new_password: confirmPassword,
  })
  if (session.value === current || session.value?.refreshToken === current?.refreshToken) save(null)
}

export async function logout() {
  const current = session.value
  if (!current) return
  try {
    await authenticated('/user/logout')
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 401) throw error
  }
  if (session.value?.refreshToken === current.refreshToken) save(null)
}
