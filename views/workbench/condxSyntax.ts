type Kind = 'literal' | 'value' | 'sequence' | 'choice' | 'quantifier' | 'marker'
interface Expr {
  kind: Kind
  pos: number
  text: string
  end: number
  children: Expr[]
  separator?: string
  slot?: number
}
export interface SyntaxSlot {
  word: string
  pos: number
  repeat: boolean
  required: boolean
  name?: string
}
const brackets = new Map([['[', ']'], ['【', '】'], ['(', ')'], ['（', '）'], ['「', '」'], ['『', '』']])
function fail(pos: number, reason: string): never {
  throw new Error(`匹配模板第 ${pos} 个字符：${reason}`)
}
function node(kind: Kind, pos: number, text = '', children: Expr[] = [], end = pos): Expr {
  return { kind, pos, text, children, end }
}
function sequence(pos: number, items: Expr[]): Expr {
  const children: Expr[] = []
  for (const item of items) {
    const previous = children.at(-1)
    if (item.kind === 'literal' && previous?.kind === 'literal') {
      previous.text += item.text
      previous.end = item.end
    } else children.push({ ...item })
  }
  return node('sequence', pos, '', children)
}
function literal(items: Expr[]): string {
  return items.every((item) => item.kind === 'literal') ? items.map((item) => item.text).join('') : ''
}
function signature(expr: Expr, base = 0, repeated = false): SyntaxSlot[] {
  const { kind, children, pos, text } = expr
  if (kind === 'value') {
    if (text === '任意') {
      if (repeated) fail(pos, '占位词 {任意} 不允许重复')
      return []
    }
    expr.slot = base
    return [{ word: text, pos, repeat: repeated, required: true }]
  }
  if (kind === 'sequence') {
    const slots: SyntaxSlot[] = []
    for (const child of children) slots.push(...signature(child, base + slots.length, repeated))
    return slots
  }
  if (kind === 'choice') {
    const slots = signature(children[0], base, repeated)
    for (const branch of children.slice(1)) {
      const other = signature(branch, base, repeated)
      const message = '候选各分支须取同一个占位词，且单值或多值的类别一致'
      if (slots.length !== other.length) fail(branch.pos, message)
      for (const [index, slot] of slots.entries()) {
        const candidate = other[index]
        if (slot.word !== candidate.word || slot.repeat !== candidate.repeat) fail(candidate.pos, message)
        slot.required &&= candidate.required
      }
    }
    return slots
  }
  if (kind === 'quantifier') {
    if (repeated) fail(pos, '要重复的内容里不能再使用量词')
    const slots = signature(children[0], base, text !== '?')
    if (text !== '?') {
      if (!slots.length) fail(pos, '要重复的内容须含可重复的占位词（标签/作者/集名）')
      for (const slot of slots) {
        if (!['标签', '作者', '集名'].includes(slot.word)) fail(slot.pos, `占位词 {${slot.word}} 不允许重复`)
      }
      const edges = repeatEdges(children[0], [{ count: 0, closer: '', bare: false, closed: false }])
      if (edges.some((edge) => !edge.bare && !(edge.count === 3 && edge.closed))) {
        fail(pos, '要重复的内容须由成对方括号包裹（如 [{作者}+]），或为带分隔文字的单个占位词（如 {{标签}+;_}）')
      }
      if (edges.some((edge) => edge.bare)) {
        if (edges.some((edge) => !edge.bare)) fail(pos, '同一处重复的各候选须统一写法：都用单个占位词加分隔文字，或都用成对方括号')
        if (!expr.separator) fail(pos, '占位词重复须指定分隔文字（分隔参数），如 {{标签}+;_}')
      }
    }
    if (text !== '+') for (const slot of slots) slot.required = false
    return slots
  }
  return []
}
interface Edge { count: number; closer: string; bare: boolean; closed: boolean }
function repeatEdges(expr: Expr, incoming: Edge[]): Edge[] {
  if (expr.kind === 'sequence') return expr.children.reduce((edges, child) => repeatEdges(child, edges), incoming)
  if (expr.kind === 'choice') {
    const unique = new Map<string, Edge>()
    for (const child of expr.children) {
      for (const edge of repeatEdges(child, incoming)) unique.set(JSON.stringify(edge), edge)
    }
    return [...unique.values()]
  }
  return incoming.map(({ count, closer }) => {
    if (count === 0 && expr.kind === 'literal') closer = brackets.get(expr.text[0]) || ''
    return { count: Math.min(3, count + 1), closer, bare: count === 0 && expr.kind === 'value',
      closed: expr.kind === 'literal' && expr.text.endsWith(closer) && closer !== '' }
  })
}
function boundaries(expr: Expr, pending: boolean): boolean {
  switch (expr.kind) {
    case 'literal': return false
    case 'value':
      if (pending) fail(expr.pos, '相邻的占位词之间缺少切分边界——请加入分隔文字')
      return true
    case 'sequence': return expr.children.reduce((state, child) => boundaries(child, state), pending)
    case 'choice': return expr.children.map((child) => boundaries(child, pending)).some(Boolean)
    case 'quantifier': return boundaries(expr.children[0], pending) || (expr.text !== '+' && pending)
    default: return pending
  }
}

export function parseSyntaxSegment(tpl: string, offset: number, vocabulary: (word: string) => unknown) {
  if (!tpl.trim()) fail(offset + 1, '格式模板不能为空')
  const input = Array.from(tpl)
  let at = 0

  function group(start: number, pos: number, body: Expr[]): Expr {
    const bars: number[] = []
    let quant = -1
    let separator = -1
    for (const [index, item] of body.entries()) {
      if (item.kind !== 'marker') continue
      if (item.text === '|') bars.push(index)
      else if (item.text === ';') {
        if (separator >= 0) fail(item.pos, '分隔文字中的结构字符须转义')
        separator = index
      } else {
        if (quant >= 0) fail(item.pos, '同层花括号只能使用一个量词')
        quant = index
      }
    }
    if (bars.length) {
      if (quant >= 0 || separator >= 0) fail(pos, '同层花括号不能混用候选、量词或分隔文字')
      let begin = 0
      const branches = [...bars, body.length].map((end) => {
        if (begin === end) fail(pos, '候选内容不能为空')
        const branch = sequence(body[begin].pos, body.slice(begin, end))
        begin = end + 1
        return branch
      })
      return node('choice', pos, '', branches, offset + at)
    }
    if (quant < 0) {
      const word = literal(body)
      if (separator < 0 && vocabulary(word)) return node('value', pos, word, [], offset + at)
      fail(pos, '花括号中须填写占位词、候选或带量词的内容')
    }
    const mark = body[quant].text
    let param = ''
    if (separator >= 0) {
      if (mark === '?' || separator !== quant + 1) fail(body[separator].pos, '分号只能紧跟重复量词 + 或 *')
      param = literal(body.slice(separator + 1))
      if (!param) fail(body[separator].pos, '分隔文字须为非空固定文本，结构字符须转义')
    }
    if (quant === 0 || quant !== (separator < 0 ? body.length : separator) - 1) {
      fail(body[quant].pos, '量词须位于完整内容之后')
    }
    const word = literal(body.slice(0, quant))
    if (vocabulary(word)) {
      const value = '{' + word + '}'
      if (mark === '?') {
        const opener = input[start - 1]
        const closer = input[at]
        const unit = opener && closer && brackets.get(opener) === closer ? opener + value + closer : value
        fail(pos, `旧简写已停用，请改为 {${unit}?}`)
      }
      fail(pos, `旧简写已停用，重复括号内的取值可写 [{${value}${mark};${param || ' '}}]，重复完整括号可写 {[${value}]${mark}}。旧默认可选空白须按样本显式处理`)
    }
    return { ...node('quantifier', pos, mark, [sequence(body[0].pos, body.slice(0, quant))], offset + at), separator: param }
  }

  function read(depth: number): Expr[] {
    const items: Expr[] = []
    while (at < input.length) {
      const start = at
      const pos = offset + start + 1
      const char = input[at]
      if (char === '}') {
        if (depth === 0) fail(pos, '花括号没有对应的左括号')
        break
      }
      at++
      if (char === '\\') {
        if (at === input.length || !'\\{}+*|?;'.includes(input[at])) fail(pos, '无效转义')
        items.push(node('literal', pos, input[at++], [], offset + at))
      } else if (char === '{') {
        if (depth === 32) fail(pos, '花括号最多嵌套 32 层')
        const contents = read(depth + 1)
        if (at === input.length) fail(pos, '花括号没有对应的右括号')
        at++
        items.push(group(start, pos, contents))
      } else items.push(node(depth > 0 && '+*|?;'.includes(char) ? 'marker' : 'literal', pos, char))
    }
    return items
  }

  const root = sequence(offset + 1, read(0))
  const slots = signature(root)
  boundaries(root, false)
  const values: Expr[] = []
  function collect(expr: Expr) {
    if (expr.kind === 'value') values.push(expr)
    for (const child of expr.children) collect(child)
  }
  collect(root)
  return { slots, values }
}
