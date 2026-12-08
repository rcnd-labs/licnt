import { createRouter, createWebHistory } from 'vue-router'
import LoginView from './views/LoginView.vue'
import NotFoundView from './views/NotFoundView.vue'
import SiteListView from './views/SiteListView.vue'
import SiteSettingsView from './views/SiteSettingsView.vue'
import SiteStatsView from './views/SiteStatsView.vue'
import SystemView from './views/SystemView.vue'
import TokensView from './views/TokensView.vue'

// 화면 경로를 더하면 서버(server/handlers/web_handler.go 의 ScreenPaths)에도 더한다.
export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: LoginView },
    { path: '/', component: SiteListView },
    { path: '/sites/new', component: SiteSettingsView },
    { path: '/sites/:siteId', component: SiteStatsView, props: true },
    { path: '/sites/:siteId/settings', component: SiteSettingsView, props: true },
    { path: '/tokens', component: TokensView },
    { path: '/system', component: SystemView },
    { path: '/:rest(.*)*', component: NotFoundView },
  ],
})
