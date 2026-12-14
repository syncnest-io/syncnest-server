import { createRouter, createWebHashHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('../views/LoginView.vue'), meta: { public: true } },
    {
      path: '/',
      component: () => import('../layouts/AdminLayout.vue'),
      children: [
        { path: '', redirect: { name: 'overview' } },
        { path: 'overview', name: 'overview', component: () => import('../views/OverviewView.vue') },
        { path: 'directory', name: 'directory', component: () => import('../views/UsersView.vue') },
        { path: 'transfers', name: 'transfers', component: () => import('../views/TransfersView.vue') },
        { path: 'service-status', name: 'service-status', component: () => import('../views/ServiceStatusView.vue') },
        { path: 'policy', name: 'policy', component: () => import('../views/PolicyView.vue') },
        { path: 'settings', name: 'settings', component: () => import('../views/SettingsView.vue') },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: { name: 'overview' } },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  await auth.ensureSession()
  if (to.meta.public) return auth.state.value === 'authenticated' ? { name: 'overview' } : true
  return auth.state.value === 'authenticated' ? true : { name: 'login' }
})
