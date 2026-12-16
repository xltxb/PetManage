import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import client from '../../api/client'
import { errorMessage, idem, numberInput, yuan } from '../../lib/http'
import s from './MemberList.module.css'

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
  const [recharge, setRecharge] = useState({ amount: 50000 as number | '', remark: '储值充值' })
  const [adjust, setAdjust] = useState({ amount: 0 as number | '', remark: '' })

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
    const body = { amount: recharge.amount, remark: recharge.remark.trim() }
    await runAction(() => client.post(`/customers/${selected.id}/wallet`, body, idem('wallet-recharge')).then(() => undefined))
  }

  async function doAdjust(e: FormEvent) {
    e.preventDefault()
    if (!selected) return
    if (!adjust.remark.trim()) {
      setError('人工调整必须填写原因')
      return
    }
    const body = { amount: adjust.amount, remark: adjust.remark.trim() }
    await runAction(() => client.put(`/customers/${selected.id}/wallet`, body, idem('wallet-adjust')).then(() => undefined))
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h3 className="text-lg font-semibold" style={{ color: 'var(--color-ink)' }}>会员客户</h3>
        <form className="flex gap-2" onSubmit={(e) => { e.preventDefault(); load() }}>
          <input value={keyword} onChange={(e) => setKeyword(e.target.value)} className={`${s.field} ${s.search}`} aria-label="搜索会员" />
          <button className={s.softBtn}>搜索</button>
        </form>
      </div>

      {error && <p className="text-sm" style={{ color: 'var(--color-berry)' }}>{error}</p>}

      <div className="grid grid-cols-[1.2fr_1fr] gap-4">
        <div className="kpi-card">
          <h4 className="text-sm font-semibold mb-3">客户列表</h4>
          {loading ? (
            <div className="text-sm" style={{ opacity: 0.55 }}>加载中...</div>
          ) : (
            customers.length === 0 && <div className="text-sm" style={{ opacity: 0.55 }}>暂无客户</div>
          )}
          {customers.map((c) => (
            <button
              key={c.id}
              type="button"
              className={`${s.rowBtn}${selected?.id === c.id ? ` ${s.active}` : ''}`}
              onClick={() => selectCustomer(c.id)}
            >
              <span>
                <span className="font-medium">{c.name}</span>
                <span className="ml-2 text-xs" style={{ opacity: 0.55 }}>{c.phone || '无手机号'}</span>
              </span>
              <span className="font-mono">{`¥${yuan(c.wallet_balance)}`}</span>
            </button>
          ))}
        </div>

        <div className="space-y-4">
          <div className="kpi-card">
            <h4 className="text-sm font-semibold mb-3">客户详情</h4>
            {!selected ? (
              <div className="text-sm" style={{ opacity: 0.55 }}>选择客户查看详情</div>
            ) : (
              <div className="grid grid-cols-2 gap-3 text-sm">
                <p><span className={s.muted}>姓名</span><br />{selected.name}</p>
                <p><span className={s.muted}>手机号</span><br />{selected.phone || '—'}</p>
                <p><span className={s.muted}>储值余额</span><br />{`¥${yuan(selected.wallet_balance)}`}</p>
                <p><span className={s.muted}>积分</span><br />{selected.points_balance}</p>
                <p><span className={s.muted}>累计消费</span><br />{`¥${yuan(selected.total_spend)}`}</p>
                <p><span className={s.muted}>等级ID</span><br />{selected.tier_id}</p>
              </div>
            )}
          </div>

          <form className="kpi-card space-y-3" onSubmit={doRecharge}>
            <h4 className="font-semibold">储值充值</h4>
            <input value={recharge.amount} onChange={(e) => setRecharge((r) => ({ ...r, amount: numberInput(e.target.value) }))} className={s.field} type="number" min="1" aria-label="充值金额分" required />
            <input value={recharge.remark} onChange={(e) => setRecharge((r) => ({ ...r, remark: e.target.value }))} className={s.field} aria-label="充值备注" />
            <button disabled={saving || !selected} className={s.primaryBtn}>充值</button>
          </form>

          <form className="kpi-card space-y-3" onSubmit={doAdjust}>
            <h4 className="font-semibold">人工调整</h4>
            <input value={adjust.amount} onChange={(e) => setAdjust((a) => ({ ...a, amount: numberInput(e.target.value) }))} className={s.field} type="number" aria-label="调整金额分" required />
            <input value={adjust.remark} onChange={(e) => setAdjust((a) => ({ ...a, remark: e.target.value }))} className={s.field} aria-label="调整原因" required />
            <button disabled={saving || !selected} className={s.primaryBtn}>调整</button>
          </form>
        </div>
      </div>
    </div>
  )
}
