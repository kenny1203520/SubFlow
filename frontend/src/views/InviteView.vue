<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useWorkspaceStore } from '../stores/workspace'
import { useI18n } from '../i18n'

type InviteState = 'idle' | 'pending' | 'done' | 'invalid' | 'wrong-account'

const route = useRoute()
const router = useRouter()
const workspace = useWorkspaceStore()
const { tr } = useI18n()
const state = ref<InviteState>('idle')
const error = ref('')
let redirect: ReturnType<typeof setTimeout> | undefined

async function accept() {
  if (state.value === 'pending' || state.value === 'done') return
  state.value = 'pending'
  error.value = ''
  if (await workspace.acceptInvitation(String(route.params.token))) {
    state.value = 'done'
    redirect = setTimeout(() => void router.push('/'), 700)
    return
  }
  // The backend answers an unknown, used, revoked or expired token with
  // not_found/conflict and an invitation for another email with forbidden.
  const code = workspace.errorCode
  if (code === 'not_found' || code === 'conflict') state.value = 'invalid'
  else if (code === 'forbidden') state.value = 'wrong-account'
  else { state.value = 'idle'; error.value = workspace.localizedError }
}
onBeforeUnmount(() => { if (redirect) clearTimeout(redirect) })
</script>
<template>
    <section class="page narrow">
        <div v-if="state === 'invalid' || state === 'wrong-account'" class="card invite-accept" role="alert">
            <p class="eyebrow">{{ tr('invitation') }}</p>
            <h1>{{ state === 'invalid' ? tr('inviteInvalidTitle') : tr('inviteWrongAccountTitle') }}</h1>
            <p>{{ state === 'invalid' ? tr('inviteInvalidDesc') : tr('inviteWrongAccountDesc') }}</p>
            <RouterLink class="primary wide" to="/">{{ tr('backToHome') }}</RouterLink>
        </div>
        <div v-else class="card invite-accept">
            <p class="eyebrow">{{ tr('invitation') }}</p>
            <h1>{{ tr('joinGroup') }}</h1>
            <p>{{ tr('inviteDesc') }}</p>
            <button class="primary wide" :disabled="state === 'pending' || state === 'done'" :aria-busy="state === 'pending'" type="button" @click="accept">
                {{ state === 'done' ? tr('joined') : state === 'pending' ? tr('processing') : tr('acceptInvitation') }}
            </button>
            <p v-if="error" class="form-error" role="alert">{{ error }}</p>
        </div>
    </section>
</template>
