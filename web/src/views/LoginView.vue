<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAppStore } from '../stores/app'

const store = useAppStore()
const router = useRouter()
const code = ref('')
const confirm = ref('')
const busy = ref(false)

async function submit() {
  if (!code.value || (isSetup && code.value !== confirm.value)) {
    store.toast(isSetup ? '两次输入不一致' : '请输入访问码', 'error')
    return
  }
  busy.value = true
  try {
    if (isSetup) await store.setup(code.value, confirm.value)
    else await store.login(code.value)
    router.push('/')
  } catch (e) {
    store.toast((e as Error).message, 'error')
  } finally {
    busy.value = false
  }
}

const isSetup = !store.status.setup
</script>

<template>
  <div class="auth-page">
    <div class="auth-card">
      <div class="brand-mark">斥</div>
      <div class="auth-heading">{{ isSetup ? '设置访问码' : '欢迎回来' }}</div>
      <form @submit.prevent="submit">
        <div class="field">
          <label>{{ isSetup ? '访问码' : '访问码' }}</label>
          <input v-model="code" class="input" type="password" :placeholder="isSetup ? '至少 4 位' : '输入访问码'" autocomplete="current-password" autofocus />
        </div>
        <div class="field" v-if="isSetup">
          <label>再次输入</label>
          <input v-model="confirm" class="input" type="password" placeholder="确认访问码" autocomplete="new-password" />
        </div>
        <button class="btn btn-primary auth-submit" :disabled="busy" type="submit">
          <span v-if="busy" class="spin"></span>{{ isSetup ? '完成设置' : '进入导航' }}
        </button>
      </form>
    </div>
  </div>
</template>

<style scoped>
.auth-page { min-height: 100vh; display: grid; place-items: center; padding: 20px; background: radial-gradient(circle at 50% 0%, var(--accent-soft), transparent 55%), var(--bg); }
.auth-card { width: min(390px, 100%); padding: 38px 34px 32px; background: var(--panel); border: 1px solid var(--line); border-radius: 20px; box-shadow: var(--shadow-md); text-align: center; animation: pop .28s var(--ease); }
.auth-card .brand-mark { width: 44px; height: 44px; margin: 0 auto 22px; font-size: 19px; border-radius: 13px; }
.auth-heading { font-size: 19px; font-weight: 680; margin-bottom: 26px; }
.auth-card .field { text-align: left; }
.auth-submit { width: 100%; height: 42px; margin-top: 6px; }
</style>
