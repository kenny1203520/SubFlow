import { computed, readonly, ref } from 'vue'

// Chrome/Edge-only event; not part of lib.dom yet.
interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>
  readonly userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>
}
type WebInstallNavigator = Navigator & { install?: () => Promise<unknown> }

// Module-level singleton: the browser fires beforeinstallprompt once, often
// before any component that wants the button has mounted.
const deferred = ref<BeforeInstallPromptEvent>()
const installed = ref(false)
const installing = ref(false)
let listening = false

const supportsWebInstall = () => typeof (globalThis.navigator as WebInstallNavigator | undefined)?.install === 'function'
const standalone = () => typeof window !== 'undefined' && (window.matchMedia?.('(display-mode: standalone)').matches || (navigator as { standalone?: boolean }).standalone === true)

function listen() {
  if (listening || typeof window === 'undefined') return
  listening = true
  installed.value = standalone()
  window.addEventListener('beforeinstallprompt', event => {
    event.preventDefault()
    deferred.value = event as BeforeInstallPromptEvent
  })
  window.addEventListener('appinstalled', () => { installed.value = true; deferred.value = undefined })
}

export function usePwaInstall() {
  listen()
  const canInstall = computed(() => !installed.value && (supportsWebInstall() || !!deferred.value))

  // Must be called straight from a click handler to keep transient activation.
  async function install(): Promise<'accepted' | 'dismissed' | 'unavailable'> {
    if (installing.value || !canInstall.value) return 'unavailable'
    installing.value = true
    try {
      if (supportsWebInstall()) {
        await (navigator as WebInstallNavigator).install!()
        installed.value = true
        return 'accepted'
      }
      const event = deferred.value
      if (!event) return 'unavailable'
      deferred.value = undefined // single-use event
      await event.prompt()
      const { outcome } = await event.userChoice
      if (outcome === 'accepted') installed.value = true
      return outcome
    } catch (error) {
      if ((error as Error)?.name === 'AbortError') return 'dismissed'
      throw error
    } finally {
      installing.value = false
    }
  }

  return { canInstall, installed: readonly(installed), installing: readonly(installing), install }
}

// Test hook: reset module state between specs.
export function resetPwaInstallForTests() { deferred.value = undefined; installed.value = false; installing.value = false }
