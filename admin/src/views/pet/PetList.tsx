import { useState, type FormEvent } from 'react'
import { ChevronRight, Scale, Search, Syringe } from 'lucide-react'
import client from '../../api/client'
import { Avatar, CardHeader, EmptyState, Notice } from '../../components/ui'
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
    <div className="space-y-5">
      <div className="toolbar">
        <form className="flex items-center gap-2" onSubmit={(e) => { e.preventDefault(); loadByCustomer() }}>
          <label className="sr-only" htmlFor="customerId">客户ID</label>
          <input id="customerId" value={customerId} onChange={(e) => setCustomerId(numberInput(e.target.value))} className="field w-32" type="number" min="1" placeholder="客户ID" />
          <button className="btn btn-soft" disabled={loading}>
            <Search size={15} />
            查询客户宠物
          </button>
        </form>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      <div className={`grid grid-cols-[1.05fr_1.15fr_.9fr] items-start gap-5 ${s.grid}`}>
        <section className="kpi-card">
          <CardHeader title="客户宠物" sub={`Pets · ${pets.length} 只`} />
          {loading ? (
            <div className="loading">加载中...</div>
          ) : (
            pets.length === 0 && <EmptyState>输入客户ID查询宠物</EmptyState>
          )}
          {pets.map((pet) => (
            <button
              key={pet.id}
              className={`row row-hover w-full text-left ${detail?.pet.id === pet.id ? 'bg-[var(--color-paper)]' : ''}`}
              onClick={() => loadDetail(pet.id)}
            >
              <span className="flex items-center gap-3 min-w-0">
                <Avatar name={pet.avatar_text || pet.name} id={pet.id} />
                <span className="flex min-w-0 flex-col">
                  <strong className="font-semibold">{pet.name}</strong>
                  <small className="text-xs muted truncate">{`${speciesLabel(pet.species)} · ${pet.breed || '未填品种'} · ${kg(pet.weight_g)}`}</small>
                </span>
              </span>
              <ChevronRight size={16} className="shrink-0 text-[var(--color-ink-faint)]" />
            </button>
          ))}
        </section>

        <section className="kpi-card">
          <CardHeader
            title="档案详情"
            sub="Profile · 健康 · 体重"
            right={
              <form className="flex items-center gap-2" onSubmit={(e) => { e.preventDefault(); loadDetail(petIdInput) }}>
                <label className="sr-only" htmlFor="petId">宠物ID</label>
                <input id="petId" value={petIdInput} onChange={(e) => setPetIdInput(numberInput(e.target.value))} className="field w-20 py-1.5" type="number" min="1" />
                <button className="btn btn-soft btn-sm" disabled={loading}>查询</button>
              </form>
            }
          />
          {!detail ? (
            <EmptyState>选择宠物查看健康和体重记录</EmptyState>
          ) : (
            <div className="space-y-5">
              <div className="flex items-center gap-4">
                <Avatar name={detail.pet.avatar_text || detail.pet.name} id={detail.pet.id} large />
                <div>
                  <h4 className="font-serif text-xl font-semibold">{detail.pet.name}</h4>
                  <p className="text-xs muted">
                    {`${speciesLabel(detail.pet.species)} · ${genderLabel(detail.pet.gender)} · ${detail.age_years}岁${detail.age_months}个月`}
                  </p>
                </div>
              </div>
              <div className="grid grid-cols-3 gap-2 text-xs">
                <span className="rounded-lg bg-[var(--color-paper)] px-3 py-2 border border-[var(--color-line)]">{`客户 ${detail.pet.customer_id}`}</span>
                <span className="rounded-lg bg-[var(--color-paper)] px-3 py-2 border border-[var(--color-line)]">{`体重 ${kg(detail.pet.weight_g)}`}</span>
                <span className="rounded-lg bg-[var(--color-paper)] px-3 py-2 border border-[var(--color-line)] truncate">{`芯片 ${detail.pet.chip_no || '-'}`}</span>
              </div>
              <div>
                <h5 className="eyebrow mb-1 flex items-center gap-1.5"><Syringe size={13} />健康记录 · Health</h5>
                {detail.health_records.length === 0 && <p className="py-2 text-[13px] text-[var(--color-ink-faint)]">暂无健康记录</p>}
                {detail.health_records.map((record) => (
                  <div key={record.id} className="row text-[13px]">
                    <span>{`${healthLabel(record.type)} · ${record.title}`}</span>
                    <small className="num text-xs muted">{`${dateLabel(record.performed_at)} / 下次 ${dateLabel(record.next_due_at)}`}</small>
                  </div>
                ))}
              </div>
              <div>
                <h5 className="eyebrow mb-1 flex items-center gap-1.5"><Scale size={13} />体重记录 · Weight</h5>
                {detail.weight_records.length === 0 && <p className="py-2 text-[13px] text-[var(--color-ink-faint)]">暂无体重记录</p>}
                {detail.weight_records.map((record) => (
                  <div key={record.id} className="row text-[13px]">
                    <span className="num font-semibold">{kg(record.weight_g)}</span>
                    <small className="num text-xs muted">{dateLabel(record.recorded_at)}</small>
                  </div>
                ))}
              </div>
            </div>
          )}
        </section>

        <div className="space-y-5">
          <form className="kpi-card space-y-3" onSubmit={createPet}>
            <CardHeader title="新建档案" sub="New pet" />
            <label className="label">客户ID<input value={form.customer_id} onChange={(e) => setFormField('customer_id', numberInput(e.target.value))} className="field" type="number" min="1" required /></label>
            <label className="label">宠物名<input value={form.name} onChange={(e) => setFormField('name', e.target.value)} className="field" required /></label>
            <div className="form-grid">
              <label className="label">物种
                <select value={form.species} onChange={(e) => setFormField('species', Number(e.target.value))} className="field">
                  <option value={1}>犬</option>
                  <option value={2}>猫</option>
                  <option value={9}>其他</option>
                </select>
              </label>
              <label className="label">性别
                <select value={form.gender} onChange={(e) => setFormField('gender', Number(e.target.value))} className="field">
                  <option value={1}>公</option>
                  <option value={2}>母</option>
                  <option value={0}>未知</option>
                </select>
              </label>
            </div>
            <label className="label">品种<input value={form.breed} onChange={(e) => setFormField('breed', e.target.value)} className="field" /></label>
            <label className="label">生日<input value={form.birthday} onChange={(e) => setFormField('birthday', e.target.value)} className="field" type="date" /></label>
            <label className="label">体重（克）<input value={form.weight_g} onChange={(e) => setFormField('weight_g', numberInput(e.target.value))} className="field" type="number" min="0" /></label>
            <label className="label">芯片号<input value={form.chip_no} onChange={(e) => setFormField('chip_no', e.target.value)} className="field" /></label>
            <label className="label">备注<input value={form.note} onChange={(e) => setFormField('note', e.target.value)} className="field" /></label>
            <label className="flex items-center gap-2 text-[13px] muted"><input checked={form.neutered} onChange={(e) => setFormField('neutered', e.target.checked)} type="checkbox" /> 已绝育</label>
            <button className="btn btn-primary btn-block" disabled={saving}>创建档案</button>
          </form>

          <form className="kpi-card space-y-3" onSubmit={addHealth}>
            <CardHeader title="健康登记" sub="Health record" />
            <label className="label">类型
              <select value={healthForm.type} onChange={(e) => setHealthField('type', e.target.value)} className="field">
                <option value="vaccine">疫苗</option>
                <option value="deworm">驱虫</option>
                <option value="exam">体检</option>
                <option value="allergy">过敏</option>
                <option value="other">其他</option>
              </select>
            </label>
            <label className="label">标题<input value={healthForm.title} onChange={(e) => setHealthField('title', e.target.value)} className="field" required /></label>
            <div className="form-grid">
              <label className="label">日期<input value={healthForm.performed_at} onChange={(e) => setHealthField('performed_at', e.target.value)} className="field" type="date" /></label>
              <label className="label">下次提醒<input value={healthForm.next_due_at} onChange={(e) => setHealthField('next_due_at', e.target.value)} className="field" type="date" /></label>
            </div>
            <label className="label">详情<input value={healthForm.detail} onChange={(e) => setHealthField('detail', e.target.value)} className="field" /></label>
            <button className="btn btn-primary btn-block" disabled={saving || !detail}>保存健康记录</button>
          </form>

          <form className="kpi-card space-y-3" onSubmit={addWeight}>
            <CardHeader title="体重更新" sub="Weight" />
            <label className="label">体重（克）<input value={weightG} onChange={(e) => setWeightG(numberInput(e.target.value))} className="field" type="number" min="1" required /></label>
            <button className="btn btn-primary btn-block" disabled={saving || !detail}>保存体重</button>
          </form>
        </div>
      </div>
    </div>
  )
}
