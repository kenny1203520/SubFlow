<script setup lang="ts">
import { useI18n } from '../i18n'
import { timezoneLabel } from '../timezone'
import { useId } from 'vue'
import BaseDialog from './BaseDialog.vue'
defineProps<{ open:boolean; savedTimezone:string; currentTimezone:string }>()
const emit=defineEmits<{ update:[]; later:[] }>()
const { tr }=useI18n()
const id=useId()
</script>
<template><BaseDialog :open="open" role="alertdialog" :aria-labelledby="`${id}-title`" :aria-describedby="`${id}-description`" @close="emit('later')"><section class="confirm-dialog timezone-mismatch-dialog">
  <h2 :id="`${id}-title`">{{tr('timezoneMismatchTitle')}}</h2>
  <p :id="`${id}-description`">{{tr('timezoneMismatchSaved',{timezone:timezoneLabel(savedTimezone)})}}</p>
  <p>{{tr('timezoneMismatchCurrent',{timezone:timezoneLabel(currentTimezone)})}}</p>
  <div class="form-actions"><button class="ghost" @click="emit('later')" type="button">{{tr('later')}}</button><button class="primary" data-initial-focus @click="emit('update')" type="button">{{tr('updateTimezone')}}</button></div>
</section></BaseDialog></template>
