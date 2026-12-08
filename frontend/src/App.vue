<script setup lang="ts">
import { useRoute } from 'vue-router'
import AppHeader from './components/AppHeader.vue'

const route = useRoute()
</script>

<template>
  <v-app>
    <AppHeader v-if="route.path !== '/login'" />
    <v-main>
      <v-container style="max-width: 1100px">
        <!-- 경로가 바뀌면 새로 만든다. 쿼리(기간, 경로 필터)만 바뀌면 그대로 둔다. -->
        <RouterView :key="route.path" />
      </v-container>
    </v-main>
  </v-app>
</template>
