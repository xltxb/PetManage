import type { ComponentType } from 'react'
import { createBrowserRouter, redirect } from 'react-router'
import { isLoggedIn } from './stores/auth'
import { isPlatformLoggedIn } from './api/platform'

// Pages are loaded on demand, one chunk each.
const page = (load: () => Promise<{ default: ComponentType }>) => async () => ({
  Component: (await load()).default,
})

export const router = createBrowserRouter([
  // Platform console: its own login and token, outside the staff shell.
  {
    path: '/platform/login',
    loader: () => (isPlatformLoggedIn() ? redirect('/platform') : null),
    lazy: page(() => import('./views/platform/PlatformLogin')),
  },
  {
    path: '/platform',
    loader: () => (isPlatformLoggedIn() ? null : redirect('/platform/login')),
    lazy: page(() => import('./views/platform/PlatformLayout')),
    children: [
      { index: true, lazy: page(() => import('./views/platform/TenantList')) },
    ],
  },
  {
    path: '/login',
    // Logged-in users have nothing to do on the login page.
    loader: () => (isLoggedIn() ? redirect('/') : null),
    lazy: page(() => import('./views/auth/Login')),
  },
  {
    path: '/',
    loader: () => (isLoggedIn() ? null : redirect('/login')),
    lazy: page(() => import('./layouts/AppShell')),
    children: [
      { index: true, lazy: page(() => import('./views/dashboard/Dashboard')) },
      { path: 'appointments', lazy: page(() => import('./views/appointment/AppointmentList')) },
      { path: 'boarding', lazy: page(() => import('./views/boarding/BoardingList')) },
      { path: 'pets', lazy: page(() => import('./views/pet/PetList')) },
      { path: 'members', lazy: page(() => import('./views/member/MemberList')) },
      { path: 'inventory', lazy: page(() => import('./views/inventory/InventoryList')) },
      { path: 'settlements', lazy: page(() => import('./views/settlement/SettlementList')) },
      { path: 'staff', lazy: page(() => import('./views/staff/StaffView')) },
      { path: 'analytics', lazy: page(() => import('./views/analytics/AnalyticsView')) },
      { path: 'settings', lazy: page(() => import('./views/setting/SettingView')) },
    ],
  },
])
