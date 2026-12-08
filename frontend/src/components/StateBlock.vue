<!-- 불러오는 중, 오류, 없음 표시 -->
<script setup lang="ts">
import { mdiAlertCircleOutline } from '@mdi/js'
import { computed } from 'vue'
import { errorText } from '../api/client'

const props = defineProps<{
  loading?: boolean
  slow?: boolean
  error?: unknown
  title?: string
  text?: string
  icon?: string
  skeleton?: string
}>()
defineEmits<{ retry: [] }>()
const message = computed(() => (props.error ? errorText(props.error) : props.title))
</script>

<template>
  <v-card v-if="loading" aria-busy="true">
    <p v-if="slow" class="text-center pt-4" role="status">서버를 시작하는 중입니다</p>
    <v-skeleton-loader :type="skeleton ?? 'heading, table-row@3'" />
  </v-card>
  <v-card v-else>
    <div class="d-flex flex-column align-center text-center pa-8">
      <v-icon v-if="error || icon" :icon="error ? mdiAlertCircleOutline : icon" :color="error ? 'error' : undefined" size="40" class="mb-3" />
      <div :role="error ? 'alert' : undefined">{{ message }}</div>
      <div v-if="text" class="text-body-medium text-medium-emphasis mt-1">{{ text }}</div>
      <v-btn v-if="error" variant="tonal" color="primary" class="mt-4" @click="$emit('retry')">다시 시도</v-btn>
      <slot />
    </div>
  </v-card>
</template>
