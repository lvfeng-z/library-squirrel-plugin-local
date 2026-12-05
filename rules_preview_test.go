// 规则草稿命中预览（PreviewRule）的单元测试：无会话/无识别快照的降级文案、
// 与保存后全量重识别的命中集一致性、求值参数面对齐（「在库名单」小标与贪婪
// 识别提取——库内谓词索引缺席会令这两类规则的预览命中/声明偏离保存后识别）、
// 纯门组合的样例退化（仅文件名+目录）、序列成员预览的同目录兄弟依赖，以及
// 前端事件协议的 previewRule 分派与只读性（档案字节不变）。
package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// previewFixtureTree 命中预览测试的样例树（相对库根；快照序=扫描的字典序：
// 序列 < 扫描 < 画集 < 静物）：
//
//	<root>/序列/成套_001..004.jpg        {键}_{序号} 成员×4（同键≥2，命中）
//	<root>/序列/落单_005.jpg             序号形态但同键计数 1 → 落单（不命中）
//	<root>/扫描/库内作者名_作品.jpg      文件名分段命中库内作者名（贪婪识别候选）
//	<root>/画集/人物画.jpg               「任意画」成员；标签不在库内名单
//	<root>/画集/风景画.jpg               「任意画」成员；标签「风景」在库内名单
//	<root>/静物/静物画.jpg               「任意画」成员；标签不在库内名单
func previewFixtureTree(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"成套_001.jpg", "成套_002.jpg", "成套_003.jpg", "成套_004.jpg", "落单_005.jpg"} {
		writeTestFile(t, root+"/序列/"+name, "s")
	}
	writeTestFile(t, root+"/扫描/库内作者名_作品.jpg", "w")
	writeTestFile(t, root+"/画集/人物画.jpg", "p")
	writeTestFile(t, root+"/画集/风景画.jpg", "p")
	writeTestFile(t, root+"/静物/静物画.jpg", "p")
}

// newPreviewFixture 命中预览测试环境：内存存储 + 桩上下文（库内作者/标签名单）+
// 档案（一条无提取的「任意画」文件规则，作组合引用的成员）+ 样例树 + 已完成
// 全量识别的会话。
func newPreviewFixture(t *testing.T) (*SessionManager, *workbenchTestCtx, *fakeSessionStore, string) {
	t.Helper()
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	ctx.library = libraryFixture{
		localAuthors: []string{"库内作者名"},
		localTags:    []string{"风景"},
	}
	m := NewSessionManagerWithStore(ctx, nil, store)

	memberRows := []CondxRow{{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "{任意}画"},
	}}}
	memberPat, err := CompileRuleConditions(memberRows)
	if err != nil {
		t.Fatalf("构造成员规则失败: %v", err)
	}
	profile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{{
		ID: "member-any-hua", Description: "预览测试成员：任意画", Source: RuleSourceManual, Enabled: true,
		Conditions: memberRows, Pattern: memberPat,
	}}}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("写入测试规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	previewFixtureTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	return m, ctx, store, root
}

// previewConclusionsHitSet 预览求值结论中命中规则清单含 ruleID 的文件相对路径集。
func previewConclusionsHitSet(conclusions []FileConclusion, ruleID string) map[string]bool {
	hits := map[string]bool{}
	for i := range conclusions {
		for _, id := range conclusions[i].MatchedRuleIDs {
			if id == ruleID {
				hits[conclusions[i].RelPath] = true
				break
			}
		}
	}
	return hits
}

// relPathSetsEqual 两个相对路径集是否相等。
func relPathSetsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if !b[key] {
			return false
		}
	}
	return true
}

// TestPreviewRuleDegradationWithoutSnapshot 降级路径：库根无活动会话、会话尚无
// 识别快照均返回固定中文文案（前端禁用态同文案）；协议分派错误应答同文案。
func TestPreviewRuleDegradationWithoutSnapshot(t *testing.T) {
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	m := NewSessionManagerWithStore(ctx, nil, store)
	draft := []byte(`{"id":"preview-dir","description":"降级测试","source":"manual","enabled":true,` +
		`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"画集"}}}],` +
		`"extractions":[],"synthesis":{}}`)

	if _, err := m.PreviewRule(root, draft); err == nil || err.Error() != ErrPreviewRuleNoSnapshot.Error() {
		t.Fatalf("无活动会话应返回降级文案，实际: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	if _, err := m.PreviewRule(root, draft); err == nil || err.Error() != ErrPreviewRuleNoSnapshot.Error() {
		t.Fatalf("无识别快照应返回降级文案，实际: %v", err)
	}

	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 201, Action: workbenchActionPreviewRule, Root: root, Rule: draft}))
	resp := ctx.lastResponse(t)
	if resp.OK || resp.RulePreview != nil || resp.Error != ErrPreviewRuleNoSnapshot.Error() {
		t.Fatalf("previewRule 无快照应错误应答且文案一致: OK=%v Error=%q", resp.OK, resp.Error)
	}
}

// TestPreviewRuleHitSetEqualsPostSaveRecognition 一致性锚：草稿预览的命中集与
// 草稿入档后全量重识别的命中集相等；预览只读（档案字节不变）；样例带草稿产出
// 的声明。
func TestPreviewRuleHitSetEqualsPostSaveRecognition(t *testing.T) {
	m, _, store, root := newPreviewFixture(t)
	draft := []byte(`{"id":"preview-dir","description":"预览草稿：画集目录规则","source":"manual","enabled":true,` +
		`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"画集"}}}],` +
		`"extractions":[{"dimension":"title","from":"constant","constant":"画集文件"}],"synthesis":{}}`)

	before := store.values[RuleProfileKVKey]
	preview, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("命中预览失败: %v", err)
	}
	if store.values[RuleProfileKVKey] != before {
		t.Fatal("命中预览不应改写规则档案")
	}
	if preview.HitTotal != 9 {
		t.Fatalf("求值面总数 = %d，期望 9（快照文件总数）", preview.HitTotal)
	}
	// 目录目标命中整个子树：画集目录下两文件
	if preview.HitCount != 2 {
		t.Fatalf("命中数 = %d，期望 2", preview.HitCount)
	}
	if len(preview.Samples) != 2 {
		t.Fatalf("样例 = %d 条，期望 2", len(preview.Samples))
	}
	for _, s := range preview.Samples {
		if s.DirRelKey != "画集" || s.Result != "作品名=画集文件" {
			t.Fatalf("样例不符（%s / %s）: %+v", s.DirRelKey, s.Result, s)
		}
	}

	conclusions, entry, _, err := m.previewRuleConclusions(root, draft)
	if err != nil {
		t.Fatalf("预览求值失败: %v", err)
	}
	previewHits := previewConclusionsHitSet(conclusions, entry.ID)

	if _, err := m.ApplySaveRule(draft); err != nil {
		t.Fatalf("草稿入档失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量重识别失败: %v", err)
	}
	sess, err := m.loadSession(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	afterHits := map[string]bool{}
	for i := range sess.Snapshot.Files {
		for _, id := range sess.Snapshot.Files[i].MatchedRuleIDs {
			if id == "preview-dir" {
				afterHits[sess.Snapshot.Files[i].RelPath] = true
			}
		}
	}
	want := map[string]bool{"画集/人物画.jpg": true, "画集/风景画.jpg": true}
	if !relPathSetsEqual(afterHits, want) {
		t.Fatalf("保存后重识别命中集不符: %v（期望 %v）", afterHits, want)
	}
	if !relPathSetsEqual(previewHits, afterHits) {
		t.Fatalf("预览命中集与保存后重识别不一致: 预览=%v 重识别=%v", previewHits, afterHits)
	}
}

// TestPreviewRuleLibraryBadgeAlignment 参数面对齐用例一（在库名单小标）：带
// library 小标的规则依赖库内谓词索引——预览命中与声明须与保存后真实识别一致
// （索引缺席时小标门恒不命中，命中数即偏离）。
func TestPreviewRuleLibraryBadgeAlignment(t *testing.T) {
	m, _, _, root := newPreviewFixture(t)
	draft := []byte(`{"id":"preview-badge","description":"预览草稿：标签在库名单","source":"manual","enabled":true,` +
		`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{标签}画"},` +
		`"badges":[{"placeholder":"标签","kind":"library","dim":"tag"}]}}],` +
		`"extractions":[{"dimension":"tag","from":"capture","captureName":"tag","row":1}],"synthesis":{}}`)

	preview, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("命中预览失败: %v", err)
	}
	// 模板命中人物画/风景画/静物画三文件，库内名单（标签=风景）只放行风景画
	if preview.HitCount != 1 {
		t.Fatalf("命中数 = %d，期望 1（在库名单小标过滤后）", preview.HitCount)
	}
	if len(preview.Samples) != 1 || preview.Samples[0].FileName != "风景画.jpg" ||
		preview.Samples[0].DirRelKey != "画集" || preview.Samples[0].Result != "标签=风景" {
		t.Fatalf("样例不符: %+v", preview.Samples)
	}

	if _, err := m.ApplySaveRule(draft); err != nil {
		t.Fatalf("草稿入档失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量重识别失败: %v", err)
	}
	sess, err := m.loadSession(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	afterHits := map[string]bool{}
	for i := range sess.Snapshot.Files {
		for _, id := range sess.Snapshot.Files[i].MatchedRuleIDs {
			if id == "preview-badge" {
				afterHits[sess.Snapshot.Files[i].RelPath] = true
			}
		}
	}
	if !relPathSetsEqual(afterHits, map[string]bool{"画集/风景画.jpg": true}) {
		t.Fatalf("保存后重识别命中集不符: %v", afterHits)
	}
	for i := range sess.Snapshot.Files {
		if !afterHits[sess.Snapshot.Files[i].RelPath] {
			continue
		}
		tagOfDraft := ""
		for _, decl := range sess.Snapshot.Files[i].Final {
			if decl.RuleID == "preview-badge" && decl.Dimension == string(DimTag) {
				tagOfDraft = decl.Value
			}
		}
		if tagOfDraft != "风景" {
			t.Fatalf("保存后识别的草稿声明不符: %q（期望 风景）", tagOfDraft)
		}
	}
}

// TestPreviewRuleScanExtractionAlignment 参数面对齐用例二（贪婪识别提取）：
// FromScan 动作依赖库内集合比对——预览命中与声明须与保存后真实识别一致
// （索引缺席时规则照常命中但零声明，样例声明即偏离）。
func TestPreviewRuleScanExtractionAlignment(t *testing.T) {
	m, _, _, root := newPreviewFixture(t)
	draft := []byte(`{"id":"preview-scan","description":"预览草稿：贪婪识别提取作者","source":"manual","enabled":true,` +
		`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"库内作者名_{任意}"}}}],` +
		`"extractions":[{"dimension":"author","from":"scan","scanScope":"path"}],"synthesis":{}}`)

	preview, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("命中预览失败: %v", err)
	}
	if preview.HitCount != 1 {
		t.Fatalf("命中数 = %d，期望 1", preview.HitCount)
	}
	if len(preview.Samples) != 1 || preview.Samples[0].FileName != "库内作者名_作品.jpg" ||
		preview.Samples[0].DirRelKey != "扫描" || preview.Samples[0].Result != "作者=库内作者名" {
		t.Fatalf("样例不符（贪婪识别声明依赖库内谓词索引）: %+v", preview.Samples)
	}

	if _, err := m.ApplySaveRule(draft); err != nil {
		t.Fatalf("草稿入档失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量重识别失败: %v", err)
	}
	sess, err := m.loadSession(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	for i := range sess.Snapshot.Files {
		if sess.Snapshot.Files[i].RelPath != "扫描/库内作者名_作品.jpg" {
			continue
		}
		authorOfDraft := ""
		for _, decl := range sess.Snapshot.Files[i].Final {
			if decl.RuleID == "preview-scan" && decl.Dimension == string(DimAuthor) {
				authorOfDraft = decl.Value
			}
		}
		if authorOfDraft != "库内作者名" {
			t.Fatalf("保存后识别的草稿声明不符: %q（期望 库内作者名）", authorOfDraft)
		}
	}
}

// TestPreviewRuleNoExtractionSampleDegradation 零提取草稿：命中照常计数，
// 样例退化为仅文件名+目录（无产出声明可显）；跨目录样例优先、不足回落同目录。
// （纯门组合〔refs 空 conditions〕形态随组合规则退役消亡，样例退化面由本
// 零提取普通草稿承载。）
func TestPreviewRuleNoExtractionSampleDegradation(t *testing.T) {
	m, _, _, root := newPreviewFixture(t)
	draft := []byte(`{"id":"preview-any-hua-plain","description":"预览草稿：零提取任意画","source":"manual","enabled":true,` +
		`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{任意}画"}}}],` +
		`"extractions":[],"synthesis":{}}`)

	preview, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("命中预览失败: %v", err)
	}
	// 「任意画」全体命中：人物画/风景画（画集）+ 静物画（静物）
	if preview.HitCount != 3 {
		t.Fatalf("命中数 = %d，期望 3", preview.HitCount)
	}
	if len(preview.Samples) != 3 {
		t.Fatalf("样例 = %d 条，期望 3（两目录共 3 命中：跨目录 2 + 回落 1）", len(preview.Samples))
	}
	dirs := map[string]int{}
	for _, s := range preview.Samples {
		if s.Result != "" {
			t.Fatalf("零提取草稿样例不应携带声明: %+v", s)
		}
		dirs[s.DirRelKey]++
	}
	if dirs["画集"] != 2 || dirs["静物"] != 1 {
		t.Fatalf("样例目录分布不符（跨目录优先、不足回落同目录）: %v", dirs)
	}
	if strings.Contains(mustMarshalPreview(t, preview.Samples), "result") {
		t.Fatalf("零提取草稿样例应仅文件名+目录（result 键缺省）: %s", mustMarshalPreview(t, preview.Samples))
	}

	conclusions, entry, _, err := m.previewRuleConclusions(root, draft)
	if err != nil {
		t.Fatalf("预览求值失败: %v", err)
	}
	previewHits := previewConclusionsHitSet(conclusions, entry.ID)
	if _, err := m.ApplySaveRule(draft); err != nil {
		t.Fatalf("草稿入档失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量重识别失败: %v", err)
	}
	sess, err := m.loadSession(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	afterHits := map[string]bool{}
	for i := range sess.Snapshot.Files {
		for _, id := range sess.Snapshot.Files[i].MatchedRuleIDs {
			if id == "preview-any-hua-plain" {
				afterHits[sess.Snapshot.Files[i].RelPath] = true
			}
		}
	}
	if !relPathSetsEqual(previewHits, afterHits) {
		t.Fatalf("预览命中集与保存后重识别不一致: 预览=%v 重识别=%v", previewHits, afterHits)
	}
}

// TestPreviewRuleSeqMemberNeedsSiblings 序列成员预览不失准：{键}_{序号} 成员的
// 求值输入须含同目录兄弟清单（同键计数≥2 才命中）——兄弟缺席的简化求值面下
// 序列目标恒不命中。落单文件（同键计数 1）不命中；草稿缺省 ID 按保存同款生成。
func TestPreviewRuleSeqMemberNeedsSiblings(t *testing.T) {
	m, _, _, root := newPreviewFixture(t)
	draft := []byte(`{"description":"预览草稿：成套序列成员","source":"manual","enabled":true,` +
		`"conditions":[{"condition":{"target":"seq","format":{"mode":"template","tpl":"{键}_{序号}"}}}],` +
		`"extractions":[{"dimension":"collection","from":"capture","captureName":"key","row":1}],"synthesis":{}}`)

	conclusions, entry, _, err := m.previewRuleConclusions(root, draft)
	if err != nil {
		t.Fatalf("预览求值失败: %v", err)
	}
	if entry.ID == "" || !strings.HasPrefix(entry.ID, "manual-") {
		t.Fatalf("缺省 ID 应按保存同款生成（manual- 前缀），实际 %q", entry.ID)
	}
	previewHits := previewConclusionsHitSet(conclusions, entry.ID)
	want := map[string]bool{
		"序列/成套_001.jpg": true, "序列/成套_002.jpg": true,
		"序列/成套_003.jpg": true, "序列/成套_004.jpg": true,
	}
	if !relPathSetsEqual(previewHits, want) {
		t.Fatalf("预览命中集不符（同键≥2 成套命中、落单出局）: %v", previewHits)
	}
	if previewHits["序列/落单_005.jpg"] {
		t.Fatal("落单文件不应命中（同键计数 1 < 2）")
	}

	preview, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("命中预览失败: %v", err)
	}
	if preview.HitCount != 4 {
		t.Fatalf("命中数 = %d，期望 4", preview.HitCount)
	}
	// 4 命中同目录：跨目录样例 1 条 + 回落补足至 3；每条带 {键} 捕获声明
	if len(preview.Samples) != 3 {
		t.Fatalf("样例 = %d 条，期望 3（同目录回落补足）", len(preview.Samples))
	}
	for _, s := range preview.Samples {
		if s.DirRelKey != "序列" || s.Result != "作品集=成套" {
			t.Fatalf("样例不符: %+v", s)
		}
	}

	// 缺省 ID 草稿入档（保存侧另行生成 ID）→ 重识别命中集仍与预览相等
	view, err := m.ApplySaveRule(draft)
	if err != nil {
		t.Fatalf("草稿入档失败: %v", err)
	}
	savedID := view.Rules[len(view.Rules)-1].ID
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量重识别失败: %v", err)
	}
	sess, err := m.loadSession(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	afterHits := map[string]bool{}
	for i := range sess.Snapshot.Files {
		for _, id := range sess.Snapshot.Files[i].MatchedRuleIDs {
			if id == savedID {
				afterHits[sess.Snapshot.Files[i].RelPath] = true
			}
		}
	}
	if !relPathSetsEqual(previewHits, afterHits) {
		t.Fatalf("预览命中集与保存后重识别不一致: 预览=%v 重识别=%v", previewHits, afterHits)
	}
}

// mustMarshalPreview 序列化样例清单（断言 JSON 形态用）。
func mustMarshalPreview(t *testing.T, samples []rulesPreviewSample) string {
	t.Helper()
	return mustMarshal(t, samples)
}

// —— 弹窗草稿快路径（阶段3）：五形态等值锚与回退分箱 ——

// newPreviewFastFixture 快路径测试环境：样例树 + 结构对齐目录 + 档案（定群
// 规则、【】命名惯例、双冲突规则、目录线索规则——不含库内谓词依赖规则）+
// 冲突文件会话赋值（赋值覆盖面入锚）+ 首轮全量识别（基座就位）。extraArchives
// 追加档案规则（组合引用/条件动作等回退形态的夹具变体）。
func newPreviewFastFixture(t *testing.T, extraArchives ...RuleEntry) (*SessionManager, string) {
	t.Helper()
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	ctx.library = libraryFixture{localAuthors: []string{"库内作者名"}, localTags: []string{"风景"}}
	m := NewSessionManagerWithStore(ctx, nil, store)

	siblingPattern, err := NewSiblingPattern(`^([^_]+)_`, `(\d+)`, 2, OutcomeCollection)
	if err != nil {
		t.Fatalf("构造兄弟群组规则失败: %v", err)
	}
	bracketRows := []CondxRow{{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "【{作者}】{标题}"},
	}}}
	bracketPattern, err := CompileRuleConditions(bracketRows)
	if err != nil {
		t.Fatalf("构造括号命名惯例模板规则失败: %v", err)
	}
	dirPattern, err := NewLocationPattern(0, 0, mustRegexPattern(t, `^线索$`, nil))
	if err != nil {
		t.Fatalf("构造目录层位置模式失败: %v", err)
	}
	rules := []RuleEntry{
		{
			ID: "test-sibling-set", Description: "快路径夹具：下划线前缀+序号成群", Source: RuleSourceManual, Enabled: true,
			Pattern: siblingPattern,
		},
		{
			ID: "test-bracket-author-title", Description: "快路径夹具：【作者】标题命名惯例", Source: RuleSourceManual, Enabled: true,
			Conditions: bracketRows, Pattern: bracketPattern,
			Extractions: []ExtractionAction{
				{Dimension: DimAuthor, From: FromCapture, CaptureName: condxVocab["作者"], Row: 1},
				{Dimension: DimTitle, From: FromCapture, CaptureName: condxVocab["标题"], Row: 1},
			},
		},
		{
			ID: "test-conflict-a", Description: "快路径夹具：标题冲突 A", Source: RuleSourceManual, Enabled: true,
			Pattern:     mustRegexPattern(t, `^(?P<c1>A).+\.jpg$`, []string{"c1"}),
			Extractions: []ExtractionAction{{Dimension: DimTitle, From: FromCapture, CaptureName: "c1"}},
		},
		{
			ID: "test-conflict-b", Description: "快路径夹具：标题冲突 B", Source: RuleSourceManual, Enabled: true,
			Pattern:     mustRegexPattern(t, `^.+(?P<c2>B)\.jpg$`, []string{"c2"}),
			Extractions: []ExtractionAction{{Dimension: DimTitle, From: FromCapture, CaptureName: "c2"}},
		},
		{
			ID: "test-dir-clue-tag", Description: "快路径夹具：线索层目录=标签", Source: RuleSourceManual, Enabled: true,
			Pattern:     dirPattern,
			Extractions: []ExtractionAction{{Dimension: DimTag, From: FromAncestorDir}},
		},
	}
	rules = append(rules, extraArchives...)
	if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: rules}); err != nil {
		t.Fatalf("写入测试规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	recognitionSampleTree(t, root)
	writeTestFile(t, root+"/对齐/月华01.png", "x")
	writeTestFile(t, root+"/对齐/月华02.png", "x")
	writeTestFile(t, root+"/对齐/月华03.png", "x")
	sess, err := m.loadSession(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	sess.Assignments = map[string]SessionAssignment{"冲突/AB.jpg": {Author: "手工作者"}}
	if err := m.saveSession(sess); err != nil {
		t.Fatalf("注入会话赋值失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮全量识别失败: %v", err)
	}
	return m, root
}

// mustDraftEntryJSON 草稿 JSON → 规则条目（保存同款构造管线，夹具档案追加用）。
func mustDraftEntryJSON(t *testing.T, ruleJSON string) RuleEntry {
	t.Helper()
	entry, err := previewDraftEntry([]byte(ruleJSON))
	if err != nil {
		t.Fatalf("构造规则条目失败: %v", err)
	}
	return *entry
}

// previewResponseOf 快路径开关就地切换执行一次弹窗预览（探针增量随返回）：
// fn 内先按当前开关态求值，再强制整库全量路径求值。
func previewResponseOf(t *testing.T, m *SessionManager, root string, draft []byte) (probeDelta int64, fast, forcedFull *rulesPreviewResult) {
	t.Helper()
	before := previewFastPathTaken.Load()
	resp, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("命中预览失败: %v", err)
	}
	probeDelta, fast = previewFastPathTaken.Load()-before, resp

	restore := previewFastPathDisabled
	previewFastPathDisabled = true
	defer func() { previewFastPathDisabled = restore }()
	full, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("整库全量路径预览失败: %v", err)
	}
	forcedFull = full
	return
}

// previewConclusionsOf 快路径开关就地切换取预览求值结论（先按当前开关态、再
// 强制整库全量路径），返回两路结论。
func previewConclusionsOf(t *testing.T, m *SessionManager, root string, draft []byte) (fast, forcedFull []FileConclusion) {
	t.Helper()
	fastConclusions, _, _, err := m.previewRuleConclusions(root, draft)
	if err != nil {
		t.Fatalf("预览求值失败: %v", err)
	}
	restore := previewFastPathDisabled
	previewFastPathDisabled = true
	defer func() { previewFastPathDisabled = restore }()
	fullConclusions, _, _, err := m.previewRuleConclusions(root, draft)
	if err != nil {
		t.Fatalf("整库全量路径预览求值失败: %v", err)
	}
	return fastConclusions, fullConclusions
}

// assertPreviewResponsesByteEqual 逐字节全等锚：两路应答 JSON 序列化字节相等
// （方案口径「逐字节」——json.Marshal 后整体比对，含样例序与缺省键形态）。
func assertPreviewResponsesByteEqual(t *testing.T, fast, full *rulesPreviewResult) {
	t.Helper()
	fastJSON, fullJSON := mustMarshal(t, fast), mustMarshal(t, full)
	if fastJSON != fullJSON {
		t.Fatalf("快路径与整库全量应答应逐字节全等:\n快路径: %s\n全量:   %s", fastJSON, fullJSON)
	}
}

// TestPreviewRuleFastPathByteEquality 等值锚·形态一（新增草稿：非组合、未被
// 引用、非定群）：快路径 vs 整库全量，同语料逐字节全等。语料覆盖定群规则群
// 成员/结构群成员/同层冲突待裁决/赋值覆盖文件/无特征文件；草稿三型分别命中
// 括号文件（作者并集+标题同值）、目录子树（标签并集）、全库通配。
func TestPreviewRuleFastPathByteEquality(t *testing.T) {
	m, root := newPreviewFastFixture(t)

	drafts := []struct {
		name  string
		json  string
		wantH int
	}{
		{"捕获提取草稿", `{"id":"fast-cap","description":"快路径草稿：捕获+常量","source":"manual","enabled":true,` +
			`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"【{任意}】{标题}"}}}],` +
			`"extractions":[{"dimension":"author","from":"constant","constant":"草稿作者"},` +
			`{"dimension":"title","from":"capture","captureName":"title","row":1}],"synthesis":{}}`, 1},
		{"目录常量草稿", `{"id":"fast-dir","description":"快路径草稿：目录常量标签","source":"manual","enabled":true,` +
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"contains","word":"线"}}}],` +
			`"extractions":[{"dimension":"tag","from":"constant","constant":"草稿标签"}],"synthesis":{}}`, 1},
		{"全库通配草稿", `{"id":"fast-any","description":"快路径草稿：通配全库","source":"manual","enabled":true,` +
			`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{任意}"}}}],` +
			`"extractions":[{"dimension":"collection","from":"constant","constant":"草稿集"}],"synthesis":{}}`, -1},
	}
	for _, d := range drafts {
		probeDelta, fastResp, fullResp := previewResponseOf(t, m, root, []byte(d.json))
		if probeDelta != 1 {
			t.Fatalf("%s：新增草稿应走快路径（探针增量 %d，期望 1）", d.name, probeDelta)
		}
		assertPreviewResponsesByteEqual(t, fastResp, fullResp)
		if d.wantH >= 0 && fastResp.HitCount != d.wantH {
			t.Fatalf("%s：命中数 = %d，期望 %d", d.name, fastResp.HitCount, d.wantH)
		}
		fastConclusions, fullConclusions := previewConclusionsOf(t, m, root, []byte(d.json))
		if !reflect.DeepEqual(fastConclusions, fullConclusions) {
			t.Fatalf("%s：快路径与整库全量结论应逐字段等值", d.name)
		}
	}

	// 语料代表性守卫：结论面覆盖定群规则群成员（GroupRuleID 非空）、结构群
	// 成员（Group 非空且 GroupRuleID 空）、赋值覆盖文件（终选含赋值作者）。
	fastConclusions, _ := previewConclusionsOf(t, m, root, []byte(drafts[2].json))
	hasRuleGroup, hasStructuralGroup, hasAssignment := false, false, false
	for i := range fastConclusions {
		c := &fastConclusions[i]
		if c.GroupRuleID != "" {
			hasRuleGroup = true
		} else if c.Group != nil {
			hasStructuralGroup = true
		}
		if c.RelPath == "冲突/AB.jpg" {
			for _, decl := range c.Final {
				if decl.Source == SourceAssignment && decl.Dimension == DimAuthor && decl.Value == "手工作者" {
					hasAssignment = true
				}
			}
		}
	}
	if !hasRuleGroup || !hasStructuralGroup || !hasAssignment {
		t.Fatalf("等值锚语料应覆盖定群规则群/结构群/赋值覆盖三形态: 规则群=%v 结构群=%v 赋值=%v",
			hasRuleGroup, hasStructuralGroup, hasAssignment)
	}
}

// TestPreviewRuleFastPathFallbackBins 等值锚·形态二/四/五：替换条目、被引用
// （替换与悬空引用）、定群草稿——全部显式回退整库全量路径
// （探针增量 0），应答与强制全量路径等值。（组合草稿〔refs 非空〕形态随
// 组合规则退役消亡——refs 草稿在新语法中不可构造，构造期即拒。）
func TestPreviewRuleFastPathFallbackBins(t *testing.T) {
	// 形态二：替换条目（草稿 ID 与档案条目同 ID，原位替换）
	m, root := newPreviewFastFixture(t)
	probeDelta, fastResp, fullResp := previewResponseOf(t, m, root, []byte(
		`{"id":"test-bracket-author-title","description":"替换草稿：同 ID 原位替换","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"【{作者}】{标题}"}}}],`+
			`"extractions":[{"dimension":"author","from":"capture","captureName":"author","row":1}],"synthesis":{}}`))
	if probeDelta != 0 {
		t.Fatalf("形态二（替换条目）应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 形态五：定群草稿（全 seq 条件行且零提取——定群改变结构群对齐参与面）
	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, []byte(
		`{"id":"fast-grouping-draft","description":"定群草稿：序列成群","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"seq","format":{"mode":"template","tpl":"{键}_{序号}"}}}],`+
			`"extractions":[],"synthesis":{}}`))
	if probeDelta != 0 {
		t.Fatalf("形态五（定群草稿）应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 形态四甲：被引用替换——草稿 ID 被档案规则的条件行 refScope 附件引用
	//（阶段2：组合 refs 直查改行扫描）。档案加一对供给方（线索层目录规则）
	// 与消费方（目录行挂 refScope 附件引用供给方，替换供给方改其命中面→
	// 消费规则门段语义随草稿在场而变）。
	mReferenced, rootReferenced := newPreviewFastFixture(t,
		mustDraftEntryJSON(t, `{"id":"arch-dir-provider","description":"档案供给方：含线索的目录","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"contains","word":"线"}}}],"extractions":[],"synthesis":{}}`),
		mustDraftEntryJSON(t, `{"id":"arch-scope-consumer","description":"档案消费规则：供给方之下的目录","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"{任意}"},"attach":[{"kind":"refScope","value":"arch-dir-provider","minCount":1}]}}],"extractions":[],"synthesis":{}}`))
	probeDelta, fastResp, fullResp = previewResponseOf(t, mReferenced, rootReferenced, []byte(
		`{"id":"arch-dir-provider","description":"被引用替换草稿","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"对齐"}}}],"extractions":[],"synthesis":{}}`))
	if probeDelta != 0 {
		t.Fatalf("形态四（被引用替换）应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 形态四乙：悬空引用的存量条目（refScope 附件指向不存在规则）在档案载入
	// 时整条弃置（rule_profile.go 第二遍悬空校验——预览求值面=载入档案），
	// 引用面按载入档案即完备：新增草稿即便恰好取悬空 ID，载入档案内也无引用
	// 者，快路径合法且等值。（组合 refs 悬空形态随 refs 退役消亡，承载面换
	// refScope 悬空——同出口同语义。）
	mDangle, rootDangle := newPreviewFastFixture(t, mustDraftEntryJSON(t,
		`{"id":"fast-arch-dangle","description":"档案消费规则：悬空引用","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"{任意}"},"attach":[{"kind":"refScope","value":"ghost-draft-id","minCount":1}]}}],"extractions":[],"synthesis":{}}`))
	probeDelta, fastResp, fullResp = previewResponseOf(t, mDangle, rootDangle, []byte(
		`{"id":"ghost-draft-id","description":"悬空引用目标草稿","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{任意}"}}}],`+
			`"extractions":[{"dimension":"title","from":"constant","constant":"悬空标题"}],"synthesis":{}}`))
	if probeDelta != 1 {
		t.Fatalf("悬空引用组合载入即弃，引用面=载入档案，新增草稿应走快路径（探针增量 %d，期望 1）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)
}

// TestPreviewRuleFastPathRefScopeBins 作用域附件（refScope·阶段2）的快路径
// 形态分箱专测（风险5）：
//   - 被引用态判定改行扫描——ruleReferencesRuleID 以条件行 refScope 附件（供给
//     方=ruleID）识别引用，不再看规则级 refs；
//   - 草稿自身含 refScope 附件 → 快路径不适用（门段在草稿独集上求值时供给方
//     不在场，结论将偏离整库全量）→ 显式回退且应答等值；
//   - 同夹具普通草稿仍走快路径（正向对照：回退归因于 refScope 而非夹具形态）。
func TestPreviewRuleFastPathRefScopeBins(t *testing.T) {
	// 单元面：行扫描识别引用（消费方条件行挂 refScope 附件引用供给方 ID）。
	consumer := mustDraftEntryJSON(t, `{"id":"scope-consumer","description":"消费规则","source":"manual","enabled":true,`+
		`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"{任意}"},"attach":[{"kind":"refScope","value":"arch-dir-provider","minCount":1}]}}],"extractions":[],"synthesis":{}}`)
	if !ruleReferencesRuleID(&consumer, "arch-dir-provider") {
		t.Fatal("refScope 行扫描应识别消费规则引用供给方")
	}
	if ruleReferencesRuleID(&consumer, "test-conflict-a") {
		t.Fatal("未引用的规则 ID 不应被行扫描命中")
	}
	// 括号子组内附件照扫（递归行扫描口径）。
	nested := mustDraftEntryJSON(t, `{"id":"scope-nested","description":"子组消费规则","source":"manual","enabled":true,`+
		`"conditions":[{"group":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"{任意}"},"attach":[{"kind":"refScope","value":"arch-dir-provider"}]}}]}],"extractions":[],"synthesis":{}}`)
	if !ruleReferencesRuleID(&nested, "arch-dir-provider") {
		t.Fatal("括号子组内的 refScope 附件应被递归行扫描识别")
	}

	// 端到端：档案含纯目录供给方；含 refScope 附件的草稿回退整库全量且应答
	// 等值；同夹具普通草稿走快路径（正向对照）。
	m, root := newPreviewFastFixture(t, mustDraftEntryJSON(t,
		`{"id":"arch-dir-provider","description":"档案供给方：含线索的目录","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"contains","word":"线"}}}],"extractions":[],"synthesis":{}}`))
	probeDelta, fastResp, fullResp := previewResponseOf(t, m, root, []byte(
		`{"id":"fast-scope-draft","description":"作用域附件草稿：供给方之下","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"{任意}"},"attach":[{"kind":"refScope","value":"arch-dir-provider"}]}}],"extractions":[],"synthesis":{}}`))
	if probeDelta != 0 {
		t.Fatalf("含 refScope 附件的草稿应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, []byte(
		`{"id":"fast-plain-draft","description":"普通目录草稿（正向对照）","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"dir","format":{"mode":"template","tpl":"对齐"}}}],"extractions":[],"synthesis":{}}`))
	if probeDelta != 1 {
		t.Fatalf("同夹具普通草稿应走快路径（探针增量 %d，期望 1——回退归因于 refScope）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)
}

// TestPreviewRuleFastPathGuardFallbacks 快路径等值护栏与基座守卫的回退分箱：
// 档案条件动作/贪婪识别动作/库内小标/谓词模式（基座产物不可按当前面重放的
// 四型）、基座缺席（逐出）、档案指纹失配（识别后档案被改写）——全部回退整库
// 全量且应答等值。
func TestPreviewRuleFastPathGuardFallbacks(t *testing.T) {
	draft := []byte(`{"id":"fast-guard-draft","description":"护栏回退草稿","source":"manual","enabled":true,` +
		`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{任意}"}}}],` +
		`"extractions":[{"dimension":"title","from":"constant","constant":"护栏标题"}],"synthesis":{}}`)

	// 护栏①：档案规则带生效条件（When）动作——两遍执行产物与草稿首遍产物
	// 在全量声明序列内交错不同序，合成对序敏感不可重放
	m, root := newPreviewFastFixture(t, RuleEntry{
		ID: "arch-when", Description: "护栏夹具：条件动作", Source: RuleSourceManual, Enabled: true,
		Pattern: mustRegexPattern(t, `^AB.+\.jpg$`, nil),
		Extractions: []ExtractionAction{{
			Dimension: DimTitle, From: FromConstant, Constant: "条件标题",
			When: &CondExpr{Kind: ExprPredicate, Source: SourceFilename, Dimension: DimTitle},
		}},
	})
	probeDelta, fastResp, fullResp := previewResponseOf(t, m, root, draft)
	if probeDelta != 0 {
		t.Fatalf("档案条件动作应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 护栏②：档案规则带贪婪识别（scan）动作——第三遍产物同上不可重放
	m, root = newPreviewFastFixture(t, RuleEntry{
		ID: "arch-scan", Description: "护栏夹具：贪婪识别动作", Source: RuleSourceManual, Enabled: true,
		Pattern:     mustRegexPattern(t, `^库内作者名\.jpg$`, nil),
		Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromScan, ScanScope: "path"}},
	})
	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, draft)
	if probeDelta != 0 {
		t.Fatalf("档案贪婪识别动作应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 护栏③：档案规则带库内名单小标（library 值校验门）——基座按识别轮名单
	// 铸造，名单换代后基座命中面与全量求值可能偏离
	badgeRows := []CondxRow{{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "{标签}画"},
		Badges: []CondxBadge{{Placeholder: "标签", Kind: CondxBadgeLibrary, Dim: "tag"}},
	}}}
	badgePattern, err := CompileRuleConditions(badgeRows)
	if err != nil {
		t.Fatalf("构造库内小标规则失败: %v", err)
	}
	m, root = newPreviewFastFixture(t, RuleEntry{
		ID: "arch-badge", Description: "护栏夹具：库内小标", Source: RuleSourceManual, Enabled: true,
		Conditions: badgeRows, Pattern: badgePattern,
		Extractions: []ExtractionAction{{Dimension: DimTag, From: FromCapture, CaptureName: "tag", Row: 1}},
	})
	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, draft)
	if probeDelta != 0 {
		t.Fatalf("档案库内小标应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 护栏④：档案谓词模式（PredicatePattern）——直接消费库内谓词索引
	m, root = newPreviewFastFixture(t, RuleEntry{
		ID: "arch-predicate", Description: "护栏夹具：谓词模式", Source: RuleSourceManual, Enabled: true,
		Pattern:     &PredicatePattern{Kind: PredicateAuthor},
		Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromPredicate}},
	})
	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, draft)
	if probeDelta != 0 {
		t.Fatalf("档案谓词模式应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 护栏⑤：档案非定群规则含序列行（带提取动作故非定群形态）——求值写共享
	// 上下文群组字段，全量路径中草稿居序尾看到被改写后的群组上下文，基座段
	// 只存提取段前初值，群组操作数/群组前缀提取类草稿将偏离
	m, root = newPreviewFastFixture(t, mustDraftEntryJSON(t,
		`{"id":"arch-seq-extract","description":"护栏夹具：序列行+提取（非定群）","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"seq","format":{"mode":"template","tpl":"{键}_{序号}"}}}],`+
			`"extractions":[{"dimension":"collection","from":"capture","captureName":"key","row":1}],"synthesis":{}}`))
	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, []byte(
		`{"id":"fast-groupprefix-draft","description":"护栏草稿：群组前缀提取","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{任意}"}}}],`+
			`"extractions":[{"dimension":"collection","from":"groupPrefix"}],"synthesis":{}}`))
	if probeDelta != 0 {
		t.Fatalf("档案非定群序列行规则应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 基座缺席（缓存逐出后重装填）：守卫指针等值失配 → 回退，应答与强制全量等值
	m, root = newPreviewFastFixture(t)
	m.evictSessionCache(normalizeLibraryRoot(root))
	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, draft)
	if probeDelta != 0 {
		t.Fatalf("基座缺席应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)

	// 档案指纹失配（识别完成后档案被保存改写、未再识别）：基座按旧档案铸造 → 回退
	m, root = newPreviewFastFixture(t)
	profile, errs := LoadProfile(m.store)
	if len(errs) > 0 || profile == nil {
		t.Fatalf("载入规则档案失败: %v", errs)
	}
	profile.Rules = append(profile.Rules, mustDraftEntryJSON(t,
		`{"id":"late-archive-rule","description":"识别后改写档案","source":"manual","enabled":true,`+
			`"conditions":[{"condition":{"target":"file","format":{"mode":"template","tpl":"never_{任意}"}}}],`+
			`"extractions":[],"synthesis":{}}`))
	if err := SaveProfile(m.store, profile); err != nil {
		t.Fatalf("改写规则档案失败: %v", err)
	}
	probeDelta, fastResp, fullResp = previewResponseOf(t, m, root, draft)
	if probeDelta != 0 {
		t.Fatalf("档案指纹失配应回退整库全量（探针增量 %d，期望 0）", probeDelta)
	}
	assertPreviewResponsesByteEqual(t, fastResp, fullResp)
}

// 【已删除·决策6 改判】TestPreviewRuleDirLevelAnchor（命中预览通道的层级锚
// 用例，原声明5 第 6 路 AE 阶段5 核验）随 dirLevel 词条退役删除：词条白名单
// 已移除、携带该词条的草稿在保存闸即拒，锚定层命中预览语义失去构造入口；
// 多段目录模板的预览通道由后续阶段用例承接（DirHit 记落地段层——自决6）。

// previewStructureDraftJSON 结构规则草稿（work 类别·按卡引用形态——决策22 落
// 档键形；决策25 后作品规则不带说明文件）：视频作品规则（视频主体/字幕/缩略图
// 三轨，各卡标识={作品}），提取动作=主文件卡 {作品}→作品名。轨行沿用「模板匹
// 配去扩展名基名+fileExt 附加条件」写法。
const previewStructureDraftJSON = `{"id":"preview-struct","description":"预览草稿：视频作品规则","source":"manual","enabled":true,` +
	`"category":"work",` +
	`"structure":{"workType":"video","tracks":[` +
	`{"role":"videoMain","rows":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{作品}"},"attach":[{"kind":"fileExt","value":".mp4"}]}}],"identity":[{"capture":"work"}]},` +
	`{"role":"subtitle","rows":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{作品}"},"attach":[{"kind":"fileExt","value":".srt"}]}}],"identity":[{"capture":"work"}]},` +
	`{"role":"thumbnail","rows":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{作品}"},"attach":[{"kind":"fileExt","value":".jpg"}]}}],"identity":[{"capture":"work"}]}]},` +
	`"extractions":[{"dimension":"title","from":"capture","captureName":"work","card":{"trackRole":"videoMain"}}],"synthesis":{}}`

// previewNoteDraftJSON 说明规则草稿（note 类别——CF 决策26/27 落档键形：主文
// 件模式 target + 说明文件模式 source + 文件间关系 link）：同名 mp4 配同名 txt、
// 描述为内容去向，无提取动作与合成策略（决策25 收窄）。
const previewNoteDraftJSON = `{"id":"preview-note","description":"预览草稿：说明规则","source":"manual","enabled":true,` +
	`"category":"note",` +
	`"structure":{"notes":[{"name":"说明",` +
	`"target":{"rows":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{作品}"},"attach":[{"kind":"fileExt","value":".mp4"}]}}]},` +
	`"source":{"rows":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{作品}"},"attach":[{"kind":"fileExt","value":".txt"}]}}]},` +
	`"link":{"equal":[{"target":[{"capture":"work","occur":1}],"source":[{"capture":"work","occur":1}]}]},` +
	`"content":["description"]}]},` +
	`"extractions":[],"synthesis":{}}`

// TestPreviewRuleStructureDraftFastPathRetiredAndHitCount 决策23 锚：结构规则草稿
// 点「预览命中」不走快路径（探针零增量——快路径只对草稿做逐文件求值、结构草
// 稿恒计 0），走整库全量路径跑结构匹配（草稿并入档案参与求值）；命中数口径沿
// 用规则管理页（structureRuleHitFileSets——作品规则=成件成员文件，CG：未成件
// 注记行不再并入），与保存后重识别的命中数一致（验收13 单测锚定）；成员文件的
// 提取声明走提取求值一步落在结论终选（决策22——甲.mp4 从主文件卡取 {作品}）。
func TestPreviewRuleStructureDraftFastPathRetiredAndHitCount(t *testing.T) {
	root := t.TempDir()
	store := newFakeSessionStore()
	videoSpec := []*sdkdto.ResourceTypeSpec{{
		ResourceType: sdkdto.ResourceTypeVideo,
		Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: contract.StoreTypeSubtitle},
			{StoreType: sdkdto.StoreRoleThumbnail, Min: 0, Max: 1},
		},
	}}
	ctx := &workbenchTestCtx{store: store, resourceTypes: videoSpec}
	m := NewSessionManagerWithStore(ctx, nil, store)
	for _, name := range []string{"甲.mp4", "甲.srt", "甲.jpg", "甲.txt", "乙.srt"} {
		writeTestFile(t, filepath.Join(root, name), "x")
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	draft := []byte(previewStructureDraftJSON)

	other := strings.Replace(previewStructureDraftJSON, "preview-struct", "other-struct", 1)
	other = strings.Replace(other, `[{"dimension":"title","from":"capture","captureName":"work","card":{"trackRole":"videoMain"}}]`, "[]", 1)
	if _, err := m.ApplySaveRule([]byte(other)); err != nil {
		t.Fatal(err)
	}

	// 快路径退役：结构草稿预览探针零增量（不进快路径）。
	before := previewFastPathTaken.Load()
	preview, err := m.PreviewRule(root, draft)
	if err != nil {
		t.Fatalf("结构草稿命中预览失败: %v", err)
	}
	if previewFastPathTaken.Load() != before {
		t.Fatal("结构规则草稿不应走预览快路径（决策23）")
	}
	// 命中数口径=规则管理页（决策25 后作品规则不带说明文件）：主/字幕/封面成
	// 件成员=3（CG：乙.srt 落单不再计入命中）。
	if preview.HitCount != 3 {
		t.Fatalf("结构草稿命中数 = %d，期望 3（只算成件成员）: %+v", preview.HitCount, preview.Samples)
	}
	if preview.HitTotal != 5 {
		t.Fatalf("求值面总数 = %d，期望 5", preview.HitTotal)
	}
	// 说明规则草稿（CF 决策26/27）同走全量路径——配对求值在成件之前，不依赖
	// 已成立作品（旧决策25 的挂靠目标前置已随说明项标识退役）。命中数=配对求
	// 值触及的文件（主文件甲.mp4 + 说明文件甲.txt——两边模式命中并集口径）。
	if _, err := m.ApplySaveRule(draft); err != nil {
		t.Fatalf("结构草稿入档失败: %v", err)
	}
	notePreview, err := m.PreviewRule(root, []byte(previewNoteDraftJSON))
	if err != nil {
		t.Fatalf("说明草稿命中预览失败: %v", err)
	}
	if notePreview.HitCount != 2 {
		t.Fatalf("说明规则草稿命中数 = %d，期望 2（配对触及的主文件+说明文件）: %+v", notePreview.HitCount, notePreview.Samples)
	}
	// 成员文件的提取声明在预览结论终选在场（全量路径跑了结构段+提取求值一步）。
	conclusions, entry, structs, err := m.previewRuleConclusions(root, draft)
	if err != nil {
		t.Fatalf("结构草稿预览求值失败: %v", err)
	}
	if structs == nil {
		t.Fatal("结构草稿预览应返回结构匹配产物")
	}
	wantConflicts := []SnapStructConflict{{
		IdentityKey:   "rel:甲.mp4",
		CandidateKeys: []string{"f:other-struct:甲.mp4", "f:preview-struct:甲.mp4"},
	}}
	if got := snapStructConflictsOf(structs); !reflect.DeepEqual(got, wantConflicts) {
		t.Fatalf("预览按相对路径归组: %+v", got)
	}
	if entry.Category != RuleCategoryWork || entry.Structure == nil {
		t.Fatalf("草稿条目应为结构条目: %+v", entry)
	}
	main := aggConclusionOf(t, conclusions, "甲.mp4")
	titleOK := false
	for _, d := range main.Final {
		if d.Dimension == DimTitle && d.Value == "甲" && d.RuleID == "preview-struct" {
			titleOK = true
		}
	}
	if !titleOK {
		t.Fatalf("甲.mp4 预览终选应含草稿按卡提取的 作品名=甲: %+v", main.Final)
	}
	// 乙.srt 落单不挂（CG：不再记未成件）：行注记不带轨名与作品键、零声明。
	lone := aggConclusionOf(t, conclusions, "乙.srt")
	if lone.StructNote.TrackRole != "" || len(lone.StructNote.WorkKeys) != 0 {
		t.Fatalf("乙.srt 落单不应挂作品（等值才挂）: %+v", lone.StructNote)
	}
	if len(lone.Final) != 0 {
		t.Fatalf("落单文件不应有声明: %+v", lone.Final)
	}

	// 验收13 锚定：草稿入档 + 全量重识别后的命中数与预览一致（规则管理页口径
	// ——structureRuleHitCounts；说明规则草稿同锚——CF 决策26/27）。
	if _, err := m.ApplySaveRule([]byte(previewNoteDraftJSON)); err != nil {
		t.Fatalf("说明草稿入档失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量重识别失败: %v", err)
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if sess.Snapshot == nil {
		t.Fatal("识别后快照不在场")
	}
	if !reflect.DeepEqual(sess.Snapshot.Conflicts, wantConflicts) || len(sess.Snapshot.Unresolved) != 0 {
		t.Fatalf("保存后冲突 %v，路径错误 %v", sess.Snapshot.Conflicts, sess.Snapshot.Unresolved)
	}
	counts := structureRuleHitCounts(sess.Snapshot)
	if counts["preview-struct"] != preview.HitCount {
		t.Fatalf("保存后重识别命中数 = %d，预览命中数 = %d（决策23 应一致）", counts["preview-struct"], preview.HitCount)
	}
	if counts["preview-note"] != notePreview.HitCount {
		t.Fatalf("说明规则保存后重识别命中数 = %d，预览命中数 = %d（决策25 应一致）", counts["preview-note"], notePreview.HitCount)
	}
}
