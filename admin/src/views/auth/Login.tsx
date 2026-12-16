import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { useAuthStore } from '../../stores/auth'

export default function Login() {
  const navigate = useNavigate()
  const login = useAuthStore((s) => s.login)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  async function handleLogin(e: FormEvent) {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      await login(username, password)
      navigate('/')
    } catch (err) {
      const maybe = err as { response?: { data?: { message?: string } } }
      setError(maybe.response?.data?.message || '登录失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center" style={{ background: 'var(--color-canvas)' }}>
      <div className="kpi-card w-full max-w-sm">
        <h1 className="text-2xl font-bold text-center mb-6" style={{ color: 'var(--color-ink)' }}>
          🐾 爪迹 PawPrint
        </h1>
        <form onSubmit={handleLogin} className="space-y-4">
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            type="text"
            placeholder="用户名"
            className="w-full px-4 py-2.5 rounded-lg border border-black/10 text-base"
            autoComplete="username"
          />
          <input
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            type="password"
            placeholder="密码"
            className="w-full px-4 py-2.5 rounded-lg border border-black/10 text-base"
            autoComplete="current-password"
          />
          {error && (
            <p className="text-sm text-center" style={{ color: 'var(--color-berry)' }}>
              {error}
            </p>
          )}
          <button
            type="submit"
            disabled={loading}
            className="w-full py-2.5 rounded-lg text-white font-medium transition-opacity"
            style={{ background: 'var(--color-coral)' }}
          >
            {loading ? '登录中...' : '登录'}
          </button>
        </form>
      </div>
    </div>
  )
}
