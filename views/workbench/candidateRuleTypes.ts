import type RuleEditDialog from './RuleEditDialog.vue'

type RuleEditorProps = InstanceType<typeof RuleEditDialog>['$props']
export type LibraryPreview = NonNullable<RuleEditorProps['previewResult']>

export interface CandidateRuleArchiveView {
  rules: RuleEditorProps['allRules']
  resourceTypes?: RuleEditorProps['aggTypes']
}

export interface CandidateRuleEditorResponse {
  ok: boolean
  error?: string
  rulesView?: CandidateRuleArchiveView
  candidateRuleSample?: CandidateRuleSample
  candidateRulePreview?: CandidateRulePreview
  rulePreview?: LibraryPreview
}

export interface CandidateRuleMember {
  relPath: string
  seqText?: string
}

export interface CandidateRuleCardView {
  key: string
  dir: string
  source: string
  formName?: string
  size: number
  reason?: string
  members: CandidateRuleMember[]
}

export interface CandidateRuleSample {
  candidate: CandidateRuleCardView
  version: string
}

export interface CandidateRuleWork {
  workKey: string
  mainFile: string
  status: 'assigned' | 'taken' | 'notMatched' | 'excludedByDraftNote'
  setId?: string
}

export interface CandidateRulePreview {
  version: string
  memberTotal: number
  rows: { relPath: string; works: CandidateRuleWork[] }[]
  sets: { id: string; name: string; identityValue: string; workCount: number; memberCount: number }[]
}

export interface CandidateRuleMemberView {
  m: CandidateRuleMember
  parts: { spans: { text: string; kind?: string }[]; ext: string }
}
