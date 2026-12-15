<script setup lang="ts">
import { computed, ref, onUnmounted } from 'vue'
import type { State } from './bridge'
const props = defineProps<{ state: State; busy?: boolean }>()
const connectionLabel = computed(() => props.state.connection === '已连接' ? '云端已连接' : props.state.connection === '连接中断' ? '云端连接中断' : props.state.connection)
defineEmits<{ logout: [] }>()
// Register new client features here as their pages become available.
const navigation = [{ id: 'tasks', label: '任务' }, { id: 'orders', label: '订单' }, { id: 'ips', label: 'IP 池' }] as const
const activePage = ref<'tasks' | 'orders' | 'ips'>('tasks')
const collapsed = ref(true)
const sidebar = ref<HTMLElement|null>(null)
let hovered = false
let closeTimer:ReturnType<typeof setTimeout>|undefined
function clearClose(){clearTimeout(closeTimer)}
function openSidebar(){clearClose();collapsed.value=false}
function enterSidebar(event:PointerEvent){if(event.pointerType==='mouse'){hovered=true;openSidebar()}}
function scheduleClose(){
 clearClose()
 closeTimer=setTimeout(()=>{
  const focused=sidebar.value?.contains(document.activeElement)&&document.activeElement?.matches(':focus-visible')
  if(!hovered&&!focused)collapsed.value=true
 },250)
}
function leaveSidebar(){hovered=false;scheduleClose()}
function focusSidebar(event:FocusEvent){if((event.target as HTMLElement)?.matches(':focus-visible'))openSidebar()}
onUnmounted(clearClose)
</script>

<template>
  <div class="client-shell" :class="{ 'sidebar-collapsed': collapsed }">
    <aside ref="sidebar" class="client-sidebar" aria-label="客户端侧边栏" @pointerenter="enterSidebar" @pointerleave="leaveSidebar" @focusin="focusSidebar" @focusout="scheduleClose">
      <div class="client-brand" :aria-label="`客户端编号 ${state.clientNumber}`"><div class="client-identity"><small class="client-number-label">客户端编号</small><span class="client-connection" role="status" :title="connectionLabel" :class="{ disconnected: state.connection !== '已连接' }"><span aria-hidden="true"></span>{{ connectionLabel }}</span></div><strong class="client-number" :title="state.clientNumber">{{ state.clientNumber }}</strong></div>
      <nav class="client-nav" aria-label="客户端功能">
        <button v-for="item in navigation" :key="item.id" type="button" :class="{ 'is-active': activePage === item.id }" :aria-current="activePage === item.id ? 'page' : undefined" :aria-label="item.label" :title="item.label" @click="activePage = item.id">
          <svg v-if="item.id === 'tasks'" viewBox="0 0 20 20" fill="none" aria-hidden="true"><rect x="3" y="3" width="14" height="14" rx="2.5" stroke="currentColor" stroke-width="1.5"/><path d="M6 7h8M6 10h8M6 13h5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/><circle cx="5" cy="7" r=".65" fill="currentColor"/><circle cx="5" cy="10" r=".65" fill="currentColor"/><circle cx="5" cy="13" r=".65" fill="currentColor"/></svg>
          <svg v-else-if="item.id === 'ips'" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.45" aria-hidden="true"><circle cx="10" cy="10" r="7.5"/><ellipse cx="10" cy="10" rx="3.25" ry="7.5"/><path d="M2.5 10h15"/></svg>
          <svg v-else viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M5 2.75h7l3 3v11.5H5z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"/><path d="M12 2.75v3h3M7.5 9h5M7.5 12h5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/><path d="M3 5.5v12a.75.75 0 0 0 .75.75H13" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/></svg>
          <span class="sidebar-copy">{{ item.label }}</span><span class="client-nav-indicator" aria-hidden="true"></span>
        </button>
      </nav>
      <div class="client-sidebar-bottom"><div id="client-sidebar-protocol" class="sidebar-protocol"></div><button class="client-logout" type="button" aria-label="退出登录" title="退出登录" :disabled="busy" @click="$emit('logout')"><span aria-hidden="true">↪</span><span class="sidebar-copy">退出登录</span></button></div>
    </aside>
    <div id="client-content" class="client-content">

      <slot :page="activePage" />
    </div>
  </div>
</template>

<style scoped>
.client-shell{display:grid;grid-template-columns:68px minmax(0,1fr);min-height:100dvh;background:var(--app-bg);color:var(--app-ink)}
.client-sidebar{flex-shrink:0;z-index:20;position:fixed;left:0;top:0;bottom:0;width:240px;height:100dvh;overflow-x:hidden;overflow-y:auto;transition:width .18s ease,box-shadow .18s ease;box-shadow:12px 0 36px #0005;display:flex;flex-direction:column;background:var(--app-sidebar);border-right:1px solid var(--app-line);padding:20px 18px 14px;min-width:0}
.client-brand{flex-shrink:0;padding:0 8px 18px;border-bottom:1px solid var(--app-line)}.client-identity{display:flex;align-items:center;justify-content:space-between;gap:8px}.client-number-label{font-size:11px;color:var(--app-muted)}.client-number{display:block;margin-top:6px;font-size:32px;font-weight:600;line-height:1.2;color:var(--app-accent);overflow-wrap:anywhere;letter-spacing:.02em}
.client-connection{white-space:nowrap;display:flex;align-items:center;gap:5px;font-size:11px;color:var(--app-success)}.client-connection>span{width:5px;height:5px;border-radius:50%;background:currentColor}.client-connection.disconnected{color:var(--app-warning)}
.client-nav{display:grid;margin-top:16px;gap:5px}.client-nav button{position:relative;display:flex;align-items:center;gap:10px;min-height:44px;width:100%;padding:10px 12px;border:1px solid transparent;border-radius:7px;background:transparent;color:var(--app-muted);font:inherit;text-align:left;transition:background .15s,border-color .15s,color .15s}.client-nav button:hover{background:var(--app-soft);color:var(--app-ink)}.client-nav button.is-active{border-color:#efb07355;background:var(--app-selected);color:var(--app-accent);font-weight:600}.client-nav button.is-active::before{content:'';position:absolute;left:-1px;top:8px;bottom:8px;width:3px;border-radius:0 3px 3px 0;background:var(--app-accent)}.client-nav svg{width:19px;height:19px;flex-shrink:0}.client-nav-indicator{margin-left:auto;width:5px;height:5px;border-radius:50%;background:currentColor;opacity:0}.client-nav button.is-active .client-nav-indicator{opacity:1}
.sidebar-protocol{margin-top:14px;min-width:0}.client-sidebar-bottom{margin-top:auto;padding-top:30px}.client-logout,.client-collapse{display:flex;align-items:center;gap:10px;width:100%;min-height:38px;border:0;border-radius:6px;background:transparent;color:var(--app-muted);font:inherit;font-size:12px;padding:8px 10px}.client-logout{justify-content:center;min-height:40px;margin:12px 0 8px;padding:9px 12px;border:1px solid var(--app-line);border-radius:7px;background:var(--app-panel);color:var(--app-ink);font-weight:500;transition:background .15s,border-color .15s,color .15s}.client-logout>span:first-child{font-size:17px;line-height:1}.client-logout:hover:not(:disabled){border-color:var(--app-accent);background:var(--app-soft);color:var(--app-accent)}.client-collapse:hover{color:var(--app-accent);background:var(--app-soft)}.client-collapse>span:first-child{font-size:20px}.client-content{grid-column:2;min-width:0;container-type:inline-size;container-name:client-workspace}
.sidebar-collapsed{grid-template-columns:68px minmax(0,1fr)}.sidebar-collapsed .sidebar-copy,.sidebar-collapsed .client-number-label,.sidebar-collapsed .client-connection{display:none}.sidebar-collapsed .client-sidebar{width:68px;padding-left:10px;padding-right:10px;box-shadow:none}.sidebar-collapsed .client-brand{padding:0 0 14px}.sidebar-collapsed .client-number{font-size:16px;text-align:center}.sidebar-collapsed .client-nav{margin-top:20px}.sidebar-collapsed .client-nav button{justify-content:center;padding:10px 0}.sidebar-collapsed .client-nav-indicator{display:none}.sidebar-collapsed .client-nav button.is-active::before{left:0;top:9px;bottom:9px}.sidebar-collapsed .client-logout,.sidebar-collapsed .client-collapse{justify-content:center}
@media(prefers-reduced-motion:reduce){.client-sidebar{transition:none}}
.client-brand{height:86px;min-height:86px;padding:0 8px 16px}
.client-number{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.sidebar-collapsed .client-brand{display:flex;align-items:center;justify-content:center;padding:0 0 16px}
.sidebar-collapsed .client-number{margin:0;font-size:13px}
.sidebar-collapsed .client-nav{margin-top:16px}
.sidebar-collapsed .client-nav button{width:48px;height:44px}
.sidebar-collapsed .client-logout{display:flex;padding:8px 0}
.client-sidebar-bottom{padding-top:20px}
.sidebar-protocol{margin-top:0;padding-top:16px;border-top:1px solid var(--app-line)}

</style>

<style scoped>
@media(pointer:coarse){.client-nav button,.client-logout,.client-collapse{min-height:44px}}
</style>

<style scoped>
.sidebar-collapsed .sidebar-protocol :deep(.sidebar-service){padding:0;border-bottom:0;gap:0}
.sidebar-collapsed .sidebar-protocol :deep(.sidebar-service>div:not(.sidebar-service-mini)),
.sidebar-collapsed .sidebar-protocol :deep(.sidebar-service>button),
.sidebar-collapsed .sidebar-protocol :deep(.sidebar-service>p){display:none}
.sidebar-collapsed .sidebar-protocol :deep(.sidebar-service-mini){display:flex;flex-direction:column;align-items:center;gap:6px;width:100%;margin:0}
.sidebar-collapsed .sidebar-protocol :deep(.sidebar-service-mini strong){font-size:11px;line-height:1.4}
.sidebar-collapsed .sidebar-protocol :deep(.sidebar-service-mini span){display:flex;align-items:center;gap:4px;margin:0;padding:0;border:0;background:none;font-size:10px;line-height:1.4;color:var(--app-muted);white-space:nowrap}
</style>
