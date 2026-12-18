import { create } from 'zustand'
import client from '../api/client'

export interface StoreInfo {
  id: number
  name: string
  role: string
}

export interface TenantInfo {
  id: number
  code: string
  name: string
}

interface TokenResponse {
  access: string
  refresh: string
  stores?: StoreInfo[]
  current_store_id?: number
  tenant?: TenantInfo
}

// The staff session's keys; logout removes only these, so the remembered
// merchant code and a platform console session survive it.
const SESSION_KEYS = ['access', 'refresh', 'stores', 'storeId', 'role', 'tenant']

interface AuthState {
  accessToken: string
  refreshToken: string
  stores: StoreInfo[]
  currentStoreId: number
  currentRole: string
  tenant: TenantInfo | null
  userDisplayName: string
  /** Logs in; an empty tenantCode lets the server use its default merchant. */
  login: (username: string, password: string, tenantCode?: string) => Promise<void>
  tryRefresh: () => Promise<boolean>
  switchStore: (storeId: number) => Promise<void>
  logout: () => void
}

function loadStores(): StoreInfo[] {
  try {
    const parsed = JSON.parse(localStorage.getItem('stores') || '[]')
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

function loadTenant(): TenantInfo | null {
  try {
    const parsed = JSON.parse(localStorage.getItem('tenant') || 'null')
    return parsed && typeof parsed === 'object' && typeof parsed.name === 'string' ? parsed : null
  } catch {
    return null
  }
}

// Concurrent 401s share one refresh request instead of each starting one.
let refreshing: Promise<boolean> | null = null

export const useAuthStore = create<AuthState>()((set, get) => {
  function setTokens(access: string, refresh: string) {
    localStorage.setItem('access', access)
    localStorage.setItem('refresh', refresh)
    set({ accessToken: access, refreshToken: refresh })
  }

  // The access token is scoped to one store; X-Store-Id must always match it.
  function setCurrentStore(storeId: number) {
    const store = get().stores.find((s) => s.id === storeId)
    if (!store) return
    localStorage.setItem('storeId', String(store.id))
    localStorage.setItem('role', store.role)
    set({ currentStoreId: store.id, currentRole: store.role })
  }

  function applyTokenResponse(data: TokenResponse) {
    setTokens(data.access, data.refresh)
    if (data.stores) {
      localStorage.setItem('stores', JSON.stringify(data.stores))
      set({ stores: data.stores })
    }
    if (data.tenant) {
      localStorage.setItem('tenant', JSON.stringify(data.tenant))
      set({ tenant: data.tenant })
    }
    const storeId = data.current_store_id || get().stores[0]?.id
    if (storeId) setCurrentStore(storeId)
  }

  return {
    accessToken: localStorage.getItem('access') || '',
    refreshToken: localStorage.getItem('refresh') || '',
    stores: loadStores(),
    currentStoreId: Number(localStorage.getItem('storeId')) || 0,
    currentRole: localStorage.getItem('role') || '',
    tenant: loadTenant(),
    userDisplayName: '',

    async login(username, password, tenantCode) {
      const body = tenantCode ? { tenant_code: tenantCode, username, password } : { username, password }
      const { data } = await client.post('/auth/login', body)
      applyTokenResponse(data.data)
    },

    tryRefresh() {
      const { refreshToken } = get()
      if (!refreshToken) return Promise.resolve(false)
      if (!refreshing) {
        refreshing = client
          .post('/auth/refresh', { refresh_token: refreshToken })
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
    },

    // Asks the backend for a token scoped to the new store; the old token
    // would be rejected by the store-scope check.
    async switchStore(storeId) {
      const { data } = await client.post('/auth/switch-store', { store_id: storeId })
      setTokens(data.data.access, data.data.refresh)
      setCurrentStore(storeId)
    },

    logout() {
      set({ accessToken: '', refreshToken: '', stores: [], tenant: null })
      SESSION_KEYS.forEach((key) => localStorage.removeItem(key))
      window.location.href = '/login'
    },
  }
})

export const isLoggedIn = () => !!useAuthStore.getState().accessToken
