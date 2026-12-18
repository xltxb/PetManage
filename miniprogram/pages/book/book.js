const api = require('../../utils/api')
const { money, dayTabs, SPECIES, speciesLabel, petError } = require('../../utils/format')
const { pickedStore } = require('../../utils/store')
const { errorText, toast } = require('../../utils/ui')
const subscribe = require('../../utils/subscribe')

const DAYS_AHEAD = 7

Page({
  data: {
    store: null,
    offering: null,
    pets: [],
    petsLoading: true,
    petsError: '',
    petId: 0,
    adding: false,
    species: SPECIES,
    newPet: { name: '', species: 1, breed: '' },
    newPetError: '',
    days: [],
    date: '',
    slots: [],
    slotsLoading: false,
    slotsError: '',
    start: '',
    submitting: false,
  },

  onLoad(query) {
    const store = pickedStore()
    if (!store || !query.offeringId) {
      wx.redirectTo({ url: '/pages/stores/stores' })
      return undefined
    }
    const offering = {
      id: Number(query.offeringId),
      name: decodeURIComponent(query.name || ''),
      priceText: money(query.price),
      duration: Number(query.duration) || 0,
    }
    const days = dayTabs(Date.now(), DAYS_AHEAD)
    this.setData({ store, offering, days, date: days[0].date })
    return Promise.all([this.loadPets(), this.loadSlots(), subscribe.loadTemplates(store.id)])
  },

  // ---- pets
  async loadPets() {
    this.setData({ petsLoading: true, petsError: '' })
    try {
      const list = await api.listPets(this.data.store.id)
      const pets = list.map((p) => ({ ...p, speciesText: speciesLabel(p.species) }))
      const keep = pets.some((p) => p.id === this.data.petId)
      this.setData({
        pets,
        petsLoading: false,
        petId: keep ? this.data.petId : (pets.length === 1 ? pets[0].id : 0),
        adding: pets.length === 0,
      })
    } catch (err) {
      this.setData({ petsLoading: false, petsError: errorText(err) })
    }
  },

  pickPet(e) {
    this.setData({ petId: Number(e.currentTarget.dataset.id), adding: false })
  },

  toggleAdd() {
    this.setData({ adding: !this.data.adding, newPetError: '' })
  },

  onPetName(e) {
    this.setData({ 'newPet.name': e.detail.value })
  },

  onPetBreed(e) {
    this.setData({ 'newPet.breed': e.detail.value })
  },

  pickSpecies(e) {
    this.setData({ 'newPet.species': Number(e.currentTarget.dataset.value) })
  },

  async addPet() {
    const pet = { ...this.data.newPet, name: this.data.newPet.name.trim(), breed: this.data.newPet.breed.trim() }
    const problem = petError(pet)
    if (problem) {
      this.setData({ newPetError: problem })
      return
    }
    this.setData({ newPetError: '' })
    try {
      const created = await api.createPet(this.data.store.id, pet)
      this.setData({ petId: created.id, newPet: { name: '', species: 1, breed: '' } })
      await this.loadPets()
      this.setData({ petId: created.id, adding: false })
    } catch (err) {
      this.setData({ newPetError: errorText(err) })
    }
  },

  // ---- date and time
  pickDay(e) {
    const date = e.currentTarget.dataset.date
    if (date === this.data.date) return undefined
    this.setData({ date, start: '' })
    return this.loadSlots()
  },

  async loadSlots() {
    const { store, offering, date } = this.data
    this.setData({ slotsLoading: true, slotsError: '', slots: [] })
    try {
      const slots = await api.availableSlots(store.id, offering.id, date)
      // Ignore an answer for a day the customer has already left.
      if (date !== this.data.date) return
      const keep = slots.some((s) => s.start === this.data.start && s.available)
      this.setData({ slots, slotsLoading: false, start: keep ? this.data.start : '' })
    } catch (err) {
      if (date !== this.data.date) return
      this.setData({ slotsLoading: false, slotsError: errorText(err) })
    }
  },

  pickSlot(e) {
    const { start, available } = e.currentTarget.dataset
    if (!available) return
    this.setData({ start })
  },

  // ---- submit
  async submit() {
    const { store, offering, petId, start, submitting } = this.data
    if (submitting) return
    if (!petId) {
      toast('请先选择宠物')
      return
    }
    if (!start) {
      toast('请选择预约时间')
      return
    }
    this.setData({ submitting: true })
    // Ask before any await: WeChat allows the prompt only from the tap.
    const allowed = subscribe.request(store.id, ['appointment_confirmed', 'visit_reminder'])
    try {
      await allowed
      await api.createAppointment({ storeId: store.id, petId, serviceOfferingId: offering.id, scheduledStart: start })
      wx.showToast({ title: '预约成功', icon: 'success' })
      wx.switchTab({ url: '/pages/my/my' })
    } catch (err) {
      toast(errorText(err))
      // The slot may have just filled up: show the current state.
      await this.loadSlots()
    } finally {
      this.setData({ submitting: false })
    }
  },
})
