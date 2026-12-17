import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { Receipt, Search, Star, Wallet } from 'lucide-react'
import client from '../../api/client'
import { Avatar, CardHeader, EmptyState, Notice } from '../../components/ui'
import { errorMessage, idem, yuan, yuanToCents } from '../../lib/http'

interface Customer {
  id: number
  name: string
  phone: string
  tier_id: number
  wallet_balance: number
  points_balance: number
  total_spend: number
}

export default function MemberList() {
  const [customers, setCustomers] = useState<Customer[]>([])
  const [selected, setSelected] = useState<Customer | null>(null)
  const [keyword, setKeyword] = useState('')
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  // Amounts are typed in yuan and sent in cents.
  const [recharge, setRecharge] = useState({ amount: '500', remark: '储值充值' })
  const [adjust, setAdjust] = useState({ amount: '', remark: '' })

  // Read by load() without making it depend on these values.
  const keywordRef = useRef(keyword)
  const selectedRef = useRef(selected)
  useEffect(() => {
    keywordRef.current = keyword
    selectedRef.current = selected
  })

  const selectCustomer = useCallback(async (id: number) => {
    setError('')
    try {
      const { data } = await client.get(`/customers/${id}`)
      selectedRef.current = data.data
      setSelected(data.data)
    } catch (err) {
      setError(errorMessage(err))
    }
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const { data } = await client.get('/customers', {
        params: { keyword: keywordRef.current.trim() || undefined, page: 1, page_size: 20 },
      })
      const list: Customer[] = data.data?.list || []
      setCustomers(list)
      if (!selectedRef.current && list.length) {
        await selectCustomer(list[0].id)
      }
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [selectCustomer])

  useEffect(() => {
    load()
  }, [load])

  async function runAction(action: () => Promise<void>) {
    setSaving(true)
    setError('')
    try {
      await action()
      if (selectedRef.current) await selectCustomer(selectedRef.current.id)
      await load()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function doRecharge(e: FormEvent) {
    e.preventDefault()
    if (!selected) return
    const amount = yuanToCents(recharge.amount)
    if (!(amount > 0)) {
      setError('充值金额必须大于 0')
      return
    }
    const body = { amount, remark: recharge.remark.trim() }
    await runAction(() => client.post(`/customers/${selected.id}/wallet`, body, idem('wallet-recharge')).then(() => undefined))
  }

  async function doAdjust(e: FormEvent) {
    e.preventDefault()
    if (!selected) return
    if (!adjust.remark.trim()) {
      setError('人工调整必须填写原因')
      return
    }
    const amount = yuanToCents(adjust.amount)
    if (!Number.isFinite(amount) || amount === 0) {
      setError('调整金额不能为 0')
      return
    }
    const body = { amount, remark: adjust.remark.trim() }
    await runAction(() => client.put(`/customers/${selected.id}/wallet`, body, idem('wallet-adjust')).then(() => undefined))
  }

  return (
    <div className="space-y-5">
      <div className="toolbar">
        <form className="flex items-center gap-2" onSubmit={(e) => { e.preventDefault(); load() }}>
          <span className="relative">
            <Search size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
            <input value={keyword} onChange={(e) => setKeyword(e.target.value)} className="field w-64 pl-9" placeholder="姓名或手机号" aria-label="搜索会员" />
          </span>
          <button className="btn btn-soft">搜索</button>
        </form>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      <div className="grid grid-cols-[1.2fr_1fr] items-start gap-5">
        <div className="kpi-card">
          <CardHeader title="客户列表" sub={`Members · ${customers.length} 位`} right={<span className="eyebrow">储值余额</span>} />
          {loading ? (
            <div className="loading">加载中...</div>
          ) : (
            customers.length === 0 && <EmptyState>暂无客户</EmptyState>
          )}
          {customers.map((c) => (
            <button
              key={c.id}
              type="button"
              aria-pressed={selected?.id === c.id}
              className={`row row-hover w-full text-left text-sm ${selected?.id === c.id ? 'bg-[var(--color-coral-50)]' : ''}`}
              onClick={() => selectCustomer(c.id)}
            >
              <span className="flex items-center gap-3 min-w-0">
                <Avatar name={c.name} id={c.id} />
                <span className="min-w-0">
                  <span className="font-semibold">{c.name}</span>
                  <span className="ml-2 num text-xs muted">{c.phone || '无手机号'}</span>
                </span>
              </span>
              <span className="num">{`¥${yuan(c.wallet_balance)}`}</span>
            </button>
          ))}
        </div>

        <div className="space-y-5">
          <div className="kpi-card">
            <CardHeader title="客户详情" sub="Member profile" />
            {!selected ? (
              <EmptyState>选择客户查看详情</EmptyState>
            ) : (
              <div className="space-y-4">
                <div className="flex items-center gap-4">
                  <Avatar name={selected.name} id={selected.id} large />
                  <div>
                    <p className="font-serif text-xl font-semibold">{selected.name}</p>
                    <p className="num text-xs muted">{selected.phone || '—'}</p>
                  </div>
                  <span className="ml-auto status-badge status-online">{`等级 ${selected.tier_id}`}</span>
                </div>
                <div className="grid grid-cols-3 gap-3">
                  {[
                    { label: '储值余额', value: `¥${yuan(selected.wallet_balance)}`, icon: Wallet, color: 'var(--color-coral)' },
                    { label: '积分', value: String(selected.points_balance), icon: Star, color: 'var(--color-honey)' },
                    { label: '累计消费', value: `¥${yuan(selected.total_spend)}`, icon: Receipt, color: 'var(--color-pine)' },
                  ].map((m) => (
                    <div key={m.label} className="rounded-xl border border-[var(--color-line)] bg-[var(--color-paper)] p-3">
                      <p className="flex items-center gap-1.5 text-xs muted">
                        <m.icon size={13} style={{ color: m.color }} />
                        {m.label}
                      </p>
                      <p className="num mt-1 text-[17px] font-semibold">{m.value}</p>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>

          <form className="kpi-card space-y-3" onSubmit={doRecharge}>
            <CardHeader title="储值充值" sub="Top up" />
            <label className="label">充值金额（元）
              <input value={recharge.amount} onChange={(e) => setRecharge((r) => ({ ...r, amount: e.target.value }))} className="field" type="number" min="0.01" step="0.01" aria-label="充值金额（元）" required />
            </label>
            <label className="label">备注
              <input value={recharge.remark} onChange={(e) => setRecharge((r) => ({ ...r, remark: e.target.value }))} className="field" aria-label="充值备注" />
            </label>
            <button disabled={saving || !selected} className="btn btn-primary btn-block">充值</button>
          </form>

          <form className="kpi-card space-y-3" onSubmit={doAdjust}>
            <CardHeader title="人工调整" sub="Adjust · 需填写原因" />
            <label className="label">调整金额（元，扣减填负数）
              <input value={adjust.amount} onChange={(e) => setAdjust((a) => ({ ...a, amount: e.target.value }))} className="field" type="number" step="0.01" aria-label="调整金额（元）" required />
            </label>
            <label className="label">调整原因
              <input value={adjust.remark} onChange={(e) => setAdjust((a) => ({ ...a, remark: e.target.value }))} className="field" aria-label="调整原因" required />
            </label>
            <button disabled={saving || !selected} className="btn btn-soft btn-block">调整</button>
          </form>
        </div>
      </div>
    </div>
  )
}
