import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  canManageStaff, canManageStores, editStaffError, newStaffError, newStaffPayload, newStoreError, newStorePayload,
  roleChip, roleStores, rolesPayload, selectionFromRoles, staffUpdatePayload, storeCodeError, storeUpdatePayload,
  usernameError,
} from './staff.ts'

test('only super_admin and store_manager may open the page; only super_admin manages stores', () => {
  assert.equal(canManageStaff('super_admin'), true)
  assert.equal(canManageStaff('store_manager'), true)
  assert.equal(canManageStaff('front_desk'), false)
  assert.equal(canManageStaff(''), false)
  assert.equal(canManageStores('super_admin'), true)
  assert.equal(canManageStores('store_manager'), false)
})

test('storeCodeError: 1-32 letters, digits, - or _', () => {
  assert.equal(storeCodeError('A'), '')
  assert.equal(storeCodeError('SH-01_b'), '')
  assert.equal(storeCodeError('a'.repeat(32)), '')
  assert.equal(storeCodeError(''), '请输入门店编码')
  assert.notEqual(storeCodeError('a'.repeat(33)), '')
  assert.notEqual(storeCodeError('sh 01'), '')
  assert.notEqual(storeCodeError('旗舰店'), '')
  assert.notEqual(storeCodeError('a.b'), '')
})

test('newStoreError checks code then name', () => {
  assert.equal(newStoreError({ code: ' sh01 ', name: ' 旗舰店 ', phone: '', address: '' }), '')
  assert.equal(newStoreError({ code: '', name: '旗舰店', phone: '', address: '' }), '请输入门店编码')
  assert.equal(newStoreError({ code: 'sh01', name: '  ', phone: '', address: '' }), '请输入门店名称')
  assert.notEqual(newStoreError({ code: 'sh01', name: '店'.repeat(65), phone: '', address: '' }), '')
})

test('store payloads trim, omit empty optional fields on create and keep them on update', () => {
  assert.deepEqual(newStorePayload({ code: ' sh01 ', name: ' 旗舰店 ', phone: ' ', address: '' }), { code: 'sh01', name: '旗舰店' })
  assert.deepEqual(
    newStorePayload({ code: 'sh01', name: '旗舰店', phone: ' 021-1 ', address: ' 上海 ' }),
    { code: 'sh01', name: '旗舰店', phone: '021-1', address: '上海' },
  )
  assert.deepEqual(storeUpdatePayload({ name: ' 新名 ', phone: '', address: ' 路 ' }, 2), { name: '新名', phone: '', address: '路', status: 2 })
})

test('usernameError: 1-64 letters, digits, . _ -', () => {
  assert.equal(usernameError('front.desk_01-a'), '')
  assert.equal(usernameError('a'.repeat(64)), '')
  assert.equal(usernameError(''), '请输入用户名')
  assert.notEqual(usernameError('a'.repeat(65)), '')
  assert.notEqual(usernameError('front desk'), '')
  assert.notEqual(usernameError('张三'), '')
})

test('rolesPayload drops 不授权 stores and sorts by store id', () => {
  assert.deepEqual(rolesPayload({ 3: 'staff', 1: 'front_desk', 2: '' }), [
    { store_id: 1, role: 'front_desk' },
    { store_id: 3, role: 'staff' },
  ])
  assert.deepEqual(rolesPayload({}), [])
  assert.deepEqual(rolesPayload({ 5: '' }), [])
})

test('selectionFromRoles round-trips through rolesPayload', () => {
  const roles = [
    { store_id: 2, role: 'finance' },
    { store_id: 1, role: 'super_admin' },
  ]
  const selection = selectionFromRoles(roles)
  assert.deepEqual(selection, { 1: 'super_admin', 2: 'finance' })
  assert.deepEqual(rolesPayload(selection), [
    { store_id: 1, role: 'super_admin' },
    { store_id: 2, role: 'finance' },
  ])
})

test('newStaffError checks username, name, password and at least one role', () => {
  const form = { username: 'frontdesk', display_name: '小王', phone: '', password: '12345678' }
  assert.equal(newStaffError(form, { 1: 'front_desk' }), '')
  assert.equal(newStaffError({ ...form, username: ' ' }, { 1: 'front_desk' }), '请输入用户名')
  assert.equal(newStaffError({ ...form, display_name: '' }, { 1: 'front_desk' }), '请输入姓名')
  assert.equal(newStaffError({ ...form, password: '1234567' }, { 1: 'front_desk' }), '初始密码至少 8 位')
  assert.equal(newStaffError(form, { 1: '' }), '请至少为一个门店分配角色')
})

test('newStaffPayload trims and sends phone only when given', () => {
  const form = { username: ' frontdesk ', display_name: ' 小王 ', phone: ' ', password: ' pass word ' }
  assert.deepEqual(newStaffPayload(form, { 2: 'staff', 1: '' }), {
    username: 'frontdesk', display_name: '小王', password: ' pass word ', roles: [{ store_id: 2, role: 'staff' }],
  })
  assert.equal(newStaffPayload({ ...form, phone: ' 13800000000 ' }, { 1: 'staff' }).phone, '13800000000')
})

test('edit staff: payload keeps the status, error needs a name and a role', () => {
  assert.deepEqual(staffUpdatePayload({ display_name: ' 小王 ', phone: '' }, 1), { display_name: '小王', phone: '', status: 1 })
  assert.equal(editStaffError({ display_name: '小王' }, { 1: 'staff' }), '')
  assert.equal(editStaffError({ display_name: ' ' }, { 1: 'staff' }), '请输入姓名')
  assert.equal(editStaffError({ display_name: '小王' }, {}), '请至少为一个门店分配角色')
})

test('roleStores lists active stores plus disabled ones the user already holds a role in', () => {
  const stores = [
    { id: 1, status: 1 },
    { id: 2, status: 2 },
    { id: 3, status: 2 },
  ]
  assert.deepEqual(roleStores(stores).map((s) => s.id), [1])
  assert.deepEqual(roleStores(stores, { 2: 'staff', 3: '' }).map((s) => s.id), [1, 2])
})

test('roleChip reads as store · role', () => {
  assert.equal(roleChip({ store_name: '旗舰店', role_name: '前台' }), '旗舰店 · 前台')
})
