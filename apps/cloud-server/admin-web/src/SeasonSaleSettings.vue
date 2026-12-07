<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from './api.ts'
import DateTimeField from './DateTimeField.vue'
const emit = defineEmits<{ close: []; unauthorized: []; saved: [data: { name: string; enabled: boolean; sale_at: string }] }>()
const dialog = ref<HTMLDialogElement>()
const draft = ref({ name: '', sale_at: '', enabled: false })
const busy = ref(false), loaded = ref(false), error = ref(''), saved = ref(false)
function showError(e: unknown) {
 const err = e as { status?: number; message?: string }
 if (err.status === 401) emit('unauthorized')
 else error.value = err.message || '无法更新套票开售配置'
}
onMounted(async () => {
 dialog.value?.showModal()
 busy.value = true
 try {
  const data = await api.seasonSale()
  const fmt = new Intl.DateTimeFormat('sv-SE', { timeZone:'Asia/Shanghai', year:'numeric', month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', second:'2-digit', hourCycle:'h23' })
  draft.value = { name: data.name, enabled: data.enabled, sale_at: data.sale_at && !data.sale_at.startsWith('0001-') ? fmt.format(new Date(data.sale_at)).replace(' ','T') : '' }
  loaded.value = true
 } catch (e) { showError(e) } finally { busy.value = false }
})
async function save() {
 if (busy.value || !loaded.value) return
 busy.value = true; error.value = ''; saved.value = false
 try {
  const {name, enabled, sale_at} = draft.value
  if (!name.trim() || !sale_at) throw new Error('请填写套票名称和开售时间')
  const data = await api.saveSeasonSale({name: name.trim(), enabled, sale_at: new Date(sale_at + '+08:00').toISOString()})
  saved.value = true
  emit('saved', data)
 } catch(e) { showError(e) } finally { busy.value = false }
}
</script>

<template>
 <dialog ref="dialog" class="season-sale-dialog" aria-labelledby="season-sale-title" @cancel.prevent="!busy && emit('close')">
  <form @submit.prevent="save">
   <h2 id="season-sale-title">配置套票开售</h2>
   <p>以北京时间填写。此配置仅供套票客户端使用。</p>
   <fieldset :disabled="busy || !loaded">
    <label>套票名称<input v-model.trim="draft.name" maxlength="120" required /></label>
    <DateTimeField v-model="draft.sale_at" label="开售时间" />
    <label class="check"><input v-model="draft.enabled" type="checkbox" /> 启用套票开售</label>
   </fieldset>
   <p v-if="error" class="error" role="alert">{{ error }}</p>
   <p v-if="saved" role="status">已保存，在线套票客户端会自动同步。</p>
   <div class="modal-actions"><button type="button" class="secondary" :disabled="busy" @click="emit('close')">关闭</button><button :disabled="busy || !loaded">保存</button></div>
  </form>
 </dialog>
</template>

<style scoped>
.season-sale-dialog{width:min(430px,calc(100vw - 32px));box-sizing:border-box;border:1px solid #cdd6e2;border-radius:12px;padding:20px;color:#243246;background:#fff}.season-sale-dialog::backdrop{background:#18233280}h2{margin:0}fieldset{border:none;padding:0;margin:12px 0;min-width:0}.check{display:flex;align-items:center;gap:8px;margin-top:14px}.check input{width:auto;margin:0}
</style>
