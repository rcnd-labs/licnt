<script setup lang="ts">
import { mdiMapMarkerQuestionOutline } from '@mdi/js'
import StateBlock from '../components/StateBlock.vue'
</script>

<template>
  <StateBlock title="찾을 수 없습니다" :icon="mdiMapMarkerQuestionOutline">
    <v-btn to="/" color="primary" variant="tonal" class="mt-4">사이트 목록</v-btn>
  </StateBlock>
</template>
