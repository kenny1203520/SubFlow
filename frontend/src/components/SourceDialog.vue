<script setup lang="ts">
import { useI18n } from '../i18n'
import { currencyLabel } from '../currency'
import { timezoneLabel } from '../timezone'
import { useId } from 'vue'
import BaseDialog from './BaseDialog.vue'
defineProps<{open:boolean;kind:'expenses'|'incomes'|'subscriptions';group?:{id:string;name:string;currency:string;timezone:string};currency:string}>()
const emit=defineEmits<{close:[]}>();const {tr,locale}=useI18n();const titleId=useId()
</script>
<template><BaseDialog :open="open" :aria-labelledby="titleId" @close="emit('close')"><section class="source-dialog"><header><h2 :id="titleId">{{tr('source')}}</h2><button class="icon-button" :aria-label="tr('close')" @click="emit('close')" type="button">×</button></header><div class="source-dialog-body"><template v-if="group"><strong>{{group.name}}</strong><span>{{currencyLabel(currency,locale)}} · {{timezoneLabel(group.timezone)}}</span><RouterLink class="primary" :to="`/groups/${group.id}/${kind}`" @click="emit('close')">{{tr('openGroup')}}</RouterLink></template><template v-else><strong>{{tr('privateRecord')}}</strong><span>{{currencyLabel(currency,locale)}}</span></template></div></section></BaseDialog></template>
