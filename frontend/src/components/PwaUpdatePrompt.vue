<script setup lang="ts">
import { useRegisterSW } from 'virtual:pwa-register/vue'
import { useI18n } from '../i18n'
import { usePwaInstall } from '../pwaInstall'

const { tr } = useI18n()
const { needRefresh, offlineReady, updateServiceWorker } = useRegisterSW()
const { canInstall, installing, install } = usePwaInstall()

function dismiss() { needRefresh.value = false; offlineReady.value = false }
async function installApp() {
  try { if ((await install()) !== 'dismissed') dismiss() } catch { /* the More page keeps the install entry */ }
}
</script>

<template>
  <div v-if="needRefresh || offlineReady" class="pwa-update-prompt">
    <span>{{ needRefresh ? tr('pwaUpdateAvailable') : tr('pwaOfflineReady') }}</span>
    <button v-if="needRefresh" class="primary" @click="updateServiceWorker()" type="button">{{ tr('pwaReload') }}</button>
    <button v-else-if="canInstall" class="primary" :aria-disabled="installing" @click="installApp" type="button">{{ tr('pwaInstall') }}</button>
    <button class="ghost" @click="dismiss" type="button">{{ tr('close') }}</button>
  </div>
</template>
