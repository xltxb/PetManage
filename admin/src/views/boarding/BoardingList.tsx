import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { RefreshCw } from 'lucide-react'
import client from '../../api/client'
import { CardHeader, EmptyState, Notice } from '../../components/ui'
import { CustomerPicker, PetSelect, RoomSelect, type Customer, type Room } from '../../components/pickers'
import { centsToYuanInput, errorMessage, idem, yuan, yuanToCents } from '../../lib/http'
import { formatStoreDate, formatStoreDateTime, storeDate, storeTimestamp } from '../../lib/storeTime'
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
  customer_name?: string
  pet_name?: string
  room_code?: string
}

interface CareLog {
  id: number
  task: string
  status: string
  note: string
  created_at: string
}

// Planned check-in and check-out are at 09:00 and 18:00 store time.
const CHECK_IN_TIME = '09:00'
const CHECK_OUT_TIME = '18:00'

const dateLabel = formatStoreDate
const dateTimeLabel = formatStoreDateTime

function roomTypeLabel(code: string) {
  const map: Record<string, string> = { small: '小型犬舍', medium: '中型犬舍', large: '大型犬舍', cat: '猫舍', suite: '豪华套间' }
  return map[code] || code || '-'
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
    customer: null as Customer | null,
    pet_id: 0,
    room: null as Room | null,
    price_yuan: '',
    planned_check_in: storeDate(),
    planned_check_out: storeDate({ days: 1 }),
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
  // Bumped after a check-in or check-out so the room list is refetched.
  const [roomsVersion, setRoomsVersion] = useState(0)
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
    const price = yuanToCents(form.price_yuan)
    const problem = !form.customer ? '请选择会员'
      : !form.pet_id ? '请选择宠物'
      : !form.room ? '请选择笼位'
      : !(price > 0) ? '每晚价格必须大于 0'
      : form.planned_check_out <= form.planned_check_in ? '离店日期必须晚于入住日期'
      : ''
    if (problem) {
      setError(problem)
      return
    }
    await runAction(async () => {
      await client.post('/boarding-orders/check-in', {
          customer_id: form.customer!.id,
          pet_id: form.pet_id,
          room_id: form.room!.id,
          room_type_code: form.room!.room_type_code,
          price_per_night: price,
          planned_check_in: storeTimestamp(form.planned_check_in, CHECK_IN_TIME),
          planned_check_out: storeTimestamp(form.planned_check_out, CHECK_OUT_TIME),
          source: 1,
          remark: form.remark.trim(),
        }, idem('boarding-check-in'))
      // Start the next check-in fresh, keeping the dates.
      setForm((f) => ({ ...initialForm(), planned_check_in: f.planned_check_in, planned_check_out: f.planned_check_out }))
      setRoomsVersion((v) => v + 1)
    })
  }

  async function checkOut(order: BoardingOrder) {
    if (!confirm(`确认办理订单 #${order.id} 退房？`)) return
    await runAction(() => client.post(`/boarding-orders/${order.id}/check-out`, {}, idem('boarding-check-out')).then(() => setRoomsVersion((v) => v + 1)))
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
    <div className="space-y-5">
      <div className="toolbar">
        <div className="flex items-center gap-2">
          <label className="sr-only" htmlFor="boarding-status">按状态筛选</label>
          <select id="boarding-status" value={status} className="field w-36" onChange={(e) => setStatus(e.target.value)}>
            <option value="">全部订单</option>
            <option value="checked_in">在住</option>
            <option value="checked_out">已退房</option>
            <option value="booked">已预约</option>
            <option value="cancelled">已取消</option>
          </select>
          <button className="btn btn-soft" onClick={load}>
            <RefreshCw size={15} />
            刷新
          </button>
        </div>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      <div className={`grid grid-cols-[1.35fr_.95fr] items-start gap-5 ${s.grid}`}>
        <section className="kpi-card">
          <CardHeader title="寄养订单" sub={`Boarding orders · 共 ${orders.length} 单`} />
          {loading ? (
            <div className="loading">加载中...</div>
          ) : (
            orders.length === 0 && <EmptyState>暂无寄养订单</EmptyState>
          )}
          {orders.map((order) => (
            <article key={order.id} className="row row-hover items-start text-sm">
              <div className="flex gap-4 min-w-0">
                <span className="icon-tile tone-honey num h-11 w-11 text-xs font-semibold" title="笼位">
                  {order.room_code || (order.room_id ? `#${order.room_id}` : '—')}
                </span>
                <div className="min-w-0 space-y-1">
                  <div className="flex items-center gap-2">
                    <span className="font-semibold">{order.pet_name || `宠物 ${order.pet_id}`}</span>
                    {order.customer_name && <span className="text-xs muted">{order.customer_name}</span>}
                    <span className="num text-xs text-[var(--color-ink-faint)]">{`订单 #${order.id}`}</span>
                    <span className={`status-badge status-${order.status}`}>{statusLabel(order.status)}</span>
                  </div>
                  <p className="text-xs muted">
                    {`笼位 ${order.room_code || order.room_id || '-'} · ${roomTypeLabel(order.room_type_snapshot)}`}
                  </p>
                  <p className="text-xs muted">
                    {`${dateLabel(order.planned_check_in)} 至 ${dateLabel(order.planned_check_out)} · ¥${yuan(order.price_per_night)}/晚`}
                  </p>
                  <p className="text-xs muted">
                    {`实际 ${dateTimeLabel(order.actual_check_in)} / ${dateTimeLabel(order.actual_check_out)} · ` +
                      `${order.nights || '-'} 晚 · 合计 ¥${yuan(order.total_amount || 0)} · 结算 ${order.settlement_id || '-'}`}
                  </p>
                </div>
              </div>
              <div className="flex flex-wrap justify-end gap-2 shrink-0">
                {order.status === 'checked_in' && (
                  <button className="btn btn-sm btn-pine" disabled={saving} onClick={() => postCare(order, 'feeding')}>喂食</button>
                )}
                {order.status === 'checked_in' && (
                  <button className="btn btn-sm btn-coral" disabled={saving} onClick={() => postCare(order, 'walking')}>遛宠</button>
                )}
                {order.status === 'checked_in' && (
                  <button className="btn btn-sm btn-berry" disabled={saving} onClick={() => checkOut(order)}>退房</button>
                )}
                <button className="btn btn-sm btn-outline-pine" disabled={saving} onClick={() => selectOrder(order)}>详情</button>
              </div>
            </article>
          ))}
        </section>

        <div className="space-y-5">
          <form className="kpi-card space-y-3" onSubmit={checkIn}>
            <CardHeader title="办理入住" sub="Check-in" />
            <div className="label">会员
              <CustomerPicker value={form.customer} onChange={(c) => setForm((f) => ({ ...f, customer: c, pet_id: 0 }))} />
            </div>
            <label className="label">宠物
              <PetSelect customerId={form.customer?.id ?? null} value={form.pet_id} onChange={(id) => setField('pet_id', id)} />
            </label>
            <label className="label">笼位
              <RoomSelect
                value={form.room?.id || 0}
                reloadKey={roomsVersion}
                // The room type's price is the default; staff can change it.
                onChange={(room) => setForm((f) => ({ ...f, room, price_yuan: room ? centsToYuanInput(room.price_per_night) : f.price_yuan }))}
              />
            </label>
            <div className="form-grid">
              <label className="label">入住日期<input value={form.planned_check_in} onChange={(e) => setField('planned_check_in', e.target.value)} className="field" type="date" required /></label>
              <label className="label">离店日期<input value={form.planned_check_out} onChange={(e) => setField('planned_check_out', e.target.value)} className="field" type="date" required /></label>
            </div>
            <label className="label">每晚价格（元）<input value={form.price_yuan} onChange={(e) => setField('price_yuan', e.target.value)} className="field" type="number" min="0.01" step="0.01" placeholder="选择笼位后自动填入" /></label>
            <label className="label">备注<input value={form.remark} onChange={(e) => setField('remark', e.target.value)} className="field" /></label>
            <button className="btn btn-primary btn-block" disabled={saving}>确认入住</button>
          </form>

          {selected && (
            <section className="kpi-card space-y-3">
              <CardHeader
                title={`照护记录 #${selected.id}`}
                sub="Care log · 今日"
                right={
                  <button className="btn btn-soft btn-sm" onClick={() => loadCareLogs(selected)}>
                    <RefreshCw size={13} />
                    刷新
                  </button>
                }
              />
              <div className="form-grid">
                <label className="label">任务
                  <select value={careForm.task} onChange={(e) => setCareForm((f) => ({ ...f, task: e.target.value }))} className="field">
                    <option value="feeding">喂食</option>
                    <option value="walking">遛宠</option>
                    <option value="medication">用药</option>
                    <option value="photo">拍照</option>
                  </select>
                </label>
                <label className="label">状态
                  <select value={careForm.status} onChange={(e) => setCareForm((f) => ({ ...f, status: e.target.value }))} className="field">
                    <option value="done">完成</option>
                    <option value="pending">待处理</option>
                  </select>
                </label>
              </div>
              <label className="label">说明<input value={careForm.note} onChange={(e) => setCareForm((f) => ({ ...f, note: e.target.value }))} className="field" /></label>
              <button className="btn btn-primary btn-block" disabled={saving || selected.status !== 'checked_in'} onClick={() => postCare(selected)}>
                登记照护
              </button>
              {careLogs.length === 0 && <EmptyState>暂无照护记录</EmptyState>}
              {careLogs.map((log) => (
                <div key={log.id} className="row text-[13px]">
                  <span className="flex items-center gap-2">
                    <span className={`h-2 w-2 rounded-full ${log.status === 'done' ? 'bg-[var(--color-pine)]' : 'bg-[var(--color-honey)]'}`} />
                    {`${taskLabel(log.task)} · ${careStatusLabel(log.status)}`}
                  </span>
                  <span className="num text-xs muted">{dateTimeLabel(log.created_at)}</span>
                </div>
              ))}
            </section>
          )}
        </div>
      </div>
    </div>
  )
}
