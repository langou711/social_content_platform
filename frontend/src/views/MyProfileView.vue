<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ApiError, request } from '../api'
import ProfileSummary from '../components/ProfileSummary.vue'
import { authenticated, changePassword, currentUserId, renameAccount } from '../session'
import type { UserProfile } from '../types'

const router = useRouter()
const profile = ref<UserProfile | null>(null)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const avatarInput = ref<HTMLInputElement | null>(null)
const avatar = ref<File | null>(null)
const bio = ref('')
const newUsername = ref('')
const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')

async function load(id = currentUserId.value) {
  error.value = ''
  profile.value = null
  if (id === null) {
    loading.value = false
    error.value = '请重新登录后查看资料。'
    return
  }
  loading.value = true
  try {
    const result = await request<UserProfile>('/user/getProfile', { id })
    if (currentUserId.value === id) {
      profile.value = result
      bio.value = result.bio
      newUsername.value = result.username
    }
  } catch (cause) {
    if (currentUserId.value === id) error.value = cause instanceof Error ? cause.message : '资料加载失败。'
  } finally {
    if (currentUserId.value === id) loading.value = false
  }
}

watch(currentUserId, id => { void load(id) }, { immediate: true })

function selectAvatar(event: Event) {
  avatar.value = (event.target as HTMLInputElement).files?.[0] ?? null
}

function requireSignIn(reason: string) {
  return router.replace({ path: '/auth', query: { next: '/me', reason } })
}

async function update(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await action()
  } catch (cause) {
    if (cause instanceof ApiError && cause.usernameUpdated) {
      await requireSignIn('username-updated')
    } else {
      error.value = cause instanceof Error ? cause.message : '保存失败，请重试。'
    }
  } finally {
    busy.value = false
  }
}

function uploadAvatar() {
  const current = profile.value
  const file = avatar.value
  if (!current || !file) return
  return update(async () => {
    const body = new FormData()
    body.append('file', file)
    const result = await authenticated<{ avatar_url: string }>('/user/uploadAvatar', body)
    if (profile.value?.id !== current.id) return
    profile.value.avatar_url = result.avatar_url
    avatar.value = null
    if (avatarInput.value) avatarInput.value.value = ''
    notice.value = '头像已更新。'
  })
}

function updateBio() {
  const current = profile.value
  const value = bio.value.trim()
  if (!current || !value) return
  return update(async () => {
    await authenticated('/user/updateProfile', { bio: value })
    if (profile.value?.id !== current.id) return
    profile.value.bio = value
    bio.value = value
    notice.value = '简介已更新。'
  })
}

function updateUsername() {
  const current = profile.value
  const value = newUsername.value.trim()
  if (!current || !value) return
  return update(async () => {
    await renameAccount(value)
    if (profile.value?.id !== current.id) return
    profile.value.username = value
    newUsername.value = value
    notice.value = '用户名已更新。'
  })
}

function updatePassword() {
  const username = profile.value?.username
  if (!username) return
  return update(async () => {
    if (newPassword.value !== confirmPassword.value) throw new Error('两次输入的新密码不一致。')
    await changePassword(username, oldPassword.value, newPassword.value, confirmPassword.value)
    oldPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    await requireSignIn('password-changed')
  })
}
</script>

<template>
  <section class="page-wrap profile-wrap">
    <div class="section-heading"><h1>我的</h1></div>
    <div v-if="loading" class="state-card compact" role="status">正在加载资料…</div>
    <div v-else-if="!profile" class="state-card compact">
      <p v-if="error" role="alert">{{ error }}</p>
      <button v-if="currentUserId !== null" class="button" @click="load()">重试</button>
      <router-link v-else class="button primary" :to="{ path: '/auth', query: { next: '/me' } }">去登录</router-link>
    </div>
    <template v-else>
      <div class="composer-card">
        <ProfileSummary :profile="profile" />
        <router-link class="profile-link" :to="{ name: 'people', params: { id: profile.id } }">查看公开资料</router-link>
      </div>
      <p v-if="error" class="form-error account-feedback" role="alert">{{ error }}</p>
      <p v-if="notice" class="form-success account-feedback" role="status">{{ notice }}</p>
      <div class="profile-forms">
        <form class="composer-card" @submit.prevent="uploadAvatar">
          <label class="field-label">
            头像
            <input ref="avatarInput" type="file" accept=".jpg,.jpeg,.png,.webp" :disabled="busy" @change="selectAvatar">
          </label>
          <button class="button" :disabled="busy || !avatar">更新头像</button>
        </form>
        <form class="composer-card" @submit.prevent="updateBio">
          <label class="field-label">
            简介
            <textarea v-model="bio" rows="2" :disabled="busy" required></textarea>
          </label>
          <button class="button" :disabled="busy || !bio.trim()">保存简介</button>
        </form>
        <form class="composer-card" @submit.prevent="updateUsername">
          <label class="field-label">
            用户名
            <input v-model.trim="newUsername" autocomplete="username" maxlength="30" :disabled="busy" required>
          </label>
          <button class="button" :disabled="busy || !newUsername">保存用户名</button>
        </form>
        <form class="composer-card" @submit.prevent="updatePassword">
          <label class="field-label">
            原密码
            <input v-model="oldPassword" type="password" autocomplete="current-password" :disabled="busy" required>
          </label>
          <label class="field-label">
            新密码
            <input v-model="newPassword" type="password" autocomplete="new-password" :disabled="busy" required>
          </label>
          <label class="field-label">
            确认新密码
            <input v-model="confirmPassword" type="password" autocomplete="new-password" :disabled="busy" required>
          </label>
          <button class="button" :disabled="busy">修改密码</button>
        </form>
      </div>
    </template>
  </section>
</template>
