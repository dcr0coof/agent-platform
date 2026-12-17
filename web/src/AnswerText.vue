<script lang="ts">
import MarkdownIt from "markdown-it";

// Untrusted model text: no HTML, remote images, autolinks or navigable URLs.
const md = new MarkdownIt({ html: false, breaks: true }).disable(["image", "link", "autolink"]);
md.renderer.rules.table_open = () => '<div class="table-scroll" tabindex="0" role="region" aria-label="表格"><table>';
md.renderer.rules.table_close = () => "</table></div>";
</script>

<script setup lang="ts">
import { computed } from "vue";
const props = defineProps<{ text: string }>();
const rendered = computed(() => md.render(props.text));
</script>

<template>
  <div class="answer-text" v-html="rendered"></div>
</template>

<style>
.message.assistant > div:last-child { flex: 1; }
.answer-text { font-size: 15px; line-height: 1.85; color: #263b33; overflow-wrap: anywhere; }
.answer-text p { white-space: normal; font: inherit; margin: .65em 0; }
.answer-text :is(h1,h2,h3,h4,h5,h6) {
  font-size: 1.12em; line-height: 1.55; color: #214937; margin: 1.55em 0 .65em;
  border-left: 3px solid #ba7949; padding-left: 10px;
}
.answer-text :is(h1,h2) { font-size: 1.24em; }
.answer-text > :first-child { margin-top: 6px; }
.answer-text strong { color: #173f32; font-weight: 650; }
.answer-text :is(ol,ul) { padding-left: 1.65em; margin: .65em 0; }
.answer-text li { margin: .32em 0; padding-left: .2em; }
.answer-text li::marker { color: #986039; font-weight: 600; }
.answer-text hr { border: 0; border-top: 1px solid #cfd6c9; margin: 1.4em 0; }
.answer-text blockquote { margin: 1em 0; padding: 4px 16px; background: #eaf0e5; border-left: 3px solid #779375; }
.answer-text pre, .answer-text .table-scroll { overflow-x: auto; border: 1px solid #d3dacb; border-radius: 9px; margin: 1em 0; }
.answer-text pre { padding: .9em; background: #f1efe6; }
.answer-text code { font-size: .92em; background: #f1efe6; border-radius: 4px; padding: .12em .25em; }
.answer-text table { width: 100%; border-spacing: 0; text-align: left; font-size: 14px; line-height: 1.6; background: #fffef9; }
.answer-text :is(td,th) { min-width: 6em; padding: 10px 14px; vertical-align: top; }
.answer-text th { background: #e2eadc; color: #294c38; }
.answer-text td { border-top: 1px solid #e6e7db; }
.answer-text tbody tr:nth-child(even) { background: #f7f7ef; }
</style>
