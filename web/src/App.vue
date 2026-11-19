<script setup lang="ts">
import AppLayout from '@/layouts/AppLayout.vue'
import ConnectionStatus from '@/components/common/ConnectionStatus.vue'
</script>

<template>
  <AppLayout>
    <template #status><ConnectionStatus /></template>
  </AppLayout>
</template>
