<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watchEffect } from "vue";
import { center, forecast, locations, paint, scales, side, windName, type Layer, type Place } from "./weather-grid";

const props = defineProps<{ destination: string; demo: boolean; changed: boolean }>();
defineEmits<{ edit: [] }>();
const names: Record<Layer, string> = { wind:"风速风向", rain:"降水", temp:"气温" };
const layer = ref<Layer>("temp");
const slot = ref(0);
const places = ref<Place[]>([]);
const selected = ref<Place>();
const data = shallowRef<Awaited<ReturnType<typeof forecast>>>();
const canvas = ref<HTMLCanvasElement>();
const error = ref("");
const busy = ref(false);
const tileError = ref(false);
const now = ref(Date.now());
const frame = computed(() => data.value?.frames[slot.value]);
const city = computed(() => frame.value?.samples[center]);
const scale = computed(() => scales[layer.value]);
const stale = computed(() => data.value && Math.abs(now.value / 1000 - data.value.timestamp) > 3600);
const format = (n: number | null, unit: string) => n === null ? "未知" : n + " " + unit;
const placeLabel = (p: Place) => [...new Set([p.name,p.admin2,p.admin1,p.country].filter(Boolean))].join(" · ");
const cityQuery = computed(() => props.destination.replace(/^.{2,6}省/, "").replace(/市$/, ""));
let controller: AbortController | undefined;
let ticker: number | undefined;
onBeforeUnmount(() => {
  controller?.abort();
  window.clearInterval(ticker);
});
watchEffect(() => {
  if (canvas.value && frame.value) paint(canvas.value, frame.value.samples, layer.value);
}, { flush:"post" });

async function load(place?: Place) {
  if (props.demo || props.changed || !props.destination || busy.value) return;
  busy.value = true;
  tileError.value = false;
  error.value = "";
  data.value = undefined;
  selected.value = place;
  slot.value = 0;
  controller = new AbortController();
  const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(18000)]);
  try {
    if (!place) {
      places.value = await locations(cityQuery.value, signal);
      if (!places.value.length) {
        error.value = "没有找到匹配地点。请在出行约束中填写一个城市名。";
        return;
      }
      if (places.value.length > 1) return;
      selected.value = places.value[0];
    }
    data.value = await forecast(selected.value!, signal);
    now.value = Date.now();
    window.clearInterval(ticker);
    ticker = window.setInterval(() => { now.value = Date.now(); }, 60000);
  } catch (e) {
    error.value = e instanceof Error && e.message.startsWith("天气服务") ? e.message :
      "天气数据暂不可用。请检查网络或稍后重试。";
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <section class="weather-panel">
    <div class="weather-head">
      <div><small>目的地天气</small><h2>{{ selected?.name || destination || "尚未选择目的地" }}</h2></div>
      <button v-if="data" class="refresh" @click="load(selected)">刷新</button>
    </div>
    <p v-if="demo">演示模式不联网，请使用真实模型模式查看地图。</p>
    <template v-else-if="!destination || changed">
      <p>{{ changed ? "目的地已修改，请先保存，再查看新地点的预报。" : "请在出行约束中填写并保存一个目的地城市。" }}</p>
      <button class="load" @click="$emit('edit')">前往出行约束</button>
    </template>
    <template v-else>
      <p v-if="busy" role="status">正在获取{{ selected ? "天气网格" : "匹配地点" }}…</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <template v-if="!busy && !data">
        <div v-if="places.length > 1 && !selected" class="places">
          <p>请选择目的地所在地区</p>
          <button v-for="p in places" :key="p.longitude + ':' + p.latitude" @click="load(p)">{{ placeLabel(p) }}</button>
        </div>
        <button v-else class="load" @click="load(selected)">{{ error ? "重新查询" : "查看当前及未来 24 小时" }}</button>
        <p class="fine">查询会向 Open-Meteo 发送城市名和附近网格坐标，向 OpenStreetMap 请求当地底图。不会发送聊天记录。</p>
      </template>
      <template v-if="data && selected && frame && city">
        <p class="region">{{ placeLabel(selected) }}
          <button v-if="places.length > 1" @click="data = undefined; selected = undefined">重选地区</button>
        </p>
        <div class="weather-switch">
          <button v-for="(name,key) in names" :key="key" :aria-pressed="layer===key" @click="layer=key">{{ name }}</button>
        </div>
        <p v-if="stale" role="alert">数据时间异常或已超过一小时，请刷新后再参考。</p>
        <div class="weather-map">
          <img v-for="tile in data.tiles" :key="tile.url" :src="tile.url" :style="{left:tile.left,top:tile.top}"
            referrerpolicy="origin" alt="" @error="tileError=true" />
          <canvas ref="canvas" width="160" height="160" :aria-label="selected.name + names[layer] + '估算分布'"></canvas>
          <svg v-if="layer==='wind'" viewBox="0 0 256 256" aria-hidden="true">
            <template v-for="(sample,i) in frame.samples" :key="i">
              <path v-if="sample.direction !== null && sample.wind" d="M0 -9L6 6L0 3L-6 6Z"
                :transform="'translate('+(12+(i%side)*58)+' '+(12+Math.floor(i/side)*58)+') rotate('+(sample.direction+180)+')'"
                fill="#173749" stroke="white" stroke-width="1.2" />
            </template>
          </svg>
          <div class="pin">{{ format(city[layer], scale.unit) }}</div>
          <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">© OpenStreetMap contributors</a>
        </div>
        <div class="scale"><span v-for="(value,i) in scale.stops" :key="value" :style="{borderColor:scale.colors[i]}">{{ value }}</span><small>{{ scale.unit }}</small></div>
        <p v-if="tileError" class="fine">地图底图加载失败，仅显示气象网格。</p>
        <p v-if="frame.samples.some(p => p[layer]===null)" class="fine">部分网格缺报，留白处不能视为零。</p>
        <div class="clock"><b>{{ slot ? '逐时预报' : stale ? '历史估算' : '当前估算' }}</b><time>{{ frame.label }}</time></div>
        <input aria-label="预报时间" type="range" min="0" max="24" step="1" v-model.number="slot" :aria-valuetext="frame.label" />
        <div class="ticks"><button v-for="i in [0,6,12,18,24]" :key="i" @click="slot=i">{{ i ? '+'+i+'h' : '现在' }}</button></div>
        <dl>
          <div><dt>气温</dt><dd>{{ format(city.temp,"°C") }}</dd></div>
          <div><dt>风速风向</dt><dd>{{ windName(city.direction) }} · {{ format(city.wind,"km/h") }}</dd></div>
          <div><dt>过去{{ slot ? '1 小时' : data.interval + ' 分钟' }}降水</dt><dd>{{ format(city.rain,"mm") }}</dd></div>
        </dl>
        <p class="fine">{{ data.timezone }} 当地时间 · 风向指来向，箭头指吹向。降水为截至所选时刻的累计量。</p>
        <p class="fine">数据来自 <a href="https://open-meteo.com/" target="_blank" rel="noopener noreferrer">Open-Meteo</a>，按 5 × 5 点插值绘制。当前值为模型估算，非实测雷达。仅供查看，不会自动传给对话模型。</p>
      </template>
    </template>
  </section>
</template>

<style scoped>
.weather-panel { padding: 22px 17px; color: #29493e; font-size: 13px; line-height: 1.65; overflow-wrap: anywhere; }
.weather-head,.clock,.ticks,dl div { display: flex; justify-content: space-between; align-items: center; gap: 6px; }
.weather-head small { color:#64796c; letter-spacing:.12em; }
h2 { margin:0; font: 600 24px/1.45 Georgia, SimSun, serif; }
button { background: transparent; color: inherit; padding: 6px; border-radius: 6px; }
button:hover { background: #e4e8db; }
.refresh,.places button { border: 1px solid #bdc7b6; padding: 7px 12px; }
.places button,.load { display:block; width:100%; margin: 8px 0; text-align:left; }
.load { background:#24533f; color:white; padding:12px; text-align:center; margin-top:20px; }
.load:hover { background:#386747; }
.region { font-size:12px; margin:4px 0 12px; }
.region button,a { text-decoration:underline; }
.fine { color:#586c5f; font-size:11px; margin:9px 0; }
[role=alert] { color:#904623; }
.weather-switch { display:flex; padding:3px; background:#dfe5d9; border-radius:9px; margin:14px 0 10px; }
.weather-switch button { flex:1; font-size:12px; }
button[aria-pressed=true] { background:#254c40; color:white; }
.weather-map { aspect-ratio:1; position:relative; overflow:hidden; border-radius:12px; background:#e2e6e4; isolation:isolate; }
.weather-map img,canvas,svg { position:absolute; width:100%; height:100%; max-width:none; }
canvas,svg { inset:0; }
.weather-map a { position:absolute; right:0; bottom:0; font-size:10px; background:#ffffffe6; color:#234035; padding:1px 4px; }
.pin { position:absolute; left:50%; top:50%; transform:translate(-50%,-135%); color:white; background:#17382fee; font-weight:600; padding:3px 9px; border-radius:7px; }
.pin::after { content:""; width:8px; height:8px; background:#17382f; border:2px solid white; border-radius:50%; position:absolute; left:50%; bottom:-35%; transform:translate(-50%,50%); }
.scale { display:flex; align-items:center; gap:1px; margin:10px 0 18px; }
.scale span { flex:1; text-align:center; border-top:5px solid; font-size:11px; }
.scale small { margin-left:5px; }
.clock { font-size:13px; font-variant-numeric:tabular-nums; }
input[type=range] { accent-color:#275541; width:100%; margin:12px 0 0; }
.ticks button { font-size:11px; padding:3px; }
dl { background:#fffdf6; padding:6px 12px; border-radius:9px; margin:14px 0; }
dl div { padding:7px 0; }
dl div+div { border-top:1px solid #e5e8df; }
dd { margin:0; font-weight:600; }
</style>
