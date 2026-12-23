<script setup lang="ts">
import { useI18n } from '../i18n'
const { tr } = useI18n()
</script>
<template>
  <section class="page narrow">
    <div class="card invite-accept not-found">
      <p class="eyebrow">404</p>
      <h1>{{ tr('notFoundTitle') }}</h1>
      <p>{{ tr('notFoundDesc') }}</p>
      <RouterLink class="primary wide" to="/home">{{ tr('backToHome') }}</RouterLink>
    </div>
  </section>
</template>
