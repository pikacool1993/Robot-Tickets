<script setup lang="ts">
import { ref } from 'vue'

defineProps<{ busy: boolean; error: string }>()
defineEmits<{ submit: [] }>()
const email = defineModel<string>('email', { required: true })
const password = defineModel<string>('password', { required: true })
const revealed = ref(false)
</script>

<template>
  <main class="entrance">
    <section class="pass" aria-labelledby="login-heading">
      <div class="cover">
        <div class="identity">
          <img src="/star.svg" alt="" width="36" height="36">
          SuperStar
        </div>
        <svg class="art" aria-hidden="true" viewBox="0 0 560 360" preserveAspectRatio="none">
          <defs><linearGradient id="ribbon">
            <stop stop-color="#5d88ff"/><stop offset=".34" stop-color="#b1eeff"/>
            <stop offset=".68" stop-color="#848cff"/><stop offset="1" stop-color="#ecd4ff"/>
          </linearGradient></defs>
          <g fill="none" stroke="url(#ribbon)" stroke-width="1.4">
            <path v-for="n in 39" :key="n" :opacity=".22 + n / 80"
              :d="'M-10 ' + (110 + n * 3.3) + ' C160 ' + (360 - n * 5.6) + ' 285 ' + (420 - n * 11) + ' 570 ' + (38 + n * 4.3)" />
          </g>
        </svg>
        <div class="stub" aria-hidden="true">BACKSTAGE<i></i>ACCESS</div>
      </div>
      <form @submit.prevent="$emit('submit')" :aria-busy="busy">
        <h1 id="login-heading">欢迎回来</h1>
        <p class="intro">登录你的 SuperStar 账号</p>
        <label for="login-email">邮箱</label>
        <div class="field">
          <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="2.5" y="4.5" width="19" height="15" rx="3"/><path d="m3 6 9 7 9-7"/></svg>
          <input id="login-email" v-model="email" type="email" autocomplete="username" required
            autocapitalize="none" spellcheck="false" placeholder="请输入邮箱地址" enterkeyhint="next">
        </div>
        <label for="login-password">密码</label>
        <div class="field">
          <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="10" width="16" height="11" rx="3"/><path d="M7 10V7a5 5 0 0 1 10 0v3m-5 5v2"/></svg>
          <input id="login-password" v-model="password" :type="revealed ? 'text' : 'password'"
            autocomplete="current-password" required placeholder="请输入密码" enterkeyhint="go">
          <button type="button" class="eye" :aria-label="revealed ? '隐藏密码' : '显示密码'" @click="revealed = !revealed">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M2 12Q6 5 12 5t10 7q-4 7-10 7T2 12Z"/><circle cx="12" cy="12" r="3"/>
              <path v-if="revealed" d="M3 3l18 18"/>
            </svg>
          </button>
        </div>
        <p v-if="error" class="failure" role="alert">{{ error }}</p>
        <button class="enter" type="submit" :disabled="busy">
          {{ busy ? '登录中…' : '登录' }}
          <svg v-if="!busy" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12h16m-6-6 6 6-6 6"/></svg>
        </button>
      </form>
    </section>
  </main>
</template>

<style scoped>
.entrance {
  display: grid; place-items: center; min-height: 100vh; min-height: 100dvh;
  padding: calc(24px + var(--safe-top)) calc(18px + var(--safe-right)) calc(24px + var(--safe-bottom)) calc(18px + var(--safe-left));
  background: #eef2fa; color: #152343;
}
.pass {
  width: min(100%, 940px); min-width: 0; display: grid; grid-template-columns: 46% 54%;
  background: white; border-radius: 26px; overflow: hidden; box-shadow: 0 24px 65px #182f651a, 0 3px 12px #16265308;
}
.cover {
  position: relative; isolation: isolate; overflow: hidden; display: flex; flex-direction: column;
  justify-content: space-between; padding: 42px 38px; color: white;
  background: radial-gradient(ellipse at 86% 55%, #4635a9, transparent 52%),
    radial-gradient(ellipse at 12% 62%, #1853ca, transparent 52%), linear-gradient(145deg,#091634,#172966 65%,#0c1739);
}
.art { position: absolute; top: 6%; left: -9%; width: 118%; height: 92%; z-index: -1; }
.identity, .stub, .field, .enter { display: flex; align-items: center; }
.identity { gap: 12px; font-size: 23px; letter-spacing: .07em; font-weight: 650; }
svg:not(.art) { fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; width: 20px; height: 20px; flex: none; }
.stub { gap: 16px; font: 600 10px/1.4 system-ui; letter-spacing: .22em; color: #c5d7ff; }
.stub i { flex: 1; border-top: 1px dashed #bcd3ff70; }
form { min-width: 0; padding: 76px clamp(36px, 6vw, 76px); }
h1 { font-size: 30px; letter-spacing: .02em; }
.intro { margin: 9px 0 32px; color: #63718a; }
label { font-size: 13px; font-weight: 600; margin: 20px 0 8px; }
.field { gap: 11px; padding-left: 15px; border-radius: 12px; border: 1px solid #dce3ef; background: #f8faff; color: #667793; }
.field:focus-within { border-color: #3765e8; box-shadow: 0 0 0 3px #3765e81a; background: white; color: #2454cf; }
input { flex: 1; height: 48px; font-size: 16px; background: transparent; border: 0; padding: 0 10px 0 0; outline: none; color: #152343; }
input::placeholder { color: #77859d; font-size: 14px; }
.eye { display: grid; place-items: center; padding: 0; width: 46px; height: 46px; background: transparent; border: 0; flex: none; }
.enter { gap: 12px; justify-content: center; width: 100%; min-height: 50px; margin-top: 30px;
  font-size: 16px; font-weight: 600; color: white; border: 0; border-radius: 12px;
  background: linear-gradient(110deg,#2058d8,#424dda); box-shadow: 0 8px 18px #2857ce30; }
.enter:active { filter: brightness(.9); }
.failure { color: var(--danger); font-size: 13px; margin-top: 14px; }
.failure + .enter { margin-top: 16px; }
@media (max-width: 760px) {
  .pass { grid-template-columns: 100%; max-width: 420px; border-radius: 22px; }
  .cover { padding: 22px 26px; height: clamp(144px, 24vh, 200px); }
  .identity { font-size: 20px; gap: 8px; }
  .stub { font-size: 9px; gap: 12px; }
  form { padding: 28px clamp(20px, 7vw, 34px) 34px; }
  h1 { font-size: 25px; }
  .intro { margin: 6px 0 24px; }
  label { margin: 16px 0 7px; }
  .enter { margin-top: 24px; }
}
@media (max-height: 650px) {
  .entrance { padding-block: calc(12px + var(--safe-top)) calc(12px + var(--safe-bottom)); }
  form { padding-block: 22px; }
  .intro { margin-bottom: 15px; }
  .enter { margin-top: 18px; }
}
@media (max-width: 760px) and (max-height: 650px) {
  .cover { height: 88px; justify-content: center; }
  .art { left: 38%; width: 75%; }
  .stub { display: none; }
}
</style>
