<script setup lang="ts">
defineProps<{ name: string }>()
const paths: Record<string, string> = {
  brand: 'M4 17V7a3 3 0 0 1 3-3h10a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H7a3 3 0 0 1-3-3ZM8 9h8M8 15h4',
  agents: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M16 4a4 4 0 0 1 0 8M22 21v-2a4 4 0 0 0-3-3.87M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  orders: 'M8 3H5a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1V4a1 1 0 0 0-1-1h-3M9 2h6v4H9ZM8 11h8M8 16h5',
  chart: 'M4 3v17h17M8 16v-5M13 16V7M18 16v-8',
  tools: 'm14 5 5 5M4 20l4-1L20 7a2 2 0 0 0-5-5L3 14l-1 5Z',
  user: 'M20 21v-2a7 7 0 0 0-14 0v2M17 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  logout: 'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9',
}
</script>
<template><svg class="admin-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="paths[name] || paths.brand" /></svg></template>
<style scoped>.admin-icon{display:block;width:20px;height:20px;flex-shrink:0}</style>
