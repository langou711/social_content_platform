<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'
import { authenticated } from '../session'

const router = useRouter()
const title = ref('')
const description = ref('')
const files = ref<File[]>([])
const previews = ref<string[]>([])
const busy = ref(false)
const error = ref('')
const input = ref<HTMLInputElement>()
const remaining = computed(() => 9 - files.value.length)
const descriptionLength = computed(() => Array.from(description.value).length)
const titleBytes = computed(() => new TextEncoder().encode(title.value.trim()).length)

function releasePreviews() {
  previews.value.forEach(URL.revokeObjectURL)
  previews.value = []
}

function selectFiles(event: Event) {
  const selected = Array.from((event.target as HTMLInputElement).files || [])
  files.value = [...files.value, ...selected].slice(0, 9)
  releasePreviews()
  previews.value = files.value.map(URL.createObjectURL)
  ;(event.target as HTMLInputElement).value = ''
}

function removeImage(index: number) {
  files.value.splice(index, 1)
  URL.revokeObjectURL(previews.value[index])
  previews.value.splice(index, 1)
}

onBeforeUnmount(releasePreviews)

async function publish() {
  error.value = ''
  if (titleBytes.value === 0 || titleBytes.value > 60) {
    error.value = '标题不能为空，且不能超过 60 个 UTF-8 字节。'
    return
  }
  if (descriptionLength.value > 1000) {
    error.value = '正文不能超过 1000 个字符。'
    return
  }
  if (!files.value.length) {
    error.value = '请至少选择一张图片。'
    return
  }

  const selectedFiles = [...files.value]
  const noteTitle = title.value.trim()
  const noteDescription = description.value
  busy.value = true
  try {
    const imageIds: number[] = []
    for (const file of selectedFiles) {
      const form = new FormData()
      form.append('file', file)
      const uploaded = await authenticated<{ id: number }>('/image/upload', form)
      imageIds.push(uploaded.id)
    }
    const result = await authenticated<{ id: number }>('/note/publish', {
      title: noteTitle,
      description: noteDescription,
      image_ids: imageIds,
    })
    await router.push(`/notes/${result.id}`)
  } catch (cause: any) {
    error.value = cause.message || '发布失败'
  } finally {
    busy.value = false
  }
}
</script>

<template>
<section class="composer-wrap">
  <router-link class="back-link" to="/">
    ← 返回发现
  </router-link>
  <div class="composer-heading">
    <h1>
      把这一刻，写下来。
    </h1>
    <p class="subheading">
      记录一段经历，分享给社区。
    </p>
  </div>
  <form class="composer-card" @submit.prevent="publish">
    <label class="field-label">
      标题
      <input v-model="title" maxlength="60" required placeholder="给这篇笔记一个标题">
    </label>
    <label class="field-label">
      正文
      <span>
        {{ descriptionLength }} / 1000
      </span>
      <textarea v-model="description" rows="7" placeholder="写下你想记录的内容…">
      </textarea>
    </label>
    <div class="field-label">
      图片
      <span>
        首张图片作为封面 · 最多 9 张
      </span>
    </div>
    <div v-if="previews.length" class="upload-grid">
      <div v-for="(src, index) in previews" :key="src" class="preview-tile">
        <img :src="src" :alt="`待上传图片 ${index + 1}`">
        <span v-if="index === 0" class="cover-badge">
          封面
        </span>
        <button type="button" :aria-label="`移除第${index + 1}张图片`" @click="removeImage(index)">
          ×
        </button>
      </div>
      <button v-if="remaining" type="button" class="add-image" @click="input?.click()">
        ＋
        <span>
          再选照片
        </span>
      </button>
    </div>
    <label v-else class="upload-drop">
      <input ref="input" type="file" accept="image/jpeg,image/png,image/webp" multiple @change="selectFiles">
      <span class="upload-plus">
        ＋
      </span>
      <b>
        选择照片
      </b>
      <small>
        JPG、PNG 或 WebP
      </small>
    </label>
    <input v-if="previews.length" ref="input" class="hidden-input" type="file" accept="image/jpeg,image/png,image/webp" multiple @change="selectFiles">
    <p v-if="error" class="form-error">
      {{ error }}
    </p>
    <div class="publish-row">
      <span>
        发布后，笔记将出现在发现页。
      </span>
      <button class="button primary" :disabled="busy || !files.length">
        {{ busy ? '正在上传与发布…' : '发布笔记' }}
      </button>
    </div>
  </form>
</section>
</template>
