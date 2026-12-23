// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resetPwaInstallForTests, usePwaInstall } from './pwaInstall'

function fireInstallPrompt(outcome: 'accepted' | 'dismissed') {
  const event = Object.assign(new Event('beforeinstallprompt', { cancelable: true }), {
    prompt: vi.fn(async () => {}),
    userChoice: Promise.resolve({ outcome }),
  })
  window.dispatchEvent(event)
  return event
}

describe('usePwaInstall', () => {
  beforeEach(() => resetPwaInstallForTests())

  it('stays hidden until the browser offers an install prompt', () => {
    expect(usePwaInstall().canInstall.value).toBe(false)
  })

  it('captures the prompt, suppresses the mini-infobar and installs once', async () => {
    const { canInstall, install } = usePwaInstall()
    const event = fireInstallPrompt('accepted')
    expect(event.defaultPrevented).toBe(true)
    expect(canInstall.value).toBe(true)
    expect(await install()).toBe('accepted')
    expect(event.prompt).toHaveBeenCalledOnce()
    expect(canInstall.value).toBe(false)
  })

  it('keeps no stale prompt after the user dismisses it', async () => {
    const { canInstall, install } = usePwaInstall()
    fireInstallPrompt('dismissed')
    expect(await install()).toBe('dismissed')
    expect(canInstall.value).toBe(false)
  })

  it('hides after appinstalled', () => {
    const { canInstall } = usePwaInstall()
    fireInstallPrompt('accepted')
    window.dispatchEvent(new Event('appinstalled'))
    expect(canInstall.value).toBe(false)
  })
})
