<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { backend, type TaskCSVPreview, type TaskCSVRow } from './bridge'
const emit = defineEmits<{ imported: [] }>()
const dialog = ref<HTMLDialogElement|null>(null)
const preview = ref<TaskCSVPreview|null>(null)
const selected = ref(new Set<number>())
const busy = ref(false), error = ref(''), notice = ref('')
const labels: Record<TaskCSVRow['status'], string> = { ready: '可导入', linked: '已关联', duplicate: '疑似重复', review: '待核对', error: '校验失败' }
const count = computed(() => selected.value.size)
const defaultRows = computed(() => preview.value?.rows.filter(row => row.defaultSelected).map(row => row.index) || [])
const needsConfirmation = (row: TaskCSVRow) => row.status === 'duplicate' || row.status === 'review'
function apply(data:TaskCSVPreview) {
 preview.value=data
 selected.value = new Set(defaultRows.value)
}
async function open() {
 error.value='';notice.value=''
 await nextTick()
 dialog.value?.showModal()
 busy.value=true
 try{apply(await backend().GetTaskCSVPreview())}catch(e){error.value=String(e)}finally{busy.value=false}
}
async function choose() {
 busy.value=true;error.value='';notice.value=''
 try{apply(await backend().OpenTaskCSV())}catch(e){error.value=String(e)}finally{busy.value=false}
}
function toggle(index: number, checked: boolean) {
 if (checked) selected.value.add(index)
 else selected.value.delete(index)
}
function selectDefaults(event: Event) {
 const checked = (event.target as HTMLInputElement).checked
 defaultRows.value.forEach(index => toggle(index, checked))
}
async function refresh() {
 busy.value=true;error.value=''
 try{apply(await backend().GetTaskCSVPreview())}catch(e){error.value=String(e)}finally{busy.value=false}
}
async function create() {
 busy.value=true;error.value='';notice.value=''
 try {
  const rows = preview.value?.rows.filter(row => selected.value.has(row.index)) || []
  const indices = rows.map(row => row.index)
  apply(await backend().CommitTaskCSV(indices, rows.filter(needsConfirmation).map(row => row.index)))
  emit('imported')
  notice.value=`已创建 ${indices.length} 个待授权任务，请导出回填 CSV。`
 }catch(e){error.value=String(e)}finally{busy.value=false}
}
async function exportCSV() {
 busy.value=true;error.value=''
 try{if(await backend().ExportTaskCSV())notice.value='回填 CSV 已保存。'}catch(e){error.value=String(e)}finally{busy.value=false}
}
function close(){if(!busy.value)dialog.value?.close()}
defineExpose({open})
onUnmounted(()=>dialog.value?.close())
</script>
<template>
 <dialog ref="dialog" class="csv-dialog" aria-labelledby="csv-title" @cancel.prevent="close">
  <header><div><h2 id="csv-title">导入套票登记</h2><p>每条记录创建一个任务，请用主观赛人的微信扫码授权。</p></div><button type="button" aria-label="关闭导入窗口" :disabled="busy" @click="close">×</button></header>
  <section class="csv-content">
   <div class="csv-toolbar">
    <div class="csv-toolbar-actions"><button type="button" :disabled="busy" @click="choose">选择 CSV</button><button type="button" :disabled="busy||!preview?.rows.length" @click="refresh">重新校验</button><label v-if="defaultRows.length"><input type="checkbox" :checked="defaultRows.every(index => selected.has(index))" :disabled="busy" @change="selectDefaults" />选择建议导入行</label></div>
    <span v-if="preview" class="csv-summary">共 {{ preview.rows.length }} 条，已选 {{ count }} 条，已创建 {{ preview.created }} 个</span>
   </div>
   <p v-if="preview?.rows.length" class="csv-muted">主观赛人和第二观赛人顺序相同才算同组。重复登记默认选编号最大的一条，同组有非数字编号时选表中最后一条。你也可以手动改选。</p>
   <p v-if="error" class="csv-error" role="alert">{{ error }}</p><p v-if="notice" class="csv-notice" role="status">{{ notice }}</p>
   <div v-if="preview?.rows.length" class="csv-table-wrap">
    <table>
     <colgroup><col class="csv-col-select"/><col class="csv-col-record"/><col class="csv-col-names"/><col class="csv-col-tiers"/><col class="csv-col-address"/><col class="csv-col-note"/><col class="csv-col-result"/></colgroup>
     <thead><tr><th>选择</th><th>登记编号</th><th>观赛人</th><th>套票档位</th><th>收货地址</th><th>备注</th><th>结果</th></tr></thead>
     <tbody>
      <tr v-for="row in preview.rows" :key="row.index">
       <td><label v-if="row.status === 'ready' || needsConfirmation(row)"><input type="checkbox" :checked="selected.has(row.index)" :disabled="busy" :aria-label="`第 ${row.line} 行${needsConfirmation(row) && !row.defaultSelected ? '已核对，仍创建' : '导入'}`" @change="toggle(row.index, ($event.target as HTMLInputElement).checked)"/><span v-if="needsConfirmation(row) && !row.defaultSelected">仍创建</span></label></td>
       <td>{{ row.registration || '—' }}<small class="csv-muted">第 {{ row.line }} 行</small></td>
       <td>{{ row.names[0] || '—' }}<small class="csv-muted">{{ row.names[1] || '—' }}</small></td>
       <td>{{ row.tiers || '—' }}</td>
       <td>{{ row.address || '—' }}<small v-if="row.recipient" class="csv-muted">{{ row.recipient }}</small></td>
       <td class="csv-note">{{ row.note || '—' }}</td>
       <td :data-status="row.status"><strong>{{ labels[row.status] }}</strong><span v-if="row.taskId"> #{{ row.taskId }}</span><small v-if="row.message">{{ row.message }}</small><small v-if="row.warning" class="csv-warning">{{ row.warning }}</small></td>
      </tr>
     </tbody>
    </table>
   </div>
   <p v-else>请选择飞书导出的 CSV 文件。</p>
  </section>
  <footer><button type="button" :disabled="busy" @click="close">关闭</button><button type="button" :disabled="busy||!preview?.rows.length" @click="exportCSV">导出回填 CSV</button><button type="button" class="csv-primary" :disabled="busy||!count" @click="create">{{ busy?'处理中…':`创建 ${count} 个任务` }}</button></footer>
 </dialog>
</template>
<style scoped>
.csv-dialog {
 box-sizing:border-box;width:1120px;max-width:calc(100vw - 32px);max-height:88vh;
 padding:0;border:1px solid var(--app-line);border-radius:10px;
 background:var(--app-panel);color:var(--app-ink);font:13px/1.5 "Microsoft YaHei",sans-serif;
}
.csv-dialog::backdrop{background:var(--app-backdrop)}
header,footer{display:flex;align-items:center;gap:8px;padding:16px 20px;background:var(--app-panel)}
header{align-items:flex-start;justify-content:space-between;border-bottom:1px solid var(--app-line)}
header>button{display:grid;place-items:center;flex:none;width:32px;padding:0;font-size:20px}
h2{font-size:18px;line-height:32px;margin:0}
p{margin:8px 0;color:var(--app-muted)}
header p{margin:0}
.csv-content{padding:16px 20px;max-height:62vh;overflow:auto}
.csv-toolbar,.csv-toolbar-actions{display:flex;align-items:center;flex-wrap:wrap;gap:8px}
.csv-toolbar{justify-content:space-between;gap:12px;margin-bottom:16px}
.csv-toolbar-actions>label{min-height:32px;margin-left:8px}
.csv-summary{margin-left:auto;color:var(--app-muted);font-variant-numeric:tabular-nums}
button{box-sizing:border-box;min-height:32px;flex:none;font:inherit;line-height:20px;padding:5px 12px;border:1px solid var(--app-line);border-radius:5px;background:var(--app-panel);color:var(--app-ink);white-space:nowrap;cursor:pointer}
button:disabled{opacity:.5;cursor:default}
input[type=checkbox]{box-sizing:border-box;flex:none;width:14px;height:14px;margin:0;accent-color:var(--app-accent);vertical-align:middle}
label{display:inline-flex;align-items:center;gap:6px;white-space:nowrap;vertical-align:middle;line-height:20px}
.csv-table-wrap{overflow:auto}
table{width:100%;min-width:900px;table-layout:fixed;border-collapse:collapse}
.csv-col-select{width:8%}.csv-col-record{width:12%}.csv-col-names{width:10%}.csv-col-tiers{width:15%}.csv-col-address{width:25%}.csv-col-note{width:11%}.csv-col-result{width:19%}
th,td{box-sizing:border-box;padding:12px 8px;border-bottom:1px solid var(--app-line);text-align:left;vertical-align:middle;overflow-wrap:anywhere}
th{color:var(--app-muted);font-weight:500;white-space:nowrap}
th:first-child,td:first-child{text-align:center}
td:nth-child(1)>label{justify-content:center}
td:nth-child(2){font-variant-numeric:tabular-nums}
small{display:block;margin-top:4px;line-height:1.5;overflow-wrap:anywhere}
.csv-error,[data-status=error]{color:var(--app-error)}
.csv-warning,[data-status=duplicate],[data-status=review]{color:var(--app-warning)}
.csv-muted{color:var(--app-muted)}
.csv-note{white-space:pre-wrap}
.csv-notice{color:var(--app-success)}
footer{justify-content:flex-end;border-top:1px solid var(--app-line)}
footer>button{min-width:72px}
footer>.csv-primary{min-width:132px}
.csv-primary{background:var(--app-accent);color:var(--app-on-accent);border-color:var(--app-accent)}
@media(max-width:640px){header,footer{padding:16px}.csv-content{padding:16px}footer{flex-wrap:wrap}.csv-summary{width:100%;margin-left:0}}
</style>
