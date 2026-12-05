// 例子模板表单元测试：词条健全（可编译、目标合法、字段非空）。
package main

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// TestExampleTemplatesSanity 例子模板表健全性：词条字段非空、模板词全在
// v4 封闭词表内、每个词条按其主体类别可编译为单行条件规则（写法真实可用，
// 而非展示性摆设）。
func TestExampleTemplatesSanity(t *testing.T) {
	templates := exampleTemplates()
	if len(templates) == 0 {
		t.Fatal("例子模板表为空")
	}
	targets := map[string]bool{string(TargetFileName): true, string(TargetDirName): true, "seq": true}
	seen := make(map[string]bool, len(templates))
	for _, tpl := range templates {
		if tpl.Name == "" || tpl.Template == "" || tpl.Description == "" {
			t.Fatalf("词条字段缺失: %+v", tpl)
		}
		if seen[tpl.Name] {
			t.Errorf("词条短名重复: %q", tpl.Name)
		}
		seen[tpl.Name] = true
		if !targets[tpl.Target] {
			t.Errorf("词条 %q 的主体类别 %q 非法", tpl.Name, tpl.Target)
		}
		target := CondxTargetDir
		if tpl.Target == string(TargetFileName) {
			target = CondxTargetFile
		} else if tpl.Target == "seq" {
			target = CondxTargetSeq
		}
		rows := []CondxRow{{Condition: &Condx{
			Target: target,
			Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl.Template},
		}}}
		if _, err := CompileRuleConditions(rows); err != nil {
			t.Errorf("词条 %q 的模板 %q 无法编译: %v", tpl.Name, tpl.Template, err)
		}
		tree, _, err := parseCondxSyntax(tpl.Template, deriveOpts{allowKey: target == CondxTargetSeq, requireSeq: target == CondxTargetSeq})
		if err != nil {
			t.Fatal(err)
		}
		var literal strings.Builder
		var visit func(*condxExpr)
		visit = func(n *condxExpr) {
			if n.kind == condxLiteral {
				literal.WriteString(n.text)
			}
			for _, child := range n.children {
				visit(child)
			}
		}
		visit(tree)
		for word := range condxVocab {
			if strings.Contains(literal.String(), word) {
				t.Errorf("词条 %q 的模板 %q 内词 %q 未按 {%s} 占位写法出现", tpl.Name, tpl.Template, word, word)
			}
		}
	}
	// 「首组内名」词条在场：模板=字面方括号 + 标签词 + 尾位吞位，目标=目录名，
	// 说明含组界统一后的取值口径（多组名取首组内名）。
	var firstInner *exampleTemplate
	for i := range templates {
		if templates[i].Template == "[{标签}]{任意}" {
			firstInner = &templates[i]
			break
		}
	}
	if firstInner == nil {
		t.Fatal("例子模板表应含首组内名词条（模板 [{标签}]{任意}）")
	}
	if firstInner.Target != string(TargetDirName) {
		t.Errorf("首组内名词条主体应为目录名，实际 %q", firstInner.Target)
	}
	for _, piece := range []string{"首组内名（[{标签}]{任意}）", "尾段"} {
		if !strings.Contains(firstInner.Description, piece) {
			t.Errorf("首组内名词条说明缺文案锚 %q: %q", piece, firstInner.Description)
		}
	}
	// 「多处标签」词条在场：同占位词多次出现（位次分立）演示——位1 圆括号组 +
	// 位2 尾部重复段组，说明注记「标签·第2处」=尾部标签组。
	var multiTag *exampleTemplate
	for i := range templates {
		if templates[i].Template == "({标签})[{作者}]{集名}{ ?}{[{标签}]+; }" {
			multiTag = &templates[i]
			break
		}
	}
	if multiTag == nil {
		t.Fatal("例子模板表应含多处标签词条（模板 ({标签})[{作者}]{集名}{ ?}{[{标签}]+; }）")
	}
	if multiTag.Target != string(TargetFileName) {
		t.Errorf("多处标签词条主体应为文件名，实际 %q", multiTag.Target)
	}
	for _, piece := range []string{"位次分立", "标签·第2处"} {
		if !strings.Contains(multiTag.Description, piece) {
			t.Errorf("多处标签词条说明缺文案锚 %q: %q", piece, multiTag.Description)
		}
	}
}

func TestExampleTemplatesCaptureSamples(t *testing.T) {
	tests := map[string]struct {
		name     string
		captures map[string][]string
	}{
		"【作者】标题":       {"【甲】雨景", map[string][]string{"author": {"甲"}, "title": {"雨景"}}},
		"作者 - 标题":      {"甲 - 雨景", map[string][]string{"author": {"甲"}, "title": {"雨景"}}},
		"pixiv 页级文件名":  {"123_p2", map[string][]string{"workid": {"123"}, "seq": {"2"}}},
		"序列成套":         {"雨景_01", map[string][]string{"key": {"雨景"}, "seq": {"01"}}},
		"序列成套·可选变化段":   {"画集 - 02.附图(Av123,P2)", map[string][]string{"setname": {"画集"}, "seq": {"02"}, "title": {"附图"}, "workid": {"123"}, "seq__2": {"2"}}},
		"目录层作者":        {"Artist[甲]", map[string][]string{"author": {"甲"}}},
		"首组内名":         {"[甲] 雨景", map[string][]string{"tag": {"甲"}}},
		"括号标签×N":       {"[中国翻訳] [DL版]", map[string][]string{"tag": {"中国翻訳", "DL版"}}},
		"连写标签×N（指定分隔）": {"a_b_c", map[string][]string{"tag": {"a", "b", "c"}}},
		"任意段吞位":        {"雨景_尾部码", map[string][]string{"title": {"雨景"}}},
		"可选分隔":         {"[甲] 画集", map[string][]string{"author": {"甲"}, "setname": {"画集"}}},
		"可选作者组":        {"[甲] 画集", map[string][]string{"author": {"甲"}, "setname": {"画集"}}},
		"多处标签":         {"(原画)[甲]画集 [夜景] [插画]", map[string][]string{"tag": {"原画"}, "author": {"甲"}, "setname": {"画集"}, "tag__2": {"夜景", "插画"}}},
		"分P 双标题":       {"雨景 - 02.附图(Av123,P2)", map[string][]string{"title": {"雨景"}, "seq": {"02"}, "title__2": {"附图"}, "workid": {"123"}, "seq__2": {"2"}}},
		"描述括号段":        {"雨景(简介)", map[string][]string{"title": {"雨景"}, "description": {"简介"}}},
		"作品标识（带锚形态）":   {"ep01.zh", map[string][]string{"work": {"ep01"}}},
	}
	for _, example := range exampleTemplates() {
		t.Run(example.Name, func(t *testing.T) {
			tc, ok := tests[example.Name]
			if !ok {
				t.Fatal("内置示例缺少匹配样本")
			}
			seq := example.Target == "seq"
			expr, captures, repeats, _, err := deriveCondxTemplate(example.Template, deriveOpts{allowKey: seq, requireSeq: seq})
			if err != nil {
				t.Fatal(err)
			}
			ctx := &ParseContext{}
			if !bindCondxCaptures(regexp.MustCompile(expr), tc.name, captures, repeats, ctx) {
				t.Fatalf("示例未命中样本 %q", tc.name)
			}
			got := map[string][]string{}
			for _, b := range ctx.Captures {
				got[b.Name] = append(got[b.Name], b.Value)
			}
			if !reflect.DeepEqual(got, tc.captures) {
				t.Fatalf("样本取值=%v，期望=%v", got, tc.captures)
			}
		})
	}
}
