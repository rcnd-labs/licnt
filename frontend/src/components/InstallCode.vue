<script setup lang="ts">
import { mdiCheck, mdiContentCopy } from '@mdi/js'
import { ref } from 'vue'

const props = defineProps<{ snippet: string; label?: string }>()
const copied = ref(false)

async function copy() {
  try {
    await navigator.clipboard.writeText(props.snippet)
    copied.value = true
  } catch {
    copied.value = false // 복사하지 못하면 글자를 직접 선택해 복사한다
  }
}
</script>

<template>
  <v-sheet border rounded class="pa-3 mb-3 bg-surface-light">
    <code class="text-body-medium" style="word-break: break-all">{{ snippet }}</code>
  </v-sheet>
  <v-btn variant="outlined" :prepend-icon="copied ? mdiCheck : mdiContentCopy" @click="copy">
    {{ copied ? '복사함' : (label ?? '코드 복사') }}
  </v-btn>
</template>
