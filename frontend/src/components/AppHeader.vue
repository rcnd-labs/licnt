<script setup lang="ts">
import { mdiChartBar, mdiLogout } from '@mdi/js'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { errorText } from '../api/client'

const router = useRouter()
const failed = ref('')

async function logout() {
  try {
    await api.logout()
    await router.push('/login')
  } catch (e) {
    failed.value = errorText(e)
  }
}
</script>

<template>
  <v-app-bar color="header" density="comfortable" flat>
    <RouterLink to="/" class="d-flex align-center text-title-large text-decoration-none mx-4" style="color: inherit">
      <v-icon :icon="mdiChartBar" class="mr-2" />licnt
    </RouterLink>
    <v-btn :active="$route.path === '/' || $route.path.startsWith('/sites')" @click="router.push('/')">사이트</v-btn>
    <v-btn to="/tokens">API 토큰</v-btn>
    <v-spacer />
    <v-btn :prepend-icon="mdiLogout" @click="logout">로그아웃</v-btn>
  </v-app-bar>
  <v-snackbar :model-value="!!failed" @update:model-value="failed = ''">{{ failed }}</v-snackbar>
</template>
