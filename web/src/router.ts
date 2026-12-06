import { createRouter, createWebHashHistory } from 'vue-router'

export const workspaceViews = ['overview', 'directory', 'transfers'] as const

export type WorkspaceView = typeof workspaceViews[number]

export function isWorkspaceView(value: unknown): value is WorkspaceView {
  return typeof value === 'string' && workspaceViews.includes(value as WorkspaceView)
}

const workspaceRouteComponent = { render: () => null }

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: { name: 'overview' } },
    { path: '/overview', name: 'overview', component: workspaceRouteComponent },
    { path: '/directory', name: 'directory', component: workspaceRouteComponent },
    { path: '/transfers', name: 'transfers', component: workspaceRouteComponent },
    { path: '/:pathMatch(.*)*', redirect: { name: 'overview' } },
  ],
})
