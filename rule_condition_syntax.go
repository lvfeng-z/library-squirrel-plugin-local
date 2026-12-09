package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type condxExprKind uint8

const (
	condxLiteral condxExprKind = iota
	condxValue
	condxSequence
	condxChoice
	condxQuantifier
	condxMarker
)

type condxExpr struct {
	kind      condxExprKind
	pos       int
	text      string
	children  []*condxExpr
	quant     rune
	separator string
	slot      int
}

type condxSlot struct {
	word, name       string
	pos              int
	repeat, required bool
}

type condxSyntaxError struct {
	pos    int
	reason string
}

func (e *condxSyntaxError) Error() string {
	return fmt.Sprintf("匹配模板第 %d 个字符：%s", e.pos, e.reason)
}

func condxSyntaxErr(pos int, format string, args ...any) error {
	return &condxSyntaxError{pos, fmt.Sprintf(format, args...)}
}

type condxSyntaxParser struct {
	input      []rune
	at, offset int
}

func (p *condxSyntaxParser) sequence(depth int) ([]*condxExpr, error) {
	var nodes []*condxExpr
	for p.at < len(p.input) {
		i := p.at
		pos := p.offset + i + 1
		r := p.input[i]
		if r == '}' {
			if depth == 0 {
				return nil, condxSyntaxErr(pos, "花括号没有对应的左括号")
			}
			break
		}
		p.at++
		node := &condxExpr{kind: condxLiteral, pos: pos, text: string(r)}
		switch {
		case r == '\\':
			if p.at == len(p.input) || !strings.ContainsRune(`\\{}+*|?;`, p.input[p.at]) {
				return nil, condxSyntaxErr(pos, "无效转义")
			}
			node.text = string(p.input[p.at])
			p.at++
		case r == '{':
			if depth == 32 {
				return nil, condxSyntaxErr(pos, "花括号最多嵌套 32 层")
			}
			body, err := p.sequence(depth + 1)
			if err != nil {
				return nil, err
			}
			if p.at == len(p.input) {
				return nil, condxSyntaxErr(pos, "花括号没有对应的右括号")
			}
			// 分隔参数只接受字面串，因此保留嵌套组的原始节点类别。
			p.at++
			node, err = p.group(i, pos, body)
			if err != nil {
				return nil, err
			}
		case depth > 0 && strings.ContainsRune("+*|?;", r):
			node.kind = condxMarker
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func condxSyntaxSequence(pos int, nodes []*condxExpr) *condxExpr {
	var items []*condxExpr
	var literal strings.Builder
	literalPos := 0
	flush := func() {
		if literal.Len() > 0 {
			items = append(items, &condxExpr{kind: condxLiteral, pos: literalPos, text: literal.String()})
			literal.Reset()
		}
	}
	for _, node := range nodes {
		if node.kind == condxLiteral {
			if literal.Len() == 0 {
				literalPos = node.pos
			}
			literal.WriteString(node.text)
			continue
		}
		flush()
		items = append(items, node)
	}
	flush()
	return &condxExpr{kind: condxSequence, pos: pos, children: items}
}

func condxSyntaxLiteral(nodes []*condxExpr) (string, bool) {
	var s strings.Builder
	for _, node := range nodes {
		if node.kind != condxLiteral {
			return "", false
		}
		s.WriteString(node.text)
	}
	return s.String(), s.Len() > 0
}

func (p *condxSyntaxParser) group(start, pos int, body []*condxExpr) (*condxExpr, error) {
	var bars []int
	quant, separator := -1, -1
	for i, node := range body {
		if node.kind != condxMarker {
			continue
		}
		switch node.text {
		case "|":
			bars = append(bars, i)
		case ";":
			if separator >= 0 {
				return nil, condxSyntaxErr(node.pos, "分隔文字中的结构字符须转义")
			}
			separator = i
		default:
			if quant >= 0 {
				return nil, condxSyntaxErr(node.pos, "同层花括号只能使用一个量词")
			}
			quant = i
		}
	}
	if len(bars) > 0 {
		if quant >= 0 || separator >= 0 {
			return nil, condxSyntaxErr(pos, "同层花括号不能混用候选、量词或分隔文字")
		}
		var branches []*condxExpr
		begin := 0
		for _, end := range append(bars, len(body)) {
			if begin == end {
				return nil, condxSyntaxErr(pos, "候选内容不能为空")
			}
			branches = append(branches, condxSyntaxSequence(body[begin].pos, body[begin:end]))
			begin = end + 1
		}
		return &condxExpr{kind: condxChoice, pos: pos, children: branches}, nil
	}
	if quant < 0 {
		if separator < 0 {
			if word, ok := condxSyntaxLiteral(body); ok && condxVocab[word] != "" {
				return &condxExpr{kind: condxValue, pos: pos, text: word}, nil
			}
		}
		return nil, condxSyntaxErr(pos, "花括号中须填写占位词、候选或带量词的内容")
	}
	mark := rune(body[quant].text[0])
	end := len(body)
	param := ""
	if separator >= 0 {
		if mark == '?' || separator != quant+1 {
			return nil, condxSyntaxErr(body[separator].pos, "分号只能紧跟重复量词 + 或 *")
		}
		var ok bool
		param, ok = condxSyntaxLiteral(body[separator+1:])
		if !ok {
			return nil, condxSyntaxErr(body[separator].pos, "分隔文字须为非空固定文本，结构字符须转义")
		}
		end = separator
	}
	if quant == 0 || quant != end-1 {
		return nil, condxSyntaxErr(body[quant].pos, "量词须位于完整内容之后")
	}
	if word, ok := condxSyntaxLiteral(body[:quant]); ok && condxVocab[word] != "" {
		return nil, p.legacyError(start, pos, word, mark, param)
	}
	unit := condxSyntaxSequence(body[0].pos, body[:quant])
	return &condxExpr{kind: condxQuantifier, pos: pos, quant: mark, separator: param, children: []*condxExpr{unit}}, nil
}

func (p *condxSyntaxParser) legacyError(start, pos int, word string, mark rune, param string) error {
	value := "{" + word + "}"
	if mark == '?' {
		if start > 0 && p.at < len(p.input) && condxOpenBrackets[p.input[start-1]] == p.input[p.at] {
			return condxSyntaxErr(pos, "旧简写已停用，请改为 {%c%s%c?}", p.input[start-1], value, p.input[p.at])
		}
		return condxSyntaxErr(pos, "旧简写已停用，请改为 {%s?}", value)
	}
	if param == "" {
		param = " "
	}
	return condxSyntaxErr(pos, "旧简写已停用，重复括号内的取值可写 [{%s%c;%s}]，重复完整括号可写 {[%s]%c}。旧默认可选空白须按样本显式处理", value, mark, param, value, mark)
}

// 签名按书写位置排列。候选的各支共用起始位置，必选性取各支交集。
func condxSyntaxSignature(node *condxExpr, base int, repeated bool) ([]condxSlot, error) {
	switch node.kind {
	case condxValue:
		if node.text == "任意" {
			if repeated {
				return nil, condxSyntaxErr(node.pos, "占位词 {%s} 不允许重复", node.text)
			}
			node.slot = -1
			return nil, nil
		}
		node.slot = base
		return []condxSlot{{word: node.text, pos: node.pos, repeat: repeated, required: true}}, nil
	case condxSequence:
		var slots []condxSlot
		for _, child := range node.children {
			part, err := condxSyntaxSignature(child, base+len(slots), repeated)
			if err != nil {
				return nil, err
			}
			slots = append(slots, part...)
		}
		return slots, nil
	case condxChoice:
		var slots []condxSlot
		for i, branch := range node.children {
			part, err := condxSyntaxSignature(branch, base, repeated)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				slots = part
				continue
			}
			if len(part) != len(slots) {
				return nil, condxSyntaxErr(branch.pos, "候选各分支须取同一个占位词，且单值或多值的类别一致")
			}
			for j := range slots {
				if part[j].word != slots[j].word || part[j].repeat != slots[j].repeat {
					return nil, condxSyntaxErr(part[j].pos, "候选各分支须取同一个占位词，且单值或多值的类别一致")
				}
				slots[j].required = slots[j].required && part[j].required
			}
		}
		return slots, nil
	case condxQuantifier:
		if repeated {
			return nil, condxSyntaxErr(node.pos, "要重复的内容里不能再使用量词")
		}
		isRepeat := node.quant != '?'
		unit := node.children[0]
		slots, err := condxSyntaxSignature(unit, base, isRepeat)
		if err != nil {
			return nil, err
		}
		if isRepeat {
			if len(slots) == 0 {
				return nil, condxSyntaxErr(node.pos, "要重复的内容须含可重复的占位词（标签/作者/集名）")
			}
			for _, slot := range slots {
				if !condxRepeatable[slot.word] {
					return nil, condxSyntaxErr(slot.pos, "占位词 {%s} 不允许重复", slot.word)
				}
			}
			if err := condxSyntaxRepeatUnit(node, unit); err != nil {
				return nil, err
			}
		}
		if node.quant != '+' {
			for i := range slots {
				slots[i].required = false
			}
		}
		return slots, nil
	}
	return nil, nil
}

// 每条路径须是裸词或有成对括号的单位。等价边缘共用状态，连续候选无须枚举组合。
func condxSyntaxRepeatUnit(group, unit *condxExpr) error {
	states := condxSyntaxRepeatEdges(unit, map[condxRepeatEdge]bool{{}: true})
	bare, wrapped := false, false
	for state := range states {
		if state.bare {
			bare = true
		} else if state.count == 3 && state.closed {
			wrapped = true
		} else {
			return condxSyntaxErr(group.pos, "要重复的内容须由成对方括号包裹（如 [{作者}+]），或为带分隔文字的单个占位词（如 {{标签}+;_}）")
		}
	}
	if bare && wrapped {
		return condxSyntaxErr(group.pos, "同一处重复的各候选须统一写法：都用单个占位词加分隔文字，或都用成对方括号")
	}
	if bare && group.separator == "" {
		return condxSyntaxErr(group.pos, "占位词重复须指定分隔文字（分隔参数），如 {{标签}+;_}")
	}
	return nil
}

type condxRepeatEdge struct {
	count        int
	closer       rune
	bare, closed bool
}

func condxSyntaxRepeatEdges(node *condxExpr, incoming map[condxRepeatEdge]bool) map[condxRepeatEdge]bool {
	switch node.kind {
	case condxSequence:
		for _, child := range node.children {
			incoming = condxSyntaxRepeatEdges(child, incoming)
		}
		return incoming
	case condxChoice:
		out := map[condxRepeatEdge]bool{}
		for _, branch := range node.children {
			for state := range condxSyntaxRepeatEdges(branch, incoming) {
				out[state] = true
			}
		}
		return out
	default:
		out := map[condxRepeatEdge]bool{}
		for state := range incoming {
			if state.count == 0 && node.kind == condxLiteral {
				first, _ := utf8.DecodeRuneInString(node.text)
				state.closer = condxOpenBrackets[first]
			}
			state.bare = state.count == 0 && node.kind == condxValue
			state.count = min(3, state.count+1)
			last, _ := utf8.DecodeLastRuneInString(node.text)
			state.closed = node.kind == condxLiteral && state.closer == last
			out[state] = true
		}
		return out
	}
}

// pending 表示一条可达路径以待分界的取值结束。路径汇合时保留最严格的路径。
func condxSyntaxBoundaries(node *condxExpr, pending bool) (bool, error) {
	switch node.kind {
	case condxLiteral:
		return false, nil
	case condxValue:
		if pending {
			return false, condxSyntaxErr(node.pos, "相邻的占位词之间缺少切分边界——请加入分隔文字")
		}
		return true, nil
	case condxSequence:
		for _, child := range node.children {
			next, err := condxSyntaxBoundaries(child, pending)
			if err != nil {
				return false, err
			}
			pending = next
		}
	case condxChoice:
		out := false
		for _, branch := range node.children {
			next, err := condxSyntaxBoundaries(branch, pending)
			if err != nil {
				return false, err
			}
			out = out || next
		}
		return out, nil
	case condxQuantifier:
		next, err := condxSyntaxBoundaries(node.children[0], pending)
		return next || (node.quant != '+' && pending), err
	}
	return pending, nil
}

func condxSyntaxSegment(tpl string, offset, base int) (*condxExpr, []condxSlot, error) {
	if strings.TrimSpace(tpl) == "" {
		return nil, nil, condxSyntaxErr(offset+1, "格式模板不能为空")
	}
	parser := condxSyntaxParser{input: []rune(tpl), offset: offset}
	nodes, err := parser.sequence(0)
	if err != nil {
		return nil, nil, err
	}
	root := condxSyntaxSequence(offset+1, nodes)
	slots, err := condxSyntaxSignature(root, base, false)
	if err != nil {
		return nil, nil, err
	}
	if _, err := condxSyntaxBoundaries(root, false); err != nil {
		return nil, nil, err
	}
	return root, slots, nil
}

func condxSyntaxTarget(slots []condxSlot, opts deriveOpts) error {
	occ := map[string]int{}
	optionalPos := 0
	hasRequiredKey := false
	for i := range slots {
		slot := &slots[i]
		en := condxVocab[slot.word]
		if en == "key" && !opts.allowKey {
			return condxSyntaxErr(slot.pos, "占位词 {%s} 仅可用于序列模板", slot.word)
		}
		if opts.requireSeq && !slot.required && (en == "key" || en == "seq" && occ[en] == 0) {
			return condxSyntaxErr(slot.pos, "占位词 {%s} 必须在所有候选路径（「|」的每一条分支）上都参与匹配", slot.word)
		}
		if opts.requireSeq && slot.repeat {
			return condxSyntaxErr(slot.pos, "序列模板不支持重复取值")
		}
		if !slot.required && optionalPos == 0 {
			optionalPos = slot.pos
		}
		hasRequiredKey = hasRequiredKey || slot.required && en != "seq"
		if en == "work" && occ["workid"] > 0 || en == "workid" && occ["work"] > 0 {
			return condxSyntaxErr(slot.pos, "{作品标识} 与 {作品号} 不可在同一模板使用")
		}
		name, err := condxPosOccur(occ, slot.word, en)
		if err != nil {
			return condxSyntaxErr(slot.pos, "%s", err)
		}
		slot.name = name
	}
	if opts.requireSeq && occ["seq"] == 0 {
		return condxSyntaxErr(1, "序列模板须包含 {序号}")
	}
	if opts.requireSeq && optionalPos > 0 && !hasRequiredKey {
		return condxSyntaxErr(optionalPos, "序列成员格式的成套键为空：可缺席的片段不参与比较，{序号} 之外须至少保留一个必选占位词（或 {公共段}）")
	}
	return nil
}

func parseCondxSyntax(tpl string, opts deriveOpts) (*condxExpr, []condxSlot, error) {
	root, slots, err := condxSyntaxSegment(tpl, 0, 0)
	if err != nil {
		return nil, nil, err
	}
	if err := condxSyntaxTarget(slots, opts); err != nil {
		return nil, nil, err
	}
	return root, slots, nil
}

func parseDirCondxSyntax(tpl string) ([]*condxExpr, []dirSegGap, []condxSlot, error) {
	segments, gaps, offsets, err := splitDirTplSegmentsAt(tpl)
	if err != nil {
		return nil, nil, nil, err
	}
	var roots []*condxExpr
	var slots []condxSlot
	for i, segment := range segments {
		root, part, err := condxSyntaxSegment(segment, offsets[i], len(slots))
		if err != nil {
			return nil, nil, nil, err
		}
		roots = append(roots, root)
		slots = append(slots, part...)
	}
	if err := condxSyntaxTarget(slots, deriveOpts{}); err != nil {
		return nil, nil, nil, err
	}
	return roots, gaps, slots, nil
}
