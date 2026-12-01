<script setup lang="ts">
import { useI18n } from '../i18n'
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
// onConfirm is declared as a prop (still bound with @confirm) so the dialog can
// await it: while it runs both actions are disabled, so a double tap cannot
// confirm twice and Esc cannot close a dialog whose action is in flight.
const props = defineProps<{ open:boolean; title:string; description?:string; danger?:boolean; busy?:boolean; error?:string; confirmLabel?:string; confirmDisabled?:boolean; onConfirm?:() => unknown }>()
const emit=defineEmits<{ cancel:[] }>()
const { tr }=useI18n()
const dialog = ref<HTMLDialogElement>()
const running = ref(false)
const pending = computed(() => props.busy || running.value)
const id = useId()
let previousFocus: HTMLElement | undefined
watch(() => props.open, async open => {
  if (open) {
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
    await nextTick()
    dialog.value?.showModal()
    dialog.value?.querySelector<HTMLElement>('[autofocus]')?.focus()
  } else {
    dialog.value?.close()
    previousFocus?.focus()
    previousFocus = undefined
  }
}, { immediate: true })
onBeforeUnmount(() => { dialog.value?.close(); previousFocus?.focus() })
async function confirm() {
  if (pending.value || props.confirmDisabled) return
  running.value = true
  try { await props.onConfirm?.() } finally { running.value = false }
}
function cancel() { if (!pending.value) emit('cancel') }
</script>
<template><Teleport to="body"><dialog v-if="open" ref="dialog" class="modal-backdrop confirm-dialog-backdrop" :aria-labelledby="`${id}-title`" :aria-describedby="description?`${id}-description`:undefined" :aria-busy="pending" @cancel.prevent="cancel" @click.self="cancel"><section class="confirm-dialog"><h2 :id="`${id}-title`">{{title}}</h2><p v-if="description" :id="`${id}-description`">{{description}}</p><slot /><p v-if="error" class="form-error" role="alert">{{error}}</p><div class="form-actions"><button type="button" class="ghost" :disabled="pending" :autofocus="danger" @click="cancel">{{tr('cancel')}}</button><button type="button" class="primary" :class="{danger}" :disabled="pending||confirmDisabled" :autofocus="!danger" @click="confirm">{{pending?tr('processing'):confirmLabel||(danger?tr('delete'):tr('confirm'))}}</button></div></section></dialog></Teleport></template>
