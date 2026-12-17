import { useEffect, useState, type FormEvent } from 'react'
import client from '../../api/client'
import { errorMessage, idem, yuan } from '../../lib/http'
import { storeNow, storeTimestamp } from '../../lib/storeTime'
import { bookableStarts } from './slots'
import { Notice } from '../../components/ui'
import { CustomerPicker, PetSelect, type Customer } from '../../components/pickers'
import s from './NewAppointmentDialog.module.css'

interface Offering { id: number; name: string; price: number; duration_min: number }
interface Station { id: number; name: string; type: string }

type Mode = 'member' | 'walkin'

export default function NewAppointmentDialog({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const [mode, setMode] = useState<Mode>('member')
  const [customer, setCustomer] = useState<Customer | null>(null)
  const [petId, setPetId] = useState(0)
  const [contactName, setContactName] = useState('')
  const [contactPhone, setContactPhone] = useState('')
  const [offerings, setOfferings] = useState<Offering[]>([])
  const [offeringId, setOfferingId] = useState(0)
  const [stations, setStations] = useState<Station[]>([])
  const [stationId, setStationId] = useState(0)
  const [date, setDate] = useState(() => storeNow().date)
  const [slots, setSlots] = useState<string[] | null>(null)
  const [start, setStart] = useState('')
  const [remark, setRemark] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  // Choices for the form.
  useEffect(() => {
    Promise.all([client.get('/appointments/service-offerings'), client.get('/appointments/stations')])
      .then(([o, st]) => {
        const list: Offering[] = o.data.data || []
        const rooms: Station[] = st.data.data || []
        setOfferings(list)
        setStations(rooms)
        setOfferingId((id) => id || list[0]?.id || 0)
        setStationId((id) => id || rooms[0]?.id || 0)
      })
      .catch((err) => setError(errorMessage(err)))
  }, [])

  // Close on Escape.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  // Free slots for the chosen station and day.
  useEffect(() => {
    if (!stationId || !date) return
    let cancelled = false
    setSlots(null)
    setStart('')
    client
      .get('/appointments/available-slots', { params: { station_id: stationId, date } })
      .then(({ data }) => !cancelled && setSlots(data.data || []))
      .catch((err) => !cancelled && (setSlots([]), setError(errorMessage(err))))
    return () => {
      cancelled = true
    }
  }, [stationId, date])

  const offering = offerings.find((o) => o.id === offeringId)
  const starts = slots && offering ? bookableStarts(slots, offering.duration_min, date) : []
  // A start that no longer fits (other service or day) is dropped.
  const chosenStart = starts.includes(start) ? start : ''

  function validate() {
    if (mode === 'member' && !customer) return '请选择会员'
    if (mode === 'walkin' && (!contactName.trim() || !contactPhone.trim())) return '散客需填写联系人和电话'
    if (!offering) return '请选择服务项目'
    if (!stationId) return '请选择工位'
    if (!chosenStart) return '请选择开始时间'
    return ''
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    const problem = validate()
    if (problem) {
      setError(problem)
      return
    }
    setSaving(true)
    setError('')
    try {
      await client.post('/appointments', {
        customer_id: mode === 'member' ? customer!.id : 0,
        pet_id: mode === 'member' ? petId : 0,
        contact_name: mode === 'member' ? customer!.name : contactName.trim(),
        contact_phone: mode === 'member' ? customer!.phone : contactPhone.trim(),
        station_id: stationId,
        scheduled_start: storeTimestamp(date, chosenStart),
        remark: remark.trim(),
        // The server prices the item from the store's service offering.
        items: [{ service_offering_id: offering!.id, station_id: stationId }],
      }, idem('appointment-create'))
      onCreated()
    } catch (err) {
      setError(errorMessage(err))
      // The slot may have just been taken: show the current free slots.
      setSlots(null)
      client
        .get('/appointments/available-slots', { params: { station_id: stationId, date } })
        .then(({ data }) => setSlots(data.data || []))
        .catch(() => setSlots([]))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className={s.backdrop} onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <form
        className={`kpi-card space-y-4 ${s.dialog}`}
        role="dialog"
        aria-modal="true"
        aria-labelledby="new-appointment-title"
        onSubmit={submit}
      >
        <div className="flex items-center justify-between">
          <div>
            <h3 id="new-appointment-title" className="font-serif text-xl font-semibold text-[var(--color-ink)]">新建预约</h3>
            <span className="eyebrow">New appointment</span>
          </div>
          <div className={s.modeSwitch}>
            <button type="button" aria-pressed={mode === 'member'} onClick={() => setMode('member')}>会员</button>
            <button type="button" aria-pressed={mode === 'walkin'} onClick={() => setMode('walkin')}>散客</button>
          </div>
        </div>

        {mode === 'member' ? (
          <div className="space-y-3">
            <CustomerPicker value={customer} onChange={setCustomer} autoFocus />
            {customer && (
              <label className="label">宠物
                <PetSelect customerId={customer.id} value={petId} onChange={setPetId} />
              </label>
            )}
          </div>
        ) : (
          <div className="form-grid">
            <label className="label">联系人<input value={contactName} onChange={(e) => setContactName(e.target.value)} className="field" /></label>
            <label className="label">电话<input value={contactPhone} onChange={(e) => setContactPhone(e.target.value)} className="field" type="tel" /></label>
          </div>
        )}

        <div className="form-grid">
          <label className="label">服务项目
            <select value={offeringId} onChange={(e) => setOfferingId(Number(e.target.value))} className="field">
              {offerings.map((o) => (
                <option key={o.id} value={o.id}>{`${o.name} · ¥${yuan(o.price)} · ${o.duration_min}分钟`}</option>
              ))}
            </select>
          </label>
          <label className="label">工位
            <select value={stationId} onChange={(e) => setStationId(Number(e.target.value))} className="field">
              {stations.map((st) => <option key={st.id} value={st.id}>{st.name}</option>)}
            </select>
          </label>
        </div>

        <label className="label">日期
          <input value={date} min={storeNow().date} onChange={(e) => setDate(e.target.value)} className="field" type="date" required />
        </label>

        <div className="space-y-2">
          <div className="label">开始时间</div>
          {slots === null ? (
            <div className="text-[13px] muted">加载可约时段...</div>
          ) : starts.length === 0 ? (
            <div className="text-[13px] muted">当天该工位没有能排下此服务的时段</div>
          ) : (
            <div className={s.slots} role="group" aria-label="开始时间">
              {starts.map((t) => (
                <button key={t} type="button" className={s.slot} aria-pressed={t === chosenStart} onClick={() => setStart(t)}>{t}</button>
              ))}
            </div>
          )}
        </div>

        <label className="label">备注<input value={remark} onChange={(e) => setRemark(e.target.value)} className="field" /></label>

        {offering && chosenStart && (
          <p className={s.summary}>{`${date} ${chosenStart} 开始，约 ${offering.duration_min} 分钟，¥${yuan(offering.price)}`}</p>
        )}
        {error && <Notice kind="error">{error}</Notice>}

        <div className={s.actions}>
          <button type="button" className="btn btn-soft" onClick={onClose}>取消</button>
          <button className="btn btn-primary" disabled={saving}>{saving ? '提交中...' : '创建预约'}</button>
        </div>
      </form>
    </div>
  )
}
