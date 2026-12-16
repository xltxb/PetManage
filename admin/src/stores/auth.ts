import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import client from '../api/client'

export interface StoreInfo {
  id: number
  name: string
  role: string
}

interface TokenResponse {
  access: string
  refresh: string
  stores?: StoreInfo[]
  current_store_id?: number
}

function loadStores(): StoreInfo[] {
  try {
    const parsed = JSON.parse(localStorage.getItem('stores') || '[]')
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export const useAuthStore = defineStore('auth', () => {
  const accessToken = ref(localStorage.getItem('access') || '')
  const refreshToken = ref(localStorage.getItem('refresh') || '')
  const stores = ref<StoreInfo[]>(loadStores())
  const currentStoreId = ref<number>(Number(localStorage.getItem('storeId')) || 0)
  const currentRole = ref(localStorage.getItem('role') || '')
  const userDisplayName = ref('')

  const isLoggedIn = computed(() => !!accessToken.value)

  function setTokens(access: string, refresh: string) {
    accessToken.value = access
    refreshToken.value = refresh
    localStorage.setItem('access', access)
    localStorage.setItem('refresh', refresh)
  }

  // The access token is scoped to one store; X-Store-Id must always match it.
  function setCurrentStore(storeId: number) {
    const store = stores.value.find((s) => s.id === storeId)
    if (!store) return
    currentStoreId.value = store.id
    currentRole.value = store.role
    localStorage.setItem('storeId', String(store.id))
    localStorage.setItem('role', store.role)
  }

  function applyTokenResponse(data: TokenResponse) {
    setTokens(data.access, data.refresh)
    if (data.stores) {
      stores.value = data.stores
      localStorage.setItem('stores', JSON.stringify(data.stores))
    }
    const storeId = data.current_store_id || stores.value[0]?.id
    if (storeId) setCurrentStore(storeId)
  }

  async function login(username: string, password: string) {
    const { data } = await client.post('/auth/login', { username, password })
    applyTokenResponse(data.data)
  }

  // Concurrent 401s share one refresh request instead of each starting one.
  let refreshing: Promise<boolean> | null = null

  function tryRefresh(): Promise<boolean> {
    if (!refreshToken.value) return Promise.resolve(false)
    if (!refreshing) {
      refreshing = client
        .post('/auth/refresh', { refresh_token: refreshToken.value })
        .then(({ data }) => {
          applyTokenResponse(data.data)
          return true
        })
        .catch(() => false)
        .finally(() => {
          refreshing = null
        })
    }
    return refreshing
  }

  // Asks the backend for a token scoped to the new store; the old token
  // would be rejected by the store-scope check.
  async function switchStore(storeId: number) {
    const { data } = await client.post('/auth/switch-store', { store_id: storeId })
    setTokens(data.data.access, data.data.refresh)
    setCurrentStore(storeId)
  }

  function logout() {
    accessToken.value = ''
    refreshToken.value = ''
    stores.value = []
    localStorage.clear()
    window.location.href = '/login'
  }

  return { accessToken, refreshToken, stores, currentStoreId, currentRole, userDisplayName, isLoggedIn, login, tryRefresh, switchStore, logout }
})
