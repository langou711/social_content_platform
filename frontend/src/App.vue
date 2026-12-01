<script setup lang="ts">
import { useRouter } from 'vue-router'
import { signedIn, logout } from './session'
import { ref } from 'vue'

const router = useRouter()
const busy = ref(false)
const error = ref('')

async function signOut() {
  error.value = ''
  busy.value = true
  try {
    await logout()
    await router.push('/')
  } catch {
    error.value = '退出失败，请重试。'
  } finally {
    busy.value = false
  }
}
</script>
<template>
<header class="topbar">
  <router-link class="brand" to="/">图文系统</router-link>
  <nav aria-label="主导航">
    <router-link to="/">
      发现
    </router-link>
    <router-link to="/people">找人</router-link>
    <router-link v-if="signedIn" to="/notifications">
      通知
    </router-link>
    <router-link v-if="signedIn" class="nav-create" to="/compose">
      ＋ 发笔记
    </router-link>
    <router-link v-if="signedIn" to="/me">我的</router-link>
    <router-link v-if="!signedIn" class="nav-login" to="/auth">
      登录 / 注册
    </router-link>
    <button v-else class="nav-account" :disabled="busy" @click="signOut">
      退出账号
    </button>
  </nav>
</header>
<main>
  <p v-if="error" class="app-error form-error" role="alert">{{ error }}</p>
  <router-view />
</main>
</template>
