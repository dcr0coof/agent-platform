<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import { savedBudgetShare, savedDailyBudget } from "./budget-share";
import { savedTripDays } from "./trip-days";
import { forecastCoverage } from "./forecast-coverage";
import { tripRecord } from "./export-record";
import { tripCalendar } from "./export-calendar";
import GuideEvidence from "./GuideEvidence.vue";
import AnswerText from "./AnswerText.vue";
import TripLandscape from "./TripLandscape.vue";
import WeatherPanel from "./WeatherPanel.vue";
import PreferenceMemory from "./PreferenceMemory.vue";
import {
  api,
  blankConstraints,
  type Constraints,
  type Message,
  type Run,
  type RunEvent,
  type Session,
} from "./api";

const sessions = ref<Session[]>([]);
const sessionFilter = ref("");
const sessionSearch = ref<HTMLInputElement | null>(null);
function clearSessionFilter() {
  sessionFilter.value = "";
  sessionSearch.value?.focus();
}
const filteredSessions = computed(() => {
  const query = sessionFilter.value.trim().toLocaleLowerCase();
  return sessions.value.filter(s => !query ||
    s.title.toLocaleLowerCase().includes(query) ||
    s.constraints.destination.toLocaleLowerCase().includes(query));
});
const current = ref<Session | null>(null);
const destination = computed(() => current.value?.constraints.destination.trim() || "");
const form = ref<Constraints>(blankConstraints());
const title = ref("新的出行");
const input = ref("");
// Keep drafts in this page only; never copy one trip's message into another.
const drafts = new Map<string, string>();
const demo = ref(false);
const ready = ref(false);
const error = ref("");
const notice = ref("");
const busy = ref(false);
const run = ref<Run | null>(null);
const events = ref<RunEvent[]>([]);
const connected = ref(true);
const sideOpen = ref(false);
const rightTab = ref<"constraints" | "activity" | "weather">("constraints");
const feed = ref<HTMLElement | null>(null);
let stream: EventSource | null = null;
let selection = 0;
let finishVersion = 0;
const refreshingRun = ref<string | null>(null);
let retry: {
  id: string;
  message: string;
  sid: string;
  revision: number;
} | null = null;
const running = computed(() => run.value?.status === "running");
const contextEvidence = computed(() => events.value.find((event) => event.type === "context.ready"));
const settling = computed(() => !!run.value && refreshingRun.value === run.value.id);
const locked = computed(() => running.value || settling.value);
const dirty = computed(
  () =>
    !!current.value &&
    (title.value !== current.value.title ||
      JSON.stringify(form.value) !== JSON.stringify(current.value.constraints)),
);
const messages = computed(() => {
  const visible: (Message & { weatherEvidence: string[]; guideEvidence: string[] })[] = [];
  const pending = new Map<string, string>();
  let evidence: string[] = [];
  let guides: string[] = [];
  let inTurn = false;
  for (const message of current.value?.messages || []) {
    if (message.role === "user") {
      pending.clear();
      evidence = [];
      guides = [];
      inTurn = true;
      visible.push({ ...message, weatherEvidence: [], guideEvidence: [] });
    } else if (message.role === "assistant" && message.tool_calls?.length) {
      if (inTurn) for (const call of message.tool_calls) {
        if (["weather", "search_travel_guide"].includes(call.function.name)) pending.set(call.id, call.function.name);
      }
    } else if (message.role === "tool" && message.tool_call_id && pending.has(message.tool_call_id)) {
      if (pending.get(message.tool_call_id) === "weather") evidence.push(message.content);
      else guides.push(message.content);
      pending.delete(message.tool_call_id);
    } else if (message.role === "assistant" && !message.tool_calls?.length) {
      visible.push({ ...message, weatherEvidence: evidence, guideEvidence: guides });
      evidence = [];
      guides = [];
      pending.clear();
      inTurn = false;
    }
  }
  return visible;
});
const missingConstraints = computed(() => {
  const saved = current.value?.constraints;
  return [
    ["出发地", saved?.origin.trim()], ["目的地", saved?.destination.trim()],
    ["开始和结束日期", saved?.start_date && saved?.end_date],
    ["出行人数", saved?.travelers], ["预算金额", saved?.budget], ["预算范围", saved?.budget_scope],
  ].filter(([, value]) => !value).map(([label]) => label as string);
});
const completeCount = computed(() => 6 - missingConstraints.value.length);
const budgetShare = computed(() => savedBudgetShare(current.value?.constraints));
const dateLabel = computed(() => {
  const { start_date, end_date } = form.value;
  if (!start_date && !end_date) return "日期待定";
  return (start_date || "开始日期待定") + " — " + (end_date || "结束日期待定");
});
const statusName: Record<string, string> = {
  running: "正在处理",
  completed: "已完成",
  cancelled: "已取消",
  failed: "执行失败",
};
const readableError = (e: unknown) =>
  e instanceof Error ? e.message : "连接异常，请稍后重试";
const reloadPage = () => window.location.reload();
const selectedTripKey = "routewise.selected-trip";
function closeStream() {
  stream?.close();
  stream = null;
}
async function scrollDown() {
  await nextTick();
  feed.value?.scrollTo({ top: feed.value.scrollHeight, behavior: "smooth" });
}
async function refreshList() {
  sessions.value = await api<Session[]>("/sessions");
}
function setSession(s: Session) {
  if (current.value?.id !== s.id) {
    if (current.value) {
      if (input.value) drafts.set(current.value.id, input.value);
      else drafts.delete(current.value.id);
    }
    input.value = drafts.get(s.id) || "";
  }
  current.value = s;
  title.value = s.title;
  form.value = { ...s.constraints };
  try {
    sessionStorage.setItem(selectedTripKey, s.id);
  } catch {
    // Storage may be disabled; the workspace must remain usable.
  }
}
async function loadSession(id: string, checkDirty = true) {
  if (busy.value) return;
  if (
    checkDirty &&
    dirty.value &&
    !window.confirm("出行约束尚未保存，确定重新载入或切换会话吗？")
  )
    return;
  const ticket = ++selection;
  busy.value = true;
  error.value = "";
  notice.value = "";
  sideOpen.value = false;
  try {
    const s = await api<Session>("/sessions/" + id);
    if (ticket !== selection) return;
    closeStream();
    setSession(s);
    run.value = s.active_run || s.latest_run || null;
    events.value = run.value?.events || [];
    retry = null;
    if (s.active_run) observe(s.active_run);
    await scrollDown();
  } catch (e) {
    if (ticket === selection) error.value = readableError(e);
  } finally {
    if (ticket === selection) busy.value = false;
  }
}
async function createSession(copyConstraints = false) {
  if (busy.value) return;
  if (copyConstraints && (!current.value || dirty.value || locked.value)) return;
  if (dirty.value && !window.confirm("出行约束尚未保存，确定新建会话吗？"))
    return;
  busy.value = true;
  error.value = "";
  try {
    const s = await api<Session>("/sessions", {
      method: "POST",
      body: JSON.stringify({
        title: copyConstraints ? Array.from(current.value!.title).slice(0, 73).join("") + " · 新对话" : "新的出行",
        constraints: copyConstraints ? current.value!.constraints : blankConstraints(),
      }),
    });
    ++selection;
    closeStream();
    setSession(s);
    sessionFilter.value = "";
    run.value = null;
    events.value = [];
    retry = null;
    sideOpen.value = false;
    notice.value = copyConstraints ? "已沿用保存的约束开启新对话；原会话和草稿保留，旧聊天未带入。" : "";
    rightTab.value = "constraints";
    await refreshList();
  } catch (e) {
    error.value = readableError(e);
  } finally {
    busy.value = false;
  }
}
async function save(): Promise<boolean> {
  if (!current.value || locked.value) return false;
  const sid = current.value.id;
  try {
    const s = await api<Session>("/sessions/" + sid, {
      method: "PUT",
      body: JSON.stringify({
        title: title.value,
        constraints: form.value,
        revision: current.value.revision,
      }),
    });
    if (current.value?.id !== sid) return false;
    setSession(s);
    notice.value = "出行约束已保存";
    await refreshList();
    return true;
  } catch (e) {
    error.value = readableError(e);
    return false;
  }
}
function restoreConstraints() {
  if (!current.value || busy.value || locked.value || !dirty.value) return;
  if (!window.confirm("放弃未保存的出行名称和约束修改，恢复本页最后保存或加载的版本？未发送消息会保留。")) return;
  title.value = current.value.title;
  form.value = { ...current.value.constraints };
  notice.value = "已恢复本页保存的约束；未发送消息保留。";
}
async function saveForm() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await save();
  } finally {
    busy.value = false;
  }
}
async function finish(id: string, sid: string) {
  if (current.value?.id !== sid || run.value?.id !== id) return;
  const ticket = ++finishVersion;
  const selected = selection;
  refreshingRun.value = id;
  closeStream();
  try {
    const [s, r] = await Promise.all([
      api<Session>("/sessions/" + sid),
      api<Run>("/runs/" + id),
    ]);
    if (ticket !== finishVersion || selected !== selection || current.value?.id !== sid || run.value?.id !== id) return;
    setSession(s);
    run.value = r;
    events.value = r.events;
    connected.value = true;
    await refreshList();
    await scrollDown();
  } catch (e) {
    if (ticket === finishVersion && selected === selection && current.value?.id === sid) error.value = readableError(e);
  } finally {
    if (ticket === finishVersion) refreshingRun.value = null;
  }
}
function observe(r: Run) {
  closeStream();
  run.value = r;
  events.value = r.events || [];
  connected.value = true;
  if (r.status !== "running") {
    void finish(r.id, r.session_id);
    return;
  }
  const last = events.value.at(-1)?.seq || 0;
  stream = new EventSource(`/api/runs/${r.id}/events?after=${last}`);
  stream.onopen = () => {
    connected.value = true;
  };
  stream.onmessage = (message) => {
    if (run.value?.id !== r.id) return;
    const event = JSON.parse(message.data) as RunEvent;
    if (!events.value.some((e) => e.seq === event.seq))
      events.value.push(event);
    if (["run.completed", "run.cancelled", "run.failed"].includes(event.type)) {
      run.value.status = event.type.slice(4);
      void finish(r.id, r.session_id);
    }
  };
  stream.onerror = () => {
    connected.value = false;
  };
}
async function send() {
  if (!current.value || busy.value || locked.value || !input.value.trim())
    return;
  busy.value = true;
  error.value = "";
  notice.value = "";
  try {
    if (dirty.value && !(await save())) return;
    const sid = current.value.id,
      message = input.value.trim();
    if (!retry || retry.sid !== sid || retry.message !== message)
      retry = {
        id: crypto.randomUUID(),
        sid,
        message,
        revision: current.value.revision,
      };
    const r = await api<Run>(`/sessions/${sid}/runs`, {
      method: "POST",
      body: JSON.stringify({
        message,
        request_id: retry.id,
        revision: retry.revision,
      }),
    });
    input.value = "";
    drafts.delete(sid);
    retry = null;
    observe(r);
    rightTab.value = "activity";
    await scrollDown();
  } catch (e) {
    error.value = readableError(e) + "。可重试发送；同一请求不会重复执行。";
  } finally {
    busy.value = false;
  }
}
async function cancel() {
  if (!run.value || busy.value) return;
  const r = run.value;
  busy.value = true;
  error.value = "";
  try {
    await api<Run>(`/runs/${r.id}/cancel`, { method: "POST" });
    await finish(r.id, r.session_id);
  } catch (e) {
    error.value = readableError(e);
  } finally {
    busy.value = false;
  }
}
function usePrompt(value: string) {
  input.value = value;
}
async function restoreRequest() {
  if (busy.value || locked.value || !run.value || !["failed", "cancelled"].includes(run.value.status)) return;
  if (input.value.trim() && input.value !== run.value.input &&
      !window.confirm("输入框已有未发送草稿，确定用本次请求替换吗？")) return;
  input.value = run.value.input;
  retry = null;
  await nextTick();
  document.querySelector<HTMLTextAreaElement>('[aria-label="出行消息"]')?.focus();
}
function exportRecord() {
  if (!current.value || busy.value || locked.value) return;
  const record = tripRecord(current.value, messages.value);
  download(record, "text/plain;charset=utf-8");
}
function exportCalendar() {
  if (!current.value || busy.value || locked.value || dirty.value) return;
  try {
    download(tripCalendar(current.value), "text/calendar;charset=utf-8");
    notice.value = "已下载出行日期草稿；请自行导入日历并核对。重复导入的处理取决于日历应用。";
  } catch (e) { error.value = readableError(e); }
}
function download(record: { text: string; filename: string }, type: string) {
  const url = URL.createObjectURL(new Blob([record.text], { type }));
  const link = document.createElement("a");
  link.href = url;
  link.download = record.filename;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
function guardUnsavedPage(event: BeforeUnloadEvent) {
  const otherDraft = [...drafts].some(([sid, value]) => sid !== current.value?.id && value.trim());
  if (!dirty.value && !input.value.trim() && !otherDraft) return;
  event.preventDefault();
  event.returnValue = "";
}
onMounted(async () => {
  window.addEventListener("beforeunload", guardUnsavedPage);
  try {
    const config = await api<{ demo: boolean }>("/bootstrap");
    demo.value = config.demo;
    await refreshList();
    let selectedID: string | null = null;
    try {
      selectedID = sessionStorage.getItem(selectedTripKey);
    } catch {
      // Fall back to the latest accessible trip when storage is unavailable.
    }
    const selected = sessions.value.find((s) => s.id === selectedID);
    if (sessions.value.length)
      await loadSession((selected || sessions.value[0]).id, false);
    else await createSession();
    ready.value = true;
  } catch (e) {
    error.value = readableError(e);
  }
});
onBeforeUnmount(() => {
  closeStream();
  window.removeEventListener("beforeunload", guardUnsavedPage);
});
</script>

<template>
  <div class="workspace">
    <aside class="sidebar" :class="{ open: sideOpen }">
      <a class="brand" href="/" aria-label="行迹首页"
        ><span class="brand-icon"><img src="/art/compass.svg" alt="" width="28" height="28" /></span
        ><span>行迹<small>ROUTEWISE</small></span></a
      >
      <button class="new-trip" :disabled="busy" @click="createSession()">
        <span>＋</span> 开启一段出行
      </button>
      <div class="nav-caption">
        我的出行 <span>{{ sessions.length.toString().padStart(2, "0") }}</span>
      </div>
      <input ref="sessionSearch" v-model="sessionFilter" type="search" aria-label="筛选出行会话" aria-describedby="session-filter-status" placeholder="搜索标题或目的地" @keydown.esc.prevent="clearSessionFilter" style="width:100%; min-width:0; box-sizing:border-box" />
      <button v-if="sessionFilter" type="button" @click="clearSessionFilter">清空会话筛选</button>
      <p id="session-filter-status" role="status" aria-atomic="true">
        显示 {{ filteredSessions.length }} / {{ sessions.length }} 个出行。
        <span v-if="sessionFilter.trim() && !filteredSessions.length">没有匹配的出行，清空搜索可查看全部。</span>
        <span v-if="current && !filteredSessions.some(s => s.id === current?.id)">当前出行“{{ current.title }}”被筛选隐藏，清空筛选可显示；当前对话未切换。</span>
      </p>
      <nav class="trip-list" aria-label="出行会话">
        <button
          v-for="s in filteredSessions"
          :key="s.id"
          :class="['trip-item', { selected: current?.id === s.id }]"
          :aria-current="current?.id === s.id ? 'true' : undefined"
          :disabled="busy"
          @click="loadSession(s.id)"
        >
          <span class="trip-dot">↗</span
          ><span
            ><strong>{{ s.title }}</strong
            ><small
              >{{ s.constraints.destination || "目的地待定"
              }}<span class="dot">·</span>{{ s.updated_at.slice(0, 10) }}</small
            ></span
          >
        </button>
      </nav>
      <div class="sidebar-bottom">
        <span class="compass">✳</span>
        <p>留一点空间，<br />给路上的新发现。</p>
        <small>YOUR NEXT CHAPTER STARTS HERE</small>
      </div>
      <div class="profile">
        <span class="avatar">我</span
        ><span>个人工作台<small>数据保存在这台电脑</small></span
        ><span class="online-dot"></span>
      </div>
    </aside>

    <main class="main-area">
      <header class="topbar">
        <div>
          <button
            class="menu-toggle"
            aria-label="打开会话列表"
            @click="sideOpen = !sideOpen"
          >
            ☰</button
          ><span>工作台</span><span class="slash">/</span
          ><strong>出行规划</strong><span class="journal-label">THE TRAVEL JOURNAL</span>
        </div>
        <span class="mode-badge"
          ><span></span>{{ demo ? "本地演示" : "模型已连接" }}</span
        >
      </header>
      <div v-if="error" class="alert" role="alert">
        {{ error
        }}<button
          @click="current ? loadSession(current.id) : reloadPage()"
        >
          刷新
        </button>
      </div>
      <div v-if="!ready && !error" class="loading" role="status">
        正在打开你的出行工作台…
      </div>
      <template v-if="current">
        <TripLandscape v-if="destination" :destination="destination" />
        <section class="trip-header">
          <TripLandscape v-if="destination" :destination="destination" />
          <div>
            <span class="eyebrow">FIELD NOTES / 出行手记</span>
            <h1>{{ current.title }}</h1>
            <p v-if="destination" class="scenic-label">目的地 · {{ destination }}</p>
            <p v-else>从你的约束开始，让每一步都更从容。</p>
          </div>
          <div class="trip-actions">
          <button class="export-record" :disabled="busy || locked" @click="exportRecord" title="下载已保存约束、已完成对话与天气依据；不含草稿">导出出行记录</button>
          <button class="export-record" :disabled="busy || locked || dirty || !current.constraints.start_date || !current.constraints.end_date" @click="exportCalendar" title="先保存开始和结束日期；下载一个全天出行草稿，不含聊天，不代表预订">下载出行日历</button>
          <button class="export-record" :disabled="busy || locked || dirty" @click="createSession(true)" title="请先保存约束并等待运行完成；仅复制已保存约束，原对话和草稿保留">沿用约束开新对话</button>
          <span class="saved-note"
            >◉ {{ dirty ? "有未保存修改" : "已保存到本机" }}</span
          >
          </div>
        </section>
        <div class="trip-facts">
          <span>↗ {{ form.destination || "目的地待定" }}</span
          ><span>▦ {{ dateLabel }}</span
          ><span
            >♧
            {{ form.travelers ? form.travelers + " 人同行" : "人数待定" }}</span
          ><span
            >¥
            {{ form.budget ? form.budget.toLocaleString() : "预算待定" }}</span
          >
        </div>
        <div class="conversation" ref="feed">
          <section v-if="!messages.length && !run" class="welcome">
            <figure class="welcome-art">
              <TripLandscape v-if="destination" :destination="destination" />
              <img v-else class="atlas-art" src="/art/travel-atlas.svg" alt="" width="640" height="240" />
              <figcaption><span>沿着好奇心，向前一点。</span><span>想象的风景 · 非真实路线</span></figcaption>
            </figure>
            <span class="eyebrow">LET'S MAKE A PLAN</span>
            <h2>{{ destination ? "一起规划这次出行" : "这次，想去哪里？" }}</h2>
            <div class="weather-motif"><img src="/art/weather.svg" alt="" width="42" height="42" /><span>天气随行，计划留白</span></div>
            <p>
              先告诉我你的想法，再一起确认日期、预算和偏好。<br />已经确定的条件，可以直接填在右侧。
            </p>
            <div class="prompt-options">
              <button @click="usePrompt('帮我检查这次出行还缺少哪些信息。')">
                <span>01</span>检查我的出行条件 <b>↗</b></button
              ><button
                @click="usePrompt('我希望少走路、行程宽松，需要提前确认什么？')"
              >
                <span>02</span>讨论偏好与行程节奏 <b>↗</b>
              </button>
            </div>
          </section>
          <template v-for="(message, index) in messages" :key="index"
            ><article :class="['message', message.role]">
              <div class="message-avatar">
                {{ message.role === "user" ? "我" : "↗" }}
              </div>
              <div>
                <div class="message-label">
                  {{ message.role === "user" ? "你" : "行迹助手" }}
                </div>
                <AnswerText v-if="message.role === 'assistant'" :text="message.content" />
                <p v-else>{{ message.content }}</p>
                <details v-if="message.weatherEvidence.length" class="weather-evidence">
                  <summary>天气依据 · {{ message.weatherEvidence.length }} 条工具结果</summary>
                  <p>本轮调用的原始记录，可能包含未知或错误信息；历史记录不代表当前天气。</p>
                  <div v-for="(evidence, i) in message.weatherEvidence" :key="i">
                    <strong class="forecast-coverage">{{ forecastCoverage(evidence) }}</strong>
                    <pre>{{ evidence }}</pre>
                  </div>
                </details>
                <details v-if="message.guideEvidence.length" class="weather-evidence guide-evidence">
                  <summary>攻略依据 · {{ message.guideEvidence.length }} 条工具结果</summary>
                  <p>本轮工具返回的静态资料，不证明回答正确或信息仍有效；请按版本与行号核对原文。</p>
                  <GuideEvidence v-for="(raw, i) in message.guideEvidence" :key="i" :raw="raw" />
                </details>
              </div>
            </article></template
          >
          <article
            v-if="run && run.status !== 'completed'"
            class="message user"
          >
            <div class="message-avatar">我</div>
            <div>
              <div class="message-label">本次请求</div>
              <p>{{ run.input }}</p>
            </div>
          </article>
          <div v-if="running" class="run-progress" role="status">
            <span class="pulse-dot"></span
            >{{
              connected
                ? events.at(-1)?.detail || "任务已接收"
                : "连接已断开，正在续接运行记录…"
            }}<button @click="rightTab = 'activity'">查看过程 →</button>
          </div>
          <div
            v-if="run && ['failed', 'cancelled'].includes(run.status)"
            class="run-notice"
            role="status"
          >
            {{ run.error }}<small>这次请求没有加入已完成的对话历史。</small>
            <button type="button" :disabled="busy || locked" @click="restoreRequest">恢复请求到输入框</button>
            <small>可修改后重新发送；恢复本身不会执行任务。</small>
          </div>
        </div>
        <div class="composer-wrap">
          <details v-if="run" :key="run.id" class="weather-evidence context-evidence" aria-label="本次运行的上下文">
            <summary>本次运行用了哪些上下文？</summary>
            <template v-if="contextEvidence">
              <pre>{{ contextEvidence.detail }}</pre>
              <p>这是本次运行开始时记录的上下文信息，刷新后仍可查看；不代表下一次请求或后续工具调用的用量。</p>
              <p>演示模式不调用模型。真实模式的历史消息数与字节数不是 token 数，也不代表模型上下文剩余额度。</p>
              <p>若有历史未载入，完整记录仍保存在当前出行。请重新提供回答所需的旧信息；重要条件请确认保存在出行约束中。</p>
            </template>
            <p v-else>本次运行尚无可用的上下文记录，不能据此推断历史加载量。</p>
          </details>
          <form class="composer" @submit.prevent="send">
            <textarea
              v-model="input"
              aria-label="出行消息"
              placeholder="说说你的出行想法，或继续补充一个条件…"
              maxlength="5000"
              :disabled="locked || busy"
              @keydown.enter.exact.prevent="!$event.isComposing && send()"
            ></textarea>
            <div class="composer-bottom">
              <span>{{
                demo
                  ? "演示回复 · 不调用模型、天气或路线"
                  : "依据已确认约束进行对话"
              }}</span
              ><button
                v-if="running"
                type="button"
                class="cancel-button"
                :disabled="busy"
                @click="cancel"
              >
                ■ 停止任务</button
              ><button
                v-else
                type="submit"
                class="send-button"
                :disabled="!input.trim() || busy || settling"
                aria-label="发送消息"
              >
                发送 <span>↑</span>
              </button>
            </div>
          </form>
          <p class="composer-caption">
            Enter 发送 · Shift + Enter 换行<span>重要条件请在右侧确认保存</span>
          </p>
          <p v-if="input" class="composer-caption" role="status">未发送消息按出行暂存于本页，刷新或关闭页面后清除。</p>
          <p v-if="settling" class="composer-caption" role="status">正在同步本轮结果，请稍候再编辑或发送。</p>
        </div>
      </template>
    </main>

    <aside v-if="current" class="details">
      <div class="detail-tabs" role="tablist" aria-label="出行详情">
        <button
          :class="{ active: rightTab === 'constraints' }"
          role="tab"
          :aria-selected="rightTab === 'constraints'"
          @click="rightTab = 'constraints'"
        >
          出行约束</button
        ><button
          :class="{ active: rightTab === 'activity' }"
          role="tab"
          :aria-selected="rightTab === 'activity'"
          @click="rightTab = 'activity'"
        >
          执行过程 <span v-if="events.length">{{ events.length }}</span>
        </button>
        <button role="tab" :class="{ active: rightTab === 'weather' }"
          :aria-selected="rightTab === 'weather'" @click="rightTab = 'weather'">天气预测</button>
      </div>
      <section v-if="rightTab === 'constraints'" class="constraints-panel">
        <div class="panel-heading">
          <h2>把确定的事，先记下来</h2>
          <p>未知的条件可以留空，助手会继续询问。</p>
        </div>
        <div class="completion">
          <span>已确认 {{ completeCount }} / 6 项（仅计已保存条件）</span>
          <p class="saved-missing" role="status">{{ missingConstraints.length ? `已保存条件待补充：${missingConstraints.join("、")}` : "六项条件均已保存；仍需核对行程、预算和天气可行性。" }}</p>
          <p class="saved-budget" role="status">{{ budgetShare }}</p>
          <p class="saved-daily-budget" role="status">{{ savedDailyBudget(current.constraints) }}</p>
          <p class="saved-days" role="status">{{ savedTripDays(current.constraints) }}</p>
          <p v-if="dirty" class="notice" role="status">表单有未保存修改，确认计数将在保存成功后更新。</p>
          <div class="segments">
            <i
              v-for="i in 6"
              :key="i"
              :class="{ filled: i <= completeCount }"
            ></i>
          </div>
        </div>
        <form @submit.prevent="saveForm">
          <fieldset :disabled="locked || busy">
            <label
              >出行名称<input
                v-model="title"
                maxlength="80"
                placeholder="给这段旅程起个名字"
            /></label>
            <div class="form-row">
              <label
                >出发地<input
                  v-model="form.origin"
                  placeholder="从哪里出发"
                  maxlength="60" /></label
              ><label
                >目的地<input
                  v-model="form.destination"
                  placeholder="想去哪里"
                  maxlength="60"
              /></label>
            </div>
            <label
              >出行日期
              <div class="form-row">
                <input
                  v-model="form.start_date"
                  type="date"
                  aria-label="开始日期"
                /><input
                  v-model="form.end_date"
                  type="date"
                  aria-label="结束日期"
                  :min="form.start_date"
                /></div
            ></label>
            <div class="form-row">
              <label
                >出行人数<input
                  :value="form.travelers || ''"
                  @input="
                    form.travelers = Number(
                      ($event.target as HTMLInputElement).value,
                    )
                  "
                  type="number"
                  min="1"
                  max="100"
                  placeholder="待确认" /></label
              ><label
                >总预算（元）<input
                  :value="form.budget || ''"
                  @input="
                    form.budget = Number(
                      ($event.target as HTMLInputElement).value,
                    )
                  "
                  type="number"
                  min="0"
                  max="10000000"
                  placeholder="待确认"
              /></label>
            </div>
            <label
              >预算包含什么<select v-model="form.budget_scope">
                <option value="">待确认</option>
                <option value="all">全部费用，含交通与住宿</option>
                <option value="local">仅当地活动，不含交通住宿</option>
              </select></label
            ><label
              >偏好与特别要求<textarea
                v-model="form.preferences"
                maxlength="1200"
                rows="3"
                placeholder="例如：不自驾、少走路、喜欢自然景观…"
              ></textarea></label
            >
            <PreferenceMemory v-model="form.preferences" />
            <button class="save-button" type="submit" :disabled="!dirty">
              {{ dirty ? "保存出行约束" : "约束已保存" }} <span>✓</span>
            </button>
            <button type="button" :disabled="!dirty" @click="restoreConstraints">恢复已保存约束</button>
          </fieldset>
          <p v-if="notice" class="notice" role="status">{{ notice }}</p>
        </form>
        <div class="quiet-note">
          <span>↗</span>
          <p>你始终掌握决定权。<br />聊天中的新偏好，请确认后同步到这里。</p>
        </div>
      </section>
      <WeatherPanel v-else-if="rightTab === 'weather'" :key="JSON.stringify([current.id,destination])"
        :destination="destination" :demo="demo" :changed="destination !== form.destination.trim()"
        @edit="rightTab = 'constraints'" />
      <section v-else class="activity-panel">
        <div class="panel-heading">
          <h2>每一步，都有记录</h2>
          <p>这里只展示真实操作与状态，不展示模型内部推理。</p>
        </div>
        <div v-if="run" class="run-summary">
          <span :class="['status-dot', run.status]"></span
          >{{ statusName[run.status] || run.status
          }}<small>{{ demo ? "本地演示运行" : "模型工具运行" }}</small>
        </div>
        <ol v-if="events.length" class="timeline">
          <li v-for="event in events" :key="event.seq">
            <span class="timeline-mark"></span>
            <div>
              <strong>{{ event.detail }}</strong
              ><small
                >{{
                  new Date(event.created_at).toLocaleTimeString("zh-CN", {
                    hour12: false,
                  })
                }}
                <span>· {{ event.type }}</span></small
              >
            </div>
          </li>
        </ol>
        <div v-else class="empty-activity">
          <span>◎</span>
          <p>发送第一条消息后，<br />这里会记录任务的执行过程。</p>
        </div>
      </section>
      <div class="details-footer"><span>↗</span> 行迹 · 为下一程留好空间</div>
    </aside>
  </div>
</template>
