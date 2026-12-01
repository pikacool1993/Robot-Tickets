<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { backend, type SeasonOrder } from './bridge'

const orders = ref<SeasonOrder[]>([])
const query = ref('')
const error = ref('')
const loading = ref(true)
let polling = false
let timer: ReturnType<typeof setInterval> | undefined
const format = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'medium' })
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  return orders.value.filter(order => [order.id, order.tierName, ...order.viewerNames].some(value => value.toLowerCase().includes(term)))
})

async function load() {
  if (polling) return
  polling = true
  try {
    orders.value = await backend().GetSeasonOrders()
    error.value = ''
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    loading.value = false
    polling = false
  }
}

onMounted(() => {
  void load()
  timer = setInterval(load, 1500)
})
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <section class="tw-orders-page" aria-labelledby="season-orders-title">
    <header class="tw-orders-heading">
      <h1 id="season-orders-title">订单 <span class="tw-task-count">{{ orders.length }}</span></h1>
    </header>
    <div class="tw-orders-toolbar">
      <label class="tw-orders-search">
        <input v-model="query" type="search" aria-label="搜索套票订单" placeholder="搜索订单号、观演人或档位" autocomplete="off" />
        <button v-if="query" type="button" @click="query = ''">清空</button>
      </label>
      <span v-if="query" class="tw-orders-count" role="status">显示 {{ filtered.length }} / {{ orders.length }} 条</span>
    </div>
    <p v-if="error" class="tw-alert" role="alert">{{ error }}</p>
    <div v-if="loading" class="tw-empty" role="status">正在读取本地订单…</div>
    <div v-else-if="!orders.length" class="tw-empty"><h2>暂无订单记录</h2></div>
    <div v-else-if="!filtered.length" class="tw-empty"><h2>没有匹配的订单</h2><button @click="query = ''">清空筛选</button></div>
    <div v-else class="tw-orders-table-wrap">
      <table class="tw-orders-table">
        <thead><tr><th>订单号</th><th>观演人</th><th>任务信息</th><th>套票档位</th><th>状态</th><th>创建时间</th></tr></thead>
        <tbody>
          <tr v-for="order in filtered" :key="order.id">
            <td class="tw-order-id">{{ order.id }}</td>
            <td>{{ order.viewerNames.join('、') }}</td>
            <td>{{ order.saleName }} · #{{ order.taskId }}</td>
            <td>{{ order.tierName }}</td>
            <td><span class="tw-order-payment">订单已创建</span></td>
            <td><time :datetime="order.createdAt">{{ format.format(new Date(order.createdAt)) }}</time></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.tw-orders-page { display: flex; flex-direction: column; height: 100dvh; min-width: 0; padding: 26px 22px 18px; }
.tw-orders-heading { margin-bottom: 18px; }
.tw-orders-heading h1 { margin: 0; font-size: 22px; font-weight: 600; }
.tw-task-count { margin-left: 6px; color: var(--app-muted); font-size: 18px; font-weight: 400; }
.tw-orders-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.tw-orders-search { display: flex; align-items: center; gap: 8px; margin: 0; }
.tw-orders-search input { width: min(300px, 45vw); padding: 7px 9px; margin: 0; }
.tw-orders-count { color: var(--app-muted); font-size: 12px; }
.tw-orders-table-wrap { flex: 1; min-height: 0; overflow: auto; border: 1px solid var(--app-line); border-radius: 8px; background: var(--app-panel); }
.tw-orders-table { width: 100%; min-width: 690px; border-collapse: collapse; font-size: 12px; }
.tw-orders-table th, .tw-orders-table td { padding: 8px 10px; text-align: left; border-bottom: 1px solid var(--app-line); }
.tw-orders-table th { position: sticky; top: 0; background: var(--app-soft); color: var(--app-muted); font-weight: 550; }
.tw-orders-table tr:hover td { background: var(--app-soft); }
.tw-order-id { color: var(--app-accent); font-weight: 600; }
.tw-order-payment, time { white-space: nowrap; }
</style>
