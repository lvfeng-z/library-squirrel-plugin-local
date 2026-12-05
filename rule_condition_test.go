// 通用条件表达式（档案 v3 语义层）的单元测试：操作数与运算符求值（含嵌套）、
// 构造期静态校验（捕获组存在性 / 类型匹配）的可读错误、v1/v2 旧档案兼容回归
// （v2 谓词组合映射为等价表达式树，行为零变化）、读侧版本不符（未来更高版本）
// 告警不中断，以及 v3 表达式档案的序列化往返。
package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// equalCondExpr 条件表达式树的递归等值比较（节点含切片字段，不可用 ==）。
func equalCondExpr(a, b *CondExpr) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Source != b.Source || a.Dimension != b.Dimension ||
		a.CaptureName != b.CaptureName || a.Str != b.Str || a.Num != b.Num {
		return false
	}
	if (a.Min == nil) != (b.Min == nil) || (a.Max == nil) != (b.Max == nil) {
		return false
	}
	if a.Min != nil && *a.Min != *b.Min {
		return false
	}
	if a.Max != nil && *a.Max != *b.Max {
		return false
	}
	if !equalCondExpr(a.Left, b.Left) || !equalCondExpr(a.Right, b.Right) ||
		!equalCondExpr(a.Operand, b.Operand) || !equalCondExpr(a.Inner, b.Inner) {
		return false
	}
	if len(a.Subs) != len(b.Subs) {
		return false
	}
	for i := range a.Subs {
		if !equalCondExpr(a.Subs[i], b.Subs[i]) {
			return false
		}
	}
	return true
}

// —— 退出标准1：操作数与运算符求值正确（含嵌套）——

// TestCondExprEvaluationTable 条件表达式树求值：谓词在场/缺席（经逻辑非表达）、
// 捕获组引用（相等/不等、未绑定不可用）、深度与群组产物字段的数值区间
// （双边/单边）、字面量比较、与/或/非逻辑组合与嵌套。
func TestCondExprEvaluationTable(t *testing.T) {
	dirAuthor := DeclPredicate{Source: SourceDir, Dimension: DimAuthor}
	fileTitle := DeclPredicate{Source: SourceFilename, Dimension: DimTitle}
	num := func(v float64) *float64 { return &v }

	ctx := &ParseContext{
		DirNames: []string{"作者甲", "画集"},
		Depth:    2,
		Captures: []CaptureBinding{{Name: "author", Value: "作者甲"}},
		Group:    &GroupAnalysis{Key: "画集", Prefix: "画集", Seq: 2, Size: 5},
	}
	decls := []MetadataDeclaration{
		{Dimension: DimAuthor, Value: "作者甲", Source: SourceDir},
	}

	cases := []struct {
		name string
		expr *CondExpr
		want bool
	}{
		// 声明在场/缺席谓词（含经逻辑非表达的缺席）
		{"谓词在场", predicateExpr(dirAuthor), true},
		{"谓词缺席", predicateExpr(fileTitle), false},
		{"非谓词=缺席", &CondExpr{Kind: ExprNot, Inner: predicateExpr(fileTitle)}, true},
		// 命名捕获组引用：相等/不等
		{"捕获组相等命中", &CondExpr{Kind: ExprEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
			Right: &CondExpr{Kind: ExprString, Str: "作者甲"}}, true},
		{"捕获组相等不中", &CondExpr{Kind: ExprEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
			Right: &CondExpr{Kind: ExprString, Str: "作者乙"}}, false},
		{"捕获组不等", &CondExpr{Kind: ExprNotEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
			Right: &CondExpr{Kind: ExprString, Str: "作者乙"}}, true},
		{"捕获组未绑定不可用", &CondExpr{Kind: ExprEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "nope"},
			Right: &CondExpr{Kind: ExprString, Str: ""}}, false},
		{"捕获组未绑定的不等也保守为假", &CondExpr{Kind: ExprNotEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "nope"},
			Right: &CondExpr{Kind: ExprString, Str: "任何值"}}, false},
		// 深度与群组产物字段：数值区间（双边/单边）
		{"深度区间内", &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprDepth}, Min: num(2), Max: num(3)}, true},
		{"深度区间外", &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprDepth}, Min: num(3), Max: num(4)}, false},
		{"深度只设上界", &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprDepth}, Max: num(2)}, true},
		{"群组大小区间", &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSize}, Min: num(2)}, true},
		{"群组序号区间外", &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSeq}, Min: num(3)}, false},
		{"数值字面量相等", &CondExpr{Kind: ExprEqual,
			Left: &CondExpr{Kind: ExprDepth}, Right: &CondExpr{Kind: ExprNumber, Num: 2}}, true},
		// 逻辑组合（与/或/非）与嵌套
		{"与全真", &CondExpr{Kind: ExprAnd, Subs: []*CondExpr{
			predicateExpr(dirAuthor),
			&CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSize}, Min: num(2)},
		}}, true},
		{"与一假", &CondExpr{Kind: ExprAnd, Subs: []*CondExpr{
			predicateExpr(fileTitle),
			&CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSize}, Min: num(2)},
		}}, false},
		{"或一真", &CondExpr{Kind: ExprOr, Subs: []*CondExpr{
			predicateExpr(fileTitle),
			&CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprDepth}, Max: num(2)},
		}}, true},
		{"或全假", &CondExpr{Kind: ExprOr, Subs: []*CondExpr{
			predicateExpr(fileTitle),
			&CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprDepth}, Min: num(3)},
		}}, false},
		{"嵌套：非(或(谓词, 与(非谓词, 区间)))", &CondExpr{Kind: ExprNot, Inner: &CondExpr{Kind: ExprOr, Subs: []*CondExpr{
			predicateExpr(dirAuthor),
			&CondExpr{Kind: ExprAnd, Subs: []*CondExpr{
				&CondExpr{Kind: ExprNot, Inner: predicateExpr(dirAuthor)},
				&CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSeq}, Max: num(1)},
			}},
		}}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.expr.Holds(ctx, decls); got != tc.want {
				t.Fatalf("求值 = %v，期望 %v（表达式: %+v）", got, tc.want, tc.expr)
			}
		})
	}

	// 非群组成员：群组产物字段取值不可用，含它的区间比较为假
	lone := &ParseContext{DirNames: []string{}, Depth: 0}
	groupSizeCond := &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSize}, Min: num(2)}
	if groupSizeCond.Holds(lone, nil) {
		t.Fatal("孤立文件的群组大小比较应为假（非群组成员取值不可用）")
	}
	// nil 条件恒真
	var nilCond *CondExpr
	if !nilCond.Holds(ctx, decls) {
		t.Fatal("nil 条件应恒真")
	}
}

// TestCondExprPipelineEvaluation 提取段两遍执行下表达式条件参与合成：
// 捕获组相等比较门控常量声明、孤立文件场景（目录源作者缺席 → 常量作者）、
// 群组字段区间门控（群组成员生效、孤立文件不生效）。
func TestCondExprPipelineEvaluation(t *testing.T) {
	// 目录层规则：命中「作者甲」目录层即产出目录源作者声明（无条件，第一遍执行）
	ancestor := mustRegex(t, string(TargetFileName), `^作者甲$`, nil)
	location, err := NewLocationPattern(0, 0, ancestor)
	if err != nil {
		t.Fatalf("构造目录层模式失败: %v", err)
	}
	dirRule := RuleEntry{
		ID: "cond-eval-dir", Source: RuleSourceManual, Enabled: true, Pattern: location,
		Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromAncestorDir}},
	}
	// 捕获组相等条件：文件名捕获的 author = "作者甲" 时声明集归属
	captureRule := RuleEntry{
		ID: "cond-eval-capture", Source: RuleSourceManual, Enabled: true,
		Pattern: mustRegex(t, string(TargetFileName), `^(?P<author>[^_]+)_\d+\.jpg$`, []string{"author"}),
		Extractions: []ExtractionAction{{Dimension: DimCollection, From: FromConstant, Constant: "集甲",
			When: &CondExpr{Kind: ExprEqual,
				Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
				Right: &CondExpr{Kind: ExprString, Str: "作者甲"}}}},
	}
	// 孤立文件场景：目录源作者缺席时兜底常量作者
	loneRule := RuleEntry{
		ID: "cond-eval-lone", Source: RuleSourceManual, Enabled: true,
		Pattern: mustRegex(t, string(TargetFileName), `^.+\.jpg$`, nil),
		Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromConstant, Constant: "佚名",
			When: &CondExpr{Kind: ExprNot, Inner: predicateExpr(DeclPredicate{Source: SourceDir, Dimension: DimAuthor})}}},
	}
	// 定群规则：track 前缀（捕获组提取分组键）+ 序号可提取的兄弟成群（分组段写入 ctx.Group）
	groupPattern, err := NewSiblingPattern(`^(track)_`, `_(\d+)\.mp3$`, 2, OutcomeCollection)
	if err != nil {
		t.Fatalf("构造定群模式失败: %v", err)
	}
	siblingRule := RuleEntry{
		ID: "cond-eval-sibling", Source: RuleSourceManual, Enabled: true, Pattern: groupPattern,
	}
	// 群组字段区间条件：群组成员数达 2 时声明集归属（孤立文件不生效）
	minSize := 2.0
	groupRule := RuleEntry{
		ID: "cond-eval-group", Source: RuleSourceManual, Enabled: true,
		Pattern: mustRegex(t, string(TargetFileName), `^track_\d+\.mp3$`, nil),
		Extractions: []ExtractionAction{{Dimension: DimTitle, From: FromConstant, Constant: "多轨作品",
			When: &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSize}, Min: &minSize}}},
	}

	files := []ScanFile{
		{FileName: "作者甲_01.jpg", DirNames: []string{"作者甲"}, RelPath: "作者甲/作者甲_01.jpg"},
		{FileName: "作者乙_01.jpg", RelPath: "作者乙_01.jpg"},
		{FileName: "track_01.mp3", RelPath: "album/track_01.mp3"},
		{FileName: "track_02.mp3", RelPath: "album/track_02.mp3"},
		{FileName: "single.mp3", RelPath: "album/single.mp3"},
	}
	rules := []RuleEntry{dirRule, captureRule, loneRule, siblingRule, groupRule}
	decisions, _ := RunPipeline(files, rules, nil)
	byRel := make(map[string]FileDecision, len(decisions))
	for _, d := range decisions {
		byRel[d.RelPath] = d
	}
	valuesOf := func(rel string, dim MetadataDimension) []string {
		var out []string
		for _, decl := range byRel[rel].Declarations {
			if decl.Dimension == dim {
				out = append(out, decl.Value)
			}
		}
		return out
	}

	// 目录内文件：目录源作者在场 → 兜底不生效；捕获组相等 → 集归属生效
	if got := valuesOf("作者甲/作者甲_01.jpg", DimAuthor); len(got) != 1 || got[0] != "作者甲" {
		t.Fatalf("目录内文件的作者应仅目录源声明: %v", got)
	}
	if got := valuesOf("作者甲/作者甲_01.jpg", DimCollection); len(got) != 1 || got[0] != "集甲" {
		t.Fatalf("捕获组相等条件应产出集归属: %v", got)
	}
	// 孤立文件：目录源作者缺席 → 兜底常量作者生效；捕获组不等于目标 → 不产出
	if got := valuesOf("作者乙_01.jpg", DimAuthor); len(got) != 1 || got[0] != "佚名" {
		t.Fatalf("孤立文件的作者应为缺席分支常量「佚名」: %v", got)
	}
	if got := valuesOf("作者乙_01.jpg", DimCollection); len(got) != 0 {
		t.Fatalf("捕获组相等不中时不应产出集归属: %v", got)
	}
	// 群组字段：成对 track 成群（size=2）生效；single 落单不生效
	if got := valuesOf("album/track_01.mp3", DimTitle); len(got) != 1 || got[0] != "多轨作品" {
		t.Fatalf("群组成员应满足大小区间条件: %v", got)
	}
	if got := valuesOf("album/single.mp3", DimTitle); len(got) != 0 {
		t.Fatalf("孤立文件的群组大小条件应不可用而不产出: %v", got)
	}
}

// —— 退出标准2：构造期静态校验报可读中文错误 ——

// TestCondExprConstructionValidation 构造期逐条校验：捕获组引用不存在、类型
// 不匹配（对字符串字面量做数值区间比较 / 相等比较两侧类型不一致 / 布尔量入
// 比较 / 逻辑组合接非布尔子式）、未知判别类别与残缺结构，均跳过规则并报含
// 规则 ID 的中文错误，不阻塞其余规则。
func TestCondExprConstructionValidation(t *testing.T) {
	pattern := mustRegex(t, string(TargetFileName), `^(?P<author>[^_]+)_\d+\.jpg$`, []string{"author"})
	num := func(v float64) *float64 { return &v }
	cases := []struct {
		name    string
		when    *CondExpr
		wantMsg string
	}{
		{"引用不存在的捕获组名", &CondExpr{Kind: ExprEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "nope"},
			Right: &CondExpr{Kind: ExprString, Str: "x"}}, "未声明的捕获组名"},
		{"对字符串字面量做数值区间比较", &CondExpr{Kind: ExprRange,
			Operand: &CondExpr{Kind: ExprString, Str: "x"}, Min: num(1)}, "要求数值操作数"},
		{"相等比较两侧类型不一致", &CondExpr{Kind: ExprEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
			Right: &CondExpr{Kind: ExprNumber, Num: 1}}, "两侧类型不一致"},
		{"布尔谓词入相等比较", &CondExpr{Kind: ExprEqual,
			Left:  predicateExpr(DeclPredicate{Source: SourceDir, Dimension: DimAuthor}),
			Right: predicateExpr(DeclPredicate{Source: SourceDir, Dimension: DimTitle})}, "不能比较布尔谓词"},
		{"逻辑与接非布尔子式", &CondExpr{Kind: ExprAnd, Subs: []*CondExpr{
			predicateExpr(DeclPredicate{Source: SourceDir, Dimension: DimAuthor}),
			&CondExpr{Kind: ExprCapture, CaptureName: "author"},
		}}, "子表达式须为布尔"},
		{"逻辑非接非布尔内层", &CondExpr{Kind: ExprNot,
			Inner: &CondExpr{Kind: ExprString, Str: "x"}}, "内层表达式须为布尔"},
		{"未知判别类别", &CondExpr{Kind: ExprKind("mystery")}, "未知的判别类别"},
		{"未知声明来源谓词", predicateExpr(DeclPredicate{Source: "nope", Dimension: DimAuthor}), "未知的声明来源"},
		{"数值区间缺界", &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprDepth}}, "缺少区间界"},
		{"数值区间下界大于上界", &CondExpr{Kind: ExprRange,
			Operand: &CondExpr{Kind: ExprDepth}, Min: num(3), Max: num(2)}, "下界 3 大于上界 2"},
		{"逻辑组合无子式", &CondExpr{Kind: ExprOr}, "至少需要一个子表达式"},
		{"比较缺右侧操作数", &CondExpr{Kind: ExprEqual,
			Left: &CondExpr{Kind: ExprString, Str: "x"}}, "缺少左侧（left）或右侧（right）操作数"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := RuleEntry{
				ID: "bad-cond", Source: RuleSourceManual, Enabled: true, Pattern: pattern,
				Extractions: []ExtractionAction{{Dimension: DimTitle, From: FromConstant, Constant: "值", When: tc.when}},
			}
			data, err := json.Marshal(&RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{rule}})
			if err != nil {
				t.Fatalf("构造测试档案失败: %v", err)
			}
			profile, errs := ParseProfile(data)
			if len(errs) != 1 {
				t.Fatalf("应恰一条错误（跳过规则），实际 %d 条: %v", len(errs), errs)
			}
			msg := errs[0].Error()
			if !strings.Contains(msg, "bad-cond") || !strings.Contains(msg, tc.wantMsg) {
				t.Fatalf("错误应含规则 ID 与 %q: %q", tc.wantMsg, msg)
			}
			if profile == nil || len(profile.Rules) != 0 {
				t.Fatalf("坏条件规则应被跳过且档案可用: %+v", profile)
			}
		})
	}

	// 合法捕获组引用（模式声明内）通过校验，不阻塞载入
	good := RuleEntry{
		ID: "good-cond", Source: RuleSourceManual, Enabled: true, Pattern: pattern,
		Extractions: []ExtractionAction{{Dimension: DimTitle, From: FromConstant, Constant: "值",
			When: &CondExpr{Kind: ExprNotEqual,
				Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
				Right: &CondExpr{Kind: ExprString, Str: "x"}}}},
	}
	data, _ := json.Marshal(&RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{good}})
	profile, errs := ParseProfile(data)
	if profile == nil || len(errs) != 0 || len(profile.Rules) != 1 {
		t.Fatalf("声明内捕获组引用应通过构造期校验: %v %v", profile, errs)
	}
}

// —— 退出标准3：无条件旧档案行为零变化（兼容回归）——

// TestLegacyConditionEquivalence v2 谓词组合 → 等价表达式树的等价性锚定：
// 对各形态的谓词组合 × 各声明集，直读求值（SynthCondition.Holds，升级前
// 语义）与映射树求值（CondExpr.Holds）结果恒等。
func TestLegacyConditionEquivalence(t *testing.T) {
	dirAuthor := DeclPredicate{Source: SourceDir, Dimension: DimAuthor}
	fileTitle := DeclPredicate{Source: SourceFilename, Dimension: DimTitle}
	conditions := []SynthCondition{
		{},
		{Present: []DeclPredicate{dirAuthor}},
		{Absent: []DeclPredicate{dirAuthor}},
		{Present: []DeclPredicate{dirAuthor, fileTitle}},
		{Absent: []DeclPredicate{dirAuthor, fileTitle}},
		{Present: []DeclPredicate{dirAuthor}, Absent: []DeclPredicate{fileTitle}},
		{Present: []DeclPredicate{fileTitle}, Absent: []DeclPredicate{dirAuthor}},
	}
	declSets := [][]MetadataDeclaration{
		{},
		{{Dimension: DimAuthor, Value: "甲", Source: SourceDir}},
		{{Dimension: DimTitle, Value: "t", Source: SourceFilename}},
		{{Dimension: DimAuthor, Value: "甲", Source: SourceDir}, {Dimension: DimTitle, Value: "t", Source: SourceFilename}},
	}
	ctx := &ParseContext{Depth: 1, DirNames: []string{"作者甲"}}
	for i, cond := range conditions {
		mapped := legacyConditionExpr(cond)
		if mapped == nil {
			// 恒真形态归一为无条件：等价性以 nil 树恒真承载
			if !cond.Holds(nil) {
				t.Fatalf("条件 %d：空谓词组合应为恒真", i)
			}
			continue
		}
		for j, decls := range declSets {
			want := cond.Holds(decls)
			got := mapped.Holds(ctx, decls)
			if got != want {
				t.Fatalf("条件 %d × 声明集 %d：直读求值 %v 与映射树求值 %v 不等价", i, j, want, got)
			}
		}
	}
}

// v2 条件档案样例（present/absent 谓词组合形态）与等价的 v3 表达式档案：
// 规则一为目录层作者声明（无条件），规则二为目录源作者在场/缺席的条件标题。
const v2ConditionProfile = `{"schemaVersion":2,"rules":[` +
	`{"id":"legacy-dir","description":"目录作者","source":"manual","enabled":true,` +
	`"pattern":{"kind":"location","minDepth":0,"maxDepth":0,"ancestor":{"kind":"regex","target":"filename","expr":"^作者甲$","captures":[]}},` +
	`"extractions":[{"dimension":"author","from":"ancestorDir"}],"synthesis":{}},` +
	`{"id":"legacy-cond","description":"v2 条件规则","source":"manual","enabled":true,` +
	`"pattern":{"kind":"regex","target":"filename","expr":"^.+\\.jpg$","captures":[]},` +
	`"extractions":[{"dimension":"title","from":"constant","constant":"在场值","when":{"present":[{"source":"dir","dimension":"author"}]}},` +
	`{"dimension":"title","from":"constant","constant":"缺席值","when":{"absent":[{"source":"dir","dimension":"author"}]}}],` +
	`"synthesis":{}}]}`

const v3EquivalentProfile = `{"schemaVersion":3,"rules":[` +
	`{"id":"legacy-dir","description":"目录作者","source":"manual","enabled":true,` +
	`"pattern":{"kind":"location","minDepth":0,"maxDepth":0,"ancestor":{"kind":"regex","target":"filename","expr":"^作者甲$","captures":[]}},` +
	`"extractions":[{"dimension":"author","from":"ancestorDir"}],"synthesis":{}},` +
	`{"id":"legacy-cond","description":"v2 条件规则","source":"manual","enabled":true,` +
	`"pattern":{"kind":"regex","target":"filename","expr":"^.+\\.jpg$","captures":[]},` +
	`"extractions":[{"dimension":"title","from":"constant","constant":"在场值","when":{"kind":"predicate","source":"dir","dimension":"author"}},` +
	`{"dimension":"title","from":"constant","constant":"缺席值","when":{"kind":"not","inner":{"kind":"predicate","source":"dir","dimension":"author"}}}],` +
	`"synthesis":{}}]}`

// TestProfileLegacyVersionsRejected v1..v3 旧档整体拒载（v4 零迁移语义）：
// 不升格、不降级、不部分载入——nil 档案 + 单条「已停用」错误。v2 谓词组合
// 形态与 v3 表达式形态样例一并作拒载素材。
func TestProfileLegacyVersionsRejected(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{"v1 无条件形态", `{"schemaVersion":1,"rules":[{"id":"v1-rule","description":"旧版规则","source":"manual","enabled":true,` +
			`"pattern":{"kind":"regex","target":"filename","expr":"^x\\.jpg$","captures":[]},` +
			`"extractions":[{"dimension":"title","from":"constant","constant":"旧值"}],"synthesis":{}}]}`},
		{"v2 谓词组合形态", v2ConditionProfile},
		{"v3 表达式形态", v3EquivalentProfile},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile, errs := ParseProfile([]byte(tc.data))
			if profile != nil {
				t.Fatalf("旧档应整体拒载（nil 档案），实际 %+v", profile)
			}
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "已停用") {
				t.Fatalf("应回单条「已停用」错误，实际 %v", errs)
			}
		})
	}
}

// equalDeclarations 声明序列逐条等值比较（求值结论一致性断言用；
// 声明含附属规则清单切片字段，不可用 ==）。
func equalDeclarations(a, b []MetadataDeclaration) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

// TestParseConditionLegacyEmptyJSON v2 恒真形态（when 两列表皆空）归一为无条件。
func TestParseConditionLegacyEmptyJSON(t *testing.T) {
	action := ExtractionAction{}
	if err := json.Unmarshal([]byte(`{"dimension":"title","from":"constant","constant":"v","when":{}}`), &action); err != nil {
		t.Fatalf("恒真 when 应可载入: %v", err)
	}
	if action.When != nil {
		t.Fatalf("恒真 when 应归一为无条件（nil），实际: %+v", action.When)
	}
}

// —— 退出标准4：读侧版本不符（未来更高版本）告警且不中断 ——

// TestProfileFutureVersionBestEffort schemaVersion=99 的档案：记版本告警、按
// 尽力解析载入（可解析规则照常参与、无法构造的规则逐条跳过），不中断整体。
func TestProfileFutureVersionBestEffort(t *testing.T) {
	future := `{"schemaVersion":99,"rules":[` +
		`{"id":"future-good","description":"可解析规则","source":"manual","enabled":true,` +
		`"pattern":{"kind":"regex","target":"filename","expr":"^x\\.jpg$","captures":[]},` +
		`"extractions":[{"dimension":"title","from":"constant","constant":"未来值"}],"synthesis":{}},` +
		`{"id":"future-bad","description":"无法解析规则","source":"manual","enabled":true,` +
		`"pattern":{"kind":"regex","target":"filename","expr":"^y\\.jpg$","captures":[]},` +
		`"extractions":[{"dimension":"title","from":"constant","constant":"v","when":{"kind":"mystery"}}],"synthesis":{}}]}`
	profile, errs := ParseProfile([]byte(future))
	if profile == nil {
		t.Fatal("未来更高版本应按尽力解析返回档案，不中断整体")
	}
	if len(errs) != 2 {
		t.Fatalf("应含 1 条版本告警 + 1 条跳过错误，实际 %d 条: %v", len(errs), errs)
	}
	if !strings.Contains(errs[0].Error(), "高于当前支持的版本") {
		t.Fatalf("首条错误应为版本告警: %v", errs[0])
	}
	if !strings.Contains(errs[1].Error(), "future-bad") {
		t.Fatalf("无法解析的规则应逐条跳过并携带规则 ID: %v", errs[1])
	}
	if len(profile.Rules) != 1 || profile.Rules[0].ID != "future-good" {
		t.Fatalf("可解析规则应照常载入: %+v", profile.Rules)
	}
	// 载入的规则照常参与求值
	decisions, _ := RunPipeline([]ScanFile{{FileName: "x.jpg", RelPath: "x.jpg"}}, profile.Rules, nil)
	if len(decisions) != 1 || len(decisions[0].Declarations) != 1 || decisions[0].Declarations[0].Value != "未来值" {
		t.Fatalf("未来版本档案的可解析规则应照常参与求值: %+v", decisions)
	}
}

// TestIsolatedFileConditionStrategyJSON 孤立文件场景的手写条件策略 JSON
// （目录源作者缺席 → 兜底常量作者并绑定角色）：完整 JSON 经 ParseProfile 构造期
// 校验通过并入档形态参与求值（手写进阶入口的端到端锚定）。
func TestIsolatedFileConditionStrategyJSON(t *testing.T) {
	profileJSON := `{"schemaVersion":6,"rules":[` +
		`{"id":"iso-dir","description":"目录层作者","source":"manual","enabled":true,` +
		`"pattern":{"kind":"location","minDepth":0,"maxDepth":0,"ancestor":{"kind":"regex","target":"filename","expr":"^作者-.*$","captures":[]}},` +
		`"extractions":[{"dimension":"author","from":"ancestorDir"}],"synthesis":{}},` +
		`{"id":"iso-lone","description":"目录源作者缺席时的兜底作者","source":"manual","enabled":true,` +
		`"pattern":{"kind":"regex","target":"filename","expr":"^.+\\.(jpg|png)$","captures":[]},` +
		`"extractions":[{"dimension":"author","from":"constant","constant":"佚名","roleName":"fallback",` +
		`"when":{"kind":"not","inner":{"kind":"predicate","source":"dir","dimension":"author"}}}],"synthesis":{}}]}`
	profile, errs := ParseProfile([]byte(profileJSON))
	if profile == nil || len(errs) != 0 {
		t.Fatalf("手写条件策略应通过构造期校验: %v %v", profile, errs)
	}
	files := []ScanFile{
		{FileName: "a.jpg", DirNames: []string{"作者-甲"}, RelPath: "作者-甲/a.jpg"},
		{FileName: "b.png", RelPath: "b.png"},
	}
	decisions, _ := RunPipeline(files, profile.Rules, nil)
	authorOf := func(rel string) (string, string) {
		for _, decl := range decisions {
			if decl.RelPath != rel {
				continue
			}
			for _, d := range decl.Declarations {
				if d.Dimension == DimAuthor {
					return d.Value, d.RoleName
				}
			}
		}
		return "", ""
	}
	if value, role := authorOf("作者-甲/a.jpg"); value != "作者-甲" || role != "" {
		t.Fatalf("目录内文件应取目录源作者且无兜底角色，实得 %q/%q", value, role)
	}
	if value, role := authorOf("b.png"); value != "佚名" || role != "fallback" {
		t.Fatalf("孤立文件应取兜底常量作者并带角色，实得 %q/%q", value, role)
	}
}

// —— v3 表达式档案的序列化往返 ——

// TestCondExprProfileRoundTrip 含各操作数与运算符的表达式档案往返：
// MarshalJSON → ParseProfile → 再 MarshalJSON 字节等价，条件树保结构。
func TestCondExprProfileRoundTrip(t *testing.T) {
	num := func(v float64) *float64 { return &v }
	profile := RuleProfile{
		SchemaVersion: CurrentSchemaVersion,
		Rules: []RuleEntry{{
			ID: "expr-rt", Description: "表达式往返", Source: RuleSourceManual, Enabled: true,
			Pattern: mustRegex(t, string(TargetFileName), `^(?P<author>[^_]+)_(?P<seq>\d+)\.jpg$`, []string{"author", "seq"}),
			Extractions: []ExtractionAction{
				{Dimension: DimTitle, From: FromConstant, Constant: "甲",
					When: &CondExpr{Kind: ExprOr, Subs: []*CondExpr{
						&CondExpr{Kind: ExprEqual,
							Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
							Right: &CondExpr{Kind: ExprString, Str: "作者甲"}},
						&CondExpr{Kind: ExprNot, Inner: predicateExpr(DeclPredicate{Source: SourceDir, Dimension: DimAuthor})},
					}}},
				{Dimension: DimCollection, From: FromConstant, Constant: "集",
					When: &CondExpr{Kind: ExprAnd, Subs: []*CondExpr{
						&CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSize}, Min: num(2)},
						&CondExpr{Kind: ExprNotEqual,
							Left:  &CondExpr{Kind: ExprNumber, Num: 0},
							Right: &CondExpr{Kind: ExprDepth}},
					}}},
			},
			Synthesis: SynthesisPolicy{},
		}},
	}
	data1, err := json.Marshal(profile)
	if err != nil {
		t.Fatalf("首次序列化失败: %v", err)
	}
	parsed, errs := ParseProfile(data1)
	if parsed == nil || len(errs) != 0 {
		t.Fatalf("往返载入失败: %v %v", parsed, errs)
	}
	if len(parsed.Rules) != 1 || len(parsed.Rules[0].Extractions) != 2 ||
		parsed.Rules[0].Extractions[0].When == nil || parsed.Rules[0].Extractions[1].When == nil {
		t.Fatalf("往返后条件树应保结构: %+v", parsed.Rules)
	}
	data2, err := json.Marshal(*parsed)
	if err != nil {
		t.Fatalf("二次序列化失败: %v", err)
	}
	if !bytes.Equal(data1, data2) {
		t.Fatalf("往返两次 JSON 字节不等价:\n首次: %s\n二次: %s", data1, data2)
	}
}

// —— 阶段2 重复段绑定扇出与提取多值 ——

// TestBindRepeatFanoutChain 重复段端到端扇出链路：命中 → 同名 N 绑定 → N 条声明
// （ApplyDeclarations）。包裹 1+ 三标签名三声明（区间含整段偏移复原）；0+ 段
// 零组零绑定→零声明零报错；显式分隔按分隔拆、无分隔不拆；普通词一名一绑定
// 单声明、Apply 末值语义回归。
func TestBindRepeatFanoutChain(t *testing.T) {
	run := func(tpl, fileName string) (*ParseContext, bool) {
		t.Helper()
		p, err := compileCondx(&Condx{Target: CondxTargetFile, Format: condxTpl(tpl)}, 1)
		if err != nil {
			t.Fatalf("模板 %q 编译失败: %v", tpl, err)
		}
		ctx := &ParseContext{}
		ok := p.Evaluate(&MatchInput{FileName: fileName}, nil, ctx)
		return ctx, ok
	}
	tagValues := func(ctx *ParseContext) []CaptureBinding {
		t.Helper()
		return ctx.CaptureAll("r1.tag")
	}
	tagAct := ExtractionAction{Dimension: DimTag, From: FromCapture, CaptureName: "tag"}

	// 包裹 1+·三标签名：[a][b][c] → r1.tag 三绑定（a/b/c，区间平移回全文本）→
	// 标签三声明。
	ctx, ok := run("{[{标签}]+}", "[a][b][c].png")
	if !ok {
		t.Fatalf("{[{标签}]+; } 对 [a][b][c].png 应命中")
	}
	bindings := tagValues(ctx)
	if len(bindings) != 3 || bindings[0].Value != "a" || bindings[1].Value != "b" || bindings[2].Value != "c" {
		t.Fatalf("三标签名应产 3 条 r1.tag 绑定 a/b/c: %+v", bindings)
	}
	if b := bindings[1]; b.Segment != "[a][b][c]" || b.Start != 4 || b.End != 5 {
		t.Fatalf("中位单元区间应为全文本内 [4,5): %+v", b)
	}
	decls := tagAct.ApplyDeclarations("rule-x", ctx)
	if len(decls) != 3 || decls[0].Value != "a" || decls[1].Value != "b" || decls[2].Value != "c" {
		t.Fatalf("三标签名应扇出 3 条标签声明 a/b/c: %+v", decls)
	}
	for _, d := range decls {
		if d.RuleID != "rule-x" || d.Dimension != DimTag || d.Source != SourceFilename {
			t.Fatalf("扇出声明形不符: %+v", d)
		}
	}
	// Apply 单返回面维持末值（既有调用面零扰动）。
	if last, hit := tagAct.Apply("rule-x", ctx); !hit || last.Value != "c" {
		t.Fatalf("Apply 应维持末值单条 c: %+v hit=%v", last, hit)
	}

	// 包裹 0+·零组：甲_ → 零绑定零声明零报错。
	ctx0, ok0 := run("{标题}_{[{标签}]*; }", "甲_.png")
	if !ok0 {
		t.Fatalf("{标题}_{[{标签}]*; } 对 甲_ 应命中（0+ 段缺席）")
	}
	if got := tagValues(ctx0); len(got) != 0 {
		t.Fatalf("0+ 段缺席应零绑定: %+v", got)
	}
	if got := tagAct.ApplyDeclarations("rule-x", ctx0); len(got) != 0 {
		t.Fatalf("0+ 段缺席应零声明零报错: %+v", got)
	}
	// 包裹 0+·在场单单元：甲_[x] → 1 绑定 x。
	ctx1, ok1 := run("{标题}_{[{标签}]*; }", "甲_[x].png")
	if !ok1 {
		t.Fatalf("{标题}_{[{标签}]*; } 对 甲_[x] 应命中")
	}
	if got := tagValues(ctx1); len(got) != 1 || got[0].Value != "x" {
		t.Fatalf("0+ 段在场单单元应 1 绑定 x: %+v", got)
	}

	// 裸词 1+·显式分隔：a_b_c 三值；ab 一值不拆。
	ctxSep, okSep := run("{标题}={{标签}+;_}", "标题甲=a_b_c.png")
	if !okSep {
		t.Fatalf("{标题}={{标签}+;_} 对 标题甲=a_b_c 应命中")
	}
	if got := tagValues(ctxSep); len(got) != 3 || got[0].Value != "a" || got[1].Value != "b" || got[2].Value != "c" {
		t.Fatalf("显式分隔应拆三值 a/b/c: %+v", got)
	}
	ctxOne, okOne := run("{标题}={{标签}+;_}", "标题甲=ab.png")
	if !okOne {
		t.Fatalf("{标题}={{标签}+;_} 对 标题甲=ab 应命中")
	}
	if got := tagValues(ctxOne); len(got) != 1 || got[0].Value != "ab" {
		t.Fatalf("无分隔不拆应单值 ab: %+v", got)
	}

	// 普通词回归：{标题}_{作者} 一名一绑定，扇出面单声明。
	ctxN, okN := run("{标题}_{作者}", "甲_乙.png")
	if !okN {
		t.Fatalf("{标题}_{作者} 对 甲_乙 应命中")
	}
	authorAct := ExtractionAction{Dimension: DimAuthor, From: FromCapture, CaptureName: "author"}
	if got := ctxN.CaptureAll("r1.author"); len(got) != 1 || got[0].Value != "乙" {
		t.Fatalf("普通词应一名一绑定: %+v", got)
	}
	if got := authorAct.ApplyDeclarations("rule-y", ctxN); len(got) != 1 || got[0].Value != "乙" {
		t.Fatalf("普通词扇出面应单声明 乙: %+v", got)
	}
}

// TestExtractRepeatFanoutPipeline 管线层扇出锚定：重复段模板经真实提取段
// （runExtractionStage，含门段）产 N 条声明——{[{标签}]+; } 对 [a][b][c].png 三条
// 标签声明 a/b/c 且命中登记单次；普通词模板同管线各维单声明回归（扇出面恒
// 单条=管线行为不变）。
func TestExtractRepeatFanoutPipeline(t *testing.T) {
	rowRule := func(id, tpl string, actions ...ExtractionAction) RuleEntry {
		t.Helper()
		rows := []CondxRow{{Condition: &Condx{Target: CondxTargetFile, Format: condxTpl(tpl)}}}
		pattern, err := CompileRuleConditions(rows)
		if err != nil {
			t.Fatalf("规则 %s 模板 %q 编译失败: %v", id, tpl, err)
		}
		return RuleEntry{
			ID: id, Description: "测试规则 " + id, Source: RuleSourceManual, Enabled: true,
			Conditions: rows, Pattern: pattern, Extractions: actions,
		}
	}
	run := func(rules []RuleEntry, fileName string) *FileDecision {
		t.Helper()
		in := &MatchInput{FileName: fileName, RelPath: fileName, Siblings: []string{fileName}}
		decision := &FileDecision{RelPath: in.RelPath, FileName: in.FileName}
		runExtractionStage(decision, rules, in, nil, &ParseContext{Depth: 0})
		return decision
	}

	// 重复段：{[{标签}]+; } 对 [a][b][c].png → 3 条标签声明（值序=绑定序）。
	repeat := rowRule("rule-rp", "{[{标签}]+}",
		ExtractionAction{Dimension: DimTag, From: FromCapture, CaptureName: "tag", Row: 1})
	decision := run([]RuleEntry{repeat}, "[a][b][c].png")
	if len(decision.MatchedRuleIDs) != 1 || decision.MatchedRuleIDs[0] != "rule-rp" {
		t.Fatalf("重复段规则应单次命中登记: %+v", decision.MatchedRuleIDs)
	}
	if len(decision.Declarations) != 3 ||
		decision.Declarations[0].Value != "a" ||
		decision.Declarations[1].Value != "b" ||
		decision.Declarations[2].Value != "c" {
		t.Fatalf("重复段应经管线产 3 条标签声明 a/b/c: %+v", decision.Declarations)
	}
	for _, d := range decision.Declarations {
		if d.RuleID != "rule-rp" || d.Dimension != DimTag || d.Source != SourceFilename {
			t.Fatalf("扇出声明形不符: %+v", d)
		}
	}

	// 普通词回归：{标题}_{作者} 同管线各维单声明（扇出面恒单条）。
	normal := rowRule("rule-nm", "{标题}_{作者}",
		ExtractionAction{Dimension: DimTitle, From: FromCapture, CaptureName: "title", Row: 1},
		ExtractionAction{Dimension: DimAuthor, From: FromCapture, CaptureName: "author", Row: 1})
	decision2 := run([]RuleEntry{normal}, "甲_乙.png")
	if len(decision2.MatchedRuleIDs) != 1 || decision2.MatchedRuleIDs[0] != "rule-nm" {
		t.Fatalf("普通词规则应单次命中登记: %+v", decision2.MatchedRuleIDs)
	}
	if len(decision2.Declarations) != 2 ||
		decision2.Declarations[0].Dimension != DimTitle || decision2.Declarations[0].Value != "甲" ||
		decision2.Declarations[1].Dimension != DimAuthor || decision2.Declarations[1].Value != "乙" {
		t.Fatalf("普通词应经管线产标题甲+作者乙两条: %+v", decision2.Declarations)
	}
}

// —— 多位出现的消费面锚（模板同占位词多次出现表达方案·阶段2）——

// TestMultiOccurExtractionFanoutFaces 提取面锚（锚①）：提取行 CaptureName 写
// 位次名 tag__2 即取位2 绑定——captureValues 按名取全部绑定（rule_profile.go
// 的 FromCapture 取值面）、ApplyDeclarations 逐值产 N 条声明（值序=绑定序）；
// 位1 裸名单声明独立；管线层（runExtractionStage）两条提取行各自产出、命中
// 登记单次；0+ 位2 缺席＝零绑定→提取行零声明零报错（引用取不到值=零产出）。
func TestMultiOccurExtractionFanoutFaces(t *testing.T) {
	run := func(tpl, fileName string) (*ParseContext, bool) {
		t.Helper()
		p, err := compileCondx(&Condx{Target: CondxTargetFile, Format: condxTpl(tpl)}, 1)
		if err != nil {
			t.Fatalf("模板 %q 编译失败: %v", tpl, err)
		}
		ctx := &ParseContext{}
		ok := p.Evaluate(&MatchInput{FileName: fileName}, nil, ctx)
		return ctx, ok
	}

	// 用户实例形态（位1 裸词 + 位2 包裹重复段）：提取行分别引用两处。
	ctx, ok := run("({标签})_{[{标签}]+; }", "(art)_[a] [b].jpg")
	if !ok {
		t.Fatalf("位1/位2 形态应命中")
	}
	pos2 := ExtractionAction{Dimension: DimCollection, From: FromCapture, CaptureName: "tag__2", Row: 1}
	decls := pos2.ApplyDeclarations("rule-mo", ctx)
	if len(decls) != 2 || decls[0].Value != "a" || decls[1].Value != "b" {
		t.Fatalf("位2 提取行应逐值产 2 条声明 a/b（值序=绑定序）: %+v", decls)
	}
	for _, d := range decls {
		if d.RuleID != "rule-mo" || d.Dimension != DimCollection || d.Source != SourceFilename {
			t.Fatalf("位2 扇出声明形不符: %+v", d)
		}
	}
	pos1 := ExtractionAction{Dimension: DimTag, From: FromCapture, CaptureName: "tag", Row: 1}
	if got := pos1.ApplyDeclarations("rule-mo", ctx); len(got) != 1 || got[0].Value != "art" {
		t.Fatalf("位1 提取行应独立单声明 art: %+v", got)
	}
	// Apply 单返回面维持末值（位次名与既有分工同构）。
	if last, hit := pos2.Apply("rule-mo", ctx); !hit || last.Value != "b" {
		t.Fatalf("位2 Apply 应维持末值单条 b: %+v hit=%v", last, hit)
	}

	// 管线层：两条提取行（位1→标签、位2→作品集）各自产出，命中登记单次。
	rows := []CondxRow{{Condition: &Condx{Target: CondxTargetFile, Format: condxTpl("({标签})_{[{标签}]+; }")}}}
	pattern, err := CompileRuleConditions(rows)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	rule := RuleEntry{
		ID: "rule-mo-pipe", Description: "多位提取管线规则", Source: RuleSourceManual, Enabled: true,
		Conditions: rows, Pattern: pattern,
		Extractions: []ExtractionAction{
			{Dimension: DimTag, From: FromCapture, CaptureName: "tag", Row: 1},
			{Dimension: DimCollection, From: FromCapture, CaptureName: "tag__2", Row: 1},
		},
	}
	in := &MatchInput{FileName: "(art)_[a] [b].jpg", RelPath: "(art)_[a] [b].jpg", Siblings: []string{"(art)_[a] [b].jpg"}}
	decision := &FileDecision{RelPath: in.RelPath, FileName: in.FileName}
	runExtractionStage(decision, []RuleEntry{rule}, in, nil, &ParseContext{})
	if len(decision.MatchedRuleIDs) != 1 || decision.MatchedRuleIDs[0] != "rule-mo-pipe" {
		t.Fatalf("多位规则应单次命中登记: %+v", decision.MatchedRuleIDs)
	}
	if len(decision.Declarations) != 3 ||
		decision.Declarations[0].Dimension != DimTag || decision.Declarations[0].Value != "art" ||
		decision.Declarations[1].Dimension != DimCollection || decision.Declarations[1].Value != "a" ||
		decision.Declarations[2].Dimension != DimCollection || decision.Declarations[2].Value != "b" {
		t.Fatalf("管线应产 位1标签art + 位2作品集a/b 三条: %+v", decision.Declarations)
	}

	// 0+ 位2 缺席：零绑定→位2 提取行零声明零报错（位1 照常产出）。
	ctxAbs, okAbs := run("{标签}_{[{标签}]*; }", "art_.jpg")
	if !okAbs {
		t.Fatalf("0+ 位2 缺席应仍命中")
	}
	if got := pos2.ApplyDeclarations("rule-mo", ctxAbs); len(got) != 0 {
		t.Fatalf("0+ 位2 缺席提取行应零声明零报错: %+v", got)
	}
	if got := pos1.ApplyDeclarations("rule-mo", ctxAbs); len(got) != 1 || got[0].Value != "art" {
		t.Fatalf("0+ 位2 缺席不扰位1 产出: %+v", got)
	}
}
