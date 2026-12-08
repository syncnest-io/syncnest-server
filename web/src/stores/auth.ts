import { ref, shallowReadonly } from 'vue'
import { authApi } from '../api/auth'
import type { User } from '../gen/admin/v1/admin_pb'
import type { AuthState } from '../types/ui'

const state = ref<AuthState>('checking')
const user = ref<User | null>(null)
let initialization: Promise<void> | null = null

async function ensureSession(): Promise<void> {
  if (state.value !== 'checking') return
  if (initialization) return initialization
  initialization = (async () => {
    try {
      user.value = await authApi.currentUser()
      state.value = 'authenticated'
    } catch {
      user.value = null
      state.value = 'anonymous'
    } finally {
      initialization = null
    }
  })()
  return initialization
}

async function login(username: string, password: string): Promise<void> {
  user.value = await authApi.login(username, password)
  state.value = 'authenticated'
}

async function logout(): Promise<void> {
  try {
    await authApi.logout()
  } finally {
    user.value = null
    state.value = 'anonymous'
  }
}

function replaceUser(nextUser: User): void {
  user.value = nextUser
}

export function useAuthStore() {
  return { state: shallowReadonly(state), user: shallowReadonly(user), ensureSession, login, logout, replaceUser }
}
