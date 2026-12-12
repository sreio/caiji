<script setup lang="ts">
import { onMounted, onUnmounted, watch, ref } from 'vue';
import { init, use, type ECharts } from 'echarts/core';
import { BarChart, LineChart } from 'echarts/charts';
import { GridComponent, TooltipComponent, LegendComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
use([BarChart, LineChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer]);
const props = defineProps<{
  labels: string[];
  values: (number | null)[];
  label: string;
  other?: number[];
  lines?: boolean;
}>();
const emit = defineEmits<{ pick: [index: number] }>();
const el = ref<HTMLElement>();
let chart: ECharts | undefined, observer: ResizeObserver;
function render() {
  const series = (name: string, data: (number | null)[], color: string) => ({
    name,
    type: props.lines ? 'line' : 'bar',
    data,
    barMaxWidth: 58,
    itemStyle: { color, borderRadius: [4, 4, 0, 0] },
    symbolSize: 6
  });
  chart?.setOption(
    {
      animationDuration: 220,
      tooltip: { trigger: 'axis', renderMode: 'richText' },
      legend: { show: !!props.other, right: 0, top: 0 },
      grid: { left: 40, right: 12, bottom: 36, top: props.other ? 48 : 20 },
      xAxis: {
        type: 'category',
        data: props.labels,
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: '#627074', hideOverlap: true }
      },
      yAxis: { type: 'value', minInterval: 1, splitLine: { lineStyle: { color: '#e9eeef' } } },
      series: [
        series(props.label, props.values, '#00776b'),
        ...(props.other ? [series('随机均值', props.other, '#aebbc5')] : [])
      ]
    },
    true
  );
}
onMounted(() => {
  chart = init(el.value!);
  chart.on('click', (e) => emit('pick', e.dataIndex));
  observer = new ResizeObserver(() => chart?.resize());
  observer.observe(el.value!);
  render();
});
watch(() => [props.values, props.labels, props.other, props.lines], render);
onUnmounted(() => {
  observer?.disconnect();
  chart?.dispose();
});
</script>
<template><div class="chart" ref="el" role="img" :aria-label="label + '，下方可读数据明细'"></div></template>
