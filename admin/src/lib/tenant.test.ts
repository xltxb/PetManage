import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  integrationConfigured, integrationPayload, newTenantError, newTenantPayload, normalizeTenantCode,
  passwordError, resetPasswordError, roleLabel, secretPlaceholder, tenantCodeError,
} from './tenant.ts'

test('normalizeTenantCode trims and lower-cases', () => {
  assert.equal(normalizeTenantCode('  Paw-01 '), 'paw-01')
  assert.equal(normalizeTenantCode('   '), '')
})

test('tenantCodeError follows the contract: 2-32 of a-z 0-9 - _', () => {
  assert.equal(tenantCodeError('ab'), '')
  assert.equal(tenantCodeError('paw_print-01'), '')
  assert.equal(tenantCodeError('a'.repeat(32)), '')
  assert.equal(tenantCodeError(''), '请输入商户编码')
  assert.notEqual(tenantCodeError('a'), '')
  assert.notEqual(tenantCodeError('a'.repeat(33)), '')
  assert.notEqual(tenantCodeError('Paw'), '')
  assert.notEqual(tenantCodeError('paw shop'), '')
  assert.notEqual(tenantCodeError('爪迹'), '')
})

test('passwordError needs at least 8 characters', () => {
  assert.equal(passwordError('12345678'), '')
  assert.equal(passwordError('1234567'), '密码至少 8 位')
  assert.equal(passwordError('', '新密码'), '新密码至少 8 位')
})

test('roleLabel shows super_admin as 商户管理员 and passes unknown codes through', () => {
  assert.equal(roleLabel('super_admin'), '商户管理员')
  assert.equal(roleLabel('store_manager'), '店长')
  assert.equal(roleLabel('custom'), 'custom')
})

test('integrationConfigured needs an id and a stored secret', () => {
  assert.equal(integrationConfigured({ app_id: 'wx1', secret_set: true }), true)
  assert.equal(integrationConfigured({ app_id: 'wx1', secret_set: false }), false)
  assert.equal(integrationConfigured({ app_id: ' ', secret_set: true }), false)
  assert.equal(integrationConfigured(undefined), false)
})

test('secretPlaceholder tells whether a secret is stored', () => {
  assert.equal(secretPlaceholder(true, 'AppSecret'), '已设置，留空则不修改')
  assert.equal(secretPlaceholder(false, 'AppSecret'), '请输入 AppSecret')
})

test('integrationPayload omits an empty secret and adds sms extras', () => {
  const form = { app_id: ' wx1 ', secret: '', provider: ' aliyun ', sign: '爪迹' }
  assert.deepEqual(integrationPayload('wechat_mini', form), { app_id: 'wx1' })
  assert.deepEqual(integrationPayload('wechat_mp', { ...form, secret: 's3' }), { app_id: 'wx1', secret: 's3' })
  assert.deepEqual(integrationPayload('sms', form), { app_id: 'wx1', extra: { provider: 'aliyun', sign: '爪迹' } })
})

const goodTenant = {
  code: 'paw-01', name: '爪迹宠物', store_name: '总店', admin_username: 'boss', admin_display_name: '', admin_password: 'secret123',
}

test('newTenantError accepts a complete form and reports the first problem', () => {
  assert.equal(newTenantError(goodTenant), '')
  assert.notEqual(newTenantError({ ...goodTenant, code: 'Paw' }), '')
  assert.equal(newTenantError({ ...goodTenant, name: ' ' }), '请输入商户名称')
  assert.equal(newTenantError({ ...goodTenant, store_name: '' }), '请输入首个门店名称')
  assert.equal(newTenantError({ ...goodTenant, admin_username: '' }), '请输入管理员用户名')
  assert.equal(newTenantError({ ...goodTenant, admin_password: 'short' }), '管理员密码至少 8 位')
})

test('newTenantPayload trims and sends the display name only when given', () => {
  assert.deepEqual(newTenantPayload({ ...goodTenant, code: ' paw-01 ' }), {
    code: 'paw-01', name: '爪迹宠物', store_name: '总店', admin_username: 'boss', admin_password: 'secret123',
  })
  assert.equal(newTenantPayload({ ...goodTenant, admin_display_name: ' 王店长 ' }).admin_display_name, '王店长')
})

test('resetPasswordError needs a username and an 8-character password', () => {
  assert.equal(resetPasswordError({ username: 'boss', password: 'secret123' }), '')
  assert.equal(resetPasswordError({ username: ' ', password: 'secret123' }), '请输入用户名')
  assert.equal(resetPasswordError({ username: 'boss', password: 'x' }), '新密码至少 8 位')
})
