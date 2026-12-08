<script setup lang="ts">
import { mdiChartBar } from '@mdi/js'
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import { ApiError, errorText } from '../api/client'
import { safeRedirect } from '../lib/format'

const route = useRoute()
const router = useRouter()
const password = ref('')
const busy = ref(false)
const error = ref<unknown>()
const wrong = computed(() => error.value instanceof ApiError && error.value.code === 'UNAUTHORIZED')

async function login() {
  if (busy.value || !password.value) return
  busy.value = true
  error.value = undefined
  try {
    await api.login(password.value)
    await router.replace(safeRedirect(route.query.redirect))
  } catch (e) {
    error.value = e
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <v-card class="mx-auto mt-12 pa-6" max-width="380">
    <h1 class="text-center text-headline-large mb-6"><v-icon :icon="mdiChartBar" color="primary" class="mr-2" />licnt</h1>
    <v-alert v-if="error && !wrong" type="warning" variant="tonal" class="mb-4">{{ errorText(error) }}</v-alert>
    <v-form @submit.prevent="login">
      <v-text-field
        v-model="password"
        type="password"
        label="비밀번호"
        autocomplete="current-password"
        variant="outlined"
        autofocus
        :error-messages="wrong ? '비밀번호가 맞지 않습니다' : []"
      />
      <v-btn type="submit" color="primary" size="large" block :loading="busy">로그인</v-btn>
    </v-form>
  </v-card>
</template>
