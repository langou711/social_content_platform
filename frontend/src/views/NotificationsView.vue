<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { authenticated } from '../session'
import { useUsernames } from '../usernames'
import type { Notice } from '../types'
const items = ref<Notice[]>([])
const error = ref('')
const loading = ref(true)
const { loadUsernames, usernameFor } = useUsernames()

async function load() {
  loading.value = true
  error.value = ''
  try {
    const result = await authenticated<{ notifications: Notice[] }>('/notification/list')
    items.value = result.notifications || []
    void loadUsernames(items.value.map(item => item.sender_id))
  } catch (cause: any) {
    error.value = cause.message || '通知加载失败'
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
<template>
<section class="page-wrap notifications-wrap">
  <div class="section-heading">
    <div>
      <h1>
        通知
      </h1>
      <p class="subheading">
        笔记收到的新互动。
      </p>
    </div>
    <button class="button refresh-button" :disabled="loading" @click="load">
      重新加载
    </button>
  </div>
  <div v-if="loading" class="state-card compact">
    正在加载通知…
  </div>
  <div v-else-if="error" class="state-card compact">
    <p>
      {{ error }}
    </p>
    <button class="button primary" @click="load">
      再试一次
    </button>
  </div>
  <div v-else-if="!items.length" class="state-card compact">
    <h2>
      暂时还没有新动态
    </h2>
    <p>
      收到互动后，会出现在这里。
    </p>
  </div>
  <div v-else class="notice-list">
    <article v-for="item in items" :key="`${item.type}-${item.id}`" class="notice-item">
      <span class="notice-symbol" :class="item.type">
        {{ item.type==='like'?'♥':'“' }}
      </span>
      <span class="notice-copy">
        <router-link class="profile-link" :to="{ name: 'people', params: { id: item.sender_id } }">
          <b>{{ usernameFor(item.sender_id) }}</b>
        </router-link>
        {{ item.type==='like'?' 喜欢了你的笔记':' 评论了你的笔记' }}
        <time>
          {{ new Date(item.created_at).toLocaleString('zh-CN') }}
        </time>
      </span>
      <router-link class="notice-open" :to="`/notes/${item.note_id}`" aria-label="查看相关笔记">→ 查看笔记</router-link>
    </article>
  </div>
</section>
</template>
