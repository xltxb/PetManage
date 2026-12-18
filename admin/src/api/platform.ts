// The platform console's own API client and session. It is separate from the
// staff client: its own token, no store header and no refresh (platform
// tokens last 8 hours; on 401 the operator logs in again).
import axios from 'axios'

const ACCESS_KEY = 'platformAccess'
const USER_KEY = 'platformUser'

export const platformToken = () => localStorage.getItem(ACCESS_KEY) || ''
export const platformUser = () => localStorage.getItem(USER_KEY) || ''
export const isPlatformLoggedIn = () => !!platformToken()

export function clearPlatformSession() {
  localStorage.removeItem(ACCESS_KEY)
  localStorage.removeItem(USER_KEY)
}

const platform = axios.create({
  baseURL: '/api/platform',
  timeout: 10000,
  headers: { 'Content-Type': 'application/json' },
})

platform.interceptors.request.use((config) => {
  const token = platformToken()
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

platform.interceptors.response.use(
  (res) => res,
  (error) => {
    // A 401 from the login request means bad credentials: the page shows it.
    const url: string = error.config?.url || ''
    if (error.response?.status === 401 && !url.endsWith('/auth/login')) {
      clearPlatformSession()
      if (window.location.pathname !== '/platform/login') window.location.href = '/platform/login'
    }
    return Promise.reject(error)
  },
)

export async function platformLogin(username: string, password: string) {
  const { data } = await platform.post('/auth/login', { username, password })
  localStorage.setItem(ACCESS_KEY, data.data.access)
  localStorage.setItem(USER_KEY, data.data.username || username)
}

export function platformLogout() {
  clearPlatformSession()
  window.location.href = '/platform/login'
}

export default platform
