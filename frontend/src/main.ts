import { createApp } from 'vue'
import App from './App.vue'
import { setUnauthorizedHandler } from './api/client'
import { vuetify } from './plugins/vuetify'
import { router } from './router'

setUnauthorizedHandler(() => {
  const current = router.currentRoute.value
  if (current.path !== '/login') void router.push({ path: '/login', query: { redirect: current.fullPath } })
})

createApp(App).use(vuetify).use(router).mount('#app')
