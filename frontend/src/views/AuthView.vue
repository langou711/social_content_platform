<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ApiError } from '../api'
import { login, register } from '../session'
const route = useRoute()
const router = useRouter()
const mode = ref<'login' | 'register'>('login')
const username = ref('')
const password = ref('')
const busy = ref(false)
const error = ref('')
const notice = ref('')
const sessionNotice = computed(() => {
  if (mode.value !== 'login') return ''
  if (route.query.reason === 'username-updated') return '用户名已修改，请使用新用户名重新登录。'
  if (route.query.reason === 'password-changed') return '密码已修改，请使用新密码重新登录。'
  return ''
})

async function submit() {
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    if (mode.value === 'register') {
      await register(username.value, password.value)
      notice.value = '账号创建成功，请登录'
      mode.value = 'login'
    } else {
      await login(username.value, password.value)
      await router.push(typeof route.query.next === 'string' ? route.query.next : '/')
    }
  } catch (cause: any) {
    error.value = cause instanceof ApiError && cause.status === 429
      ? '尝试次数较多，请稍等片刻再登录'
      : cause instanceof ApiError && cause.status === 401
        ? '账号或密码不正确'
        : cause.message
  } finally {
    busy.value = false
  }
}
</script>
<template>
<section class="auth-shell">
  <div class="auth-art">
    <h1>
      日常值得
      <br>
      被认真收藏。
    </h1>
  </div>
  <form class="auth-panel" @submit.prevent="submit">
    <h2>
      {{ mode==='login'?'欢迎回来':'创建你的账号' }}
    </h2>
    <p class="subheading">
      {{ mode==='login'?'登录后继续浏览与分享。':'加入社区，保存灵感。' }}
    </p>
    <label>
      用户名
      <input v-model.trim="username" autocomplete="username" required maxlength="30" placeholder="输入用户名">
    </label>
    <label>
      密码
      <input v-model="password" :autocomplete="mode==='login'?'current-password':'new-password'" type="password" required placeholder="输入密码">
    </label>
    <p v-if="error" class="form-error">
      {{ error }}
    </p>
    <p v-if="notice || sessionNotice" class="form-success" role="status">
      {{ notice || sessionNotice }}
    </p>
    <button class="button primary auth-submit" :disabled="busy">
      {{ busy?'请稍候…':mode==='login'?'登录':'注册' }}
    </button>
    <p class="auth-switch">
      {{ mode==='login'?'还没有账号？':'已经有账号？' }}
      <button type="button" @click="mode=mode==='login'?'register':'login';error='';notice=''">
        {{ mode==='login'?'立即注册':'去登录' }}
      </button>
    </p>
    <router-link class="back-home" to="/">
      ← 回到发现
    </router-link>
  </form>
</section>
</template>
