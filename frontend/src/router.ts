import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { scrollBehavior } from './scrollBehavior'
import { pb } from './pocketbase'
import AuthView from './views/AuthView.vue'
import DashboardView from './views/DashboardView.vue'
import GroupsView from './views/GroupsView.vue'
import MembersView from './views/MembersView.vue'
import GroupAuditView from './views/GroupAuditView.vue'
import GroupRolesView from './views/GroupRolesView.vue'
import SubscriptionsView from './views/SubscriptionsView.vue'
import IncomesView from './views/IncomesView.vue'
import ExpensesView from './views/ExpensesView.vue'
import ProfileView from './views/ProfileView.vue'
import InviteView from './views/InviteView.vue'
import GroupWorkspaceView from './views/GroupWorkspaceView.vue'
import AdminView from './views/AdminView.vue'
import AboutView from './views/AboutView.vue'
import SetupView from './views/SetupView.vue'
import ShareView from './views/ShareView.vue'
import ShareManagerView from './views/ShareManagerView.vue'
import PersonalLedgerView from './views/PersonalLedgerView.vue'
import GroupLedgerView from './views/GroupLedgerView.vue'
import NotificationCenterView from './views/NotificationCenterView.vue'
import HomeView from './views/HomeView.vue'
import MoreView from './views/MoreView.vue'
import NotFoundView from './views/NotFoundView.vue'
import ChatWebView from './views/ChatWebView.vue'

export const routes: RouteRecordRaw[] = [
  { path: '/setup', name: 'setup', component: SetupView, meta: { public: true } },
  { path: '/auth', name: 'auth', component: AuthView, meta: { public: true } },
  { path: '/auth/reset-password', name: 'auth-reset-password', component: AuthView, meta: { public: true } },
  { path: '/auth/confirm-email-change', name: 'auth-confirm-email-change', component: AuthView, meta: { public: true } },
  { path: '/share/:token', name: 'share', component: ShareView, meta: { public: true } },
  // Opened from a chat, with its own token instead of a login.
  { path: '/chat-web', name: 'chat-web', component: ChatWebView, meta: { public: true, standalone: true } },
  { path: '/invite/:token', name: 'invite', component: InviteView },
  { path: '/', redirect: { name: 'home' } },
  { path: '/home', name: 'home', component: HomeView },
  { path: '/more', name: 'more', component: MoreView },
  { path: '/overview', name: 'dashboard', component: DashboardView },
  { path: '/groups', name: 'groups', component: GroupsView },
  {
    path: '/groups/:groupId', component: GroupWorkspaceView,
    children: [
      { path: '', redirect: { name: 'group-overview' } },
      { path: 'overview', name: 'group-overview', component: DashboardView },
      { path: 'ledger', name: 'group-ledger', component: GroupLedgerView },
      { path: 'expenses', name: 'group-expenses', component: ExpensesView },
      { path: 'incomes', name: 'group-incomes', component: IncomesView },
      { path: 'subscriptions', name: 'group-subscriptions', component: SubscriptionsView },
      { path: 'members', name: 'group-members', component: MembersView },
      { path: 'roles', name: 'group-roles', component: GroupRolesView },
      { path: 'audit', name: 'group-audit', component: GroupAuditView },
      { path: 'settings', name: 'group-settings', component: GroupsView },
      { path: 'share', name: 'group-share', component: ShareManagerView },
    ],
  },
  { path: '/personal', name: 'personal-ledger', component: PersonalLedgerView },
  { path: '/personal/incomes', name: 'personal-incomes', component: IncomesView },
  { path: '/personal/expenses', name: 'personal-expenses', component: ExpensesView },
  { path: '/personal/subscriptions', name: 'personal-subscriptions', component: SubscriptionsView },
  { path: '/personal/share', name: 'personal-share', component: ShareManagerView },
  { path: '/members', redirect: { name: 'groups' } },
  { path: '/subscriptions', redirect: { name: 'personal-subscriptions' } },
  { path: '/expenses', redirect: { name: 'personal-expenses' } },
  { path: '/profile', name: 'profile', component: ProfileView },
  { path: '/notifications', name: 'notifications', component: NotificationCenterView },
  { path: '/about', name: 'about', component: AboutView },
  { path: '/admin', name: 'admin', component: AdminView },
  { path: '/admin/:section(settings|users|roles|audit|notification-emails|chatbot)', name: 'admin-section', component: AdminView },
  { path: '/:pathMatch(.*)*', name: 'not-found', component: NotFoundView },
]

export const router = createRouter({ history: createWebHistory(), routes, scrollBehavior })
router.beforeEach(async to => {
  if (to.name === 'setup') return true
  if (!to.meta.public && !pb.authStore.isValid) return { name: 'auth', query: { redirect: to.fullPath } }
  if (to.name === 'auth' && pb.authStore.isValid) return to.query.redirect ? String(to.query.redirect) : { name: 'home' }
  if (String(to.path).startsWith('/admin')) {
    // Only a definite answer denies access. A network or server hiccup lets the
    // page load so AdminView can show its own error and retry, instead of
    // silently bouncing an administrator to /home.
    try {
      const response = await fetch('/api/subflow/v1/system/access', { headers: { Authorization: `Bearer ${pb.authStore.token}` } })
      if (response.status === 401 || response.status === 403) return { name: 'home', query: { denied: 'admin' } }
      if (!response.ok) return true
      const body = await response.json()
      const permissions: string[] = body?.data?.permissions || []
      if (!permissions.some(value => value.startsWith('system.'))) return { name: 'home', query: { denied: 'admin' } }
    } catch { return true }
  }
  return true
})
