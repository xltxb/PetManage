import axios, { type InternalAxiosRequestConfig } from 'axios'
import { useAuthStore } from '../stores/auth'

const client = axios.create({
  baseURL: '/api/v1',
  timeout: 10000,
  headers: { 'Content-Type': 'application/json' },
})

// Requests that must never trigger a token refresh: a 401 from them means
// the credentials themselves are bad, and refreshing would loop forever.
const NO_REFRESH_PATHS = ['/auth/login', '/auth/refresh']

type RetriableConfig = InternalAxiosRequestConfig & { _retried?: boolean }

// Request interceptor — inject JWT + store ID
client.interceptors.request.use((config) => {
  const auth = useAuthStore.getState()
  if (auth.accessToken) {
    config.headers.Authorization = `Bearer ${auth.accessToken}`
  }
  if (auth.currentStoreId) {
    config.headers['X-Store-Id'] = String(auth.currentStoreId)
  }
  return config
})

// Response interceptor — on 401, refresh once and retry the request once
client.interceptors.response.use(
  (res) => res,
  async (error) => {
    const config = error.config as RetriableConfig | undefined
    const url = config?.url || ''
    const skipRefresh = !config || config._retried || NO_REFRESH_PATHS.some((p) => url.endsWith(p))
    if (error.response?.status === 401 && !skipRefresh) {
      const auth = useAuthStore.getState()
      config._retried = true
      if (await auth.tryRefresh()) {
        // The request interceptor sets the new token and store headers.
        return client.request(config)
      }
      auth.logout()
    }
    return Promise.reject(error)
  }
)

export default client
