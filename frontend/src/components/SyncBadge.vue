<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '../i18n'
import { localizeErrorCode } from '../api/errorMessage'

const props = defineProps<{ pendingSync?: boolean; syncError?: string }>()
const { tr } = useI18n()
const reason = computed(() => props.syncError ? localizeErrorCode(props.syncError, tr) : '')
</script>

<template>
  <span v-if="props.syncError" class="sync-badge sync-badge-error" :title="tr('syncErrorBadgeHelp', { reason })">⚠ {{ tr('syncErrorBadge') }}</span>
  <span v-else-if="props.pendingSync" class="sync-badge sync-badge-pending" :title="tr('pendingSyncBadgeHelp')">☁︎/ {{ tr('pendingSyncBadge') }}</span>
</template>
