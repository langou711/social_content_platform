const base = '/api'

export class ApiError extends Error {
  constructor(public status: number, message: string, public usernameUpdated = false) {
    super(message)
  }
}

export async function request<T>(path: string, body?: unknown, token?: string): Promise<T> {
  const headers: Record<string, string> = {}
  if (body !== undefined && !(body instanceof FormData)) headers['Content-Type'] = 'application/json'
  if (token) headers.Authorization = `Bearer ${token}`
  const response = await fetch(base + path, {
    method: 'POST',
    headers,
    body: body === undefined ? undefined : body instanceof FormData ? body : JSON.stringify(body),
  })
  let data: unknown
  try {
    data = await response.json()
  } catch {
    // HTTP status remains actionable even if body is empty.
  }
  if (!response.ok) {
    const errorBody = data && typeof data === 'object'
      ? data as { err?: unknown; username_updated?: unknown }
      : undefined
    throw new ApiError(
      response.status,
      typeof errorBody?.err === 'string' ? errorBody.err : `请求失败（${response.status}）`,
      errorBody?.username_updated === true,
    )
  }
  return data as T
}

export function mediaUrl(path: string) {
  if (path.startsWith('http')) return path
  if (path.startsWith('/static/')) return path
  return `/static/${path.replace(/^\//, '')}`
}
