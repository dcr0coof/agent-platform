<script setup lang="ts">
import { computed } from "vue";
const props = defineProps<{ destination: string }>();
const scenes = [
  ["北京", "天坛", "temple"], ["武汉", "黄鹤楼", "tower"], ["杭州", "西湖", "lake"],
  ["上海", "东方明珠", "pearl"], ["广州", "广州塔", "canton"],
  ["西安", "大雁塔", "pagoda"], ["南京", "秦淮河", "river"],
  ["桂林", "漓江", "karst"], ["阳朔", "漓江", "karst"],
];
const scene = computed(() => {
  const matches = scenes.filter(([city]) => props.destination.includes(city));
  return matches.length === 1 ? matches[0] : ["", "山水", "hills"];
});
</script>

<template>
  <svg viewBox="0 0 840 230" preserveAspectRatio="xMidYMax meet" class="trip-landscape"
    :data-scene="scene[1]" aria-hidden="true">
    <circle cx="477" cy="78" r="41" fill="#e6a46b"/>
    <path d="M0 135Q44 114 73 127L196 76L232 88L290 68L410 134L540 98L708 129L795 75L840 89V194H0" fill="#abc4b9"/>
    <path d="M0 123Q75 84 207 142Q267 158 365 126T514 136Q680 168 840 91V195H0" fill="#72988b"/>
    <path v-if="scene[2] === 'karst'" d="M302 185Q347 172 366 109T408 94Q435 195 459 149T501 63Q536 25 547 101Q568 161 589 146Q617 108 630 59T679 82Q700 165 730 175Z" fill="#416858"/>
    <g fill="none" stroke="#466153" stroke-width="2.4" stroke-linecap="round">
      <path d="M330 54q11 -2 15 6q2 -8 13 -10m10 -14q7 -1 11 5q3 -7 10 -8m-93 41q6 -2 11 4q2 -6 9 -8"/>
    </g>
    <g transform="translate(596 176)">
      <g v-if="scene[2] === 'temple'">
        <path d="M-110 0v-8h19v-9h15v-10H76v10h15v9h19v8" fill="#ac9d79"/>
        <path d="M-66 -27v-52h14v-29h14v-26h76v26h14v29h14v52" fill="#985037"/>
        <path v-for="n in 10" :key="n" :d="'M'+(n*13-71)+' -67v38'" stroke="#ecbf7d" stroke-width="5"/>
        <g v-for="n in 3" :key="n" :transform="'translate(0 '+(-59-31*(n-1))+') scale('+(1.12-.18*n)+' 1)'">
          <path d="M-85 0Q-30 -9 0 -37Q30 -9 85 0L68 7H-68Z" fill="#284e58" stroke="#315454" stroke-width="3"/>
          <path d="M-81 0H81" stroke="#d3ac65" stroke-width="3"/>
        </g>
        <path d="M0 -153v-17" stroke="#ad793d" stroke-width="5"/>
      </g>
      <g v-else-if="['tower','lake','river'].includes(scene[2])" :transform="scene[2]==='lake'?'translate(52 0) scale(.55)':scene[2]==='river'?'scale(.8)':''">
        <g v-for="n in (scene[2] === 'river' ? 2 : 5)" :key="n"
          :transform="'translate(0 '+(-30*(n-1))+') scale('+(1.04-.085*n)+' 1)'">
          <path d="M-45 0v-31h90V0" fill="#9e4e31"/>
          <path v-for="j in 7" :key="j" :d="'M'+(j*12-48)+' -19v16'" stroke="#ecc17c" stroke-width="5"/>
          <path d="M-71 -37Q-54 -24 -19 -39L0 -51L19 -39Q54 -24 71 -37L52 -22H-52Z" :fill="scene[2]==='tower'?'#ad732b':'#315854'"/>
          <path d="M-68 -34L-53 -22H53L68 -34M-51 -4H51" fill="none" stroke="#603c2e" stroke-width="3"/>
        </g>
      </g>
      <g v-else-if="scene[2]==='pagoda'" fill="#a87c4d">
        <path v-for="n in 7" :key="n" :transform="'translate(0 '+(-23*(n-1))+') scale('+(1.1-.09*n)+' 1)'"
          d="M-48 0V-19H-53V-23H53V-19H48V0H5V-9a5 5 0 0 0-10 0V0Z"/>
      </g>
      <g v-else-if="['pearl','canton'].includes(scene[2])">
        <path d="M-188 0v-31h25v-27h16v58h14v-74h21v74h18v-52h20v-38h16V0H56v-56h22v-61h20V0h12v-75h24v75" fill="#55796e"/>
        <path d="M0 -179V0" stroke="#435b5a" stroke-width="4"/>
        <g v-if="scene[2]==='pearl'" fill="#b16852">
          <path d="M-27 0L-5 -60V-120H5v60L27 0" fill="none" stroke="#475d5a" stroke-width="6"/>
          <circle cy="-59" r="23"/><circle cy="-124" r="14"/><circle cy="-151" r="5"/>
        </g>
        <path v-else d="M-24 0Q8 -99 -13 -134H17Q-8 -85 24 0Z" fill="#567b79"/>
      </g>
    </g>
    <path d="M0 171Q130 128 244 170T456 174Q573 166 672 174T840 145V194H0" fill="#365f52"/>
    <path d="M0 186H840V230H0Z" fill="#8fb0a4"/>
    <path v-if="['lake','river'].includes(scene[2])" d="M160 191Q344 112 530 191H442Q346 129 250 191Z" fill="#e5d7b6" stroke="#44675f" stroke-width="3"/>
    <path d="M0 187H840M36 201h163m38 15h81m157 -17h166m-98 12h149m-267 12h164m139 -24h94" stroke="#f9edcf" stroke-width="3"/>
    <path d="M372 195h62l-11 7h-41Zm17 -2v-9l18 -5 12 5v9" fill="#694f38"/>
  </svg>
</template>

<style>
.trip-landscape { position: absolute; pointer-events: none; user-select: none; width: 100%; inset: auto 0 0; height: 100%; z-index: -1; }
.trip-header, .main-area { isolation: isolate; position: relative; }
.trip-header .trip-landscape { opacity: .56; mask-image: linear-gradient(90deg, transparent 5%, #0005 32%, black 54%, black 72%, transparent 91%); }
.main-area > .trip-landscape { opacity: .085; bottom: 9rem; height: auto; }
.trip-header .export-record { background-color: #fbfaf2eb; }
.trip-header .scenic-label { color: #405d4e; font-weight: 600; width: fit-content; background: #faf8eef0; padding: 2px 6px; border-radius: 4px; }
.welcome-art { isolation: isolate; position: relative; }
.welcome-art .trip-landscape { position: static; display: block; height: auto; opacity: .8; }
@media(max-width: 760px) { .trip-header .trip-landscape { opacity: .3; } }
</style>
