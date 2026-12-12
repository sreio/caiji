<script setup lang="ts">
import { pad, type Game, type Line, type Draw } from './domain';
const props = defineProps<{
  row: Pick<Line, 'Front' | 'Back'>;
  game?: Game;
  match?: Draw | null;
  mode?: string;
}>();
function style(n: number, i: number, back: boolean) {
  const d = props.match;
  if (!d) return '';
  if (back) return d.Back.includes(n) ? 'hit' : 'miss';
  if (d.Back?.length) return d.Front.includes(n) ? 'hit' : 'miss';
  if (props.mode && props.mode !== 'single')
    return d.Front.filter((v) => v === n).length > props.row.Front.slice(0, i).filter((v) => v === n).length
      ? 'hit'
      : 'miss';
  return d.Front[i] === n ? 'hit' : 'miss';
}
</script>
<template>
  <div
    class="balls"
    :aria-label="row.Front.join(' ') + (row.Back?.length ? ' 加 ' + row.Back.join(' ') : '')"
  >
    <span class="zone"
      ><span v-for="(n, i) in row.Front" :key="i" class="ball" :class="style(n, i, false)">{{
        row.Back?.length ? pad(n) : n
      }}</span></span
    >
    <span v-if="row.Back?.length" class="zone back"
      ><span v-for="(n, i) in row.Back" :key="i" class="ball" :class="style(n, i, true)">{{
        pad(n)
      }}</span></span
    >
  </div>
</template>
