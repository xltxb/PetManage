import { useState, type FormEvent } from 'react'
import client from '../../api/client'
import { errorMessage, idem, numberInput } from '../../lib/http'
import { dateOnlyValue, formatDateOnly, storeDate } from '../../lib/storeTime'
import s from './PetList.module.css'

interface Pet {
  id: number
  customer_id: number
  name: string
  species: number
  breed: string
  gender: number
  neutered: boolean
  birthday?: string
  weight_g: number
  chip_no: string
  avatar_text: string
  note: string
}

interface HealthRecord {
  id: number
  type: string
  title: string
  performed_at?: string
  next_due_at?: string
}

interface WeightRecord {
  id: number
  weight_g: number
  recorded_at: string
}

interface PetDetail {
  pet: Pet
  age_years: number
  age_months: number
  health_records: HealthRecord[]
  weight_records: WeightRecord[]
}

function kg(grams: number) {
  return grams ? `${(grams / 1000).toFixed(1)}kg` : '-'
}

// Pet dates (health records, weights) are calendar days, not instants.
const dateLabel = formatDateOnly

function speciesLabel(value: number) {
  const map: Record<number, string> = { 1: '犬', 2: '猫', 9: '其他' }
  return map[value] || '未知'
}

function genderLabel(value: number) {
  const map: Record<number, string> = { 1: '公', 2: '母', 0: '未知' }
  return map[value] || '未知'
}

function healthLabel(value: string) {
  const map: Record<string, string> = { vaccine: '疫苗', deworm: '驱虫', exam: '体检', allergy: '过敏', other: '其他' }
  return map[value] || value
}

// A birthday is a calendar day: send it as that day, not as the browser's
// local midnight, which is the day before in UTC for any zone east of it.
function birthdayValue(date: string) {
  return date ? dateOnlyValue(date) : null
}

type NumField = number | ''

export default function PetList() {
  const [customerId, setCustomerId] = useState<NumField>(1)
  const [petIdInput, setPetIdInput] = useState<NumField>(1)
  const [pets, setPets] = useState<Pet[]>([])
  const [detail, setDetail] = useState<PetDetail | null>(null)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [weightG, setWeightG] = useState<NumField>(5000)
  const [form, setForm] = useState({
    customer_id: 1 as NumField,
    name: '布丁',
    species: 1,
    breed: '',
    gender: 0,
    neutered: false,
    birthday: '',
    weight_g: 5000 as NumField,
    chip_no: '',
    note: '',
  })
  const [healthForm, setHealthForm] = useState({
    type: 'vaccine',
    title: '年度疫苗',
    performed_at: storeDate(),
    next_due_at: '',
    detail: '',
  })

  const setFormField = <K extends keyof typeof form>(key: K, value: (typeof form)[K]) => setForm((f) => ({ ...f, [key]: value }))
  const setHealthField = <K extends keyof typeof healthForm>(key: K, value: (typeof healthForm)[K]) =>
    setHealthForm((f) => ({ ...f, [key]: value }))

  async function loadDetail(id: NumField) {
    if (!id) return
    setLoading(true)
    setError('')
    try {
      const { data } = await client.get(`/pets/${id}`)
      const next: PetDetail = data.data
      setDetail(next)
      setPetIdInput(id)
      setWeightG((w) => next?.pet.weight_g || w)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }

  async function loadByCustomer(id: NumField = customerId) {
    setLoading(true)
    setError('')
    try {
      const { data } = await client.get(`/customers/${id}/pets`)
      const list: Pet[] = data.data || []
      setPets(list)
      if (list.length > 0) {
        await loadDetail(list[0].id)
      }
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }

  async function runAction(action: () => Promise<void>) {
    setSaving(true)
    setError('')
    try {
      await action()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function createPet(e: FormEvent) {
    e.preventDefault()
    await runAction(async () => {
      const { data } = await client.post('/pets', {
        customer_id: form.customer_id,
        name: form.name.trim(),
        species: form.species,
        breed: form.breed.trim(),
        gender: form.gender,
        neutered: form.neutered,
        birthday: birthdayValue(form.birthday),
        weight_g: form.weight_g,
        chip_no: form.chip_no.trim(),
        note: form.note.trim(),
      }, idem('pet-create'))
      setCustomerId(form.customer_id)
      await loadByCustomer(form.customer_id)
      await loadDetail(data.data.id)
    })
  }

  async function addHealth(e: FormEvent) {
    e.preventDefault()
    if (!detail) return
    const petID = detail.pet.id
    await runAction(async () => {
      await client.post(`/pets/${petID}/health`, {
        type: healthForm.type,
        title: healthForm.title.trim(),
        performed_at: healthForm.performed_at,
        next_due_at: healthForm.next_due_at,
        detail: healthForm.detail.trim(),
      }, idem('pet-health'))
      await loadDetail(petID)
    })
  }

  async function addWeight(e: FormEvent) {
    e.preventDefault()
    if (!detail) return
    const petID = detail.pet.id
    await runAction(async () => {
      await client.post(`/pets/${petID}/weights`, {
        weight_g: weightG,
        recorded_at: storeDate(),
      }, idem('pet-weight'))
      await loadDetail(petID)
    })
  }

  return (
    <div className={`space-y-4 ${s.root}`}>
      <div className="flex items-center justify-between">
        <h3 className="text-lg font-semibold" style={{ color: 'var(--color-ink)' }}>宠物档案</h3>
        <form className={s.lookup} onSubmit={(e) => { e.preventDefault(); loadByCustomer() }}>
          <label className={s.srOnly} htmlFor="customerId">客户ID</label>
          <input id="customerId" value={customerId} onChange={(e) => setCustomerId(numberInput(e.target.value))} className={`${s.field} ${s.compact}`} type="number" min="1" />
          <button className={s.softBtn} disabled={loading}>查询客户宠物</button>
        </form>
      </div>

      {error && <p className="text-sm" style={{ color: 'var(--color-berry)' }}>{error}</p>}

      <div className={`grid grid-cols-[1.05fr_1.15fr_.9fr] gap-4 ${s.grid}`}>
        <section className="kpi-card">
          <div className="flex items-center justify-between mb-3">
            <h4 className="text-sm font-semibold">客户宠物</h4>
            <span className="text-xs" style={{ opacity: 0.55 }}>{`${pets.length} 只`}</span>
          </div>
          {loading ? (
            <div className={s.muted}>加载中...</div>
          ) : (
            pets.length === 0 && <div className={s.muted}>输入客户ID查询宠物</div>
          )}
          {pets.map((pet) => (
            <button key={pet.id} className={s.petRow} onClick={() => loadDetail(pet.id)}>
              <span className={s.avatar}>{pet.avatar_text || pet.name.slice(0, 1)}</span>
              <span className={s.petInfo}>
                <strong>{pet.name}</strong>
                <small>{`${speciesLabel(pet.species)} · ${pet.breed || '未填品种'} · ${kg(pet.weight_g)}`}</small>
              </span>
            </button>
          ))}
        </section>

        <section className="kpi-card">
          <div className="flex items-center justify-between mb-3">
            <h4 className="text-sm font-semibold">档案详情</h4>
            <form className={s.lookup} onSubmit={(e) => { e.preventDefault(); loadDetail(petIdInput) }}>
              <label className={s.srOnly} htmlFor="petId">宠物ID</label>
              <input id="petId" value={petIdInput} onChange={(e) => setPetIdInput(numberInput(e.target.value))} className={`${s.field} ${s.idField}`} type="number" min="1" />
              <button className={s.softBtn} disabled={loading}>查询</button>
            </form>
          </div>
          {!detail ? (
            <div className={s.muted}>选择宠物查看健康和体重记录</div>
          ) : (
            <div className="space-y-3">
              <div className={s.detailHead}>
                <span className={`${s.avatar} ${s.large}`}>{detail.pet.avatar_text || detail.pet.name.slice(0, 1)}</span>
                <div>
                  <h4 className="font-semibold">{detail.pet.name}</h4>
                  <p className="text-xs" style={{ opacity: 0.6 }}>
                    {`${speciesLabel(detail.pet.species)} · ${genderLabel(detail.pet.gender)} · ${detail.age_years}岁${detail.age_months}个月`}
                  </p>
                </div>
              </div>
              <div className={s.metrics}>
                <span>{`客户 ${detail.pet.customer_id}`}</span>
                <span>{`体重 ${kg(detail.pet.weight_g)}`}</span>
                <span>{`芯片 ${detail.pet.chip_no || '-'}`}</span>
              </div>
              <div>
                <h5 className={s.sectionTitle}>健康记录</h5>
                {detail.health_records.length === 0 && <div className={`${s.muted} ${s.small}`}>暂无健康记录</div>}
                {detail.health_records.map((record) => (
                  <div key={record.id} className={s.recordRow}>
                    <span>{`${healthLabel(record.type)} · ${record.title}`}</span>
                    <small>{`${dateLabel(record.performed_at)} / 下次 ${dateLabel(record.next_due_at)}`}</small>
                  </div>
                ))}
              </div>
              <div>
                <h5 className={s.sectionTitle}>体重记录</h5>
                {detail.weight_records.length === 0 && <div className={`${s.muted} ${s.small}`}>暂无体重记录</div>}
                {detail.weight_records.map((record) => (
                  <div key={record.id} className={s.recordRow}>
                    <span>{kg(record.weight_g)}</span>
                    <small>{dateLabel(record.recorded_at)}</small>
                  </div>
                ))}
              </div>
            </div>
          )}
        </section>

        <div className="space-y-4">
          <form className="kpi-card space-y-3" onSubmit={createPet}>
            <h4 className="font-semibold">新建档案</h4>
            <label className={s.label}>客户ID<input value={form.customer_id} onChange={(e) => setFormField('customer_id', numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
            <label className={s.label}>宠物名<input value={form.name} onChange={(e) => setFormField('name', e.target.value)} className={s.field} required /></label>
            <div className={s.formGrid}>
              <label className={s.label}>物种
                <select value={form.species} onChange={(e) => setFormField('species', Number(e.target.value))} className={s.field}>
                  <option value={1}>犬</option>
                  <option value={2}>猫</option>
                  <option value={9}>其他</option>
                </select>
              </label>
              <label className={s.label}>性别
                <select value={form.gender} onChange={(e) => setFormField('gender', Number(e.target.value))} className={s.field}>
                  <option value={1}>公</option>
                  <option value={2}>母</option>
                  <option value={0}>未知</option>
                </select>
              </label>
            </div>
            <label className={s.label}>品种<input value={form.breed} onChange={(e) => setFormField('breed', e.target.value)} className={s.field} /></label>
            <label className={s.label}>生日<input value={form.birthday} onChange={(e) => setFormField('birthday', e.target.value)} className={s.field} type="date" /></label>
            <label className={s.label}>体重（克）<input value={form.weight_g} onChange={(e) => setFormField('weight_g', numberInput(e.target.value))} className={s.field} type="number" min="0" /></label>
            <label className={s.label}>芯片号<input value={form.chip_no} onChange={(e) => setFormField('chip_no', e.target.value)} className={s.field} /></label>
            <label className={s.label}>备注<input value={form.note} onChange={(e) => setFormField('note', e.target.value)} className={s.field} /></label>
            <label className={s.check}><input checked={form.neutered} onChange={(e) => setFormField('neutered', e.target.checked)} type="checkbox" /> 已绝育</label>
            <button className={s.primaryBtn} disabled={saving}>创建档案</button>
          </form>

          <form className="kpi-card space-y-3" onSubmit={addHealth}>
            <h4 className="font-semibold">健康登记</h4>
            <label className={s.label}>类型
              <select value={healthForm.type} onChange={(e) => setHealthField('type', e.target.value)} className={s.field}>
                <option value="vaccine">疫苗</option>
                <option value="deworm">驱虫</option>
                <option value="exam">体检</option>
                <option value="allergy">过敏</option>
                <option value="other">其他</option>
              </select>
            </label>
            <label className={s.label}>标题<input value={healthForm.title} onChange={(e) => setHealthField('title', e.target.value)} className={s.field} required /></label>
            <div className={s.formGrid}>
              <label className={s.label}>日期<input value={healthForm.performed_at} onChange={(e) => setHealthField('performed_at', e.target.value)} className={s.field} type="date" /></label>
              <label className={s.label}>下次提醒<input value={healthForm.next_due_at} onChange={(e) => setHealthField('next_due_at', e.target.value)} className={s.field} type="date" /></label>
            </div>
            <label className={s.label}>详情<input value={healthForm.detail} onChange={(e) => setHealthField('detail', e.target.value)} className={s.field} /></label>
            <button className={s.primaryBtn} disabled={saving || !detail}>保存健康记录</button>
          </form>

          <form className="kpi-card space-y-3" onSubmit={addWeight}>
            <h4 className="font-semibold">体重更新</h4>
            <label className={s.label}>体重（克）<input value={weightG} onChange={(e) => setWeightG(numberInput(e.target.value))} className={s.field} type="number" min="1" required /></label>
            <button className={s.primaryBtn} disabled={saving || !detail}>保存体重</button>
          </form>
        </div>
      </div>
    </div>
  )
}
