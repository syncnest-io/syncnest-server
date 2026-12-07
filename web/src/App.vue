<script setup lang="ts">
import { Cloud, LoaderCircle } from '@lucide/vue'
import { useAuthStore } from './stores/auth'

const auth = useAuthStore()
</script>

<template>
  <main v-if="auth.state.value === 'checking'" class="loading-screen" aria-live="polite">
    <div class="brand-mark"><Cloud :size="24" stroke-width="2" /></div>
    <LoaderCircle class="spin" :size="22" />
    <span>正在载入</span>
  </main>
  <RouterView v-else />
</template>
