<template>
  <AutoHeightDialog
    v-model:state="state"
    :width="$slots['candidate-card'] ? 'min(1120px, 94vw)' : 'min(780px, 94vw)'"
    :close-on-click-modal="false"
    :close-on-press-escape="false"
    :show-close="false"
  >
    <template #header>
      <div class="li-cred-header">
        <span>条件编辑 · {{ headerText }}</span>
      </div>
    </template>

    <div :class="{ 'li-cred-candidate-layout': $slots['candidate-card'] }">
    <div v-if="draft" class="li-cred-body">
      <!-- 新增态首步：条件种类选择（「添加哪种条件？」——文件名/目录名/序列；
           选定后进入该种类编辑；编辑态直达内容（下方三步漏斗含目标卡可再切换）） -->
      <template v-if="mode === 'add' && !draft.condition">
        <p class="li-cred-q">添加哪种条件？</p>
        <div class="li-condx-targets">
          <button
            v-for="t in CONDX_TARGETS"
            :key="t.value"
            type="button"
            class="li-condx-card"
            :title="t.note"
            @click="setRowTarget(draft, t.value)"
          >
            <span class="li-condx-card-label">{{ t.label }}</span>
            <span class="li-condx-card-note">{{ t.note }}</span>
          </button>
          <!-- 规则级引用卡已随 refs 退役删除（编辑面回三分） -->
        </div>
      </template>

      <!-- 三步漏斗（与原行内编辑同款：目标卡/格式模板/词条/例子模板/附加条件/值校验/
           位次角标与漂移提示·多段分组与层距提示）+行级「非」——编辑对象为开窗时的
           深拷贝草稿，确定才回写 -->
      <template v-else>
        <label class="li-condx-neg li-cred-neg">
          <input v-model="draft.negated" type="checkbox">
          <span>非（本行匹配条件取反）</span>
        </label>
        <!-- Step 1 目标三卡（一次点选：文件名/目录名/序列；规则级引用已退役，编辑面回三分） -->
        <div class="li-condx-targets">
          <button
            v-for="t in CONDX_TARGETS"
            :key="t.value"
            type="button"
            class="li-condx-card"
            :class="{ 'is-active': condx && condx.target === t.value }"
            :title="t.note"
            @click="setRowTarget(draft, t.value)"
          >
            <span class="li-condx-card-label">{{ t.label }}</span>
            <span class="li-condx-card-note">{{ t.note }}</span>
          </button>
        </div>
        <template v-if="condx">
          <!-- Step 2 格式模板：目录双问法 + 模板输入 + 词条点选 + 例子模板 -->
          <div class="li-condx-fmt">
            <el-select
              v-if="condx.target === 'dir'"
              :model-value="condx.format.mode"
              size="small"
              class="li-condx-mode"
              @update:model-value="setRowFormatMode($event)"
            >
              <el-option label="整条按模板" value="template" />
              <el-option label="含这个词" value="contains" />
            </el-select>
            <el-input
              v-if="condx.format.mode === 'contains'"
              v-model="condx.format.word"
              size="small"
              placeholder="包含词（纯文字，不含占位词）"
            />
            <textarea
              v-else
              v-model="condx.format.tpl"
              class="li-condx-tpl"
              rows="2"
              spellcheck="false"
              :placeholder="'如 【{作者}】{标题} / {公共段}_{序号}（点下方词条插入光标处）'"
              @blur="onTplSelection($event.target.selectionStart)"
              @keyup="onTplSelection($event.target.selectionStart)"
              @click="onTplSelection($event.target.selectionStart)"
            />
          </div>
          <!-- 模板词元切分预览（位次角标·按段分组）：多段目录模板按段分组、段间画
               分隔符（剧本1 帧2「词元：Artist[ {作者} ] / {集名}」）；同词根多位
               各自成 chip、出现序跨段连续（决策2），位≥2 带「第N处」角标；悬浮
               注记位次与寻址组名、重复段位的多值禁引 -->
          <div v-if="tplSegGroups.length" class="li-condx-toks">
            <template v-for="(g, gi) in tplSegGroups" :key="`g${gi}`">
              <template v-for="(t, ti) in g.toks" :key="`${gi}-${ti}`">
                <span v-if="!t.ph" class="li-condx-tok-lit">{{ t.text }}</span>
                <span
                  v-else
                  class="li-condx-tok"
                  :data-pos="t.occur && t.occur > 1 ? `第${t.occur}处` : null"
                  :title="tplTokTitle(t) || undefined"
                >{{ '{' + t.text + '}' }}</span>
              </template>
              <span v-if="g.sep" class="li-condx-tok-sep">{{ g.sep }}</span>
            </template>
          </div>
          <!-- 多段目录模板的层距提示行（帧2 逐字）：写「/」即多段，提示随段在场 -->
          <p v-if="tplGapHintVisible" class="li-condx-gap-hint">段间「/」=下一级目录；「//」=之下任意多层、「/{2}」=中间隔 2 级</p>
          <div v-if="condx.format.mode === 'template'" class="li-condx-chips">
            <button
              v-for="v in CONDX_VOCAB"
              :key="v.word"
              type="button"
              class="li-condx-chip"
              :title="v.note"
              @click="insertWordAtCursor(v.word)"
            >{{ '{' + v.word + '}' }}</button>
            <span class="li-condx-chips-sep">｜</span>
            <button
              v-for="ex in CONDX_EXAMPLES"
              :key="ex.name"
              type="button"
              :class="['li-condx-chip is-example', { 'is-optional': ex.template.indexOf('?') >= 0 }]"
              :title="`${ex.template}（${ex.description}）`"
              @click="applyExample(ex)"
            >{{ ex.name }}</button>
          </div>
          <!-- Step 3 附加条件（终结谓词，按目标封闭集）+ 值校验 -->
          <div class="li-condx-extra">
            <div class="li-condx-extra-head">
              <span class="li-condx-label">附加条件（模板之外再限定）</span>
              <el-select
                v-if="rowAttachOptions.length"
                :model-value="''"
                size="small"
                class="li-condx-addsel"
                placeholder="+ 加一条"
                @update:model-value="addRowAttach($event)"
              >
                <el-option v-for="o in rowAttachOptions" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </div>
            <div v-for="(a, ai) in condx.attach" :key="ai" class="li-condx-inline">
              <span class="li-condx-inline-label">{{ attachLabelOf(a.kind) }}</span>
              <textarea
                v-if="attachNeeds(a, 'tpl')"
                v-model="a.tpl"
                class="li-condx-minitpl"
                rows="1"
                spellcheck="false"
                placeholder="模板片段（如 {序号}）"
              />
              <el-input v-if="attachNeeds(a, 'word')" v-model="a.word" size="small" placeholder="包含词" class="li-condx-mini" />
              <el-input-number v-if="attachNeeds(a, 'count')" v-model="a.minCount" :min="1" size="small" controls-position="right" class="li-condx-num" />
              <el-select v-if="attachNeeds(a, 'types')" v-model="a.types" size="small" multiple placeholder="类型" class="li-condx-mini">
                <el-option v-for="t in CONDX_TYPE_OPTIONS" :key="t" :label="t" :value="t" />
              </el-select>
              <el-input v-if="attachNeeds(a, 'value') && a.kind !== 'refScope'" v-model="a.value" size="small" placeholder=".jpg" class="li-condx-mini" />
              <!-- 作用域附件（refScope·决策8 甲案）：来源下拉（「库根」恒在列、
                   排首位、缺省选中；其后纯目录规则，选项文本=规则描述——帧2/帧3/帧4）
                   +层距三选下拉（隔 N 级档配数字输入 N≥2） -->
              <template v-if="a.kind === 'refScope'">
                <el-select
                  :model-value="a.value || ''"
                  size="small"
                  class="li-condx-refsel"
                  placeholder="选择要引用的目录规则"
                  @update:model-value="a.value = String($event)"
                >
                  <el-option v-for="c in refScopeCandidates" :key="c.id" :label="c.label" :value="c.id" />
                  <!-- 已选供给方不在候选（悬空/停用/非纯目录）时的残影：仅供呈现不可重选 -->
                  <el-option
                    v-if="refScopeStaleValue(a)"
                    :label="refScopeStaleValue(a) || ''"
                    :value="refScopeStaleValue(a) || ''"
                    disabled
                  />
                </el-select>
                <el-select
                  :model-value="refScopeGapKeyOf(a.minCount)"
                  size="small"
                  class="li-condx-gap"
                  @update:model-value="setRefScopeGap(a, $event)"
                >
                  <el-option
                    v-for="g in REFSCOPE_GAP_OPTIONS"
                    :key="g.value"
                    :label="g.label"
                    :value="g.value"
                  />
                </el-select>
                <el-input-number
                  v-if="refScopeGapKeyOf(a.minCount) === 'n'"
                  v-model="a.minCount"
                  :min="2"
                  size="small"
                  controls-position="right"
                  class="li-condx-num"
                />
              </template>
              <el-button size="small" text type="danger" @click="removeAttach(ai)">删</el-button>
            </div>
            <div class="li-condx-extra-head">
              <span class="li-condx-label">检查占位词的值</span>
              <el-select
                v-if="condxRowPlaceholders(condx).length"
                :model-value="''"
                size="small"
                class="li-condx-addsel"
                placeholder="+ 加一条检查"
                @update:model-value="addRowBadge($event)"
              >
                <el-option v-for="k in CONDX_BADGE_KINDS" :key="k.value" :label="k.label" :value="k.value" />
              </el-select>
            </div>
            <div v-for="(b, bi) in condx.badges" :key="bi" class="li-condx-inline">
              <!-- 词位下拉位次化：取值=位次化组名（行内唯一）、条目按位出
                   （位≥2 显示「词·第N处」）；选中回写词根+位次（位1 不落
                   occur，与内核 omitempty 同口径=存量档案零变化） -->
              <el-select
                :model-value="badgePhKey(b)"
                size="small"
                class="li-condx-mini"
                @update:model-value="setBadgePh(b, $event)"
              >
                <el-option v-for="p in condxRowPlaceholders(condx)" :key="p.group" :label="`{${p.word}}`" :value="p.group" />
              </el-select>
              <span class="li-condx-dot">●</span>
              <el-select :model-value="b.kind" size="small" class="li-condx-mini" @update:model-value="setBadgeKind(b, $event)">
                <el-option v-for="k in CONDX_BADGE_KINDS" :key="k.value" :label="k.label" :value="k.value" />
              </el-select>
              <el-select v-if="badgeNeeds(b, 'dim')" v-model="b.dim" size="small" placeholder="要核对的维度" class="li-condx-mini">
                <el-option v-for="d in CONDX_BADGE_DIMS" :key="d" :label="dimNameOf(d)" :value="d" />
              </el-select>
              <label v-if="badgeNeeds(b, 'dim')" class="li-condx-fold" title="把大小写、全半角、空格与 _ - 的差异折叠后与库内已有名比对（唯一同形才命中）"><input v-model="b.fold" type="checkbox"><span>忽略书写差异</span></label>
              <template v-if="badgeNeeds(b, 'againstRow')">
                <el-select v-model="b.againstRow" size="small" placeholder="另一行（须更早）" class="li-condx-mini">
                  <el-option v-for="f in earlierFlatRows()" :key="f.row" :label="`第 ${f.row} 行`" :value="f.row" />
                </el-select>
                <!-- 相等类别的对方词下拉按对方行位次出条目（含「·第N处」） -->
                <el-select
                  :model-value="againstPhKey(b)"
                  size="small"
                  placeholder="另一行的占位词"
                  class="li-condx-mini"
                  @update:model-value="setBadgeAgainstPh(b, $event)"
                >
                  <el-option v-for="p in againstEntries(b)" :key="p.group" :label="`{${p.word}}`" :value="p.group" />
                </el-select>
              </template>
              <el-input v-if="badgeNeeds(b, 'value')" v-model="b.value" size="small" placeholder="要比对的固定值" class="li-condx-mini" />
              <el-button size="small" text type="danger" @click="removeBadge(bi)">删</el-button>
            </div>
            <!-- 位次漂移提示（值校验面）：占位词位次/相等对方词位次落在受
                 影响组名上时报出，请复核指向 -->
            <p v-if="badgeDriftText" class="li-ref-notice">{{ badgeDriftText }}</p>
          </div>
          <!-- 位次漂移提示（模板面）：编辑会话内模板变更前后位次表 diff 出
               「位次号变化/指向变化」的组名（主形态=在已有出现之前插入同
               词根新出现→后续位次整体 +1），报出受影响词位 -->
          <p v-if="tplDriftText" class="li-ref-notice">{{ tplDriftText }}</p>
        </template>
        <!-- 行级校验红字（与保存闸门同函数） -->
        <p v-if="rowHintText" class="li-red-row-hint">{{ rowHintText }}</p>
      </template>
    </div>

      <slot name="candidate-card" />
    </div>

    <template #footer>
      <div class="li-cred-actions">
        <el-button @click="doCancel">取消</el-button>
        <el-button type="primary" :disabled="mode === 'add' && !draft?.condition" @click="doConfirm">确定</el-button>
      </div>
    </template>
  </AutoHeightDialog>
</template>

<script setup lang="ts">
// 条件编辑弹窗：规则编辑面卡片总览的逐条件编辑入口（卡片〔编辑〕/〔+ 加条件〕）。
// 承载条件行「三步漏斗」全部编辑能力（目标三卡/格式模板/词条点选/例子模板/
// 附加条件·含作用域附件（refScope：供给方规则选择+层距三选）/值校验/位次角标
// 与漂移提示·多段分组与层距提示）+行级「非」。编辑对象=开窗时目标行的深拷贝
// 草稿——〔确定〕经 confirm 事件回写主视图（弹窗→主视图事件链，语义与行内就地
// 编辑等价；行级校验红字在场时确定拦住、弹窗不关——剧本1 帧3/剧本2 帧3）、
// 〔取消〕不动（新增态由主视图移除开窗时追加的空行）。壳=主程序全局注册的
// AutoHeightDialog（EntryConfirmDialog 先例——无需 import；单弹窗确定关窗模式
// 沿用已退役的原括号组弹窗），常驻挂载、开关纯由 state 控制。
import { computed, ref, watch } from 'vue'
import {
  DIMENSION_OPTIONS,
  CONDX_TARGETS,
  CONDX_VOCAB,
  CONDX_ATTACH_OPTIONS,
  CONDX_TYPE_OPTIONS,
  CONDX_BADGE_KINDS,
  CONDX_BADGE_DIMS,
  CONDX_EXAMPLES,
  REFSCOPE_GAP_OPTIONS,
  REFSCOPE_LIBRARY_ROOT,
  refScopeGapKeyOf,
  refScopeGapCountOf,
  cloneJSON,
  condxFlatRows,
  condxRowPlaceholders,
  condxRowAllPlaceholders,
  condxOccurDrift,
  condxPosName,
  condxVocabOf,
  condxTplSegOccurChips,
  condxRowError,
  type CondxRowForm,
  type CondxForm,
  type CondxBadgeForm,
  type CondxAttachForm,
  type CondxOccEntry,
  type CondxTplTok,
  type CondxTplSegGroup
} from './ruleFormModel'

const state = defineModel<boolean>('state', { required: true })

const props = withDefaults(
  defineProps<{
    // 编辑目标行（主视图行树内的引用——confirm 回写、cancel 移除均按它定位）
    row: CondxRowForm | null
    // 目标行的全局先序行号（行级校验与值校验对方行候选的口径）
    no: number
    // add=新增态（首步条件种类选择）；edit=编辑态（直达内容）
    mode?: 'edit' | 'add'
    // 全树行表（顶层）：行级校验与值校验对方行候选按全局先序展平（对方行可跨组
    // 引用——全局行号+「须早于本行」约束）
    rootRows?: CondxRowForm[] | null
    // 位次漂移结果（全局行号→受影响组名+显示词，主视图随模板变更刷新）：本行
    // equal 值校验的对方行漂移提示读取；本行模板漂移在弹窗内就地 diff（基线=开窗
    // 快照）
    occurDrift?: Record<number, { group: string; word: string }[]>
    // 作用域附件（refScope）的来源候选（首项「库根」恒在列，其后纯目录规则：
    // 只含目录行、启用、非聚合、非本条自身——携带作用域附件的链式供给方一并入
    // 列，成环由保存期校验拒绝并点名环路路径；主视图自档案规则列表算得传入。无
    // 纯目录规则时仅库根一项——帧4，无空态红字拦）
    refScopeCandidates?: { id: string; label: string }[]
    trackDraft?: boolean
  }>(),
  { mode: 'edit', rootRows: null, refScopeCandidates: () => [] }
)

const emit = defineEmits<{
  // 〔确定〕：草稿回写主视图（主视图按行引用就地写回 negated/condition——行对象
  // 身份不变，行号引用不受影响）
  confirm: [row: CondxRowForm, draft: CondxRowForm]
  // 〔取消〕（含新增态）：主视图移除开窗时追加的空行（仅新增态）
  cancel: [row: CondxRowForm]
  'draft-change': [draft: CondxRowForm | null]
}>()

// 编辑草稿：开窗时深拷贝目标行，全部编辑只落在草稿上
const draft = ref<CondxRowForm | null>(null)
// 本行位次基线（开窗快照）：弹窗内模板漂移 diff 的「前」——弹窗期间行树不动，
// 基线与主视图位次快照中该行的条目一致
let baseEntries: CondxOccEntry[] = []

watch(state, (open) => {
  if (!open || !props.row) return
  draft.value = cloneJSON(props.row)
  baseEntries = draft.value.condition ? condxRowAllPlaceholders(draft.value.condition) : []
})

watch([state, draft], ([open, row]) => {
  if (props.trackDraft) emit('draft-change', open && row ? cloneJSON(row) : null)
}, { deep: true })

// 草稿条件对象（模板绑定用；目标切换/清空跟随草稿）
const condx = computed<CondxForm | null>(() => draft.value?.condition ?? null)

// 全局先序展平（行级校验与值校验对方行候选共用）：rootRows=顶层行表（对方行可
// 跨组引用——全局先序行号+「须早于本行」约束）
const flatRows = computed(() => condxFlatRows(props.rootRows || (props.row ? [props.row] : [])))

// 弹窗头文案：`N [目标词]`（未选目标时仅序号）
const headerText = computed(() => {
  const c = condx.value
  const target = c ? CONDX_TARGETS.find((t) => t.value === c.target) : undefined
  return target ? `${props.no} [${target.label}]` : `${props.no}`
})

// 行级校验红字（与保存闸门同函数；空行报「行内容不完整」）
const rowHintText = computed(() => {
  const c = condx.value
  if (!c) return '行内容不完整'
  return condxRowError(props.no, c, flatRows.value)
})

// 本行模板位次漂移（弹窗内就地 diff：基线=开窗快照 vs 草稿当前位次表）
const ownDrift = computed<{ group: string; word: string }[]>(() => {
  const c = condx.value
  if (!c) return []
  return condxOccurDrift(baseEntries, condxRowAllPlaceholders(c))
})

const tplDriftText = computed(() => {
  if (!ownDrift.value.length) return ''
  const words = ownDrift.value.map((d) => `{${d.word}}`).join('、')
  return `⚠ 模板里占位词的出现顺序已变化：${words} 的指向可能已改变（在已有出现之前插入同名占位词，会使后面的出现整体后移一位）——引用它的提取、生效条件、值检查行需复核`
})

// 本行值校验的漂移提示：占位词位次（就地 diff）或相等对方词位次（主视图漂移结果）
// 落在受影响组名上。
const badgeDriftText = computed(() => {
  const c = condx.value
  if (!c || !(c.badges || []).length) return ''
  const hits: string[] = []
  for (const b of c.badges || []) {
    const v = condxVocabOf(b.placeholder || '')
    if (v && ownDrift.value.some((d) => d.group === condxPosName(v.group, b.occur || 1))) {
      hits.push(`{${b.placeholder || '?'}${b.occur && b.occur > 1 ? `·第${b.occur}处` : ''}}`)
    }
    if (b.kind === 'equal' && b.againstRow) {
      const av = condxVocabOf(b.againstPh || '')
      const againstDrift = (props.occurDrift || {})[b.againstRow] || []
      if (av && againstDrift.some((d) => d.group === condxPosName(av.group, b.againstOccur || 1))) {
        hits.push(`第 ${b.againstRow} 行 {${b.againstPh || '?'}${b.againstOccur && b.againstOccur > 1 ? `·第${b.againstOccur}处` : ''}}`)
      }
    }
  }
  if (!hits.length) return ''
  return `⚠ 「检查占位词的值」引用的出现位置已变化：${hits.join('、')}——请复核引用的是第几次出现`
})

// —— 〔确定〕/〔取消〕/转引用行 ——

function doConfirm(): void {
  if (!props.row || !draft.value) return
  // 新增态未选种类：确定按钮已禁用，此处防御
  if (props.mode === 'add' && !draft.value.condition) return
  // 行级校验与保存闸同函数（剧本1 帧3/剧本2 帧3）：红字在场时确定拦住、弹窗不关
  if (rowHintText.value) return
  emit('confirm', props.row, draft.value)
  state.value = false
}

function doCancel(): void {
  if (!props.row) return
  emit('cancel', props.row)
  state.value = false
}

// —— 行编辑辅助（目标卡/格式/词条插入/例子模板/附加/值校验——与原行内编辑同款） ——

// 目标三卡点选：首次进入带默认格式（template + 空模板），切换目标保留格式段
function setRowTarget(row: CondxRowForm, target: 'file' | 'dir' | 'seq'): void {
  if (!row.condition) {
    row.condition = { target, format: { mode: 'template', tpl: '' }, badges: [], attach: [] }
    // 序列默认形态一步到位（{公共段}_{序号}）
    if (target === 'seq') row.condition.format.tpl = '{公共段}_{序号}'
    return
  }
  row.condition.target = target
  if (target !== 'dir' && row.condition.format.mode === 'contains') {
    row.condition.format = { mode: 'template', tpl: '' }
  }
  if (target === 'seq' && row.condition.format.mode === 'template' && !(row.condition.format.tpl || '').trim()) {
    row.condition.format.tpl = '{公共段}_{序号}'
  }
  row.condition.attach = (row.condition.attach || []).filter((a) => rowAttachValues(target).indexOf(a.kind) >= 0)
}

function setRowFormatMode(mode: string): void {
  const c = condx.value
  if (!c) return
  c.format = mode === 'contains' ? { mode: 'contains', word: '' } : { mode: 'template', tpl: '' }
}

// 词条点选插入光标处（记录 textarea 选区；无选区追加到末尾）——弹窗内单行编辑，
// 选区不再按行号分键
let tplSel: number | null = null
function onTplSelection(sel: number): void {
  tplSel = sel
}
function insertWordAtCursor(word: string): void {
  const c = condx.value
  if (!c || c.format.mode !== 'template') return
  const tpl = c.format.tpl || ''
  const piece = `{${word}}`
  if (tplSel == null || tplSel < 0 || tplSel > tpl.length) {
    c.format.tpl = tpl + piece
    return
  }
  c.format.tpl = tpl.slice(0, tplSel) + piece + tpl.slice(tplSel)
  tplSel = tplSel + piece.length
}

function applyExample(ex: { template: string; target: 'file' | 'dir' | 'seq' }): void {
  const row = draft.value
  if (!row) return
  setRowTarget(row, ex.target)
  if (row.condition) row.condition.format = { mode: 'template', tpl: ex.template }
}

// 附加谓词（按目标封闭集）
function rowAttachValues(target: string): string[] {
  return (CONDX_ATTACH_OPTIONS[target] || []).map((o) => o.value)
}
const rowAttachOptions = computed<{ value: string; label: string }[]>(() => {
  const c = condx.value
  return (CONDX_ATTACH_OPTIONS[c ? c.target : ''] || []).map((o) => ({ value: o.value, label: o.label }))
})
function attachLabelOf(kind: string): string {
  const c = condx.value
  const hit = (CONDX_ATTACH_OPTIONS[c ? c.target : ''] || []).find((o) => o.value === kind)
  return hit ? hit.label : kind
}
function attachNeeds(a: CondxAttachForm, need: string): boolean {
  const c = condx.value
  const hit = (CONDX_ATTACH_OPTIONS[c ? c.target : ''] || []).find((o) => o.value === a.kind)
  return !!hit && hit.needs.indexOf(need) >= 0
}
function addRowAttach(kind: string): void {
  const c = condx.value
  if (!c) return
  if (!c.attach) c.attach = []
  // 作用域附件缺省=库根（帧2：来源首项恒在列，无未选态）+紧邻（层距 1=紧邻
  // 缺省——MinCount 0 为「任意深度」哨兵，缺省值必须显式落档，不可省略）
  c.attach.push(kind === 'refScope' ? { kind, value: REFSCOPE_LIBRARY_ROOT, minCount: 1 } : { kind })
}
function removeAttach(ai: number): void {
  const c = condx.value
  if (c?.attach) c.attach.splice(ai, 1)
}

// 值校验
function addRowBadge(kind: string): void {
  const c = condx.value
  if (!c) return
  if (!c.badges) c.badges = []
  const first = condxRowPlaceholders(c)[0]
  // 词位缺省=首个可引用位；occur 仅在位≥2 落 JSON（位1 裸组名=存量档案零变化，
  // 与内核 omitempty 同口径）。
  c.badges.push(
    first
      ? { placeholder: first.baseWord, occur: first.occur > 1 ? first.occur : undefined, kind: kind as CondxBadgeForm['kind'] }
      : { placeholder: '', kind: kind as CondxBadgeForm['kind'] }
  )
}
function removeBadge(bi: number): void {
  const c = condx.value
  if (c?.badges) c.badges.splice(bi, 1)
}
// 模板词元切分 chips（位次角标呈现·按段分组，段间画分隔符——剧本1 帧2）：
// 解析失败（未闭合 {、段界非法等）静默不显示——行级校验已报错。
const tplSegGroups = computed<CondxTplSegGroup[]>(() => {
  const c = condx.value
  if (!c || c.format.mode !== 'template') return []
  return condxTplSegOccurChips(c.format.tpl || '').groups || []
})

// 多段目录模板的层距提示行可见性（帧1→帧2：写入「/」即浮出）。
const tplGapHintVisible = computed(() => {
  const c = condx.value
  return !!c && c.target === 'dir' && c.format.mode === 'template' && (c.format.tpl || '').indexOf('/') >= 0
})

// —— 作用域附件（refScope）行内编辑辅助 ——

// 层距三选改档（隔 N 级档保留既有 ≥2 值、缺省 2）。
function setRefScopeGap(a: CondxAttachForm, key: string): void {
  a.minCount = refScopeGapCountOf(key as 'adjacent' | 'any' | 'n', a.minCount)
}

// 已选供给方不在候选（悬空/停用/非纯目录/本条自身）时的残影值：仅供行上呈现。
function refScopeStaleValue(a: CondxAttachForm): string {
  if (!a.value) return ''
  return props.refScopeCandidates.some((c) => c.id === a.value) ? '' : a.value
}

// 占位词 chip 的悬浮说明：位≥2 注记位次与寻址组名；重复段位注记多值禁引。
function tplTokTitle(t: CondxTplTok): string {
  if (t.occur && t.occur > 1) {
    return `同名占位词第 ${t.occur} 次出现：单独取值与引用（引用名 ${t.posName}）${t.repeat ? '；重复段（一次取多个值）仅提取段可引用' : ''}`
  }
  if (t.repeat) return '重复段（一次取多个值）：仅提取段可引用，暂不能用于生效条件、值检查、条件表达式引用'
  return ''
}

// equal 对方行候选（全局先序行号早于本行的 condition 行——括号子组内编辑时含组外
// 更早行）
function earlierFlatRows(): { row: number; condx: CondxForm }[] {
  return flatRows.value.filter((f) => f.row < props.no)
}
// 值校验词位选择的取值键：位次化组名（行内唯一）；旧档无 occur=位1 裸组名。
function badgePhKey(b: CondxBadgeForm): string {
  const v = condxVocabOf(b.placeholder || '')
  return v ? condxPosName(v.group, b.occur || 1) : b.placeholder || ''
}
function setBadgePh(b: CondxBadgeForm, group: string): void {
  const c = condx.value
  const hit = c ? condxRowPlaceholders(c).find((p) => p.group === group) : undefined
  if (!hit) return
  b.placeholder = hit.baseWord
  b.occur = hit.occur > 1 ? hit.occur : undefined
}
function setBadgeKind(b: CondxBadgeForm, kind: string): void {
  b.kind = kind as CondxBadgeForm['kind']
  b.dim = undefined
  b.fold = undefined
  b.againstRow = undefined
  b.againstPh = undefined
  b.againstOccur = undefined
  b.value = undefined
}
function badgeNeeds(b: CondxBadgeForm, need: string): boolean {
  const hit = CONDX_BADGE_KINDS.find((k) => k.value === b.kind)
  return !!hit && hit.needs.indexOf(need) >= 0
}
// equal 相等类别的对方词下拉：按对方行位次出条目（含「·第N处」）。
function earlierFlatRowsForBadge(b: CondxBadgeForm): CondxForm | null {
  const hit = flatRows.value.find((f) => f.row === b.againstRow)
  return hit ? hit.condx : null
}
function againstEntries(b: CondxBadgeForm): CondxOccEntry[] {
  const hit = earlierFlatRowsForBadge(b)
  return hit ? condxRowPlaceholders(hit) : []
}
function againstPhKey(b: CondxBadgeForm): string {
  const v = condxVocabOf(b.againstPh || '')
  return v ? condxPosName(v.group, b.againstOccur || 1) : b.againstPh || ''
}
function setBadgeAgainstPh(b: CondxBadgeForm, group: string): void {
  const target = earlierFlatRowsForBadge(b)
  const hit = target ? condxRowPlaceholders(target).find((p) => p.group === group) : undefined
  if (!hit) return
  b.againstPh = hit.baseWord
  b.againstOccur = hit.occur > 1 ? hit.occur : undefined
}
function dimNameOf(dim: string): string {
  const hit = DIMENSION_OPTIONS.find((d) => d.value === dim)
  return hit ? hit.label : dim
}
</script>

<style scoped>
.li-cred-candidate-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.65fr) minmax(0, 1fr);
  gap: 16px;
}

.li-cred-candidate-layout > .li-cred-body {
  max-height: calc(86vh - 120px);
  min-width: 0;
  overflow: auto;
}

@media (max-width: 760px) {
  .li-cred-candidate-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .li-cred-candidate-layout > .li-cred-body {
    max-height: calc(62vh - 135px);
  }
}
/* 条件编辑弹窗（三步漏斗随行内编辑迁入，样式同款随迁） */
.li-cred-header {
  display: flex;
  align-items: center;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-cred-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 4px 0;
}

/* 新增态首步提问（「添加哪种条件？」） */
.li-cred-q {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

/* 行级「非」勾选（卡片上「非」以徽标呈现，开关住在弹窗内） */
.li-cred-neg {
  align-self: flex-start;
}

.li-cred-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.li-condx-neg {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-condx-targets {
  display: flex;
  gap: 8px;
}

.li-condx-card {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 10px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  background: transparent;
  cursor: pointer;
  text-align: left;
}

.li-condx-card.is-active {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.li-condx-card-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-condx-card-note {
  font-size: 11px;
  color: var(--app-text-secondary);
  line-height: 1.5;
}

.li-condx-fmt {
  display: flex;
  gap: 8px;
  align-items: flex-start;
}

.li-condx-mode {
  width: 130px;
  flex: none;
}

.li-condx-tpl {
  flex: 1;
  resize: vertical;
  font-family: var(--app-font-mono, monospace);
  font-size: 13px;
  line-height: 1.6;
  padding: 6px 8px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  background: transparent;
  color: var(--app-text-primary);
}

.li-condx-tpl:focus {
  outline: none;
  border-color: var(--el-color-primary);
}

.li-condx-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
}

/* 模板词元切分预览（位次角标）：字面段灰字 + 占位词 chip；位≥2 的 chip 带
   「第N处」角标（data-pos，复用可选 chip 的 ::after 角标样式先例）、主色描边 */
.li-condx-toks {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  align-items: center;
}

.li-condx-tok-lit {
  font-size: 12px;
  color: var(--app-text-secondary);
  word-break: break-all;
}

.li-condx-tok {
  font-size: 12px;
  padding: 1px 6px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: 10px;
  color: var(--app-text-primary);
}

.li-condx-tok[data-pos] {
  border-color: var(--el-color-primary);
}

.li-condx-tok[data-pos]::after {
  content: attr(data-pos);
  margin-left: 4px;
  padding: 0 3px;
  font-size: 10px;
  line-height: 1.4;
  border-radius: 4px;
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

/* 多段目录模板的段间分隔符（剧本1 帧2「词元：Artist[ {作者} ] / {集名}」） */
.li-condx-tok-sep {
  font-size: 12px;
  font-weight: 600;
  color: var(--el-color-primary);
}

/* 多段模板的层距提示行（帧2 逐字文案） */
.li-condx-gap-hint {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* 作用域附件（refScope）行：供给方规则选择下拉（选项文本=规则描述，可宽） */
.li-condx-refsel {
  width: 260px;
}

/* 作用域附件层距三选下拉 */
.li-condx-gap {
  width: 150px;
}

.li-condx-chip {
  font-size: 12px;
  padding: 2px 8px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: 10px;
  background: transparent;
  cursor: pointer;
  color: var(--app-text-primary);
}

.li-condx-chip:hover {
  border-color: var(--el-color-primary);
  color: var(--el-color-primary);
}

.li-condx-chip.is-example {
  color: var(--app-text-secondary);
}

/* 可选记号词条（模板含 ? 的示例）：虚化虚线边框 + 淡色「可选」角标 */
.li-condx-chip.is-optional {
  border-style: dashed;
  color: var(--app-text-secondary);
}

.li-condx-chip.is-optional::after {
  content: '可选';
  margin-left: 4px;
  padding: 0 3px;
  font-size: 10px;
  line-height: 1.4;
  border-radius: 4px;
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.li-condx-chips-sep {
  color: var(--app-border-color-lighter, var(--app-border-color-light));
}

.li-condx-extra {
  display: flex;
  flex-direction: column;
  gap: 6px;
  border-top: 1px dashed var(--app-border-color-lighter, var(--app-border-color-light));
  padding-top: 8px;
}

.li-condx-extra-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.li-condx-label {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-condx-addsel {
  width: 180px;
}

.li-condx-inline {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.li-condx-inline-label {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-condx-minitpl {
  width: 160px;
  resize: none;
  font-family: var(--app-font-mono, monospace);
  font-size: 12px;
  padding: 4px 6px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  background: transparent;
  color: var(--app-text-primary);
}

.li-condx-mini {
  width: 150px;
}

.li-condx-num {
  width: 110px;
}

.li-condx-dot {
  color: var(--el-color-primary);
  font-size: 10px;
}

.li-condx-fold {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* 行级校验红字（与主视图共用同名词，两份同值） */
.li-red-row-hint {
  margin: 0;
  font-size: 12px;
  color: var(--app-color-danger);
  word-break: break-all;
}

/* 提示级 ⚠（位次漂移提示；与主视图共用同名词，两份同值） */
.li-ref-notice {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-color-warning, var(--app-text-secondary));
  word-break: break-all;
}
</style>
