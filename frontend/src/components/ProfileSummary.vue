<script setup lang="ts">
import { ref, watch } from 'vue'
import { mediaUrl } from '../api'
import type { UserProfile } from '../types'

const props = defineProps<{ profile: UserProfile }>()
const avatarFailed = ref(false)
watch(() => props.profile.avatar_url, () => { avatarFailed.value = false })
</script>

<template>
  <div class="profile-summary">
    <span class="avatar profile-avatar" aria-hidden="true">
      <img v-if="profile.avatar_url && !avatarFailed" :src="mediaUrl(profile.avatar_url)" alt="" @error="avatarFailed = true">
      <template v-else>{{ profile.username.slice(0, 1) }}</template>
    </span>
    <div>
      <h2>{{ profile.username }}</h2>
      <p>{{ profile.bio || '暂无简介' }}</p>
    </div>
  </div>
</template>
