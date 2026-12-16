<template>
  <span>{{ t('home.heroLead') }}<br v-if="stacked" />{{ t('home.heroFocus') }}<span class="charge" aria-hidden="true">
    <i v-for="n in 4" :key="n"></i>
  </span></span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ stacked?: boolean }>()
const { t } = useI18n()
</script>

<style scoped>
.charge {
  @apply relative inline-flex -rotate-6;
  margin-left: 0.19em;
  vertical-align: 0.04em;
  padding: 0.055em;
  gap: 0.045em;
  border: 0.052em solid;
  border-radius: 0.13em;
}

.charge::after {
  content: '';
  position: absolute;
  inset: 28% -0.14em 28% auto;
  width: 0.065em;
  background: currentColor;
  border-radius: 0 1em 1em 0;
}

.charge i {
  width: 0.15em;
  height: 0.37em;
  border-radius: 0.03em;
  background: #ffc451;
}

@media (prefers-reduced-motion: no-preference) {
  .charge i { animation: charge 4s ease-out infinite; }
  .charge i:nth-child(2) { animation-delay: 140ms; }
  .charge i:nth-child(3) { animation-delay: 280ms; }
  .charge i:nth-child(4) { animation-delay: 420ms; }
}

@keyframes charge {
  0%, 18%, 100% { opacity: 1; }
  8% { opacity: 0.16; }
}
</style>
