<template>
  <RuleEditDialog
    :state="true"
    mode="rule"
    candidate-mode
    :rule="newRule"
    :all-rules="archive?.rules"
    :agg-types="archive?.resourceTypes"
    :saving="saving"
    :save-error="saveError"
    :preview-available="!invalidated"
    :previewing="libraryPreviewing"
    :preview-result="libraryPreview"
    :preview-error="libraryPreviewError"
    @update:state="onVisibilityChange"
    @candidate-draft="onDraft"
    @save="saveRule"
    @preview="previewLibrary"
    @preview-close="libraryPreview = null"
  >
    <template #candidate-card="{ nested }">
      <CandidateRuleCard
        :key="String(nested)"
        :candidate="candidate"
        :members="members"
        :result="result"
        :message="status"
        :busy="busy"
        :scroll-top="scrollTop"
        @scroll="scrollTop = $event"
      />
    </template>
  </RuleEditDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import CandidateRuleCard from './CandidateRuleCard.vue'
import RuleEditDialog from './RuleEditDialog.vue'
import type {
  CandidateRuleArchiveView,
  CandidateRuleCardView,
  CandidateRuleEditorResponse,
  CandidateRuleMemberView,
  CandidateRulePreview,
  LibraryPreview,
} from './candidateRuleTypes'

const props = defineProps<{
  root: string
  candidateId: string
  candidate: CandidateRuleCardView
  members: CandidateRuleMemberView[]
  invalidated: boolean
  request: (action: string, payload: Record<string, unknown>) => Promise<CandidateRuleEditorResponse>
}>()
const emit = defineEmits<{ closed: []; saved: [] }>()

const newRule = {
  id: '', isNew: true, source: 'manual', description: '', enabled: true, category: 'workset', extractions: [],
}
const archive = shallowRef<CandidateRuleArchiveView | null>(null)
const sampleVersion = ref('')
const sampleError = ref('')
const result = shallowRef<CandidateRulePreview | null>(null)
const trialError = ref('')
const busy = ref(false)
const started = ref(false)
const scrollTop = ref(0)
const saving = ref(false)
const saveError = ref('')
const libraryPreview = shallowRef<LibraryPreview | null>(null)
const libraryPreviewing = ref(false)
const libraryPreviewError = ref('')
const staleMessage = '识别结果或规则档案已变化，请重新识别后打开候选卡片'

let active = true
let draft: string | null = null
let nested = false
let revision = 0
let timer: ReturnType<typeof setTimeout> | undefined
let lastCommitted: { draft: string; result: CandidateRulePreview } | null = null
let lastNested: { draft: string; result: CandidateRulePreview } | null = null

const status = computed(() => {
  if (props.invalidated) return staleMessage
  if (sampleError.value) return sampleError.value
  if (!sampleVersion.value) return '正在读取候选卡片…'
  if (trialError.value) return trialError.value
  if (busy.value) return '正在按草稿规则预览本组成员…'
  if (result.value) return ''
  return started.value ? '请补全作品集规则' : '请填写成员条件，并选择按什么归为同一作品集'
})

function cancelPending(): void {
  revision++
  clearTimeout(timer)
  busy.value = false
}

function scheduleTrial(): void {
  cancelPending()
  result.value = null
  trialError.value = ''
  if (!active || !draft || props.invalidated || !sampleVersion.value) return
  const stored = lastCommitted?.draft === draft ? lastCommitted : lastNested?.draft === draft ? lastNested : null
  if (stored) {
    result.value = stored.result
    if (!nested) lastCommitted = stored
    return
  }
  const requestRevision = revision
  const requestDraft = draft
  const requestNested = nested
  const version = sampleVersion.value
  busy.value = true
  timer = setTimeout(async () => {
    const response = await props.request('previewCandidateRule', {
      root: props.root,
      candidateId: props.candidateId,
      candidateRuleVersion: version,
      rule: JSON.parse(requestDraft),
    })
    if (!active || props.invalidated || requestRevision !== revision) return
    busy.value = false
    const trial = response.candidateRulePreview
    if (!response.ok || !trial || trial.version !== version || trial.memberTotal !== props.candidate.size) {
      trialError.value = response.error || '候选成员或识别上下文不完整，无法按草稿规则预览本组成员'
      if (response.error === staleMessage) {
        sampleError.value = staleMessage
        sampleVersion.value = ''
        lastCommitted = null
        lastNested = null
      }
      return
    }
    result.value = trial
    if (requestNested) lastNested = { draft: requestDraft, result: trial }
    else lastCommitted = { draft: requestDraft, result: trial }
  }, 250)
}

function onDraft(payload: string | null, isNested: boolean, hasStarted: boolean): void {
  started.value = hasStarted || isNested
  draft = payload
  nested = isNested
  scheduleTrial()
}

watch(() => props.invalidated, (invalid) => {
  if (!invalid) return
  cancelPending()
  result.value = null
  libraryPreview.value = null
  lastCommitted = null
  lastNested = null
}, { flush: 'sync' })

onMounted(async () => {
  const [sampleResponse, archiveResponse] = await Promise.all([
    props.request('candidateRuleSample', { root: props.root, candidateId: props.candidateId }),
    props.request('getRules', { root: props.root }),
  ])
  if (!active || props.invalidated) return
  const sample = sampleResponse.candidateRuleSample
  if (!sampleResponse.ok || !sample || sample.candidate.size !== props.candidate.size) {
    sampleError.value = sampleResponse.error || '候选成员或识别上下文不完整，无法按草稿规则预览本组成员'
  } else {
    sampleVersion.value = sample.version
    scheduleTrial()
  }
  if (archiveResponse.ok) archive.value = archiveResponse.rulesView || null
  else saveError.value = archiveResponse.error || '读取规则档案失败'
})

function close(): void {
  active = false
  cancelPending()
  emit('closed')
}

function onVisibilityChange(open: boolean): void {
  if (!open && !saving.value) close()
}

onBeforeUnmount(() => {
  active = false
  cancelPending()
})

async function saveRule(rule: unknown): Promise<void> {
  if (saving.value) return
  saving.value = true
  saveError.value = ''
  const response = await props.request('saveRule', { root: props.root, rule })
  if (!active) return
  saving.value = false
  if (!response.ok) {
    saveError.value = response.error || '保存规则失败'
    return
  }
  emit('saved')
  close()
}

async function previewLibrary(rule: unknown): Promise<void> {
  libraryPreviewing.value = true
  libraryPreviewError.value = ''
  libraryPreview.value = null
  const response = await props.request('previewRule', { root: props.root, rule })
  if (!active || props.invalidated) return
  libraryPreviewing.value = false
  if (response.ok && response.rulePreview) libraryPreview.value = response.rulePreview
  else libraryPreviewError.value = response.error || '预览匹配失败'
}
</script>
