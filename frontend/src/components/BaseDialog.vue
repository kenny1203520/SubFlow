<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
// A native modal <dialog>: showModal() makes the rest of the page inert (focus
// trap) and turns Escape into a `cancel` event. Callers name it through
// aria-labelledby / aria-label, which fall through to the <dialog>.
defineOptions({ inheritAttrs: false })
const props = withDefaults(defineProps<{ open: boolean; dismissible?: boolean }>(), { dismissible: true })
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
let previousFocus: HTMLElement | undefined
function restoreFocus() { previousFocus?.focus(); previousFocus = undefined }
watch(() => props.open, async open => {
  if (open) {
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
    await nextTick()
    if (!dialog.value?.open) dialog.value?.showModal()
    dialog.value?.querySelector<HTMLElement>('[data-initial-focus]')?.focus()
  } else {
    dialog.value?.close()
    restoreFocus()
  }
}, { immediate: true })
onBeforeUnmount(() => { dialog.value?.close(); restoreFocus() })
function dismiss() { if (props.dismissible) emit('close') }
</script>
<template><Teleport to="body"><dialog v-if="open" ref="dialog" class="modal-backdrop confirm-dialog-backdrop" aria-modal="true" v-bind="$attrs" @cancel.prevent="dismiss" @click.self="dismiss"><slot /></dialog></Teleport></template>
