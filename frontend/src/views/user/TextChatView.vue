<template>
  <AppLayout><TextConversation v-if="auth.user" :key="auth.user.id" :owner="auth.user.id" /></AppLayout>
</template>
<script setup lang="ts">
import AppLayout from '@/components/layout/AppLayout.vue'
import TextConversation from '@/components/studio/TextConversation.vue'
import { useAuthStore } from '@/stores/auth'
const auth = useAuthStore()
</script>
