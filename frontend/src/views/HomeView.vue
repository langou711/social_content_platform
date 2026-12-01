<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { request, mediaUrl } from '../api'
import type { FeedNote, FeedResponse } from '../types'
const notes = ref<FeedNote[]>([])
const latest = ref(0)
const hasMore = ref(true)
const loading = ref(false)
const error = ref('')
const failedCovers = ref(new Set<number>())

async function load(reset = false) {
  if (loading.value || (!hasMore.value && !reset)) return
  loading.value = true
  error.value = ''
  if (reset) {
    latest.value = 0
    notes.value = []
    hasMore.value = true
    failedCovers.value.clear()
  }
  try {
    const page = await request<FeedResponse>('/note/listLatest', {
      limit: 20,
      latest_time: latest.value,
    })
    notes.value.push(...(page.note_list || []))
    latest.value = page.next_time
    hasMore.value = page.has_more && page.note_list?.length > 0
  } catch (cause: any) {
    error.value = cause.message || '暂时无法加载内容'
  } finally {
    loading.value = false
  }
}
onMounted(() => load())
</script>
<template>
<section class="page-wrap">
  <div class="section-heading">
    <div>
      <h1>
        发现笔记
      </h1>
    </div>
  </div>
  <div v-if="error && !notes.length" class="state-card">
    <span class="state-icon">
      ↗
    </span>
    <h2>
      加载笔记失败
    </h2>
    <p>
      {{ error }}
    </p>
    <button class="button primary" @click="load(true)">
      重新加载
    </button>
  </div>
  <div v-else-if="!loading && !notes.length" class="state-card">
    <span class="state-icon">
      ✳
    </span>
    <h2>
      暂无公开笔记
    </h2>
    <router-link class="button primary" to="/compose">发布笔记</router-link>
  </div>
  <div v-else class="note-grid">
    <router-link v-for="(note, index) in notes" :key="note.id" class="note-card" :to="`/notes/${note.id}`">
      <div class="card-image" :class="`tone-${index % 5}`">
        <img
          v-if="note.cover_url && !failedCovers.has(note.id)"
          :src="mediaUrl(note.cover_url)"
          :alt="note.title"
          loading="lazy"
          @error="failedCovers.add(note.id)"
        >
        <span v-else class="image-fallback">
          暂无图片
        </span>
      </div>
      <div class="card-copy">
        <h2>
          {{ note.title || '未命名笔记' }}
        </h2>
        <div class="author-line">
          <span class="avatar">
            {{ note.author?.username?.slice(0,1) || 'B' }}
          </span>
          <span>
            {{ note.author?.username || '社区成员' }}
          </span>
          <time>
            {{ new Date(note.created_at).toLocaleDateString('zh-CN') }}
          </time>
        </div>
      </div>
    </router-link>
  </div>
  <div v-if="error && notes.length" class="inline-error">
    {{ error }}
    <button @click="load()">
      重试
    </button>
  </div>
  <div v-if="loading" class="loading-line" role="status">
    <i>
    </i>
    正在加载笔记…
  </div>
  <div v-if="!hasMore && notes.length" class="end-line">
    已显示全部笔记
  </div>
  <button v-if="hasMore && !loading && notes.length" class="button more-button" @click="load()">
    加载更多
  </button>
</section>
</template>
