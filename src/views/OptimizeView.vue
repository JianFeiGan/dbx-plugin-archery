<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { archeryApi } from "../api";
import { t } from "../i18n";
import { describeError } from "../lib/errors";
import { presetRange, type DateRangePreset } from "../lib/date-range";
import type { OptimizeTab } from "../lib/nav";
import { prettyJson, slowQueryResult } from "../lib/optimize";
import { explainSql } from "../lib/sql";
import type { InstanceItem, QueryResult, ResourceItem, SlowQueryPage } from "../types";
import DateRangeFilter from "../components/DateRangeFilter.vue";
import NavIcon from "../components/NavIcon.vue";
import ResultGrid from "../components/ResultGrid.vue";
import SqlEditor from "../components/SqlEditor.vue";

const props = defineProps<{
  instances: InstanceItem[];
  tab: OptimizeTab;
}>();

const emit = defineEmits<{
  toast: [text: string, error?: boolean];
}>();

type OptimizeTool = "sqladvisor" | "sqltuning" | "explain";

const instanceName = ref("");
const dbName = ref("");
const dbs = ref<ResourceItem[]>([]);
const dbLoading = ref(false);
const dbError = ref("");

const currentInstance = computed(() =>
  props.instances.find((item) => item.name === instanceName.value),
);

async function loadDbs(): Promise<void> {
  const name = instanceName.value;
  dbs.value = [];
  dbName.value = "";
  dbError.value = "";
  if (!name) return;
  dbLoading.value = true;
  try {
    const instance = props.instances.find((item) => item.name === name);
    const list = await archeryApi.resources({
      instanceName: name,
      instanceId: instance?.id,
      resourceType: "database",
    });
    if (name !== instanceName.value) return;
    dbs.value = list;
  } catch (error) {
    if (name === instanceName.value) dbError.value = describeError(error);
  } finally {
    if (name === instanceName.value) dbLoading.value = false;
  }
}

// ---- 优化工具 ----

const tool = ref<OptimizeTool>("sqladvisor");
const sql = ref("");
const running = ref(false);
const error = ref("");
const report = ref("");
const tuning = ref<unknown>(null);
const explainResult = ref<QueryResult | null>(null);
const info = ref("");

function clearOutput(): void {
  error.value = "";
  report.value = "";
  tuning.value = null;
  explainResult.value = null;
  info.value = "";
}

function requireTarget(): boolean {
  if (!instanceName.value) {
    emit("toast", t("optimize.needInstance"), true);
    return false;
  }
  if (!dbName.value) {
    emit("toast", t("optimize.needDatabase"), true);
    return false;
  }
  if (!sql.value.trim()) {
    emit("toast", t("optimize.needSql"), true);
    return false;
  }
  return true;
}

async function run(): Promise<void> {
  if (running.value || !requireTarget()) return;
  clearOutput();
  running.value = true;
  const instance = instanceName.value;
  const db = dbName.value;
  const statement = sql.value;
  try {
    if (tool.value === "explain") {
      const plan = explainSql(statement, currentInstance.value?.dbType ?? "");
      if (!plan) {
        error.value = t("optimize.explainUnsupported");
        return;
      }
      explainResult.value = await archeryApi.query({
        instanceName: instance,
        dbName: db,
        sqlContent: plan,
        limitNum: 100,
      });
      info.value = t("optimize.explainDone");
      return;
    }
    if (tool.value === "sqltuning") {
      tuning.value = await archeryApi.optimizeSqlTuning({
        instanceName: instance,
        dbName: db,
        sql: statement,
      });
      info.value = t("optimize.tuningDone");
      return;
    }
    report.value = await archeryApi.optimizeSqlAdvisor({
      instanceName: instance,
      dbName: db,
      sql: statement,
    });
    if (!report.value.trim()) error.value = t("optimize.advisorEmpty");
  } catch (err) {
    error.value = describeError(err);
  } finally {
    running.value = false;
  }
}

function onEditorRun(payload: { selection: string }): void {
  if (payload.selection.trim()) sql.value = payload.selection;
  void run();
}

async function copy(text: string): Promise<void> {
  try {
    await archeryApi.copy(text);
    emit("toast", t("app.copied"));
  } catch {
    emit("toast", t("privilege.copyFailed"), true);
  }
}

// ---- 慢查日志 ----

const slowInstance = ref("");
const slowDb = ref("");
const slowSearch = ref("");
const slowLimit = ref(20);
const slowRange = ref({ ...presetRange("last7") });
const slowLoading = ref(false);
const slowError = ref("");
const slowPage = ref<SlowQueryPage | null>(null);

const slowResult = computed(() => slowQueryResult(slowPage.value));
const slowInfo = computed(() => {
  const page = slowPage.value;
  if (!page) return "";
  if (page.filteredCount && page.filteredCount > 0) {
    return t("optimize.slowFiltered", {
      n: page.filteredCount,
      pages: page.scannedPages ?? 1,
    });
  }
  return t("optimize.slowTotal", { n: page.total });
});
const slowInstances = computed(() => props.instances.map((item) => item.name));
const slowPresets: DateRangePreset[] = ["today", "yesterday", "last7", "last30", "custom"];

async function runSlow(): Promise<void> {
  if (slowLoading.value) return;
  if (!slowInstance.value) {
    emit("toast", t("optimize.needInstance"), true);
    return;
  }
  slowLoading.value = true;
  slowError.value = "";
  try {
    slowPage.value = await archeryApi.slowQueryLogs({
      instanceName: slowInstance.value,
      startDate: slowRange.value.start,
      endDate: slowRange.value.end,
      dbName: slowDb.value.trim() || undefined,
      search: slowSearch.value.trim() || undefined,
      limit: slowLimit.value,
      sortOrder: "desc",
    });
  } catch (err) {
    slowPage.value = null;
    slowError.value = describeError(err);
  } finally {
    slowLoading.value = false;
  }
}

/** 切换回优化工具时清掉上一次的报错，避免两个页签互相污染。 */
watch(
  () => props.tab,
  () => {
    error.value = "";
    slowError.value = "";
  },
);
</script>

<template>
  <div class="page page-fill optimize-page">
    <section v-if="tab === 'advisor'" class="panel card-fill optimize-panel">
      <div class="panel-heading optimize-toolbar">
        <label class="optimize-field">
          <span class="optimize-label">{{ t("optimize.instance") }}</span>
          <select
            v-model="instanceName"
            class="form-control form-control-sm optimize-select"
            @change="loadDbs"
          >
            <option value="">{{ t("optimize.selectInstance") }}</option>
            <option v-for="item in instances" :key="item.name" :value="item.name">
              {{ item.name }}
            </option>
          </select>
        </label>

        <label class="optimize-field">
          <span class="optimize-label">{{ t("optimize.database") }}</span>
          <select
            v-model="dbName"
            class="form-control form-control-sm optimize-select"
            :disabled="!instanceName || dbLoading || dbs.length === 0"
          >
            <option value="">{{ t("optimize.selectDatabase") }}</option>
            <option v-for="db in dbs" :key="db.name" :value="db.name">{{ db.name }}</option>
          </select>
        </label>

        <span class="spacer"></span>

        <label class="optimize-field">
          <span class="optimize-label">{{ t("optimize.tool") }}</span>
          <select v-model="tool" class="form-control form-control-sm optimize-select">
            <option value="sqladvisor">{{ t("optimize.toolAdvisor") }}</option>
            <option value="sqltuning">{{ t("optimize.toolTuning") }}</option>
            <option value="explain">{{ t("optimize.toolExplain") }}</option>
          </select>
        </label>

        <button class="btn btn-primary btn-sm" :disabled="running" @click="run">
          <span v-if="running" class="spinner"></span>
          {{ running ? t("optimize.loading") : t("optimize.run") }}
        </button>
      </div>

      <div v-if="dbError" class="error-box optimize-error">{{ dbError }}</div>

      <div class="optimize-body">
        <div class="optimize-editor">
          <SqlEditor
            v-model="sql"
            :placeholder="t('optimize.sqlPlaceholder')"
            @run="onEditorRun"
          />
        </div>

        <div class="optimize-output">
          <div v-if="error" class="error-box optimize-error">{{ error }}</div>

          <div v-else-if="running" class="optimize-empty" role="status">
            <span class="spinner"></span>
            <span>{{ t("optimize.loading") }}</span>
          </div>

          <div v-else-if="tool === 'explain' && (explainResult || info)" class="optimize-grid">
            <ResultGrid
              :result="explainResult"
              :loading="false"
              :error="''"
              :info="info"
              :row-limit="100"
              :export-dir="''"
              @copy="copy"
              @toast="(text, isError) => emit('toast', text, isError)"
              @save-dir="() => undefined"
            />
          </div>

          <pre v-else-if="tool === 'sqltuning' && tuning !== null" class="optimize-report">{{
            prettyJson(tuning)
          }}</pre>

          <pre v-else-if="tool === 'sqladvisor' && report" class="optimize-report">{{
            report
          }}</pre>

          <div v-else class="optimize-empty" role="status">
            <span class="optimize-empty-icon"><NavIcon name="optimize" :size="22" /></span>
            <strong>{{ t("optimize.resultHint") }}</strong>
            <span class="optimize-empty-detail">{{ t("optimize.resultHintDetail") }}</span>
          </div>
        </div>
      </div>
    </section>

    <section v-else class="panel card-fill optimize-panel">
      <div class="panel-heading optimize-toolbar">
        <label class="optimize-field">
          <span class="optimize-label">{{ t("optimize.instance") }}</span>
          <select v-model="slowInstance" class="form-control form-control-sm optimize-select">
            <option value="">{{ t("optimize.selectInstance") }}</option>
            <option v-for="name in slowInstances" :key="name" :value="name">{{ name }}</option>
          </select>
        </label>

        <label class="optimize-field">
          <span class="optimize-label">{{ t("optimize.database") }}</span>
          <input
            v-model="slowDb"
            class="form-control form-control-sm optimize-select"
            type="text"
            :placeholder="t('optimize.dbOptional')"
            @keydown.enter="runSlow"
          />
        </label>

        <DateRangeFilter
          v-model:start="slowRange.start"
          v-model:end="slowRange.end"
          :presets="slowPresets"
          @change="runSlow"
        />

        <div class="optimize-search">
          <NavIcon name="search" :size="13" class="optimize-search-icon" />
          <input
            v-model="slowSearch"
            class="form-control form-control-sm"
            type="search"
            :placeholder="t('optimize.slowSearchPlaceholder')"
            @keydown.enter="runSlow"
          />
        </div>

        <select v-model.number="slowLimit" class="form-control form-control-sm optimize-limit">
          <option :value="20">{{ t("optimize.limitOption", { n: 20 }) }}</option>
          <option :value="50">{{ t("optimize.limitOption", { n: 50 }) }}</option>
          <option :value="100">{{ t("optimize.limitOption", { n: 100 }) }}</option>
        </select>

        <button class="btn btn-primary btn-sm" :disabled="slowLoading" @click="runSlow">
          <span v-if="slowLoading" class="spinner"></span>
          {{ slowLoading ? t("optimize.loading") : t("optimize.slowQuery") }}
        </button>
      </div>

      <div class="optimize-result">
        <div v-if="slowError" class="error-box optimize-error">
          {{ t("optimize.slowFailed") }}：{{ slowError }}
        </div>
        <div v-else-if="!slowPage && !slowLoading" class="optimize-empty" role="status">
          <span class="optimize-empty-icon"><NavIcon name="optimize" :size="22" /></span>
          <strong>{{ t("optimize.slowHint") }}</strong>
          <span class="optimize-empty-detail">{{ t("optimize.slowHintDetail") }}</span>
        </div>
        <ResultGrid
          v-else
          :result="slowResult"
          :loading="slowLoading"
          :error="''"
          :info="slowInfo"
          :row-limit="slowLimit"
          :export-dir="''"
          @copy="copy"
          @toast="(text, isError) => emit('toast', text, isError)"
          @save-dir="() => undefined"
        />
      </div>
    </section>
  </div>
</template>
