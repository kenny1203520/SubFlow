import type { RouterScrollBehavior } from 'vue-router'

// Back/forward restores the saved position and a hash scrolls to its target.
// A query-only change on the same page (month, date, filters, paging) keeps
// the reader where they are; any other navigation starts at the top.
export const scrollBehavior: RouterScrollBehavior = (to, from, savedPosition) => {
  if (savedPosition) return savedPosition
  // The chat page's fragment carries its sign-in values, not an element id.
  if (to.meta?.standalone) return { top: 0 }
  if (to.hash) return { el: to.hash }
  if (to.path === from.path) return false
  return { top: 0 }
}
