// PawPrint mini-program API client.
//
// Every request carries the mini-program's own AppID in the X-Wx-AppId header:
// the server finds the merchant (tenant) by it, so one server can serve many
// merchants' mini-programs. The customer token from /wx/auth/login is sent as
// "Authorization: Bearer"; writes that create something send an
// Idempotency-Key so a retried tap cannot book twice.
//
// Use the shared instance in pages:
//   const api = require('../../utils/api')
//   await api.login(storeId)
//   const offerings = await api.listServiceOfferings(storeId)
// createApi() takes the wx object and settings explicitly, for tests.

const TOKEN_KEY = 'pawprint.customerToken'
const CUSTOMER_KEY = 'pawprint.customerId'
const STORE_KEY = 'pawprint.storeId'

// ApiError carries the server's envelope code (see 开发文档 §17.1) and the
// HTTP status; message is the server's message, fit to show to the user.
class ApiError extends Error {
  constructor(message, code, status) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

function idempotencyKey() {
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 12)}`
}

function createApi(options) {
  const wx = options.wx
  const baseURL = options.baseURL.replace(/\/+$/, '')

  // The AppID of the running mini-program, which names the merchant.
  let cachedAppId = options.appId || ''
  function appId() {
    if (!cachedAppId) {
      const info = wx.getAccountInfoSync()
      cachedAppId = (info && info.miniProgram && info.miniProgram.appId) || ''
    }
    return cachedAppId
  }

  function send(method, path, { data, query, token, idempotent } = {}) {
    const header = { 'Content-Type': 'application/json', 'X-Wx-AppId': appId() }
    if (token) header.Authorization = `Bearer ${token}`
    if (idempotent) header['Idempotency-Key'] = idempotencyKey()
    let url = baseURL + path
    if (query) {
      const qs = Object.keys(query)
        .filter((k) => query[k] !== undefined && query[k] !== null)
        .map((k) => `${encodeURIComponent(k)}=${encodeURIComponent(query[k])}`)
        .join('&')
      if (qs) url += `?${qs}`
    }
    return new Promise((resolve, reject) => {
      wx.request({
        url,
        method,
        data,
        header,
        success(res) {
          const body = res.data || {}
          if (res.statusCode >= 200 && res.statusCode < 300 && body.code === 0) {
            resolve(body.data)
          } else {
            reject(new ApiError(body.message || `请求失败（${res.statusCode}）`, body.code, res.statusCode))
          }
        },
        fail(err) {
          reject(new ApiError((err && err.errMsg) || '网络错误，请稍后重试', -1, 0))
        },
      })
    })
  }

  function wxLoginCode() {
    return new Promise((resolve, reject) => {
      wx.login({
        success: (res) => (res.code ? resolve(res.code) : reject(new ApiError('微信登录失败', -1, 0))),
        fail: (err) => reject(new ApiError((err && err.errMsg) || '微信登录失败', -1, 0)),
      })
    })
  }

  // login signs the customer in at a store of this merchant (first login
  // creates the member) and keeps the token.
  async function login(storeId) {
    const code = await wxLoginCode()
    const data = await send('POST', '/wx/auth/login', { data: { code, store_id: storeId } })
    wx.setStorageSync(TOKEN_KEY, data.token)
    wx.setStorageSync(CUSTOMER_KEY, data.customer_id)
    wx.setStorageSync(STORE_KEY, storeId)
    return data
  }

  function logout() {
    wx.removeStorageSync(TOKEN_KEY)
    wx.removeStorageSync(CUSTOMER_KEY)
  }

  const token = () => wx.getStorageSync(TOKEN_KEY) || ''

  // authed sends with the customer token. If the server no longer accepts it
  // (expired, or issued before the merchant moved to its own mini-program),
  // it logs in again once and retries.
  async function authed(method, path, opts, storeId) {
    if (!token()) await login(storeId)
    try {
      return await send(method, path, { ...opts, token: token() })
    } catch (err) {
      if (!(err instanceof ApiError) || err.status !== 401) throw err
      logout()
      await login(storeId)
      return send(method, path, { ...opts, token: token() })
    }
  }

  return {
    login,
    logout,
    isLoggedIn: () => !!token(),
    customerId: () => wx.getStorageSync(CUSTOMER_KEY) || 0,
    appId,

    // The merchant's open stores.
    listStores() {
      return send('GET', '/wx/stores')
    },

    // Start times of one day (YYYY-MM-DD) for a service: [{ start, label, available }].
    availableSlots(storeId, serviceOfferingId, date) {
      return send('GET', '/wx/available-slots', {
        query: { store_id: storeId, service_offering_id: serviceOfferingId, date },
      })
    },

    // The customer's pets.
    listPets(storeId) {
      return authed('GET', '/wx/pets', {}, storeId)
    },

    // Add a pet. species: 1 dog, 2 cat, 9 other; gender: 0 unknown, 1 male, 2 female.
    createPet(storeId, { name, species, breed, gender }) {
      return authed('POST', '/wx/pets', {
        data: { store_id: storeId, name, species, breed: breed || '', gender: gender || 0 },
        idempotent: true,
      }, storeId)
    },

    // The customer's appointments from today on.
    myAppointments(storeId) {
      return authed('GET', '/wx/appointments', {}, storeId)
    },

    // Bind the phone WeChat verified (code from a button with
    // open-type="getPhoneNumber"). If a member registered in store has that
    // phone, this account is merged into the member and from then on the
    // customer is that member: the new token is kept.
    // Returns { customer_id, token, merged, phone }.
    async bindPhone(storeId, code) {
      const data = await authed('POST', '/wx/me/phone', { data: { store_id: storeId, code }, idempotent: true }, storeId)
      wx.setStorageSync(TOKEN_KEY, data.token)
      wx.setStorageSync(CUSTOMER_KEY, data.customer_id)
      return data
    },

    // Notifications for the customer (booking confirmations, reminders),
    // newest first: [{ id, code, title, content, store_name, created_at, read, link }].
    messages(storeId, page = 1, pageSize = 20) {
      return authed('GET', '/wx/messages', { query: { page, page_size: pageSize } }, storeId)
    },

    async unreadMessages(storeId) {
      const data = await authed('GET', '/wx/messages/unread-count', {}, storeId)
      return data.count
    },

    readMessages(storeId) {
      return authed('POST', '/wx/messages/read', {}, storeId)
    },

    // The merchant's subscribe-message template IDs: { code: templateId }
    // for appointment_confirmed, visit_reminder and vaccine_due when set up.
    subscribeTemplates(storeId) {
      return send('GET', '/wx/subscribe-templates', { query: { store_id: storeId } })
    },

    // Record the template IDs wx.requestSubscribeMessage answered "accept" for.
    subscribe(storeId, accepted) {
      return authed('POST', '/wx/subscriptions', { data: { store_id: storeId, accepted } }, storeId)
    },

    // The customer's membership card: tier, next tier, stored value, points.
    me(storeId) {
      return authed('GET', '/wx/me', {}, storeId)
    },

    // Stored-value (kind "wallet") or points (kind "points") history, newest first.
    ledger(storeId, kind, page = 1, pageSize = 20) {
      const path = kind === 'points' ? '/wx/points-transactions' : '/wx/wallet-transactions'
      return authed('GET', path, { query: { page, page_size: pageSize } }, storeId)
    },

    // Paid and refunded orders with their items, newest first.
    orders(storeId, page = 1, pageSize = 20) {
      return authed('GET', '/wx/orders', { query: { page, page_size: pageSize } }, storeId)
    },

    // Services of a store that can be booked online.
    listServiceOfferings(storeId) {
      return send('GET', '/wx/service-offerings', { query: { store_id: storeId } })
    },

    // Book a service for one of the customer's pets. scheduledStart is a Date
    // or an ISO 8601 string with a time zone.
    createAppointment({ storeId, petId, serviceOfferingId, scheduledStart }) {
      const start = scheduledStart instanceof Date ? scheduledStart.toISOString() : scheduledStart
      return authed('POST', '/wx/appointments', {
        data: { store_id: storeId, pet_id: petId, service_offering_id: serviceOfferingId, scheduled_start: start },
        idempotent: true,
      }, storeId)
    },

    // Cancel the customer's own appointment (within the store's deadline).
    cancelAppointment(appointmentId, storeId) {
      return authed('POST', `/wx/appointments/${appointmentId}/cancel`, { query: { store_id: storeId } }, storeId)
    },
  }
}

// The shared instance for pages, created on first use.
let shared = null
function instance() {
  if (!shared) {
    // eslint-disable-next-line no-undef
    shared = createApi({ wx, baseURL: require('../config').API_BASE })
  }
  return shared
}

module.exports = {
  createApi,
  ApiError,
  login: (...a) => instance().login(...a),
  logout: () => instance().logout(),
  isLoggedIn: () => instance().isLoggedIn(),
  customerId: () => instance().customerId(),
  listServiceOfferings: (...a) => instance().listServiceOfferings(...a),
  listStores: () => instance().listStores(),
  availableSlots: (...a) => instance().availableSlots(...a),
  listPets: (...a) => instance().listPets(...a),
  createPet: (...a) => instance().createPet(...a),
  myAppointments: (...a) => instance().myAppointments(...a),
  me: (...a) => instance().me(...a),
  bindPhone: (...a) => instance().bindPhone(...a),
  messages: (...a) => instance().messages(...a),
  unreadMessages: (...a) => instance().unreadMessages(...a),
  readMessages: (...a) => instance().readMessages(...a),
  subscribeTemplates: (...a) => instance().subscribeTemplates(...a),
  subscribe: (...a) => instance().subscribe(...a),
  ledger: (...a) => instance().ledger(...a),
  orders: (...a) => instance().orders(...a),
  createAppointment: (...a) => instance().createAppointment(...a),
  cancelAppointment: (...a) => instance().cancelAppointment(...a),
}
