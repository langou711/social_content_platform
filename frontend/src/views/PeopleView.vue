<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ApiError, request } from '../api'
import ProfileSummary from '../components/ProfileSummary.vue'
import type { UserProfile } from '../types'

const route = useRoute()
const router = useRouter()
const username = ref('')
const profile = ref<UserProfile | null>(null)
const loading = ref(false)
const searching = ref(false)
const profileError = ref('')
const searchError = ref('')

watch(() => route.params.id, async (param, _, onCleanup) => {
  let active = true
  onCleanup(() => { active = false })
  profile.value = null
  profileError.value = ''
  loading.value = false
  if (!param) return
  const id = Number(param)
  if (!Number.isSafeInteger(id) || id <= 0) {
    profileError.value = '无效的用户 ID。'
    return
  }
  loading.value = true
  try {
    const result = await request<UserProfile>('/user/getProfile', { id })
    if (active) profile.value = result
  } catch (error) {
    if (active) {
      profileError.value = error instanceof ApiError && error.status === 404
        ? '找不到该用户。'
        : error instanceof Error ? error.message : '资料加载失败。'
    }
  } finally {
    if (active) loading.value = false
  }
}, { immediate: true })

async function search() {
  if (searching.value || !username.value) return
  const origin = route.fullPath
  searching.value = true
  searchError.value = ''
  try {
    const { id } = await request<{ id: number }>('/user/findByUsername', { username: username.value })
    if (route.fullPath === origin) await router.push({ name: 'people', params: { id } })
  } catch (error) {
    searchError.value = error instanceof ApiError && error.status === 404
      ? '找不到该用户名。'
      : error instanceof Error ? error.message : '查找失败。'
  } finally {
    searching.value = false
  }
}
</script>

<template>
  <section class="page-wrap profile-wrap">
    <div class="section-heading"><h1>{{ route.params.id ? '用户资料' : '找人' }}</h1></div>
    <form class="composer-card" role="search" @submit.prevent="search">
      <label class="field-label" for="people-username">按用户名查找</label>
      <div class="profile-search-row">
        <input id="people-username" v-model.trim="username" maxlength="30" autocomplete="off" required>
        <button class="button primary" :disabled="searching || !username">{{ searching ? '查找中…' : '查找' }}</button>
      </div>
      <p v-if="searchError" class="form-error" role="alert">{{ searchError }}</p>
    </form>
    <div v-if="loading" class="composer-card" role="status">正在加载资料…</div>
    <div v-else-if="profileError" class="composer-card form-error" role="alert">{{ profileError }}</div>
    <div v-else-if="profile" class="composer-card">
      <ProfileSummary :profile="profile" />
    </div>
  </section>
</template>
