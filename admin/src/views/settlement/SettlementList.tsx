import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { ReceiptText, RefreshCw } from 'lucide-react'
import client from '../../api/client'
import { CardHeader, EmptyState, Notice } from '../../components/ui'
import { errorMessage, idem, numberInput, yuan } from '../../lib/http'

interface Settlement {
  id: number
  code: string
  biz_type: string
  status: string
  total_amount: number
  paid_amount: number
}

function bizLabel(biz: string) {
  const map: Record<string, string> = { service: '服务', retail: '零售', boarding: '寄养', mixed: '混合', recharge: '充值' }
  return map[biz] || biz
}

function bizTone(biz: string) {
  const map: Record<string, string> = { service: 'tone-coral', retail: 'tone-pine', boarding: 'tone-honey', recharge: 'tone-sky' }
  return map[biz] || 'tone-berry'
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
    <div className="space-y-5">
      <div className="toolbar">
        <div className="flex items-center gap-2">
          <label className="sr-only" htmlFor="settlement-status">按状态筛选</label>
          <select id="settlement-status" value={status} className="field w-36" onChange={(e) => setStatus(e.target.value)}>
            <option value="">全部结算单</option>
            <option value="unpaid">未支付</option>
            <option value="paid">已支付</option>
            <option value="refunded">已退款</option>
            <option value="void">已作废</option>
          </select>
          <button onClick={load} className="btn btn-soft">
            <RefreshCw size={15} />
            刷新
          </button>
        </div>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      <div className="grid grid-cols-[1.4fr_.9fr] items-start gap-5">
        <div className="kpi-card">
          <CardHeader title="结算单" sub={`Settlements · ${settlements.length} 张`} />
          {loading ? (
            <div className="loading">加载中...</div>
          ) : (
            settlements.length === 0 && <EmptyState>暂无结算单</EmptyState>
          )}
          {settlements.map((row) => (
            <div key={row.id} className="row row-hover text-sm" data-settlement={row.code || row.id}>
              <div className="flex items-center gap-3 min-w-0">
                <span className={`icon-tile ${bizTone(row.biz_type)}`}><ReceiptText size={17} /></span>
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="num font-semibold">{row.code || `#${row.id}`}</span>
                    <span className={`status-badge status-${row.status}`}>{statusLabel(row.status)}</span>
                  </div>
                  <p className="text-xs muted mt-0.5">{bizLabel(row.biz_type)}</p>
                </div>
              </div>
              <div className="flex items-center gap-5 shrink-0">
                <div className="text-right leading-tight">
                  <div className="num font-semibold">{`¥${yuan(row.total_amount)}`}</div>
                  <div className="num text-xs muted">{`实收 ¥${yuan(row.paid_amount)}`}</div>
                </div>
                <div className="flex w-[150px] justify-end gap-2">
                  {row.status === 'unpaid' && <button onClick={() => pay(row, 'cash')} disabled={saving} className="btn btn-sm btn-pine">现金</button>}
                  {row.status === 'unpaid' && <button onClick={() => pay(row, 'wallet')} disabled={saving} className="btn btn-sm btn-coral">钱包</button>}
                  {row.status === 'paid' && <button onClick={() => refund(row)} disabled={saving} className="btn btn-sm btn-outline-berry">退款</button>}
                  {row.status === 'unpaid' && <button onClick={() => voidSettlement(row)} disabled={saving} className="btn btn-sm btn-outline-berry">作废</button>}
                </div>
              </div>
            </div>
          ))}
        </div>

        <form className="kpi-card space-y-3" onSubmit={createSettlement}>
          <CardHeader title="新建结算" sub="New settlement" />
          <label className="label">客户ID<input value={form.customer_id} onChange={(e) => setField('customer_id', numberInput(e.target.value))} className="field" type="number" min="0" /></label>
          <label className="label">业务类型
            <select value={form.biz_type} onChange={(e) => setField('biz_type', e.target.value)} className="field">
              <option value="service">服务</option>
              <option value="retail">零售</option>
              <option value="boarding">寄养</option>
              <option value="mixed">混合</option>
            </select>
          </label>
          <label className="label">来源类型
            <select value={form.source_type} onChange={(e) => setField('source_type', e.target.value)} className="field">
              <option value="appointment">预约服务</option>
              <option value="product">商品（扣库存）</option>
              <option value="boarding_order">寄养订单</option>
              <option value="recharge">充值</option>
            </select>
          </label>
          <label className="label">来源ID<input value={form.source_id} onChange={(e) => setField('source_id', numberInput(e.target.value))} className="field" type="number" min="0" /></label>
          <label className="label">项目名称<input value={form.name} onChange={(e) => setField('name', e.target.value)} className="field" required /></label>
          <label className="label">单价（分）<input value={form.unit_price} onChange={(e) => setField('unit_price', numberInput(e.target.value))} className="field" type="number" min="1" required /></label>
          <label className="label">数量<input value={form.quantity} onChange={(e) => setField('quantity', numberInput(e.target.value))} className="field" type="number" min="1" required /></label>
          <label className="label">备注<input value={form.remark} onChange={(e) => setField('remark', e.target.value)} className="field" /></label>
          <button disabled={saving} className="btn btn-primary btn-block">创建结算单</button>
        </form>
      </div>
    </div>
  )
}
