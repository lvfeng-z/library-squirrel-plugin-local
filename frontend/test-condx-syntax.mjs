import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { registerHooks } from 'node:module'
import { test } from 'node:test'

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === './condxSyntax') return nextResolve('./condxSyntax.ts', context)
    return nextResolve(specifier, context)
  }
})

const {
  CONDX_EXAMPLES, condxNormalizeTpl, condxRowAllPlaceholders, condxRowError,
  condxRowPlaceholders, condxTplSegOccurChips, parseCondxFormSyntax, structureExtractionCaptureOptions
} = await import('../views/workbench/ruleFormModel.ts')

const fixtures = JSON.parse(readFileSync(new URL('../testdata/condx_syntax.json', import.meta.url), 'utf8'))
for (const example of fixtures) {
  test(`${example.target}: ${example.template}`, () => {
    const target = { file: 'file', directory: 'dir', sequence: 'seq' }[example.target]
    const parsed = parseCondxFormSyntax(example.template, target)
    if (example.errorPosition) {
      assert.match(parsed.error, new RegExp(`第 ${example.errorPosition} 个字符`))
      assert.ok(parsed.error.includes(example.diagnostic), parsed.error)
    } else {
      assert.equal(parsed.error, undefined)
      assert.deepEqual(parsed.slots.map((slot) => {
        const kind = slot.repeat ? (slot.required ? '+' : '*') : (slot.required ? '1' : '?')
        return `${slot.name}:${kind}`
      }), example.slots || [])
    }
  })
}

test('内置示例均可用', () => {
  for (const example of CONDX_EXAMPLES) {
    assert.equal(parseCondxFormSyntax(example.template, example.target).error, undefined, example.name)
  }
})

test('候选共用位置，值校验只允许引用单值位置', () => {
  const row = {
    target: 'file', format: { mode: 'template', tpl: '{{[{标签}]+}|{【{标签}】+}}-{标签}' },
    attach: [], badges: []
  }
  assert.deepEqual(condxRowAllPlaceholders(row).map((slot) => [slot.group, slot.repeat]), [['tag', true], ['tag__2', false]])
  assert.deepEqual(condxRowPlaceholders(row).map((slot) => slot.group), ['tag__2'])
})

test('作品集产出可引用第 2 处标签，值校验仍只允许第 1 处', () => {
  const row = {
    target: 'dir', format: { mode: 'template', tpl: '{({标签})?}{ ?}[{作者}]{ ?}{标题}{ ?}{[{标签}]*; }' },
    attach: [], badges: []
  }
  assert.deepEqual(structureExtractionCaptureOptions([{ condition: row }]).filter(({ value }) => value.startsWith('tag')), [
    { value: 'tag', label: '{标签}' },
    { value: 'tag__2', label: '{标签·第2处}' }
  ])
  assert.deepEqual(condxRowPlaceholders(row).filter(({ group }) => group.startsWith('tag')).map(({ group }) => group), ['tag'])
})

test('候选在模板标记中共享位置，目录段编号连续', () => {
  const { groups } = condxTplSegOccurChips('{[{作者}]|【{作者}】}/{2}{作者}')
  const names = groups.map((group) => group.toks.filter((token) => token.ph).map((token) => token.posName))
  assert.deepEqual(names, [['author', 'author'], ['author__2']])
})

test('纯字面模板、包含词及附加条件诊断', () => {
  const row = { target: 'dir', format: { mode: 'template', tpl: String.raw`\{作品\}` }, attach: [], badges: [] }
  assert.equal(condxNormalizeTpl(row.format.tpl), row.format.tpl)
  assert.equal(condxRowError(1, row, []), '')
  assert.equal(condxRowError(1, { ...row, format: { mode: 'contains', word: '雨景' } }, []), '')
  assert.match(condxRowError(1, { ...row, attach: [{ kind: 'parentFormat', tpl: '{标签?}' }] }, []), /第 1 个字符.*\{\{标签\}\?\}/)
})
