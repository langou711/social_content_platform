import { ref } from 'vue'
import { request } from './api'

export function useUsernames() {
  const usernames = ref(new Map<number, string>())
  const pending = new Set<number>()

  async function loadUsernames(ids: number[]) {
    await Promise.all([...new Set(ids)].map(async id => {
      if (usernames.value.has(id) || pending.has(id)) return
      pending.add(id)
      try {
        const result = await request<{ username: string }>('/user/findByID', { id })
        usernames.value.set(id, result.username)
      } catch {
        // 单个资料查询失败时，列表仍可以用 ID 标识用户。
      } finally {
        pending.delete(id)
      }
    }))
  }

  function usernameFor(id: number) {
    return usernames.value.get(id) || `用户 ${id}`
  }

  return { loadUsernames, usernameFor }
}
