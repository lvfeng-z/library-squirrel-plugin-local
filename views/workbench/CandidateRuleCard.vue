<template>
  <aside class="li-candidate-card" aria-label="疑似作品集">
    <h3>疑似作品集</h3>
    <div class="li-candidate-detail">
      <strong>{{ candidate.key || '（空键）' }}</strong>
      <span>{{ candidate.size }} 成员</span>
      <span>{{ sourceLabel }}</span>
    </div>
    <p class="li-candidate-path">{{ candidate.dir || '根目录' }}</p>
    <p v-if="candidate.reason" class="li-candidate-note">{{ candidate.reason }}</p>
    <h4>按此建议的识别结果</h4>
    <div ref="scroller" class="li-candidate-list" @scroll="onScroll">
      <div aria-live="polite" :aria-busy="busy" class="li-candidate-result">
        <p v-if="message">{{ message }}</p>
        <template v-else-if="result">
          <p v-if="!result.sets.length">本卡没有成员归入</p>
          <p v-for="set in result.sets" :key="set.id">
            归入「{{ setTitle(set.id) }}」{{ set.memberCount }} / {{ result.memberTotal }}
          </p>
          <p class="li-candidate-note">按此建议预计得到的作品集名</p>
        </template>
      </div>
      <p v-if="candidate.size > members.length" class="li-candidate-note">
        显示前 {{ members.length }} 个成员（共 {{ candidate.size }} 个），预览覆盖全部成员
      </p>
      <div v-for="{ m, parts } in members" :key="m.relPath" class="li-candidate-member">
        <span class="li-candidate-file" :title="m.relPath">
          <span v-if="m.seqText" class="li-candidate-seq">#{{ m.seqText }} </span><span
            v-for="(part, index) in parts.spans"
            :key="index"
            :class="part.kind ? `li-candidate-seg-${part.kind}` : ''"
          >{{ part.text }}</span><span class="li-candidate-note">{{ parts.ext }}</span>
        </span>
        <ul v-if="result" class="li-candidate-works">
          <li v-if="!rowsByPath.get(m.relPath)?.length">未归入作品集</li>
          <li v-for="work in rowsByPath.get(m.relPath)" :key="work.workKey" :title="work.mainFile">
            <span v-if="work.mainFile !== m.relPath || (rowsByPath.get(m.relPath)?.length ?? 0) > 1">
              {{ work.mainFile }}<template v-if="work.mainFile !== m.relPath">（附属文件）</template> ·
            </span>
            <span :class="{ 'li-candidate-assigned': work.status === 'assigned' }">{{ workStatus(work) }}</span>
          </li>
        </ul>
      </div>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { CandidateRuleCardView, CandidateRuleMemberView, CandidateRulePreview, CandidateRuleWork } from './candidateRuleTypes'

const props = defineProps<{
  candidate: CandidateRuleCardView
  members: CandidateRuleMemberView[]
  result: CandidateRulePreview | null
  message: string
  busy: boolean
  scrollTop: number
}>()
const emit = defineEmits<{ scroll: [scrollTop: number] }>()
const scroller = ref<HTMLElement | null>(null)
onMounted(() => {
  if (scroller.value) scroller.value.scrollTop = props.scrollTop
})

function onScroll(): void {
  if (scroller.value) emit('scroll', scroller.value.scrollTop)
}

const sourceLabel = computed(() => props.candidate.source === 'dir'
  ? '目录候选'
  : props.candidate.formName ? `序列·${props.candidate.formName}` : '序列群')
const rowsByPath = computed(() => new Map(props.result?.rows.map((row) => [row.relPath, row.works])))
const setTitles = computed(() => {
  const sets = props.result?.sets || []
  const names = new Map<string, number>()
  const identities = new Map<string, number>()
  for (const { name, identityValue } of sets) {
    names.set(name, (names.get(name) || 0) + 1)
    const key = JSON.stringify([name, identityValue])
    identities.set(key, (identities.get(key) || 0) + 1)
  }
  return new Map(sets.map(({ id, name, identityValue }, index) => {
    if (names.get(name) === 1) return [id, name]
    const label = `${name}（${identityValue}）`
    return [id, identities.get(JSON.stringify([name, identityValue])) === 1 ? label : `${label} #${index + 1}`]
  }))
})

function setTitle(id?: string): string {
  return id ? setTitles.value.get(id) || '' : ''
}

function workStatus(work: CandidateRuleWork): string {
  switch (work.status) {
    case 'assigned': return `归入 ${setTitle(work.setId)}`
    case 'taken': return '已由其他规则归集'
    case 'excludedByDraftNote': return '作为说明文件'
    case 'notMatched': return '未归入'
  }
}
</script>

<style scoped>
.li-candidate-card {
  min-width: 0;
  align-self: start;
  display: flex;
  flex-direction: column;
  max-height: calc(86vh - 120px);
  border: 1px solid var(--app-border-color, var(--el-border-color));
  border-radius: 8px;
  padding: 12px;
  gap: 6px;
}

.li-candidate-card h3,
.li-candidate-card h4,
.li-candidate-card p { margin: 0; }
.li-candidate-detail { display: flex; flex-wrap: wrap; gap: 4px 10px; }
.li-candidate-path { overflow-wrap: anywhere; }
.li-candidate-note { color: var(--app-text-secondary); font-size: 12px; }
.li-candidate-list { min-height: 0; overflow: auto; scrollbar-gutter: stable; }
.li-candidate-result { min-height: 48px; padding: 3px 0 6px; }
.li-candidate-member {
  border-top: 1px solid var(--app-border-color, var(--el-border-color));
  padding: 6px 0;
  display: flex;
  justify-content: space-between;
  gap: 8px;
  overflow-wrap: anywhere;
}
.li-candidate-member > * { min-width: 0; }
.li-candidate-works { list-style: none; font-size: 12px; padding: 0; margin: 0; }
.li-candidate-assigned { color: var(--el-color-success); }
.li-candidate-seq,
.li-candidate-seg-seq { color: var(--el-color-warning); }
.li-candidate-seg-author { background: var(--el-color-primary-light-9); }
.li-candidate-seg-workId { background: var(--el-color-warning-light-9); }
.li-candidate-seg-title { background: var(--el-color-success-light-9); }

@media (max-width: 760px) {
  .li-candidate-card { grid-row: 1; max-height: 30vh; }
}
</style>
