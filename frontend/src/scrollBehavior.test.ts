import { describe, expect, it } from 'vitest'
import type { RouteLocationNormalized } from 'vue-router'
import { scrollBehavior } from './scrollBehavior'

const route = (path: string, hash = '') => ({ path, hash }) as RouteLocationNormalized

describe('router scroll behavior', () => {
  it('restores the saved position on back and forward', () => {
    expect(scrollBehavior(route('/groups'), route('/home'), { left: 0, top: 640 })).toEqual({ left: 0, top: 640 })
  })

  it('scrolls to a hash target', () => {
    expect(scrollBehavior(route('/about', '#licenses'), route('/home'), null)).toEqual({ el: '#licenses' })
  })

  it('keeps the position when only the query of the same page changes', () => {
    expect(scrollBehavior(route('/dashboard'), route('/dashboard'), null)).toBe(false)
  })

  it('never treats the chat page fragment as a scroll target', () => {
    const chat = { path: '/chat-web', hash: '#code=x', meta: { standalone: true } } as unknown as RouteLocationNormalized
    expect(scrollBehavior(chat, route('/'), null)).toEqual({ top: 0 })
  })

  it('starts a new page at the top', () => {
    expect(scrollBehavior(route('/groups'), route('/dashboard'), null)).toEqual({ top: 0 })
  })
})
