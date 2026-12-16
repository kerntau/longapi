<template>
  <div class="hero-art">
    <svg viewBox="0 0 480 420" fill="none" aria-hidden="true" class="absolute inset-0 size-full">
      <g stroke="currentColor" stroke-width="0.8" opacity=".22">
        <ellipse cx="240" cy="210" rx="244" ry="104" transform="rotate(-28 240 210)" />
        <circle cx="240" cy="210" r="180" stroke-dasharray="2 6" />
      </g>
      <circle cx="60" cy="210" r="4" fill="currentColor" />
      <circle cx="420" cy="210" r="3" fill="currentColor" />
      <path class="spark" fill="currentColor" d="M363 45q2 17 17 19-15 2-17 19-2-17-17-19 15-2 17-19Z" />
      <path class="spark" fill="currentColor" d="M113 320q1 10 10 11-9 1-10 11-1-10-10-11 9-1 10-11Z" />
    </svg>
    <button
      type="button"
      class="mascot relative w-[64%] rounded-full focus-visible:outline-offset-4"
      :class="{ jumping }"
      :aria-label="t('home.playMascot')"
      @click="jumping = true"
      @animationend.self="jumping = false"
    >
      <span class="floating relative block">
        <img :src="siteLogo || '/logo.svg'" class="aspect-square w-full object-contain" alt="" draggable="false" />
        <svg
          v-if="withMask && siteLogo === '/nailong.png'"
          viewBox="0 0 1200 1200"
          class="sleep-mask pointer-events-none absolute inset-0 size-full"
          aria-hidden="true"
        >
          <g transform="rotate(15 670 553)">
            <path d="M60 544Q160 486 263 512" fill="none" stroke="#443936" stroke-width="55" />
            <path d="M155 522C158 332 301 270 461 289Q700 325 889 327C1030 331 1125 408 1116 562C1108 722 1046 800 914 782C785 766 829 627 730 622C634 616 606 804 389 787C244 775 150 682 155 522Z" fill="#302c30" stroke="#564a4a" stroke-width="15" />
            <path d="M287 520q93 122 205 0m358-2q55 94 132 2" fill="none" stroke="#fff4d8" stroke-width="26" stroke-linecap="round" />
            <path d="M666 394q-27 84 63 87a60 60 0 1 1-63-87" fill="#ffcf69" />
          </g>
        </svg>
      </span>
      <span v-if="jumping" aria-hidden="true" class="heart">♥</span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'

defineProps<{ siteLogo: string; withMask?: boolean }>()

const { t } = useI18n()
const jumping = ref(false)
</script>

<style scoped>
.sleep-mask {
  opacity: var(--mask-opacity, 0);
  transform: translateY(var(--mask-lift, -28%));
  @apply motion-safe:transition-all motion-safe:duration-300;
}

.hero-art {
  @apply relative grid shrink-0 place-items-center;
  aspect-ratio: 8 / 7;
}

.hero-art img {
  filter: drop-shadow(0 18px 20px rgb(0 0 0 / 12%));
}

.heart {
  @apply pointer-events-none absolute right-0 top-0 text-3xl text-rose-400 md:text-5xl;
}

.jumping {
  animation: hop 720ms both;
}

@media (prefers-reduced-motion: no-preference) {
  .floating { animation: float 4s ease-in-out infinite; }
  .heart { animation: heart 720ms ease-out both; }
  .spark {
    transform-box: fill-box;
    transform-origin: center;
    animation: sparkle 2.8s ease-in-out infinite alternate;
  }
  .spark:last-child { animation-delay: -2.8s; }
}

@keyframes float {
  0%, 100% { transform: translateY(3%) rotate(-4deg); }
  50% { transform: translateY(-5%) rotate(4deg); }
}

@keyframes sparkle {
  from { transform: scale(0.62) rotate(-16deg); opacity: 0.45; }
  to { transform: scale(1.15) rotate(16deg); color: #ffc451; }
}

@keyframes hop {
  12% { transform: translateY(4%) scale(1.05, 0.92); }
  42% { transform: translateY(-22%) rotate(-13deg); }
  73% { transform: translateY(3%) scale(1.04, 0.95); }
  88% { transform: translateY(-4%) rotate(3deg); }
}

@keyframes heart {
  from { transform: translate(-60%, 80%) scale(0.3); opacity: 0; }
  40% { opacity: 1; }
  to { transform: translate(45%, -70%) rotate(14deg); opacity: 0; }
}

@media (prefers-reduced-motion: reduce) {
  .jumping { animation-name: feedback; }
  @keyframes feedback {
    50% { opacity: 0.9; }
  }
}
</style>
