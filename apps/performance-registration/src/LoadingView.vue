<script setup lang="ts">
defineProps<{ mode: 'auth' | 'formal' | 'intent' | 'stats'; compact?: boolean }>()
const starUrl = import.meta.env.BASE_URL + 'star.svg'
const iconUrl = import.meta.env.BASE_URL + 'icon.svg'
const labels = { auth: '正在验证登录', formal: '正在读取演出订单', intent: '正在读取意向客户', stats: '正在汇总演出数据' }
</script>

<template>
  <div class="waiting" :class="{ splash: mode === 'auth', compact }" role="status" aria-atomic="true">
    <svg v-if="mode === 'auth'" class="waves" viewBox="0 0 600 240" preserveAspectRatio="none" aria-hidden="true">
      <defs><linearGradient id="light-trail">
        <stop stop-color="#5988ff"/><stop offset=".36" stop-color="#a9eaff"/>
        <stop offset=".7" stop-color="#908aff"/><stop offset="1" stop-color="#ffc8ff"/>
      </linearGradient></defs>
      <g stroke="url(#light-trail)" fill="none" stroke-width=".9">
        <path v-for="i in 32" :key="i" :opacity=".12 + i / 92"
          :d="'M-5 ' + (60 + i * 3) + ' C175 ' + (245 - i * 5) + ' 380 ' + (260 - i * 10) + ' 605 ' + (18 + i * 4)" />
      </g>
    </svg>
    <div class="status-line">
      <div class="mark" aria-hidden="true">
        <img v-if="mode === 'auth' || mode === 'formal'" class="star" :src="mode === 'auth' ? starUrl : iconUrl" alt="">
        <svg v-else viewBox="0 0 32 32">
          <g v-if="mode === 'intent'">
            <circle cx="13" cy="11" r="5"/><path d="M4 26a9 8 0 0 1 18 0M22 7a5 5 0 0 1 0 9m2 3q5 2 5 7"/>
          </g>
          <path v-else-if="mode === 'stats'" d="M5 26h22M8 21v-6m8 6V6m8 15V11"/>
        </svg>
      </div>
      <strong v-if="mode === 'auth'">SuperStar</strong>
      <div class="caption">{{ labels[mode] }}<span class="pulse" aria-hidden="true"><i></i><i></i><i></i></span></div>
    </div>
    <div v-if="!compact && mode !== 'auth'" class="placeholders" aria-hidden="true">
      <div v-for="n in 3" :key="n" class="row">
        <i :class="{ round: mode === 'intent' }"></i><span></span><b></b>
      </div>
    </div>
  </div>
</template>

<style scoped>
.waiting { color: #435983; display: grid; justify-items: center; gap: 26px; padding: 30px 0 12px; }
.status-line { display: grid; justify-items: center; gap: 14px; }
.mark { width: 56px; height: 56px; position: relative; display: grid; place-items: center; color: #365dde; border-radius: 50%; background: #e7edff; }
.mark::after { content: ""; position: absolute; inset: -4px; border-radius: 50%; border: 2px solid #4163db1c; border-top-color: #4379f3; border-right-color: #9688ff; animation: orbit 1.25s linear infinite; }
.mark svg { width: 56%; height: 56%; fill: none; stroke: currentColor; stroke-width: 1.9; stroke-linejoin: round; stroke-linecap: round; }
.caption { display: flex; align-items: center; gap: 7px; font-size: 13px; letter-spacing: .045em; }
.pulse { display: flex; gap: 3px; }
.pulse i { width: 3px; height: 3px; background: currentColor; border-radius: 50%; animation: beat 1.35s ease-in-out infinite; }
.pulse i:nth-child(2) { animation-delay: .15s; }
.pulse i:last-child { animation-delay: .3s; }
.splash {
  position: relative; isolation: isolate; overflow: hidden; min-height: 100vh; min-height: 100dvh;
  align-content: center; padding: var(--safe-top) var(--safe-right) var(--safe-bottom) var(--safe-left);
  color: #fff; background: radial-gradient(ellipse at 80% 80%,#4936af88,transparent 52%),
    radial-gradient(ellipse at 15% 65%,#2258d58a,transparent 54%),linear-gradient(150deg,#0b1638,#192865 68%,#101939);
}
.waves { position: absolute; z-index: -1; width: 100%; height: 40%; bottom: 0; }
.splash .mark { width: 74px; height: 74px; margin-bottom: 10px; color: white; background: #ffffff14; }
.splash .mark::after { border-color: #ffffff21; border-top-color: #b4f1ff; border-right-color: #aaa7ff; }
.splash strong { letter-spacing: .12em; font-size: 24px; }
.splash .caption { color: #d3e3ff; }
.placeholders { display: grid; gap: 10px; width: min(100%, 740px); }
.row { display: flex; align-items: center; gap: 14px; padding: 16px; background: #ffffffd9; border-radius: 14px; overflow: hidden; position: relative; }
.row::after { content: ""; position: absolute; inset: 0; background: linear-gradient(105deg,transparent 25%,#ffffffbe,transparent 75%); animation: sheen 1.8s ease-in-out infinite; }
.row i, .row b, .row span, .row span::after { background: #e3e9f6; border-radius: 6px; }
.row i { width: 40px; height: 40px; border-radius: 11px; }
.row i.round { border-radius: 50%; }
.row span { width: 42%; height: 11px; margin-bottom: 20px; }
.row:nth-child(2) span { width: 34%; }
.row span::after { content: ""; display: block; transform: translateY(21px); width: 69%; height: 9px; }
.row b { margin-left: auto; width: 16%; height: 19px; }
.compact { padding: 6px 0; }
.compact .status-line { display: flex; align-items: center; gap: 10px; }
.compact .mark { width: 20px; height: 20px; background: transparent; }
.compact .mark::after { inset: 0; }
.star { width: 64%; height: 64%; }
.splash .star { width: 80%; height: 80%; }
.compact svg, .compact .star { display: none; }
@keyframes orbit { to { transform: rotate(360deg); } }
@keyframes beat { 0%, 100% { opacity: .3; } 45% { opacity: 1; transform: translateY(-2px); } }
@keyframes sheen { from { transform: translateX(-100%); } to { transform: translateX(100%); } }
@media (prefers-reduced-motion: reduce) {
  .mark::after, .pulse i, .row::after { animation: none; }
  .row::after { display: none; }
}
</style>
