import { useCallback, useEffect, useState, type FormEvent } from 'react'
import client from '../../api/client'
import { dateInput, errorMessage, idem, numberInput, yuan } from '../../lib/http'
import s from './BoardingList.module.css'

interface BoardingOrder {
  id: number
  customer_id: number
  pet_id: number
  room_id?: number
  room_type_snapshot: string
  price_per_night: number
  status: string
  planned_check_in: string
  planned_check_out: string
  actual_check_in?: string
  actual_check_out?: string
  nights?: number
  total_amount?: number
  settlement_id?: number
}

interface CareLog {
  id: number
  task: string
  status: string
  note: string
  created_at: string
}

function toAPIDate(date: string, hour: number) {
  return new Date(`${date}T${String(hour).padStart(2, '0')}:00:00`).toISOString()
}

function dateLabel(value: string) {
  return value ? new Date(value).toLocaleDateString('zh-CN') : '-'
}

function dateTimeLabel(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
}

function statusLabel(value: string) {
  const map: Record<string, string> = { booked: '已预约', checked_in: '在住', checked_out: '已退房', cancelled: '已取消' }
  return map[value] || value
}

function taskLabel(value: string) {
  const map: Record<string, string> = { feeding: '喂食', walking: '遛宠', medication: '用药', photo: '拍照' }
  return map[value] || value
}

function careStatusLabel(value: string) {
  return value === 'done' ? '完成' : '待处理'
}

function initialForm() {
  return {
    customer_id: 1 as number | '',
    pet_id: 1 as number | '',
    room_id: 1 as number | '',
    room_type_code: 'small',
    price_per_night: 8800 as number | '',
    planned_check_in: dateInput(new Date()),
    planned_check_out: dateInput(new Date(Date.now() + 24 * 60 * 60 * 1000)),
    remark: '',
  }
}

export default function BoardingList() {
  const [orders, setOrders] = useState<BoardingOrder[]>([])
  const [careLogs, setCareLogs] = useState<CareLog[]>([])
  const [selected, setSelected] = useState<BoardingOrder | null>(null)
  const [status, setStatus] = useState('checked_in')
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [form, setForm] = useState(initialForm)
  const [careForm, setCareForm] = useState({ task: 'feeding', status: 'done', note: '状态正常' })

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const { data } = await client.get('/boarding-orders', {
        params: { status: status || undefined, page: 1, page_size: 20 },
      })
      const list: BoardingOrder[] = data.data?.list || []
      setOrders(list)
      // Keep the selected order in sync with the reloaded list.
      setSelected((current) => (current ? list.find((order) => order.id === current.id) || null : null))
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

  async function checkIn(e: FormEvent) {
    e.preventDefault()
    await runAction(() =>
      client
        .post('/boarding-orders/check-in', {
          customer_id: form.customer_id,
          pet_id: form.pet_id,
          room_id: form.room_id,
          room_type_code: form.room_type_code,
          price_per_night: form.price_per_night,
          planned_check_in: toAPIDate(form.planned_check_in, 9),
          planned_check_out: toAPIDate(form.planned_check_out, 18),
          source: 1,
          remark: form.remark.trim(),
        }, idem('boarding-check-in'))
        .then(() => undefined),
    )
  }

  async function checkOut(order: BoardingOrder) {
    if (!confirm(`确认办理订单 #${order.id} 退房？`)) return
    await runAction(() => client.post(`/boarding-orders/${order.id}/check-out`, {}, idem('boarding-check-out')).then(() => undefined))
  }

  async function loadCareLogs(order: BoardingOrder) {
    setError('')
    try {
      const { data } = await client.get(`/boarding-orders/${order.id}/care-logs`)
      setCareLogs(data.data || [])
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  async function postCare(order: BoardingOrder, task?: string) {
    const body = {
      task: task || careForm.task,
      status: task ? 'done' : careForm.status,
      note: task ? '快捷照护登记' : careForm.note.trim(),
    }
    await runAction(() => client.post(`/boarding-orders/${order.id}/care-logs`, body, idem('boarding-care')).then(() => loadCareLogs(order)))
  }

  async function selectOrder(order: BoardingOrder) {
    setSelected(order)
    await loadCareLogs(order)
  }

  const setField = <K extends keyof ReturnType<typeof initialForm>>(key: K, value: ReturnType<typeof initialForm>[K]) =>
    setForm((f) => ({ ...f, [key]: value }))

  return (
    <div className={`space-y-4 ${s.root}`}>
      <div className="flex items-center justify-between">
        <h3 className="text-lg font-semibold" style={{ color: 'var(--color-ink)' }}>寄养业务</h3>
        <div className="flex gap-2">
          <select
            value={status}
            className={`${s.field} ${s.compact}`}
            onChange={(e) => setStatus(e.target.value)}
          >
            <option value="">全部</option>
            <option value="checked_in">在住</option>
            <option value="checked_out">已退房</option>
            <option value="booked">已预约</option>
            <option value="cancelled">已取消</option>
          </select>
          <button className={s.softBtn} onClick={load}>刷新</button>
        </div>
      </div>

      {error && <p className="text-sm" style={{ color: 'var(--color-berry)' }}>{error}</p>}

      <div className={`grid grid-cols-[1.35fr_.95fr] gap-4 ${s.grid}`}>
        <section className="kpi-card">
          <div className="flex items-center justify-between mb-3">
            <h4 className="text-sm font-semibold">寄养订单</h4>
            <span className="text-xs" style={{ opacity: 0.55 }}>{`共 ${orders.length} 单`}</span>
          </div>
          {loading ? (
            <div className={s.muted}>加载中...</div>
          ) : (
            orders.length === 0 && <div className={s.muted}>暂无寄养订单</div>
          )}
          {orders.map((order) => (
            <article key={order.id} className={s.orderRow}>
              <div className={s.orderMain}>
                <div className="flex items-center gap-2">
                  <span className="font-medium">{`订单 #${order.id}`}</span>
                  <span className={`status-badge status-${order.status}`}>{statusLabel(order.status)}</span>
                </div>
                <p className="text-xs mt-1" style={{ opacity: 0.58 }}>
                  {`客户 ${order.customer_id} · 宠物 ${order.pet_id} · 笼位 ${order.room_id || '-'} · ${order.room_type_snapshot || '-'}`}
                </p>
                <p className="text-xs mt-1" style={{ opacity: 0.58 }}>
                  {`${dateLabel(order.planned_check_in)} 至 ${dateLabel(order.planned_check_out)} · ¥${yuan(order.price_per_night)}/晚`}
                </p>
                <p className="text-xs mt-1" style={{ opacity: 0.58 }}>
                  {`实际 ${dateTimeLabel(order.actual_check_in)} / ${dateTimeLabel(order.actual_check_out)} · ` +
                    `${order.nights || '-'} 晚 · 合计 ¥${yuan(order.total_amount || 0)} · 结算 ${order.settlement_id || '-'}`}
                </p>
              </div>
              <div className={s.rowActions}>
                {order.status === 'checked_in' && (
                  <button className={`${s.miniBtn} ${s.pine}`} disabled={saving} onClick={() => postCare(order, 'feeding')}>喂食</button>
                )}
                {order.status === 'checked_in' && (
                  <button className={`${s.miniBtn} ${s.coral}`} disabled={saving} onClick={() => postCare(order, 'walking')}>遛宠</button>
                )}
                {order.status === 'checked_in' && (
                  <button className={`${s.miniBtn} ${s.berry}`} disabled={saving} onClick={() => checkOut(order)}>退房</button>
                )}
                <button className={`${s.miniBtn} ${s.ghost}`} disabled={saving} onClick={() => selectOrder(order)}>详情</button>
              </div>
            </article>
          ))}
        </section>

        <div className="space-y-4">
          <form className="kpi-card space-y-3" onSubmit={checkIn}>
            <h4 className="font-semibold">办理入住</h4>
            <div className={s.formGrid}>
              <label className={s.label}>客户ID<input value={form.customer_id} onChange={(e) => setField('customer_id', numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
              <label className={s.label}>宠物ID<input value={form.pet_id} onChange={(e) => setField('pet_id', numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
              <label className={s.label}>笼位ID<input value={form.room_id} onChange={(e) => setField('room_id', numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
              <label className={s.label}>房型
                <select value={form.room_type_code} onChange={(e) => setField('room_type_code', e.target.value)} className={s.field}>
                  <option value="small">小型犬舍</option>
                  <option value="medium">中型犬舍</option>
                  <option value="large">大型犬舍</option>
                  <option value="cat">猫舍</option>
                </select>
              </label>
              <label className={s.label}>入住日期<input value={form.planned_check_in} onChange={(e) => setField('planned_check_in', e.target.value)} className={s.field} type="date" required /></label>
              <label className={s.label}>离店日期<input value={form.planned_check_out} onChange={(e) => setField('planned_check_out', e.target.value)} className={s.field} type="date" required /></label>
            </div>
            <label className={s.label}>每晚价格（分）<input value={form.price_per_night} onChange={(e) => setField('price_per_night', numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
            <label className={s.label}>备注<input value={form.remark} onChange={(e) => setField('remark', e.target.value)} className={s.field} /></label>
            <button className={s.primaryBtn} disabled={saving}>确认入住</button>
          </form>

          {selected && (
            <section className="kpi-card space-y-3">
              <div className="flex items-center justify-between">
                <h4 className="font-semibold">{`照护记录 #${selected.id}`}</h4>
                <button className={s.softBtn} onClick={() => loadCareLogs(selected)}>刷新</button>
              </div>
              <div className={s.formGrid}>
                <label className={s.label}>任务
                  <select value={careForm.task} onChange={(e) => setCareForm((f) => ({ ...f, task: e.target.value }))} className={s.field}>
                    <option value="feeding">喂食</option>
                    <option value="walking">遛宠</option>
                    <option value="medication">用药</option>
                    <option value="photo">拍照</option>
                  </select>
                </label>
                <label className={s.label}>状态
                  <select value={careForm.status} onChange={(e) => setCareForm((f) => ({ ...f, status: e.target.value }))} className={s.field}>
                    <option value="done">完成</option>
                    <option value="pending">待处理</option>
                  </select>
                </label>
              </div>
              <label className={s.label}>说明<input value={careForm.note} onChange={(e) => setCareForm((f) => ({ ...f, note: e.target.value }))} className={s.field} /></label>
              <button className={s.primaryBtn} disabled={saving || selected.status !== 'checked_in'} onClick={() => postCare(selected)}>
                登记照护
              </button>
              {careLogs.length === 0 && <div className={s.muted}>暂无照护记录</div>}
              {careLogs.map((log) => (
                <div key={log.id} className={s.careLog}>
                  <span>{`${taskLabel(log.task)} · ${careStatusLabel(log.status)}`}</span>
                  <span>{dateTimeLabel(log.created_at)}</span>
                </div>
              ))}
            </section>
          )}
        </div>
      </div>
    </div>
  )
}
