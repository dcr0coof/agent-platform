<script setup lang="ts">
import { onMounted, ref } from "vue";
import { api } from "./api";

type Template = { preferences: string; version: string };
const value = defineModel<string>({ required: true });
const saved = ref<Template | null>(null);
const pending = ref(false);
const status = ref("");

async function sync(preferences?: string) {
  if (pending.value) return;
  if (preferences !== undefined && saved.value?.preferences &&
    !window.confirm(preferences ? "替换常用偏好？已保存的行程不受影响。" : "清除常用偏好？已保存的行程和聊天仍会保留。")) return;
  pending.value = true;
  try {
    saved.value = await api<Template>("/preferences", preferences === undefined ? {} : {
      method: "PUT",
      body: JSON.stringify({ preferences, version: saved.value?.version }),
    });
    status.value = preferences === undefined ? "" : preferences
      ? "已记住。当前行程仍需单独保存约束。" : "已清除常用偏好。";
  } catch (e) {
    saved.value = null;
    status.value = e instanceof Error ? e.message : "暂时无法读取常用偏好";
  } finally {
    pending.value = false;
  }
}
function apply() {
  if (!saved.value?.preferences) return;
  if (value.value.trim() && !window.confirm("用常用偏好替换当前输入的偏好？")) return;
  value.value = saved.value.preferences;
  status.value = "已填入，保存出行约束后生效。";
}
onMounted(() => sync());
</script>

<template>
  <section class="preference-memory" aria-label="常用偏好">
    <p>常用偏好 · 仅本浏览器工作区</p>
    <p v-if="saved?.preferences" class="template-text">{{ saved.preferences }}</p>
    <p v-else-if="saved">记住后可在其他行程手动填入。</p>
    <div v-if="saved">
      <button type="button" :disabled="pending || !value.trim() || value.trim() === saved.preferences" @click="sync(value.trim())">{{ saved.preferences ? "更新常用偏好" : "记住偏好" }}</button>
      <template v-if="saved.preferences">
        <button type="button" :disabled="pending || value === saved.preferences" @click="apply">填入本次</button>
        <button type="button" :disabled="pending" @click="sync('')">清除记忆</button>
      </template>
    </div>
    <button v-else-if="!pending" type="button" @click="sync()">重新读取</button>
    <p v-if="status" role="status">{{ status }}</p>
  </section>
</template>

<style scoped>
.preference-memory { padding: 12px; margin: -6px 0 16px; border-radius: 6px; background: #ecefe2; color: #4d6043; font-size: 12px; }
p { line-height: 1.6; margin: 0; }
p + p { margin-top: 4px; }
.template-text { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 7em; overflow-y: auto; color: #253f28; }
div { display: flex; flex-wrap: wrap; gap: 5px 12px; }
button { font-size: 12px; padding: 7px 0 2px; color: #34552c; text-decoration: underline; text-underline-offset: 3px; }
</style>
