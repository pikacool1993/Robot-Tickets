<script setup lang="ts">
import {ref} from 'vue'
import IPPoolPanel from './IPPoolPanel.vue'
import ProtocolProxyPanel from './ProtocolProxyPanel.vue'
defineProps<{protocol:string}>()
const tab=ref('business')
</script>
<template><div class="pool-tabs" role="tablist" aria-label="IP 池分类"><button id="business-tab" role="tab" :aria-selected="tab==='business'" aria-controls="business-panel" @click="tab='business'">业务 IP 池</button><button id="protocol-tab" role="tab" :aria-selected="tab==='protocol'" aria-controls="protocol-panel" @click="tab='protocol'">协议代理</button></div><div v-if="tab==='business'" id="business-panel" role="tabpanel" aria-labelledby="business-tab"><IPPoolPanel/></div><div v-else id="protocol-panel" role="tabpanel" aria-labelledby="protocol-tab"><ProtocolProxyPanel :protocol="protocol"/></div></template>
<style scoped>.pool-tabs{display:flex;gap:8px;padding:20px 24px 0;border-bottom:1px solid var(--app-line)}.pool-tabs button{font:inherit;background:transparent;color:var(--app-muted);border:0;border-bottom:2px solid transparent;padding:10px 14px}.pool-tabs button[aria-selected=true]{border-color:var(--app-accent);color:var(--app-accent)}</style>
