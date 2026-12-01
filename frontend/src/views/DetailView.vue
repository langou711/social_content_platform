<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { authenticated, currentUserId, signedIn } from '../session'
import { request, mediaUrl } from '../api'
import { useUsernames } from '../usernames'
import type { CommentItem, NoteDetail } from '../types'
const route = useRoute()
const router = useRouter()
const detail = ref<NoteDetail | null>(null)
const comments = ref<CommentItem[]>([])
const liked = ref(false)
const text = ref('')
const error = ref('')
const busy = ref(false)
const imageIndex = ref(0)
const imageFailed = ref(false)
const noteId = computed(() => Number(route.params.id))
const { loadUsernames, usernameFor } = useUsernames()
let loadVersion = 0

async function loadComments(id: number, version = loadVersion) {
  const result = await request<CommentItem[]>('/comment/listAll', { note_id: id })
  if (version !== loadVersion || id !== noteId.value) return
  comments.value = result || []
  void loadUsernames(comments.value.map(comment => comment.author_id))
}

async function load() {
  const id = noteId.value
  const version = ++loadVersion
  detail.value = null
  comments.value = []
  liked.value = false
  text.value = ''
  error.value = ''
  imageIndex.value = 0
  imageFailed.value = false
  try {
    const result = await request<NoteDetail>('/note/getDetail', { id })
    if (version !== loadVersion) return
    detail.value = result
    await loadComments(id, version)
    if (version === loadVersion && signedIn.value) {
      try {
        const status = await authenticated<{ liked: boolean }>('/note/isLiked', { note_id: id })
        if (version === loadVersion) liked.value = status.liked
      } catch {
        // Public note details remain available if restoring the session fails.
      }
    }
  } catch (cause) {
    if (version === loadVersion) error.value = cause instanceof Error ? cause.message : '笔记加载失败'
  }
}

async function toggleLike() {
  if (busy.value) return
  if (!signedIn.value) return router.push('/auth')
  const version = loadVersion
  busy.value = true
  try {
    const path = liked.value ? '/note/unlike' : '/note/like'
    const result = await authenticated<{ liked: boolean }>(path, { note_id: noteId.value })
    if (version === loadVersion) liked.value = result.liked
  } catch (cause: any) {
    if (version === loadVersion) error.value = cause.message
  } finally {
    busy.value = false
  }
}

async function publishComment() {
  if (busy.value || !text.value.trim()) return
  if (!signedIn.value) return router.push({ path: '/auth', query: { next: route.fullPath } })
  const id = noteId.value
  const version = loadVersion
  busy.value = true
  error.value = ''
  try {
    await authenticated('/comment/publish', { note_id: id, content: text.value })
    if (version !== loadVersion) return
    text.value = ''
    await loadComments(id, version)
  } catch (cause: any) {
    if (version === loadVersion) error.value = cause.message
  } finally {
    busy.value = false
  }
}

async function deleteNote() {
  const note = detail.value
  if (busy.value || !note || currentUserId.value !== note.author.id || !window.confirm('确定删除这篇笔记吗？')) return
  busy.value = true
  error.value = ''
  try {
    await authenticated('/note/delete', { note_id: note.id })
    if (noteId.value === note.id) await router.replace('/')
  } catch (cause) {
    if (noteId.value === note.id) error.value = cause instanceof Error ? cause.message : '删除笔记失败。'
  } finally {
    busy.value = false
  }
}

async function deleteComment(comment: CommentItem) {
  if (busy.value || currentUserId.value !== comment.author_id || !window.confirm('确定删除这条评论吗？')) return
  const version = loadVersion
  busy.value = true
  error.value = ''
  try {
    await authenticated('/comment/delete', { comment_id: comment.id })
    if (version === loadVersion) comments.value = comments.value.filter(item => item.id !== comment.id)
  } catch (cause) {
    if (version === loadVersion) error.value = cause instanceof Error ? cause.message : '删除评论失败。'
  } finally {
    busy.value = false
  }
}

watch(noteId, load, { immediate: true })
</script>
<template>
<section class="detail-wrap">
  <router-link class="back-link" to="/">
    ← 返回发现
  </router-link>
  <div v-if="error && !detail" class="state-card">
    <h2>
      暂时无法打开这篇笔记
    </h2>
    <p>
      {{ error }}
    </p>
    <button class="button primary" @click="load">
      重试
    </button>
  </div>
  <template v-if="detail">
    <article class="detail-grid">
      <div class="gallery">
        <div class="hero-media">
          <img v-if="detail.images?.length && !imageFailed" :src="mediaUrl(detail.images[imageIndex].url)" :alt="detail.title" @error="imageFailed=true">
          <div v-if="!detail.images?.length || imageFailed" class="image-fallback large">
            图片暂不可用
          </div>
          <button v-if="detail.images?.length>1" class="gallery-arrow left" aria-label="上一张" @click="imageIndex=(imageIndex+detail.images.length-1)%detail.images.length;imageFailed=false">
            ‹
          </button>
          <button v-if="detail.images?.length>1" class="gallery-arrow right" aria-label="下一张" @click="imageIndex=(imageIndex+1)%detail.images.length;imageFailed=false">
            ›
          </button>
        </div>
        <div v-if="detail.images?.length>1" class="thumbs">
          <button v-for="(image,i) in detail.images" :key="image.id" :class="{selected:imageIndex===i}" :aria-label="`查看第${i+1}张图片`" @click="imageIndex=i;imageFailed=false">
            <img :src="mediaUrl(image.url)" alt="">
          </button>
        </div>
      </div>
      <div class="detail-content">
        <div class="author-line detail-author">
          <span class="avatar">
            {{ detail.author.username.slice(0,1) }}
          </span>
          <router-link class="profile-link" :to="{ name: 'people', params: { id: detail.author.id } }">
            <b>{{ detail.author.username }}</b>
          </router-link>
          <button v-if="currentUserId === detail.author.id" class="delete-action" type="button" :disabled="busy" @click="deleteNote">
            删除笔记
          </button>
        </div>
        <h1>
          {{ detail.title }}
        </h1>
        <p class="detail-description">
          {{ detail.description }}
        </p>
        <div v-if="detail.tags?.length" class="tag-row">
          <span v-for="tag in detail.tags" :key="tag">
            # {{ tag }}
          </span>
        </div>
        <time class="date-line">
          {{ new Date(detail.created_at).toLocaleString('zh-CN') }}
        </time>
        <hr>
        <div class="comment-heading">
          <h2>
            评论
          </h2>
          <span>
            {{ comments.length }}
          </span>
        </div>
        <div v-if="!comments.length" class="comments-empty">
          还没有评论，留下第一句话吧。
        </div>
        <div v-for="comment in comments" :key="comment.id" class="comment-item">
          <span class="avatar small">
            {{ comment.author_id }}
          </span>
          <div class="comment-copy">
            <router-link class="profile-link" :to="{ name: 'people', params: { id: comment.author_id } }">
              <b>{{ usernameFor(comment.author_id) }}</b>
            </router-link>
            <p>
              {{ comment.content }}
            </p>
            <time>
              {{ new Date(comment.created_at).toLocaleString('zh-CN') }}
            </time>
          </div>
          <button v-if="currentUserId === comment.author_id" class="delete-action" type="button" :disabled="busy" @click="deleteComment(comment)">
            删除评论
          </button>
        </div>
        <form class="comment-form" @submit.prevent="publishComment">
          <label for="comment-text" class="sr-only">
            写下评论
          </label>
          <textarea id="comment-text" v-model="text" placeholder="写下评论…" rows="3" maxlength="1000">
          </textarea>
          <p v-if="error" class="form-error" role="alert">
            {{ error }}
          </p>
          <div class="comment-actions">
            <button v-if="signedIn" class="like-button" type="button" :disabled="busy" :aria-pressed="liked" @click="toggleLike">
              {{ liked ? '♥ 已喜欢' : '♡ 喜欢' }}
            </button>
            <router-link v-else class="like-button" to="/auth">
              ♡ 登录后喜欢
            </router-link>
            <button class="button primary" :disabled="busy || !text.trim()">
              发布评论
            </button>
          </div>
        </form>
      </div>
    </article>
</template></section></template>
