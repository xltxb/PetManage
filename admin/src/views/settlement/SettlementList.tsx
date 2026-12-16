import { useCallback, useEffect, useState, type FormEvent } from 'react'
import client from '../../api/client'
import { errorMessage, idem, numberInput, yuan } from '../../lib/http'
import s from './SettlementList.module.css'

interface Settlement {
  id: number
  code: string
  biz_type: string
  status: string
  total_amount: number
  paid_amount: number
}

function statusLabel(st: string) {
  const map: Record<string, string> = { unpaid: '未支付', paid: '已支付', refunded: '已退款', void: '已作废' }
  return map[st] || st
}

type NumField = number | ''

export default function SettlementList() {
  const [settlements, setSettlements] = useState<Settlement[]>([])
  const [status, setStatus] = useState('')
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [form, setForm] = useState({
    customer_id: 0 as NumField,
    biz_type: 'service',
    source_type: 'appointment',
    source_id: 0 as NumField,
    name: '手工项目',
    unit_price: 1000 as NumField,
    quantity: 1 as NumField,
    remark: '',
  })
  const setField = <K extends keyof typeof form>(key: K, value: (typeof form)[K]) => setForm((f) => ({ ...f, [key]: value }))

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const { data } = await client.get('/settlements', {
        params: { status: status || undefined, page: 1, page_size: 20 },
      })
      setSettlements(data.data?.list || [])
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [status])

  // Loads on mount and whenever the status filter changes.
  useEffect(() => {
    load()
  }, [load])

  async function runAction(action: () => Promise<void>) {
    setSaving(true)
    setError('')
    try {
      await action()
      await load()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function createSettlement(e: FormEvent) {
    e.preventDefault()
    await runAction(() =>
      client
        .post('/settlements', {
          customer_id: form.customer_id || 0,
          biz_type: form.biz_type,
          remark: form.remark.trim(),
          items: [{
            source_type: form.source_type,
            source_id: form.source_id || 0,
            name: form.name.trim(),
            unit_price: form.unit_price,
            quantity: form.quantity,
          }],
        }, idem('settlement-create'))
        .then(() => undefined),
    )
  }

  async function pay(row: Settlement, method: string) {
    await runAction(() =>
      client.post(`/settlements/${row.id}/pay`, { method, amount: row.total_amount }, idem('settlement-pay')).then(() => undefined),
    )
  }

  async function refund(row: Settlement) {
    if (!confirm(`确认退款 ${row.code || row.id}？`)) return
    await runAction(() =>
      client.post(`/settlements/${row.id}/refund`, { reason: '顾客要求退款' }, idem('settlement-refund')).then(() => undefined),
    )
  }

  async function voidSettlement(row: Settlement) {
    if (!confirm(`确认作废 ${row.code || row.id}？`)) return
    await runAction(() => client.post(`/settlements/${row.id}/void`, {}, idem('settlement-void')).then(() => undefined))
  }

  return (
    <div className={`space-y-4 ${s.root}`}>
      <div className="flex items-center justify-between">
        <h3 className="text-lg font-semibold" style={{ color: 'var(--color-ink)' }}>结算收银</h3>
        <div className="flex gap-2">
          <select value={status} className={`${s.field} ${s.compact}`} onChange={(e) => setStatus(e.target.value)}>
            <option value="">全部</option>
            <option value="unpaid">未支付</option>
            <option value="paid">已支付</option>
            <option value="refunded">已退款</option>
            <option value="void">已作废</option>
          </select>
          <button onClick={load} className={s.softBtn}>刷新</button>
        </div>
      </div>

      {error && <p className="text-sm" style={{ color: 'var(--color-berry)' }}>{error}</p>}

      <div className="grid grid-cols-[1.4fr_.9fr] gap-4">
        <div className="kpi-card">
          <h4 className="text-sm font-semibold mb-3">结算单</h4>
          {loading ? (
            <div className="text-sm" style={{ opacity: 0.55 }}>加载中...</div>
          ) : (
            settlements.length === 0 && <div className="text-sm" style={{ opacity: 0.55 }}>暂无结算单</div>
          )}
          {settlements.map((row) => (
            <div key={row.id} className={s.settlementRow}>
              <div>
                <div className="flex items-center gap-2">
                  <span className="font-medium">{row.code || `#${row.id}`}</span>
                  <span className={`status-badge status-${row.status}`}>{statusLabel(row.status)}</span>
                </div>
                <p className="text-xs mt-1" style={{ opacity: 0.55 }}>
                  {`${row.biz_type} · 应收 ¥${yuan(row.total_amount)} · 实收 ¥${yuan(row.paid_amount)}`}
                </p>
              </div>
              <div className="flex items-center gap-2">
                {row.status === 'unpaid' && <button onClick={() => pay(row, 'cash')} disabled={saving} className={`${s.miniBtn} ${s.pine}`}>现金</button>}
                {row.status === 'unpaid' && <button onClick={() => pay(row, 'wallet')} disabled={saving} className={`${s.miniBtn} ${s.coral}`}>钱包</button>}
                {row.status === 'paid' && <button onClick={() => refund(row)} disabled={saving} className={`${s.miniBtn} ${s.berry}`}>退款</button>}
                {row.status === 'unpaid' && <button onClick={() => voidSettlement(row)} disabled={saving} className={`${s.miniBtn} ${s.ghost}`}>作废</button>}
              </div>
            </div>
          ))}
        </div>

        <form className="kpi-card space-y-3" onSubmit={createSettlement}>
          <h4 className="font-semibold">新建结算</h4>
          <label className={s.label}>客户ID<input value={form.customer_id} onChange={(e) => setField('customer_id', numberInput(e.target.value))} className={s.field} type="number" min="0" /></label>
          <label className={s.label}>业务类型
            <select value={form.biz_type} onChange={(e) => setField('biz_type', e.target.value)} className={s.field}>
              <option value="service">服务</option>
              <option value="retail">零售</option>
              <option value="boarding">寄养</option>
              <option value="mixed">混合</option>
            </select>
          </label>
          <label className={s.label}>来源类型
            <select value={form.source_type} onChange={(e) => setField('source_type', e.target.value)} className={s.field}>
              <option value="appointment">预约服务</option>
              <option value="product">商品（扣库存）</option>
              <option value="boarding_order">寄养订单</option>
              <option value="recharge">充值</option>
            </select>
          </label>
          <label className={s.label}>来源ID<input value={form.source_id} onChange={(e) => setField('source_id', numberInput(e.target.value))} className={s.field} type="number" min="0" /></label>
          <label className={s.label}>项目名称<input value={form.name} onChange={(e) => setField('name', e.target.value)} className={s.field} required /></label>
          <label className={s.label}>单价（分）<input value={form.unit_price} onChange={(e) => setField('unit_price', numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
          <label className={s.label}>数量<input value={form.quantity} onChange={(e) => setField('quantity', numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
          <label className={s.label}>备注<input value={form.remark} onChange={(e) => setField('remark', e.target.value)} className={s.field} /></label>
          <button disabled={saving} className={s.primaryBtn}>创建结算单</button>
        </form>
      </div>
    </div>
  )
}
