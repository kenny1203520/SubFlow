<script setup lang="ts">
import { useI18n } from '../i18n'
import { computed, ref, useId } from 'vue'
import BaseDialog from './BaseDialog.vue'
// onConfirm is declared as a prop (still bound with @confirm) so the dialog can
// await it: while it runs both actions are disabled, so a double tap cannot
// confirm twice and Esc cannot close a dialog whose action is in flight.
const props = defineProps<{ open:boolean; title:string; description?:string; danger?:boolean; busy?:boolean; error?:string; confirmLabel?:string; confirmDisabled?:boolean; onConfirm?:() => unknown }>()
const emit=defineEmits<{ cancel:[] }>()
const { tr }=useI18n()
const running = ref(false)
const pending = computed(() => props.busy || running.value)
const id = useId()
async function confirm() {
  if (pending.value || props.confirmDisabled) return
  running.value = true
  try { await props.onConfirm?.() } finally { running.value = false }
}
function cancel() { if (!pending.value) emit('cancel') }
</script>
<template><BaseDialog :open="open" :dismissible="!pending" :aria-labelledby="`${id}-title`" :aria-describedby="description?`${id}-description`:undefined" :aria-busy="pending" @close="cancel"><section class="confirm-dialog"><h2 :id="`${id}-title`">{{title}}</h2><p v-if="description" :id="`${id}-description`">{{description}}</p><slot /><p v-if="error" class="form-error" role="alert">{{error}}</p><div class="form-actions"><button type="button" class="ghost" :disabled="pending" :data-initial-focus="danger" @click="cancel">{{tr('cancel')}}</button><button type="button" class="primary" :class="{danger}" :disabled="pending||confirmDisabled" :data-initial-focus="!danger" @click="confirm">{{pending?tr('processing'):confirmLabel||(danger?tr('delete'):tr('confirm'))}}</button></div></section></BaseDialog></template>
