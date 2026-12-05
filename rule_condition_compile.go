package main

import (
	"regexp"
	"strings"
)

type condxCompiler struct {
	err     error
	slots   []condxSlot
	groups  int
	repeats []condxRepeatDesc
}

func compileCondxSyntax(root *condxExpr, slots []condxSlot) (string, []string, []condxRepeatDesc, []string, error) {
	c := condxCompiler{slots: slots}
	expr := "^" + c.emit(root, 0, true) + "$"
	var captures, optional []string
	used := make(map[int]bool)
	var visit func(*condxExpr)
	visit = func(n *condxExpr) {
		if n.kind == condxValue && n.slot >= 0 {
			used[n.slot] = true
		}
		for _, child := range n.children {
			visit(child)
		}
	}
	visit(root)
	for i, s := range slots {
		if !used[i] || s.repeat {
			continue
		}
		captures = append(captures, s.name)
		if !s.required {
			optional = append(optional, s.name)
		}
	}
	if _, err := regexp.Compile(expr); err != nil {
		return "", nil, nil, nil, condxSyntaxErr(root.pos, "格式正则编译失败: %v", err)
	}
	if c.err != nil {
		return "", nil, nil, nil, condxSyntaxErr(root.pos, "重复单元正则无法编译: %v", c.err)
	}
	return expr, captures, c.repeats, optional, nil
}

func (c *condxCompiler) emit(n *condxExpr, closer rune, tail bool) string {
	switch n.kind {
	case condxLiteral:
		return regexp.QuoteMeta(n.text)
	case condxValue:
		body := condxValuePattern(n.text, closer, tail)
		if n.slot < 0 {
			return "(?:" + body + ")"
		}
		c.groups++
		return "(?P<" + c.slots[n.slot].name + ">" + body + ")"
	case condxSequence:
		var out strings.Builder
		for i, item := range n.children {
			itemCloser := closer
			if item.kind == condxValue && item.text == "任意" && itemCloser != 0 {
				if i+1 < len(n.children) {
					next := n.children[i+1]
					if next.kind == condxLiteral && !strings.HasPrefix(next.text, string(itemCloser)) {
						itemCloser = 0
					}
				}
			}
			out.WriteString(c.emit(item, itemCloser, tail && i == len(n.children)-1))
			if item.kind == condxLiteral {
				closer = tailClosingBracket(item.text)
			} else {
				closer = 0
			}
		}
		return out.String()
	case condxChoice:
		parts := make([]string, 0, len(n.children))
		for _, child := range n.children {
			parts = append(parts, c.emit(child, closer, tail))
		}
		return "(?:" + strings.Join(parts, "|") + ")"
	case condxQuantifier:
		if n.quant == '?' {
			return "(?:" + c.emit(n.children[0], closer, tail) + ")?"
		}
		return c.repeat(n, closer)
	}
	panic("无法编译的模板节点")
}

func condxValuePattern(word string, closer rune, tail bool) string {
	switch {
	case condxAlnum[word]:
		return "[0-9A-Za-z]+"
	case condxDigits[word]:
		return "[0-9]+"
	case closer != 0:
		return "[^" + string(closer) + "]+"
	case word == "任意" && tail:
		return ".*"
	default:
		return ".+?"
	}
}

func (c *condxCompiler) repeat(n *condxExpr, outerCloser rune) string {
	unit := n.children[0]
	sep := regexp.QuoteMeta(n.separator)
	c.groups++
	index := c.groups
	var body string
	edges := condxSyntaxRepeatEdges(unit, map[condxRepeatEdge]bool{{}: true})
	bare := edges[condxRepeatEdge{count: 1, bare: true}]
	if bare {
		slot := c.slots[condxFirstRepeatSlot(unit)]
		middle, last := condxBarePatterns(n.separator, outerCloser)
		body = "(?:" + middle + sep + ")*" + last
		c.repeats = append(c.repeats, condxRepeatDesc{separator: n.separator, En: slot.name, GroupIndex: index})
	} else {
		used := make(map[int]bool)
		plainUnit, captured := c.wrapped(unit, 0, used)
		more := "(?:" + sep + plainUnit + ")*"
		body = plainUnit + more
		replay, err := regexp.Compile("^(" + captured + ")" + more + "$")
		if err != nil {
			c.err = err
		}
		for i, slot := range c.slots {
			if used[i] {
				c.repeats = append(c.repeats, condxRepeatDesc{En: slot.name, GroupIndex: index, separator: n.separator, replay: replay})
			}
		}
	}
	if n.quant == '*' {
		return "(?:(" + body + "))?"
	}
	return "(" + body + ")"
}

func condxFirstRepeatSlot(n *condxExpr) int {
	for n.kind != condxValue {
		n = n.children[0]
	}
	return n.slot
}

// wrapped 保留单元内候选与取值的相对顺序。配对括号有多种可能时，
// 各种开闭括号须来自同一个候选的分支，才不会拼成不配对的路径。
func (c *condxCompiler) wrapped(n *condxExpr, closer rune, used map[int]bool) (string, string) {
	if closer == 0 {
		states := condxSyntaxRepeatEdges(n, map[condxRepeatEdge]bool{{}: true})
		for state := range states {
			if closer != 0 && state.closer != closer {
				closer = 0
				break
			}
			closer = state.closer
		}
	}
	switch n.kind {
	case condxSequence:
		var plain, captured strings.Builder
		for _, child := range n.children {
			p, cap := c.wrapped(child, closer, used)
			plain.WriteString(p)
			captured.WriteString(cap)
		}
		return plain.String(), captured.String()
	case condxChoice:
		var plain, captured []string
		for _, branch := range n.children {
			p, cap := c.wrapped(branch, closer, used)
			plain = append(plain, p)
			captured = append(captured, cap)
		}
		return "(?:" + strings.Join(plain, "|") + ")", "(?:" + strings.Join(captured, "|") + ")"
	case condxLiteral:
		literal := regexp.QuoteMeta(n.text)
		return literal, literal
	case condxValue:
		if closer == 0 {
			c.err = condxSyntaxErr(n.pos, "重复单位缺少配对的闭括号")
			return "", ""
		}
		value := "[^" + condxClassEscape(string(closer)) + "]+?"
		used[n.slot] = true
		return value, "(?P<" + c.slots[n.slot].name + ">" + value + ")"
	}
	panic("无法编译的重复单位节点")
}

// condxBarePatterns 从分隔串的前缀状态生成正则。末单元可保留不完整的前缀，
// 有后继的单元还须保证分隔串首次完整出现于单元结束处。
func condxBarePatterns(separator string, closer rune) (string, string) {
	sep := []rune(separator)
	if len(sep) == 1 {
		excluded := separator + "\n"
		if closer != 0 {
			excluded = separator + string(closer)
		}
		value := "[^" + condxClassEscape(excluded) + "]+"
		return value, value
	}
	var alphabet []rune
	for _, ch := range sep {
		if ch != closer && !strings.ContainsRune(string(alphabet), ch) {
			alphabet = append(alphabet, ch)
		}
	}
	excluded := string(alphabet)
	if closer != 0 {
		excluded += string(closer)
	} else {
		excluded += "\n"
	}
	build := func(middle bool) string {
		start, end := len(sep), len(sep)+1
		edges := make([][]string, end+1)
		for i := range edges {
			edges[i] = make([]string, end+1)
		}
		for i := 0; i <= start; i++ {
			state := i
			if i == start {
				state = 0
			}
			if i != start && (!middle || strings.Index(string(sep[:state])+separator, separator) == len(string(sep[:state]))) {
				edges[i][end] = "(?:)"
			}
			edges[i][0] = "[^" + condxClassEscape(excluded) + "]"
			for _, ch := range alphabet {
				if closer == 0 && ch == '\n' {
					continue
				}
				word := string(sep[:state]) + string(ch)
				if strings.HasSuffix(word, separator) {
					continue
				}
				next := min(state+1, len(sep)-1)
				for !strings.HasSuffix(word, string(sep[:next])) {
					next--
				}
				edges[i][next] = condxRegexAlt(edges[i][next], regexp.QuoteMeta(string(ch)))
			}
		}
		for k := len(sep) - 1; k >= 0; k-- {
			loop := edges[k][k]
			if loop != "" {
				loop = "(?:" + loop + ")*"
			}
			for i := 0; i <= start; i++ {
				if i == k || edges[i][k] == "" {
					continue
				}
				for j := 0; j <= end; j++ {
					if j == k || edges[k][j] == "" {
						continue
					}
					path := edges[i][k] + loop + edges[k][j]
					if j == end {
						edges[i][j] = condxRegexAlt(path, edges[i][j])
					} else {
						edges[i][j] = condxRegexAlt(edges[i][j], path)
					}
				}
			}
		}
		return edges[start][end]
	}
	return build(true), build(false)
}

func condxRegexAlt(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return "(?:" + a + "|" + b + ")"
}
