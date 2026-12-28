<template>
  <div class="inline-flex max-w-full flex-wrap gap-0.5 rounded-lg border bg-muted/40 p-0.5" role="group" :aria-label="label">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      class="inline-flex min-h-8 items-center gap-1.5 whitespace-nowrap rounded-md px-3 text-xs font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-foreground"
      :class="option.value === model ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
      :aria-pressed="option.value === model"
      @click="model = option.value"
    >
      <component :is="option.icon" v-if="option.icon" class="h-3.5 w-3.5" aria-hidden="true" />
      {{ option.label }}
    </button>
  </div>
</template>

<script setup lang="ts" generic="T extends string">
import type { Component } from 'vue'

defineProps<{ options: Array<{ value: T; label: string; icon?: Component }>; label: string }>()
const model = defineModel<T>({ required: true })
</script>
