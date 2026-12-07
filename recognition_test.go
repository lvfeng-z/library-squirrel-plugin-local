// 全量识别引擎的单元测试：七类元素聚合（构造目录树：已识别/未识别有线索/
// 序列成群落单/待裁决各形态齐备）、结构形态表的形态判定与结构群聚合、
// 会话赋值按维度覆盖、谓词索引注入求值与分页拉全、死路径赋值报告、快照
// 往返、目录 mtime 增量、以及前端协议的 startRecognition / getPanorama 分派。
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 库查询桩（谓词索引构造的分页数据源）——

// libraryFixture 分页查询桩的数据集：五轨名字全集。
type libraryFixture struct {
	localAuthors     []string
	siteAuthors      []string
	localTags        []string
	siteTags         []string
	localWorkSets    []string
	failSiteTrack    bool
	failWorkSetTrack bool
}

// errIndexTrackFailure 桩的失败轨错误。
var errIndexTrackFailure = &plainError{"站点作者轨查询失败（测试桩）"}

// plainError 简单错误类型。
type plainError struct{ msg string }

func (e *plainError) Error() string { return e.msg }

// pageOf 按分页参数切片名字全集（页码从 1 起、页大小按请求生效）。
func pageOf(names []string, req *sdkdto.PageRequest) []string {
	page := int(req.GetPage())
	if page < 1 {
		page = 1
	}
	size := int(req.GetPageSize())
	if size < 1 {
		size = libraryIndexPageSize
	}
	start := (page - 1) * size
	if start >= len(names) {
		return nil
	}
	end := start + size
	if end > len(names) {
		end = len(names)
	}
	return names[start:end]
}

func (c *workbenchTestCtx) QueryLocalAuthors(req *sdkdto.QueryLocalAuthorsRequest) (*sdkdto.QueryLocalAuthorsResponse, error) {
	c.indexBuildSeq.Add(1) // 索引构造观测：首轨必经（名单缓存测试的计数额面）
	names := pageOf(c.library.localAuthors, req.Page)
	items := make([]*sdkdto.LocalAuthorDTO, 0, len(names))
	for _, name := range names {
		value := name
		items = append(items, &sdkdto.LocalAuthorDTO{AuthorName: &value})
	}
	return &sdkdto.QueryLocalAuthorsResponse{Items: items}, nil
}

func (c *workbenchTestCtx) QuerySiteAuthors(req *sdkdto.QuerySiteAuthorsRequest) (*sdkdto.QuerySiteAuthorsResponse, error) {
	if c.library.failSiteTrack {
		return nil, errIndexTrackFailure
	}
	names := pageOf(c.library.siteAuthors, req.Page)
	items := make([]*sdkdto.SiteAuthorInfo, 0, len(names))
	for _, name := range names {
		items = append(items, &sdkdto.SiteAuthorInfo{AuthorName: name})
	}
	return &sdkdto.QuerySiteAuthorsResponse{Items: items}, nil
}

func (c *workbenchTestCtx) QueryLocalTags(req *sdkdto.QueryLocalTagsRequest) (*sdkdto.QueryLocalTagsResponse, error) {
	names := pageOf(c.library.localTags, req.Page)
	items := make([]*sdkdto.LocalTagDTO, 0, len(names))
	for _, name := range names {
		value := name
		items = append(items, &sdkdto.LocalTagDTO{LocalTagName: &value})
	}
	return &sdkdto.QueryLocalTagsResponse{Items: items}, nil
}

func (c *workbenchTestCtx) QuerySiteTags(req *sdkdto.QuerySiteTagsRequest) (*sdkdto.QuerySiteTagsResponse, error) {
	names := pageOf(c.library.siteTags, req.Page)
	items := make([]*sdkdto.SiteTagInfo, 0, len(names))
	for _, name := range names {
		items = append(items, &sdkdto.SiteTagInfo{TagName: name})
	}
	return &sdkdto.QuerySiteTagsResponse{Items: items}, nil
}

func (c *workbenchTestCtx) QueryLocalWorkSets(req *sdkdto.QueryLocalWorkSetsRequest) (*sdkdto.QueryLocalWorkSetsResponse, error) {
	if c.library.failWorkSetTrack {
		return nil, errIndexTrackFailure
	}
	names := pageOf(c.library.localWorkSets, req.Page)
	items := make([]*sdkdto.WorkSetNameEntry, 0, len(names))
	for _, name := range names {
		// 行 id 跨页单调递增（同桩多次拉取也稳定唯一），供 WorkSetIDs 断言；
		// atomic 发号（见 workbenchTestCtx.workSetIDSeq 注释）
		items = append(items, &sdkdto.WorkSetNameEntry{Id: c.workSetIDSeq.Add(1), Name: name})
	}
	return &sdkdto.QueryLocalWorkSetsResponse{Items: items}, nil
}

// —— 测试用规则构造 ——

// recognitionTestRules 构造识别测试的档案规则：兄弟群组定群（非下划线前缀 +
// 序号）、双 filename 命中的同层冲突（title 两值）、谓词作者规则（吃库内索引）、
// 目录层含义规则（「线索」层=标签）。
func recognitionTestRules(t *testing.T) []RuleEntry {
	t.Helper()
	siblingPattern, err := NewSiblingPattern(`^([^_]+)_`, `(\d+)`, 2, OutcomeCollection)
	if err != nil {
		t.Fatalf("构造兄弟群组规则失败: %v", err)
	}
	conflictA := mustRegexPattern(t, `^(?P<c1>A).+\.jpg$`, []string{"c1"})
	conflictB := mustRegexPattern(t, `^.+(?P<c2>B)\.jpg$`, []string{"c2"})
	dirAncestor := mustRegexPattern(t, `^线索$`, nil)
	dirPattern, err := NewLocationPattern(0, 0, dirAncestor)
	if err != nil {
		t.Fatalf("构造目录层位置模式失败: %v", err)
	}
	// 内置退休后的档案等价条目：【作者】标题命名惯例（样例树「已识别」目录
	// 的识别由此承载——v4 文件行模板）。
	bracketRows := []CondxRow{{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "【{作者}】{标题}"},
	}}}
	bracketPattern, err := CompileRuleConditions(bracketRows)
	if err != nil {
		t.Fatalf("构造括号命名惯例模板规则失败: %v", err)
	}
	return []RuleEntry{
		{
			ID: "test-sibling-set", Description: "测试：下划线前缀+序号成群", Source: RuleSourceManual, Enabled: true,
			Pattern: siblingPattern,
		},
		{
			ID: "test-bracket-author-title", Description: "测试：【作者】标题命名惯例", Source: RuleSourceManual, Enabled: true,
			Conditions: bracketRows, Pattern: bracketPattern,
			Extractions: []ExtractionAction{
				{Dimension: DimAuthor, From: FromCapture, CaptureName: condxVocab["作者"], Row: 1},
				{Dimension: DimTitle, From: FromCapture, CaptureName: condxVocab["标题"], Row: 1},
			},
		},
		{
			ID: "test-conflict-a", Description: "测试：标题冲突 A", Source: RuleSourceManual, Enabled: true,
			Pattern:     conflictA,
			Extractions: []ExtractionAction{{Dimension: DimTitle, From: FromCapture, CaptureName: "c1"}},
		},
		{
			ID: "test-conflict-b", Description: "测试：标题冲突 B", Source: RuleSourceManual, Enabled: true,
			Pattern:     conflictB,
			Extractions: []ExtractionAction{{Dimension: DimTitle, From: FromCapture, CaptureName: "c2"}},
		},
		{
			ID: "test-predicate-author", Description: "测试：文件名命中库内作者", Source: RuleSourceManual, Enabled: true,
			Pattern:     &PredicatePattern{Kind: PredicateAuthor},
			Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromPredicate}},
		},
		{
			ID: "test-dir-clue-tag", Description: "测试：线索层目录=标签", Source: RuleSourceManual, Enabled: true,
			Pattern:     dirPattern,
			Extractions: []ExtractionAction{{Dimension: DimTag, From: FromAncestorDir}},
		},
	}
}

// newRecognitionFixture 构造识别干跑测试环境：内存存储 + 桩上下文 + 测试档案
// （含禁用规则一条，供元素6 启用态呈现）+ 指定库根会话与赋值。
func newRecognitionFixture(t *testing.T, root string, assigns map[string]SessionAssignment) (*SessionManager, *workbenchTestCtx) {
	t.Helper()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	ctx.library = libraryFixture{
		localAuthors: []string{"库内作者名"},
		siteAuthors:  []string{"站点作者甲"},
		localTags:    []string{"风景"},
		// 集名互证：与序列群分组键同名（群组键「库内作者名」同时是库内既有集名）
		localWorkSets: []string{"库内作者名"},
	}
	m := NewSessionManagerWithStore(ctx, nil, store)

	rules := recognitionTestRules(t)
	rules = append(rules, RuleEntry{
		ID: "test-disabled", Description: "测试：禁用规则不参与求值", Source: RuleSourceManual, Enabled: false,
		Pattern: mustRegexPattern(t, `^never_.+\.jpg$`, nil),
	})
	profile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: rules}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("写入测试规则档案失败: %v", err)
	}

	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	if len(assigns) > 0 {
		sess, err := m.loadSession(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		sess.Assignments = assigns
		if err := m.saveSession(sess); err != nil {
			t.Fatalf("注入会话赋值失败: %v", err)
		}
	}
	return m, ctx
}

// mustRegexPattern 测试内构造正则模式（失败即中止）。
func mustRegexPattern(t *testing.T, expr string, captures []string) *RegexPattern {
	t.Helper()
	pattern, err := NewRegexPattern(string(TargetFileName), expr, captures)
	if err != nil {
		t.Fatalf("构造正则模式 %q 失败: %v", expr, err)
	}
	return pattern
}

// writeTestFile 构造测试文件（父目录自动创建）。
func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入文件失败: %v", err)
	}
}

// recognitionSampleTree 构造样例目录树（七类元素各形态齐备；群组前缀
// 「库内作者名」命中库内索引，验证群组前缀侧的谓词线索）：
//
//	<root>/已识别/【作者A】标题1.jpg      内置规则命中 → identified
//	<root>/线索/任意名.jpg                目录层含义规则（线索层=标签）→ identified
//	<root>/12345678_p0.jpg               pixiv 形态 → clueful(pixiv-id)
//	<root>/库内作者名.jpg                 谓词规则注入索引后命中 → identified(predicate 源)
//	<root>/序列/库内作者名_001..003.jpg   兄弟群组成群：前缀命中库内作者（谓词线索）
//	                                     + 集名候选（群组前缀线索），零填充序号
//	<root>/序列/lone_007.jpg             序号形态但组大小 1 → 落单（plain）
//	<root>/冲突/AB.jpg                   双规则同层 title 冲突 → 待裁决（元素5）
//	<root>/顶层说明.txt                  无任何特征 → plain
func recognitionSampleTree(t *testing.T, root string) {
	t.Helper()
	writeTestFile(t, root+"/已识别/【作者A】标题1.jpg", "a")
	writeTestFile(t, root+"/线索/任意名.jpg", "b")
	writeTestFile(t, root+"/12345678_p0.jpg", "c")
	writeTestFile(t, root+"/库内作者名.jpg", "d")
	writeTestFile(t, root+"/序列/库内作者名_001.jpg", "e")
	writeTestFile(t, root+"/序列/库内作者名_002.jpg", "f")
	writeTestFile(t, root+"/序列/库内作者名_003.jpg", "g")
	writeTestFile(t, root+"/序列/lone_007.jpg", "h")
	writeTestFile(t, root+"/冲突/AB.jpg", "i")
	writeTestFile(t, root+"/顶层说明.txt", "j")
}

// recognitionSampleRelPaths 样例树的全量相对路径清单（总数断言用）。
var recognitionSampleRelPaths = []string{
	"已识别/【作者A】标题1.jpg",
	"线索/任意名.jpg",
	"12345678_p0.jpg",
	"库内作者名.jpg",
	"序列/库内作者名_001.jpg",
	"序列/库内作者名_002.jpg",
	"序列/库内作者名_003.jpg",
	"序列/lone_007.jpg",
	"冲突/AB.jpg",
	"顶层说明.txt",
}

// TestRunFullRecognitionSevenElements 全量识别干跑的七类元素聚合断言。
func TestRunFullRecognitionSevenElements(t *testing.T) {
	root := t.TempDir()
	// 死路径赋值：引用不存在的相对路径
	m, _ := newRecognitionFixture(t, root, map[string]SessionAssignment{
		"不存在的目录/旧文件.jpg": {Author: "旧作者", UpdatedAtMs: 1},
	})
	recognitionSampleTree(t, root)

	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}

	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if sess.State != WorkbenchSessionRecognized {
		t.Fatalf("识别完成后会话状态 = %s，期望 recognized", sess.State)
	}
	snap := sess.Snapshot
	if snap == nil {
		t.Fatal("识别完成后快照不在场")
	}

	fileByRel := make(map[string]SnapFile, len(snap.Files))
	for _, f := range snap.Files {
		fileByRel[f.RelPath] = f
	}
	assertHasDecl := func(f SnapFile, dim, value string) {
		t.Helper()
		for _, decl := range f.Final {
			if decl.Dimension == dim && decl.Value == value {
				return
			}
		}
		t.Fatalf("文件 %s 缺少 %s=%s 声明（终选: %+v）", f.RelPath, dim, value, f.Final)
	}
	assertHasClue := func(f SnapFile, kind string) {
		t.Helper()
		for _, clue := range f.Clues {
			if clue.Kind == kind {
				return
			}
		}
		t.Fatalf("文件 %s 缺少 %s 线索（线索: %+v）", f.RelPath, kind, f.Clues)
	}

	// —— 元素2：已识别资源（终选声明 + 分组归属）——
	identified := fileByRel["已识别/【作者A】标题1.jpg"]
	if identified.State != snapStateIdentified {
		t.Fatalf("内置规则命中文件状态 = %s，期望 identified（终选声明: %+v）", identified.State, identified.Final)
	}
	assertHasDecl(identified, "author", "作者A")
	assertHasDecl(identified, "title", "标题1")

	// 谓词索引注入求值：库内作者名命中谓词规则 → author 声明（predicate 源）
	predHit := fileByRel["库内作者名.jpg"]
	if predHit.State != snapStateIdentified {
		t.Fatalf("谓词规则命中文件状态 = %s，期望 identified（终选: %+v）", predHit.State, predHit.Final)
	}
	assertHasDecl(predHit, "author", "库内作者名")
	foundPredicate := false
	for _, decl := range predHit.Final {
		if decl.Source == string(SourcePredicate) {
			foundPredicate = true
		}
	}
	if !foundPredicate {
		t.Fatalf("谓词声明未产出（终选: %+v）", predHit.Final)
	}

	// —— 元素3：有价值未识别（线索类别齐备）——
	pixiv := fileByRel["12345678_p0.jpg"]
	if pixiv.State != snapStateClueful {
		t.Fatalf("pixiv 形态文件状态 = %s，期望 clueful（线索: %+v）", pixiv.State, pixiv.Clues)
	}
	assertHasClue(pixiv, cluePixivID)

	// —— 目录层含义规则验证（元素1 的正向覆盖）：线索层文件带 tag 声明 ——
	dirCovered := fileByRel["线索/任意名.jpg"]
	if dirCovered.State != snapStateIdentified {
		t.Fatalf("目录含义覆盖文件状态 = %s，期望 identified（终选: %+v）", dirCovered.State, dirCovered.Final)
	}
	assertHasDecl(dirCovered, "tag", "线索")

	// —— 元素4：序列群（公共前缀/组大小/零填充序号原文/成群落单）——
	if len(snap.Groups) != 1 {
		t.Fatalf("序列群数量 = %d，期望 1（groups: %+v）", len(snap.Groups), snap.Groups)
	}
	group := snap.Groups[0]
	if group.DirRelKey != "序列" || group.Key != "库内作者名" || group.Size != 3 {
		t.Fatalf("序列群形态不符: %+v", group)
	}
	if group.RuleID != "test-sibling-set" {
		t.Fatalf("定群规则 = %s，期望 test-sibling-set", group.RuleID)
	}
	if len(group.Members) != 3 {
		t.Fatalf("群组成员数 = %d，期望 3", len(group.Members))
	}
	for i, member := range group.Members {
		if wantSeq := i + 1; member.Seq != wantSeq {
			t.Fatalf("成员 %s 集内序 = %d，期望 %d", member.RelPath, member.Seq, wantSeq)
		}
		if wantText := []string{"001", "002", "003"}[i]; member.SeqText != wantText {
			t.Fatalf("成员 %s 序号原文 = %q，期望 %q（零填充形态）", member.RelPath, member.SeqText, wantText)
		}
	}
	// 群组成员无元数据声明 → 群组前缀谓词命中 + 集名候选双线索；分组键命中库内
	// 既有集名（互证索引）→ 集名互证线索（挂点验证：attachSetNameCrossCheck 在
	// aggregatePanorama 内生效）
	setMember := fileByRel["序列/库内作者名_001.jpg"]
	if setMember.State != snapStateClueful {
		t.Fatalf("群组成员状态 = %s，期望 clueful（线索: %+v）", setMember.State, setMember.Clues)
	}
	assertHasClue(setMember, cluePredicateAuthor)
	assertHasClue(setMember, clueGroupPrefix)
	assertHasClue(setMember, clueSetMatch)
	if setMember.GroupKey != "库内作者名" || setMember.GroupSeq != 1 {
		t.Fatalf("群组成员分组归属不符: key=%s seq=%d", setMember.GroupKey, setMember.GroupSeq)
	}
	// 落单：同序号形态但组大小 1，不成群
	lone := fileByRel["序列/lone_007.jpg"]
	if lone.GroupKey != "" {
		t.Fatalf("落单文件带群组键 %q", lone.GroupKey)
	}
	if lone.State != snapStatePlain {
		t.Fatalf("落单无特征文件状态 = %s，期望 plain", lone.State)
	}

	// —— 元素5：待裁决项（冲突维度与候选对照）——
	conflict := fileByRel["冲突/AB.jpg"]
	if len(conflict.PendingDims) != 1 || conflict.PendingDims[0] != "title" {
		t.Fatalf("冲突文件待裁决维度 = %+v，期望 [title]", conflict.PendingDims)
	}
	if len(snap.Pending) != 1 {
		t.Fatalf("待裁决明细数 = %d，期望 1（%+v）", len(snap.Pending), snap.Pending)
	}
	pending := snap.Pending[0]
	if pending.RelPath != "冲突/AB.jpg" || pending.Dimension != "title" {
		t.Fatalf("待裁决明细形态不符: %+v", pending)
	}
	if len(pending.Candidates) != 2 {
		t.Fatalf("待裁决候选数 = %d，期望 2（双方规则声明对照）", len(pending.Candidates))
	}

	// —— 元素1：目录结构与层含义（规则覆盖与未覆盖）——
	dirByRel := make(map[string]SnapDir, len(snap.Dirs))
	for _, d := range snap.Dirs {
		dirByRel[d.RelKey] = d
	}
	rootDir, ok := dirByRel[""]
	if !ok || rootDir.Depth != 0 {
		t.Fatalf("目录树缺根节点: %+v", snap.Dirs)
	}
	clueDir, ok := dirByRel["线索"]
	if !ok {
		t.Fatal("目录树缺「线索」层")
	}
	if len(clueDir.Meanings) != 1 || clueDir.Meanings[0].Type != string(PathTypeLocalTag) || clueDir.Meanings[0].Name != "线索" {
		t.Fatalf("「线索」层含义不符: %+v（期望 localTag:线索）", clueDir.Meanings)
	}
	if clueDir.MeaningRuleID != "test-dir-clue-tag" {
		t.Fatalf("「线索」层覆盖规则 = %s", clueDir.MeaningRuleID)
	}
	uncovered, ok := dirByRel["序列"]
	if !ok || len(uncovered.Meanings) != 0 {
		t.Fatalf("「序列」层应为未覆盖（无含义），实际: %+v", uncovered.Meanings)
	}

	// —— 元素6：规则档案态（来源/启用态/命中数）——
	statByID := make(map[string]SnapRuleStat, len(snap.RuleStats))
	for _, stat := range snap.RuleStats {
		statByID[stat.ID] = stat
	}
	if stat := statByID["test-conflict-a"]; !stat.Enabled || stat.HitCount != 1 {
		t.Fatalf("冲突规则 A 统计不符: %+v", stat)
	}
	if stat := statByID["test-disabled"]; stat.Enabled || stat.HitCount != 0 {
		t.Fatalf("禁用规则统计不符: %+v", stat)
	}
	if stat := statByID["test-bracket-author-title"]; !stat.Enabled || stat.HitCount != 1 {
		t.Fatalf("括号命名惯例规则统计不符: %+v", stat)
	}

	// —— 元素7：会话决策态骨架（死路径赋值报告；赋值/忽略/选择集计数活数据面
	// 由 getPanorama 协议测试覆盖）——
	if len(snap.StaleAssignments) != 1 || snap.StaleAssignments[0] != "不存在的目录/旧文件.jpg" {
		t.Fatalf("死路径赋值报告不符: %+v", snap.StaleAssignments)
	}

	// —— 汇总统计一致性 ——
	if snap.Stats.TotalFiles != len(recognitionSampleRelPaths) {
		t.Fatalf("总文件数 = %d，期望 %d", snap.Stats.TotalFiles, len(recognitionSampleRelPaths))
	}
	if snap.Stats.Identified != 3 {
		t.Fatalf("已识别计数 = %d，期望 3（内置 + 目录含义 + 谓词）", snap.Stats.Identified)
	}
	if snap.Stats.Clueful != 4 {
		t.Fatalf("有线索计数 = %d，期望 4（pixiv + 三名群组成员）", snap.Stats.Clueful)
	}
	if snap.Stats.Plain != 3 {
		t.Fatalf("无线索计数 = %d，期望 3（落单 + 顶层 txt + 冲突文件）", snap.Stats.Plain)
	}
	if snap.Stats.PendingFiles != 1 || snap.Stats.GroupCount != 1 || snap.Stats.StaleAssignments != 1 {
		t.Fatalf("待裁决/群组/死路径计数不符: %+v", snap.Stats)
	}
}

// TestRunFullRecognitionAssignmentOverride 会话赋值参与求值：显式维度覆盖档案
// 结论、未指定维度保留。
func TestRunFullRecognitionAssignmentOverride(t *testing.T) {
	root := t.TempDir()
	// 对内置规则命中的文件赋值：覆盖 author 维度（识别错的修正），title 未指定保留
	m, _ := newRecognitionFixture(t, root, map[string]SessionAssignment{
		"已识别/【作者A】标题1.jpg": {Author: "修正作者", UpdatedAtMs: 9},
	})
	writeTestFile(t, root+"/已识别/【作者A】标题1.jpg", "a")

	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, _ := m.SessionOf(root)
	var target SnapFile
	for _, f := range sess.Snapshot.Files {
		if f.RelPath == "已识别/【作者A】标题1.jpg" {
			target = f
		}
	}
	if !target.Assigned {
		t.Fatal("赋值文件缺 assigned 标记")
	}
	var authorValues, titleValues []string
	for _, decl := range target.Final {
		switch decl.Dimension {
		case "author":
			authorValues = append(authorValues, decl.Value)
		case "title":
			titleValues = append(titleValues, decl.Value)
		}
	}
	if len(authorValues) != 1 || authorValues[0] != "修正作者" {
		t.Fatalf("赋值后作者声明 = %v，期望仅 [修正作者]（档案同维度被覆盖）", authorValues)
	}
	if len(titleValues) != 1 || titleValues[0] != "标题1" {
		t.Fatalf("未指定维度应保留档案结论，title = %v，期望 [标题1]", titleValues)
	}
}

// TestRunFullRecognitionIncremental 目录 mtime 增量：档案指纹一致时未变目录跳过
// 求值并复用旧结论；目录内容变化后重算该目录。
func TestRunFullRecognitionIncremental(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	recognitionSampleTree(t, root)

	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮识别失败: %v", err)
	}
	first, _ := m.SessionOf(root)
	if first.Snapshot.Stats.SkippedDirs != 0 {
		t.Fatalf("首轮识别不应有跳过目录，实际 %d", first.Snapshot.Stats.SkippedDirs)
	}

	// 二轮：磁盘未变、档案未变 → 全部目录按游标跳过，结论复用
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("增量识别失败: %v", err)
	}
	second, _ := m.SessionOf(root)
	if second.Snapshot.Stats.SkippedDirs == 0 {
		t.Fatal("增量识别应跳过未变目录，实际跳过 0 个")
	}
	// 结论性统计不漂移（SkippedDirs 是本轮增量事实，不参与对比）
	first.Snapshot.Stats.SkippedDirs, second.Snapshot.Stats.SkippedDirs = 0, 0
	if !reflect.DeepEqual(first.Snapshot.Stats, second.Snapshot.Stats) {
		t.Fatalf("增量轮统计漂移: 首轮 %+v，增量轮 %+v", first.Snapshot.Stats, second.Snapshot.Stats)
	}
	if second.Snapshot.GeneratedAtMs == first.Snapshot.GeneratedAtMs {
		t.Fatal("增量轮应产出新快照")
	}

	// 磁盘变化：新目录写入 → 总数演进、新增文件有结论
	time.Sleep(2 * time.Millisecond)
	writeTestFile(t, root+"/新目录/新增.txt", "new")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("变化后识别失败: %v", err)
	}
	third, _ := m.SessionOf(root)
	if third.Snapshot.Stats.TotalFiles != len(recognitionSampleRelPaths)+1 {
		t.Fatalf("变化后总文件数 = %d", third.Snapshot.Stats.TotalFiles)
	}
	var newFile *SnapFile
	for i := range third.Snapshot.Files {
		if third.Snapshot.Files[i].RelPath == "新目录/新增.txt" {
			newFile = &third.Snapshot.Files[i]
		}
	}
	if newFile == nil || newFile.State != snapStatePlain {
		t.Fatalf("新增文件结论缺失或状态不符: %+v", newFile)
	}
}

// stampEvaluatorBuild 模拟打标构建：在临时目录落一份带 buildId 的插件清单并
// 把测试桩的插件根指向它（求值器构建标识的读取面走真实清单解析路径）。
func stampEvaluatorBuild(t *testing.T, ctx *workbenchTestCtx, buildID string) {
	t.Helper()
	dir := t.TempDir()
	manifest := `{"buildId": "` + buildID + `"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("写入测试插件清单失败: %v", err)
	}
	ctx.pluginRootDir = dir
}

// TestRunFullRecognitionEvaluatorGate 求值器构建标识的增量闸门三态：相等→增量；
// 当前为空串（未打标构建）→放行；旧快照空串而当前有值（存量库升级到打标
// 构建）或两值不同（求值器换版）→强制全量。快照铸造同步铸入当前标识。
func TestRunFullRecognitionEvaluatorGate(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	recognitionSampleTree(t, root)

	// 打标首轮：全量，快照铸入标识
	stampEvaluatorBuild(t, ctx, "build-a")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("打标首轮识别失败: %v", err)
	}
	first, _ := m.SessionOf(root)
	if first.Snapshot.EvaluatorBuildID != "build-a" {
		t.Fatalf("快照应铸入求值器构建标识 build-a，实际 %q", first.Snapshot.EvaluatorBuildID)
	}

	// 同一求值器且磁盘未变：增量（未变目录按游标跳过）
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("同求值器二轮识别失败: %v", err)
	}
	same, _ := m.SessionOf(root)
	if same.Snapshot.Stats.SkippedDirs == 0 {
		t.Fatal("求值器标识相等且磁盘未变时应按游标跳过（增量）")
	}

	// 求值器换版：标识不同 → 全量，快照铸入新标识
	stampEvaluatorBuild(t, ctx, "build-b")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("换版识别失败: %v", err)
	}
	swapped, _ := m.SessionOf(root)
	if swapped.Snapshot.Stats.SkippedDirs != 0 {
		t.Fatalf("求值器换版应强制全量，实际跳过 %d 个目录", swapped.Snapshot.Stats.SkippedDirs)
	}
	if swapped.Snapshot.EvaluatorBuildID != "build-b" {
		t.Fatalf("换版后快照应铸入 build-b，实际 %q", swapped.Snapshot.EvaluatorBuildID)
	}

	// 当前未打标（开发直跑形态）：不参与比对 → 放行（增量），快照铸出空串
	ctx.pluginRootDir = ""
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("未打标识别失败: %v", err)
	}
	untagged, _ := m.SessionOf(root)
	if untagged.Snapshot.Stats.SkippedDirs == 0 {
		t.Fatal("当前构建未打标时应放行既有游标（增量）")
	}
	if untagged.Snapshot.EvaluatorBuildID != "" {
		t.Fatalf("未打标构建铸出的快照标识应为空串，实际 %q", untagged.Snapshot.EvaluatorBuildID)
	}

	// 存量库升级：旧快照空串而当前有值 → 强制全量
	stampEvaluatorBuild(t, ctx, "build-c")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("升级后识别失败: %v", err)
	}
	upgraded, _ := m.SessionOf(root)
	if upgraded.Snapshot.Stats.SkippedDirs != 0 {
		t.Fatalf("旧快照空串而当前有值应强制全量，实际跳过 %d 个目录", upgraded.Snapshot.Stats.SkippedDirs)
	}
}

// TestRunFullRecognitionIncrementalGroupRestore 全员已识别结构群的增量轮复原：
// 结构群成员全部已识别时，文件行不落群组键（已识别成员的群组信息只在群卡），
// 增量轮按目录整组复原群卡，群聚合计数与全量轮一致。
func TestRunFullRecognitionIncrementalGroupRestore(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	// 三文件仅尾号数字互异：结构对齐成群；括号命名惯例规则全部识别 → 全员
	// 已识别的结构群（群卡在场而成员文件行无群组键）
	writeTestFile(t, root+"/成群已识别/【作者A】标题1.jpg", "a")
	writeTestFile(t, root+"/成群已识别/【作者A】标题2.jpg", "b")
	writeTestFile(t, root+"/成群已识别/【作者A】标题3.jpg", "c")

	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮识别失败: %v", err)
	}
	first, _ := m.SessionOf(root)
	groupOfDir := func(snap *RecognitionSnapshot) *SnapGroup {
		for i := range snap.Groups {
			if snap.Groups[i].DirRelKey == "成群已识别" {
				return &snap.Groups[i]
			}
		}
		return nil
	}
	g := groupOfDir(first.Snapshot)
	if g == nil || g.RuleID != "" || len(g.Members) != 3 {
		t.Fatalf("首轮应产出全员已识别的结构群: %+v", g)
	}
	for _, f := range first.Snapshot.Files {
		if f.DirRelKey == "成群已识别" && (len(f.Final) == 0 || f.GroupKey != "") {
			t.Fatalf("首轮成员应已识别且文件行不落群组键: %+v", f)
		}
	}

	// 二轮：磁盘未变 → 全部目录按游标跳过；群卡应整组复原
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("增量识别失败: %v", err)
	}
	second, _ := m.SessionOf(root)
	if second.Snapshot.Stats.SkippedDirs == 0 {
		t.Fatal("增量识别应跳过未变目录，实际跳过 0 个")
	}
	if g2 := groupOfDir(second.Snapshot); g2 == nil || len(g2.Members) != 3 {
		t.Fatalf("增量轮丢失全员已识别结构群: %+v", g2)
	}
	first.Snapshot.Stats.SkippedDirs, second.Snapshot.Stats.SkippedDirs = 0, 0
	if !reflect.DeepEqual(first.Snapshot.Stats, second.Snapshot.Stats) {
		t.Fatalf("增量轮统计漂移: 首轮 %+v，增量轮 %+v", first.Snapshot.Stats, second.Snapshot.Stats)
	}
}

// TestScannerEnumerateMtimeIncrement 轻量枚举的目录级增量语义。
func TestScannerEnumerateMtimeIncrement(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root+"/a/one.txt", "1")
	writeTestFile(t, root+"/b/sub/two.txt", "2")

	scanner := NewScanner(root)
	first, err := scanner.Enumerate(nil)
	if err != nil {
		t.Fatalf("首轮枚举失败: %v", err)
	}
	if len(first.Files) != 2 || len(first.AllFiles) != 2 {
		t.Fatalf("首轮应全量求值: files=%d all=%d", len(first.Files), len(first.AllFiles))
	}

	second, err := scanner.Enumerate(first.DirMtimes)
	if err != nil {
		t.Fatalf("增量枚举失败: %v", err)
	}
	if len(second.Files) != 0 {
		t.Fatalf("未变目录不应重求值，实际 %d 个文件", len(second.Files))
	}
	if len(second.AllFiles) != 2 {
		t.Fatalf("全量清单应保持: %d", len(second.AllFiles))
	}
	// 子目录内部变化只改子目录 mtime：父目录仍跳过、变化子目录的全部直接文件重求值
	time.Sleep(2 * time.Millisecond)
	writeTestFile(t, root+"/b/sub/three.txt", "3")
	third, err := scanner.Enumerate(second.DirMtimes)
	if err != nil {
		t.Fatalf("变化后枚举失败: %v", err)
	}
	if len(third.Files) != 2 || third.Files[0].RelPath != "b/sub/three.txt" || third.Files[1].RelPath != "b/sub/two.txt" {
		t.Fatalf("变化子目录应整目录重求值（two+three）: %+v", third.Files)
	}
	if !containsStr(third.SkippedDirKeys, "") || !containsStr(third.SkippedDirKeys, "a") {
		t.Fatalf("未变目录应保持跳过: %+v", third.SkippedDirKeys)
	}
}

// containsStr 切片包含判定。
func containsStr(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

// TestRecognitionSnapshotRoundTrip 快照序列化往返等价（会话 KV 裁剪形态的存取）。
func TestRecognitionSnapshotRoundTrip(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	recognitionSampleTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, _ := m.SessionOf(root)

	// 会话工件整体往返（快照嵌在会话 KV 内）
	data, err := json.Marshal(sess)
	if err != nil {
		t.Fatalf("会话序列化失败: %v", err)
	}
	var restored WorkbenchSession
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("会话反序列化失败: %v", err)
	}
	if !reflect.DeepEqual(sess.Snapshot, restored.Snapshot) {
		t.Fatal("快照往返不等价")
	}

	// 经存储层重读（loadSession 路径）
	loaded, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("重读会话失败: %v", err)
	}
	if !reflect.DeepEqual(sess.Snapshot, loaded.Snapshot) {
		t.Fatal("快照经 KV 往返不等价")
	}
}

// TestBuildLibraryIndexPagingAndFallback 谓词索引构造：分页拉全（条数跨页）与
// 失败轨降级、查询源不可用降 nil。
func TestBuildLibraryIndexPagingAndFallback(t *testing.T) {
	// 跨页：本地作者 405 名（页大小 200 → 3 页）
	localAuthors := make([]string, 405)
	for i := range localAuthors {
		localAuthors[i] = "作者" + string(rune('A'+i%26)) + string(rune('0'+i%10)) + string(rune('a'+i%26)) + string(rune('0'+(i/10)%10))
	}
	// 跨页：库内作品集 205 名（第五轨，页大小 200 → 2 页）
	localWorkSets := make([]string, 205)
	for i := range localWorkSets {
		localWorkSets[i] = "作品集" + string(rune('A'+i%26)) + string(rune('0'+i%10)) + string(rune('a'+i%26)) + string(rune('0'+(i/10)%10))
	}
	ctx := &workbenchTestCtx{store: newFakeSessionStore()}
	ctx.library = libraryFixture{
		localAuthors:  localAuthors,
		localTags:     []string{"风景"},
		siteAuthors:   []string{"站点作者甲"},
		localWorkSets: localWorkSets,
		failSiteTrack: false,
	}
	lib := BuildLibraryIndex(ctx, nil)
	if lib == nil {
		t.Fatal("索引不应为 nil")
	}
	if len(lib.AuthorNames) != len(localAuthors)+1 {
		t.Fatalf("跨页拉全后作者名 = %d，期望 %d", len(lib.AuthorNames), len(localAuthors)+1)
	}
	if _, ok := lib.TagNames["风景"]; !ok {
		t.Fatal("本地标签未入索引")
	}
	if len(lib.WorkSetNames) != len(localWorkSets) {
		t.Fatalf("跨页拉全后作品集名 = %d，期望 %d", len(lib.WorkSetNames), len(localWorkSets))
	}
	if _, ok := lib.WorkSetNames[localWorkSets[0]]; !ok {
		t.Fatal("库内作品集名未入索引")
	}
	// 集 id 索引与集名全集同轨同源：拉全后逐名有行 id（桩按页序发号，首名=1、
	// 跨页末名=205——跨页条目的 id 不因翻页重置）
	if len(lib.WorkSetIDs) != len(localWorkSets) {
		t.Fatalf("跨页拉全后集名→行 id = %d，期望 %d", len(lib.WorkSetIDs), len(localWorkSets))
	}
	if id := lib.WorkSetIDs[localWorkSets[0]]; id != 1 {
		t.Fatalf("首个集名的行 id = %d，期望 1", id)
	}
	if id := lib.WorkSetIDs[localWorkSets[len(localWorkSets)-1]]; id != int64(len(localWorkSets)) {
		t.Fatalf("跨页末名的行 id = %d，期望 %d", id, len(localWorkSets))
	}

	// 失败轨（站点作者 / 库内作品集）按空集降级：不污染其余轨道、不返回 nil
	failCtx := &workbenchTestCtx{store: newFakeSessionStore()}
	failCtx.library = libraryFixture{
		localAuthors:     []string{"仅本地"},
		localWorkSets:    []string{"不该出现的集名"},
		failSiteTrack:    true,
		failWorkSetTrack: true,
	}
	failLib := BuildLibraryIndex(failCtx, nil)
	if failLib == nil || len(failLib.AuthorNames) != 1 {
		t.Fatalf("失败轨降级形态不符: %+v", failLib.AuthorNames)
	}
	if len(failLib.WorkSetNames) != 0 {
		t.Fatalf("作品集失败轨应按空集降级，实际: %+v", failLib.WorkSetNames)
	}
	if len(failLib.WorkSetIDs) != 0 {
		t.Fatalf("作品集失败轨的集 id 索引应按空集降级，实际: %+v", failLib.WorkSetIDs)
	}

	// 查询源不可用 → nil 索引（谓词恒不命中）
	if got := BuildLibraryIndex(nil, nil); got != nil {
		t.Fatal("查询源不可用应返回 nil 索引")
	}
}

// TestHandleFrontendRequestRecognitionActions 前端协议：getPanorama 未识别错误
// 应答、识别后三分节（overview/files/domain）分节裁剪与决策态附带、startRecognition
// 启动应答与无会话错误。
func TestHandleFrontendRequestRecognitionActions(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	recognitionSampleTree(t, root)

	// getPanorama：未识别时错误应答
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 101, Action: workbenchActionGetPanorama, Root: root}))
	if resp := ctx.lastResponse(t); resp.OK || resp.Seq != 101 {
		t.Fatalf("未识别会话的 getPanorama 应错误应答: %+v", resp)
	}

	// 同步跑完识别（协议层 startRecognition 为异步包装，此处直调主体保证确定性）
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}

	// 缺省请求=overview 概览分节：目录树/群/规则统计在场，文件明细与选择域
	// 不出现在本载荷；随答会话决策态；单页整答回执
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 102, Action: workbenchActionGetPanorama, Root: root}))
	resp := ctx.lastResponse(t)
	if !resp.OK || resp.Seq != 102 || resp.Panorama == nil {
		t.Fatalf("getPanorama 失败: %+v", resp)
	}
	if resp.Panorama.DirMtimes != nil {
		t.Fatal("前端投影不应携带增量游标表")
	}
	if len(resp.Panorama.Dirs) == 0 || len(resp.Panorama.Groups) != 1 || len(resp.Panorama.RuleStats) == 0 {
		t.Fatalf("概览分节缺节: dirs=%d groups=%d rules=%d",
			len(resp.Panorama.Dirs), len(resp.Panorama.Groups), len(resp.Panorama.RuleStats))
	}
	if len(resp.Panorama.Files) != 0 || resp.Domain != nil {
		t.Fatal("概览分节不应携带文件明细与选择域")
	}
	if resp.Decisions == nil {
		t.Fatal("概览分节应附带会话决策态（元素7 骨架）")
	}
	if resp.Page == nil || resp.Page.Section != panoramaSectionOverview || !resp.Page.Done ||
		resp.Page.NextCursor != "" || resp.Page.Generation != sess.Snapshot.GeneratedAtMs {
		t.Fatalf("概览分节分页回执不符: %+v", resp.Page)
	}

	// files 分节：仅文件明细（整树单页承载），不携带目录树/群/规则态/决策态/
	// 差异集/选择域；回执按全量条数落 total/done
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 103, Action: workbenchActionGetPanorama, Root: root, Section: panoramaSectionFiles}))
	resp = ctx.lastResponse(t)
	if !resp.OK || resp.Seq != 103 || resp.Panorama == nil {
		t.Fatalf("分节 getPanorama 失败: %+v", resp)
	}
	if len(resp.Panorama.Files) != len(recognitionSampleRelPaths) {
		t.Fatalf("文件分节形态不符: files=%d", len(resp.Panorama.Files))
	}
	if len(resp.Panorama.Dirs) != 0 || len(resp.Panorama.Groups) != 0 || len(resp.Panorama.RuleStats) != 0 {
		t.Fatal("文件分节不应携带目录树/群/规则态")
	}
	if resp.Decisions != nil || resp.Diff != nil || resp.Domain != nil {
		t.Fatal("文件分节不应随答决策态/差异集/选择域")
	}
	if resp.Page == nil || resp.Page.Section != panoramaSectionFiles || resp.Page.Offset != 0 ||
		resp.Page.Count != len(recognitionSampleRelPaths) || resp.Page.Total != len(recognitionSampleRelPaths) ||
		!resp.Page.Done || resp.Page.NextCursor != "" {
		t.Fatalf("文件分节分页回执不符: %+v", resp.Page)
	}

	// domain 分节：仅选择域（样例树=10 作品〔每文件一件〕+1 集，合计 11 条目单页承载），
	// 不携带全景（无 Files/Dirs）与决策态/差异集
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 106, Action: workbenchActionGetPanorama, Root: root, Section: panoramaSectionDomain}))
	resp = ctx.lastResponse(t)
	if !resp.OK || resp.Seq != 106 || resp.Panorama != nil || resp.Domain == nil {
		t.Fatalf("选择域分节 getPanorama 失败: %+v", resp)
	}
	if len(resp.Domain.Works) != 10 || len(resp.Domain.Sets) != 1 {
		t.Fatalf("选择域分节形态不符: works=%d sets=%d", len(resp.Domain.Works), len(resp.Domain.Sets))
	}
	if resp.Decisions != nil || resp.Diff != nil {
		t.Fatal("选择域分节不应随答决策态/差异集")
	}
	if resp.Page == nil || resp.Page.Section != panoramaSectionDomain || resp.Page.Offset != 0 ||
		resp.Page.Count != 11 || resp.Page.Total != 11 || !resp.Page.Done || resp.Page.NextCursor != "" {
		t.Fatalf("选择域分节分页回执不符: %+v", resp.Page)
	}

	// 未知分节词汇：错误应答
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 107, Action: workbenchActionGetPanorama, Root: root, Section: "不存在的分节"}))
	if resp := ctx.lastResponse(t); resp.OK || !strings.Contains(resp.Error, "未知的 getPanorama 分节") {
		t.Fatalf("未知分节应错误应答: %+v", resp)
	}

	// startRecognition：完成态再启动=合法重识别请求（started=true，异步执行）
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 104, Action: workbenchActionStartRecognition, Root: root}))
	if resp := ctx.lastResponse(t); !resp.OK || !resp.Started {
		t.Fatalf("startRecognition 应答不符: %+v", resp)
	}

	// 无会话库根：错误应答
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{Seq: 105, Action: workbenchActionStartRecognition, Root: root + "/不存在"}))
	if resp := ctx.lastResponse(t); resp.OK {
		t.Fatal("无会话库根的 startRecognition 不应成功")
	}
}

// injectSessionSnapshot 测试直注：经识别完成落库入口写入指定快照（绕过识别
// 干跑，构造分页/世代/页界测试所需的大规模或特定世代快照；重复调用=模拟
// 重识别覆写，世代随新快照前移）。
func injectSessionSnapshot(t *testing.T, m *SessionManager, root string, snap *RecognitionSnapshot) {
	t.Helper()
	if _, err := m.CompleteRecognition(root, snap); err != nil {
		t.Fatalf("注入快照失败: %v", err)
	}
}

// TestGetPanoramaCursorPaging 游标分页：5 万条文件快照按页大小提示逐页拉取，
// 拼接与全量投影逐条全等、Page 回执 offset/count/total/nextCursor/done 逐页
// 正确；选择域分节同口径（作品序列在前集在后，含跨界页）。
func TestGetPanoramaCursorPaging(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)

	const fileTotal = 50000
	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1700000000000,
		RootPath:      root,
		Files:         make([]SnapFile, fileTotal),
	}
	for i := range snap.Files {
		rel := fmt.Sprintf("目录甲/文件%06d.jpg", i)
		snap.Files[i] = SnapFile{RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: "目录甲", State: snapStatePlain}
	}
	injectSessionSnapshot(t, m, root, snap)

	// files 分节：提示 1 万条/页 → 5 页拉完
	var got []SnapFile
	cursor := ""
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(200 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionFiles, Cursor: cursor, PageSizeHint: 10000,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Panorama == nil || resp.Page == nil {
			t.Fatalf("files 分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		p := resp.Page
		if p.Section != panoramaSectionFiles || p.Generation != snap.GeneratedAtMs ||
			p.Total != fileTotal || p.Offset != len(got) || p.Count != len(resp.Panorama.Files) {
			t.Fatalf("files 页回执不符（第 %d 页）: %+v（已收 %d 条）", page+1, p, len(got))
		}
		got = append(got, resp.Panorama.Files...)
		if p.Done {
			if p.NextCursor != "" {
				t.Fatal("末页不应携带续拉游标")
			}
			if page+1 != 5 {
				t.Fatalf("提示 1 万条/页应 5 页拉完，实际 %d 页", page+1)
			}
			break
		}
		if p.NextCursor == "" {
			t.Fatal("非末页缺续拉游标")
		}
		cursor = p.NextCursor
	}
	if !reflect.DeepEqual(got, panoramaViewOf(snap).Files) {
		t.Fatal("逐页拼接与全量投影逐条不全等")
	}

	// domain 分节：6 集成员（1 集）+ 6 落单各成单文件作品 → 作品 12 + 集 1
	// = 13 条目共用一个下标空间；提示 5 条/页 → 末页作品尾+集头同页（跨界页）
	domSnap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1700000000001,
		RootPath:      root,
	}
	for i := 1; i <= 6; i++ {
		rel := fmt.Sprintf("甲/画集_%02d.jpg", i)
		domSnap.Files = append(domSnap.Files, SnapFile{
			RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: "甲",
			State: snapStatePlain, GroupKey: "画集", GroupSeq: i,
		})
	}
	for i := 1; i <= 6; i++ {
		rel := fmt.Sprintf("乙/落单_%02d.jpg", i)
		domSnap.Files = append(domSnap.Files, SnapFile{
			RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: "乙", State: snapStatePlain,
		})
	}
	// 阶段6 机械修复：作品清单为选择域唯一来源——桩携带 12 件单文件作品
	// （6 集成员 + 6 落单），集归属=主文件群键的序列群集兜底。
	for i := 1; i <= 6; i++ {
		domSnap.Works = append(domSnap.Works, singleImageWork(fmt.Sprintf("f:甲/画集_%02d.jpg", i), fmt.Sprintf("甲/画集_%02d.jpg", i)))
	}
	for i := 1; i <= 6; i++ {
		domSnap.Works = append(domSnap.Works, singleImageWork(fmt.Sprintf("f:乙/落单_%02d.jpg", i), fmt.Sprintf("乙/落单_%02d.jpg", i)))
	}
	injectSessionSnapshot(t, m, root, domSnap)
	wantDomain := domainViewOf(DeriveWorkDomain(domSnap, nil))
	if len(wantDomain.Works) != 12 || len(wantDomain.Sets) != 1 {
		t.Fatalf("选择域测试桩形态不符: works=%d sets=%d", len(wantDomain.Works), len(wantDomain.Sets))
	}

	var gotWorks []*SelectableWork
	var gotSets []*WorkSetView
	cursor = ""
	straddled := false
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(300 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionDomain, Cursor: cursor, PageSizeHint: 5,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Domain == nil || resp.Page == nil || resp.Panorama != nil {
			t.Fatalf("domain 分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		p := resp.Page
		if p.Section != panoramaSectionDomain || p.Generation != domSnap.GeneratedAtMs ||
			p.Total != 13 || p.Offset != len(gotWorks)+len(gotSets) ||
			p.Count != len(resp.Domain.Works)+len(resp.Domain.Sets) {
			t.Fatalf("domain 页回执不符（第 %d 页）: %+v", page+1, p)
		}
		if len(resp.Domain.Works) > 0 && len(resp.Domain.Sets) > 0 {
			straddled = true // 作品尾+集头同页
		}
		gotWorks = append(gotWorks, resp.Domain.Works...)
		gotSets = append(gotSets, resp.Domain.Sets...)
		if p.Done {
			if p.NextCursor != "" {
				t.Fatal("末页不应携带续拉游标")
			}
			break
		}
		cursor = p.NextCursor
	}
	if !straddled {
		t.Fatal("提示 5 条/页的 13 条目序列应出现作品→集跨界页")
	}
	if !reflect.DeepEqual(gotWorks, wantDomain.Works) || !reflect.DeepEqual(gotSets, wantDomain.Sets) {
		t.Fatal("选择域逐页拼接与全量推导不全等")
	}
}

// TestGetPanoramaGenerationStale 世代失效：拉取中途快照世代前移 → 旧游标请求
// 报「世代变更，请整轮重拉」错误应答（复用既有错误应答通路）。
func TestGetPanoramaGenerationStale(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)

	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1000,
		RootPath:      root,
	}
	for i := 0; i < 10; i++ {
		rel := fmt.Sprintf("d/f%d.jpg", i)
		snap.Files = append(snap.Files, SnapFile{RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: "d", State: snapStatePlain})
	}
	injectSessionSnapshot(t, m, root, snap)

	// 首页（提示 3 条/页 → 非末页，携带续拉游标）
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
		Seq: 400, Action: workbenchActionGetPanorama, Root: root,
		Section: panoramaSectionFiles, PageSizeHint: 3,
	}))
	resp := ctx.lastResponse(t)
	if !resp.OK || resp.Page == nil || resp.Page.Done || resp.Page.NextCursor == "" {
		t.Fatalf("files 首页应答不符: %+v", resp)
	}

	// 拉取中途换世代（模拟重识别产出新快照）→ 旧游标请求报世代变更
	newer := *snap
	newer.GeneratedAtMs = 2000
	injectSessionSnapshot(t, m, root, &newer)
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
		Seq: 401, Action: workbenchActionGetPanorama, Root: root,
		Section: panoramaSectionFiles, Cursor: resp.Page.NextCursor, PageSizeHint: 3,
	}))
	if stale := ctx.lastResponse(t); stale.OK || !strings.Contains(stale.Error, "世代变更") {
		t.Fatalf("旧游标应报世代变更: %+v", stale)
	}

	// 游标解析的世代校验单锚（sentinel 语义）
	if _, err := decodePanoramaCursor("1000:3", 2000); !errors.Is(err, errPanoramaGenerationStale) {
		t.Fatalf("世代不一致应回 errPanoramaGenerationStale: %v", err)
	}
	if _, err := decodePanoramaCursor("残缺游标", 2000); !errors.Is(err, errPanoramaCursorInvalid) {
		t.Fatalf("无法解析的游标应回 errPanoramaCursorInvalid: %v", err)
	}
}

// TestGetPanoramaPageByteBound 页实测硬门：每页断言以 json.Marshal 实测完整
// 应答字节为准（≤ 软界 panoramaPageSoftBytes，非估算值）——估算函数仅作首遍
// 打包提示，实测兜底漂移。夹具三形态：
//   - 估算放大型：RelPath/DirRelKey 含大量 `<&>`（json 序列化为 \u003c 等
//     六字节转义，估算按单字节计数低估约 6 倍）——估算首遍装出的页实测超
//     软界，硬门须从尾部卸条目直至达标（首页回执条数 < 估算首遍装页条数
//     即卸载实证）；
//   - 真实嵌套形态：每条含多条结构分段线索（投影展开）+ 终选声明 + 疑似
//     线索 + 命中规则；
//   - 单条巨条目：独立成页（首条必装的推进保证）。
func TestGetPanoramaPageByteBound(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)

	escapeHeavy := strings.Repeat("<&>", 5667) // ~17KB：实测转义后 ~102KB/字段（×2 字段 ≈ 6 倍低估）
	huge := strings.Repeat("y", 3<<20)         // 3MB 目录名：单条估算 ≈ 9MB > 页目标
	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1700000000002,
		RootPath:      root,
	}
	hugeRel := huge + "/单条超界.jpg"
	for i := 0; i < 60; i++ {
		rel := fmt.Sprintf("%s/f%02d.jpg", escapeHeavy, i)
		snap.Files = append(snap.Files, SnapFile{RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: escapeHeavy, State: snapStatePlain})
	}
	for i := 0; i < 80; i++ {
		rel := fmt.Sprintf("作者%02d/画集%02d/【作者名】タイトル文段_汉_%05d(%d).jpg", i%7, i%11, i, i%40)
		f := SnapFile{
			RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: fmt.Sprintf("作者%02d/画集%02d", i%7, i%11),
			State: snapStateClueful, GroupKey: fmt.Sprintf("タイトル文段_%05d", i), GroupSeq: i%40 + 1,
			Final: []SnapDecl{{
				Dimension: "作者", Value: fmt.Sprintf("作者名%02d", i%7), Source: "rule",
				RoleName: "画师", RuleID: "test-bracket-author-title",
			}},
			MatchedRuleIDs: []string{"test-bracket-author-title"},
			Clues:          []SnapClue{{Kind: "库内作者", Detail: fmt.Sprintf("命中库内作者 作者名%02d", i%7)}},
		}
		snap.Files = append(snap.Files, f)
	}
	snap.Files = append(snap.Files, SnapFile{RelPath: hugeRel, FileName: fileNameOfRel(hugeRel), DirRelKey: huge, State: snapStatePlain})
	injectSessionSnapshot(t, m, root, snap)
	view := panoramaViewOf(snap)

	// 估算首遍装页条数（首页）：硬门卸载的对照基线
	firstPassEnd := panoramaPackEnd(func(i int) int { return snapFileWireBytes(view.Files[i]) }, 0, len(view.Files), panoramaPageMaxEntries)

	var got []SnapFile
	hugeAlone := false
	trimmedFirstPage := false
	cursor := ""
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(500 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionFiles, Cursor: cursor,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Panorama == nil || resp.Page == nil {
			t.Fatalf("字节界分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("页应答序列化失败: %v", err)
		}
		if len(data) > panoramaPageSoftBytes {
			t.Fatalf("第 %d 页实测 %d 字节超软界 %d", page+1, len(data), panoramaPageSoftBytes)
		}
		if page == 0 && resp.Page.Count < firstPassEnd {
			trimmedFirstPage = true // 估算放大型条目超软界 → 硬门已卸载
		}
		if len(resp.Panorama.Files) == 1 && resp.Panorama.Files[0].RelPath == hugeRel {
			hugeAlone = true
		}
		got = append(got, resp.Panorama.Files...)
		if resp.Page.Done {
			if page+1 < 2 {
				t.Fatalf("超界规模快照应分多页，实际 %d 页", page+1)
			}
			break
		}
		cursor = resp.Page.NextCursor
	}
	if len(got) != 141 {
		t.Fatalf("逐页合计条数 = %d，期望 141", len(got))
	}
	if !hugeAlone {
		t.Fatal("单条超界条目应独立成页")
	}
	if !trimmedFirstPage {
		t.Fatalf("估算放大型条目应触发硬门卸载（首页回执 %d 条 ≥ 估算首遍 %d 条）", 0, firstPassEnd)
	}
	if !reflect.DeepEqual(got, view.Files) {
		t.Fatal("逐页拼接与全量投影逐条不全等")
	}
}

// TestGetPanoramaOverviewPaging overview 分节分页：应答的全部重载荷清单——
// 全景八段（目录树/序列群/候选三仓/待裁决明细/作品清单/作品集清单）+决策态
// 三清单（赋值/忽略/选择集）+差异集三清单（变更/新增/消失）——共用一个下标
// 空间逐页预算装配，逐页拼接与全量投影/全量决策态/全量差异集逐条全等（含跨
// 界页：一页同时携带相邻段条目）；统计/规则档案态小字段与决策态/差异集容器
// 每页随答、文件明细恒不随答；每页实测 ≤ 软界。
func TestGetPanoramaOverviewPaging(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, map[string]SessionAssignment{
		"甲/a_1.jpg": {Author: "作者甲", Title: "标题甲", UpdatedAtMs: 1700000000001},
		"乙/b_1.jpg": {Author: "作者乙", Collection: "集乙", UpdatedAtMs: 1700000000002},
	})
	// 决策态另两清单入段：忽略清单与选择集直接注入会话（轻字段）
	{
		sess, err := m.loadSession(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		sess.Ignored = []string{"乙/b_1.jpg"}
		sess.Selection = []string{"f:甲/a_1.jpg"}
		if err := m.saveSession(sess); err != nil {
			t.Fatalf("注入忽略/选择集失败: %v", err)
		}
	}

	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1700000000003,
		RootPath:      root,
		Dirs: []SnapDir{
			{RelKey: "甲", Name: "甲", Depth: 1, FileCount: 2},
			{RelKey: "乙", Name: "乙", Depth: 1, FileCount: 2},
		},
		Groups: []SnapGroup{{DirRelKey: "甲", Key: "群A", Size: 2, RuleID: "test-sibling-set",
			Members: []SnapGroupMember{{RelPath: "甲/a_1.jpg", Seq: 1, SeqText: "1"}}}},
		Candidates:          []SnapCandidate{{Key: "候选甲", Dir: "甲", Source: candSourceDir, Size: 2, Reason: "目录信号", Members: []SnapCandMember{{RelPath: "甲/a_1.jpg"}}}},
		IgnoredCandidates:   []SnapCandidate{{Key: "忽略乙", Dir: "乙", Source: candSourceGroup, Size: 1, Members: []SnapCandMember{{RelPath: "乙/b_1.jpg"}}}},
		ConfirmedCandidates: []SnapCandidate{{Key: "确认丙", Dir: "乙", Source: candSourceDir, Size: 1, ConfirmedSetName: "确认丙", Members: []SnapCandMember{{RelPath: "乙/c_1.jpg"}}}},
		Pending: []SnapPending{{RelPath: "甲/a_1.jpg", FileName: "a_1.jpg", Dimension: "标题",
			Reason: "同层冲突", Candidates: []SnapDecl{{Dimension: "标题", Value: "甲", Source: "rule"}}}},
		// 作品/作品集两清单入段（大库回归修复批的第八/九段）：规则作品带轨/
		// 说明/完整性数据位、单文件作品小条目各一，集清单一条含成员键
		Works: []SnapStructWork{
			{Key: "f:甲/a_1.jpg", WorkType: "image", MainFile: "甲/a_1.jpg", ThumbnailHasMembers: true},
			{Key: "f:乙/b_1.jpg", RuleID: "test-sibling-set", WorkType: "image", MainFile: "乙/b_1.jpg",
				Tracks:              []SnapStructTrack{{Role: "图片", Files: []string{"乙/b_1.jpg"}}},
				Notes:               []SnapStructNoteMembers{{Name: "说明文本", Files: []string{"乙/b_1.txt"}, Content: []MetadataDimension{DimDescription}}},
				Incomplete:          []SnapStructIncomplete{{Role: "说明文本", Kind: "missing"}},
				ThumbnailHasMembers: true},
		},
		Worksets:  []SnapStructWorkset{{RuleID: "test-sibling-set", IdentityValue: "群A", Name: "群A", MemberWorkKeys: []string{"f:甲/a_1.jpg"}}},
		RuleStats: []SnapRuleStat{{ID: "test-sibling-set", Description: "测试：下划线前缀+序号成群", Source: string(RuleSourceManual), Enabled: true, HitCount: 2}},
		Stats:     SnapStats{TotalFiles: 4, GroupCount: 1, PendingFiles: 1},
	}
	diff := &SnapDiff{
		Changed: []SnapDiffEntry{{RelPath: "乙/b_1.jpg",
			Before: &SnapConclusion{State: snapStatePlain}, After: &SnapConclusion{State: snapStateClueful}}},
		Removed: []SnapDiffEntry{},
		Added:   []SnapDiffEntry{{RelPath: "甲/a_1.jpg", After: &SnapConclusion{State: snapStatePlain}}},
	}
	if _, err := m.CompleteRecognitionWithDiff(root, snap, diff); err != nil {
		t.Fatalf("注入快照与差异集失败: %v", err)
	}
	sessFull, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取全会话失败: %v", err)
	}
	want := panoramaOverviewViewOf(snap)
	wantDec := decisionsViewOf(sessFull)
	total := len(snap.Dirs) + len(snap.Groups) + len(snap.Candidates) +
		len(snap.IgnoredCandidates) + len(snap.ConfirmedCandidates) + len(snap.Pending) +
		len(snap.Works) + len(snap.Worksets) +
		len(wantDec.Assignments) + len(wantDec.Ignored) + len(wantDec.Selection) +
		len(diff.Changed) + len(diff.Added) + len(diff.Removed)

	var gotDirs []SnapDir
	var gotGroups []SnapGroup
	var gotCands, gotIgnored, gotConfirmed []SnapCandidate
	var gotPending []SnapPending
	var gotWorks []SnapStructWork
	var gotWorksets []SnapStructWorkset
	gotDec := &workbenchSessionDecisionsView{
		Assignments: []workbenchAssignmentView{}, Ignored: []string{}, Selection: []string{},
	}
	gotDiff := &SnapDiff{Changed: []SnapDiffEntry{}, Added: []SnapDiffEntry{}, Removed: []SnapDiffEntry{}}
	straddled := false
	cursor := ""
	pages := 0
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(600 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionOverview, Cursor: cursor, PageSizeHint: 2,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Panorama == nil || resp.Page == nil {
			t.Fatalf("overview 分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("页应答序列化失败: %v", err)
		}
		if len(data) > panoramaPageSoftBytes {
			t.Fatalf("第 %d 页实测 %d 字节超软界 %d", page+1, len(data), panoramaPageSoftBytes)
		}
		p := resp.Page
		received := len(gotDirs) + len(gotGroups) + len(gotCands) + len(gotIgnored) + len(gotConfirmed) +
			len(gotPending) + len(gotWorks) + len(gotWorksets) +
			len(gotDec.Assignments) + len(gotDec.Ignored) + len(gotDec.Selection) +
			len(gotDiff.Changed) + len(gotDiff.Added) + len(gotDiff.Removed)
		count := countOverviewPage(resp.Panorama) + countDecisionsPage(resp.Decisions) + countDiffPage(resp.Diff)
		if p.Section != panoramaSectionOverview || p.Generation != snap.GeneratedAtMs ||
			p.Total != total || p.Offset != received || p.Count != count {
			t.Fatalf("overview 页回执不符（第 %d 页）: %+v（已收 %d 条，页计 %d）", page+1, p, received, count)
		}
		// 小字段每页随答；文件明细恒不随答
		if len(resp.Panorama.RuleStats) == 0 || resp.Panorama.Stats.TotalFiles != 4 || len(resp.Panorama.Files) != 0 {
			t.Fatalf("overview 页应每页随答小字段且不携带文件明细（第 %d 页）", page+1)
		}
		// 决策态/差异集容器每页随答（清单页片由装配器区间落页）
		if resp.Decisions == nil || resp.Diff == nil {
			t.Fatalf("overview 页应每页随答决策态与差异集容器（第 %d 页）", page+1)
		}
		pan := resp.Panorama
		if len(pan.Dirs) > 0 && len(pan.Groups) > 0 || len(pan.Groups) > 0 && len(pan.Candidates) > 0 ||
			len(pan.Candidates) > 0 && len(pan.IgnoredCandidates) > 0 || len(pan.IgnoredCandidates) > 0 && len(pan.ConfirmedCandidates) > 0 ||
			len(pan.ConfirmedCandidates) > 0 && len(pan.Pending) > 0 ||
			len(pan.Pending) > 0 && len(pan.Works) > 0 || len(pan.Works) > 0 && len(pan.Worksets) > 0 {
			straddled = true
		}
		if len(pan.Worksets) > 0 && len(resp.Decisions.Assignments) > 0 ||
			len(pan.Pending) > 0 && len(resp.Decisions.Assignments) > 0 ||
			len(resp.Decisions.Selection) > 0 && len(resp.Diff.Changed) > 0 {
			straddled = true // 作品/作品集段与决策态/差异集段的跨界页同样成立
		}
		gotDirs = append(gotDirs, pan.Dirs...)
		gotGroups = append(gotGroups, pan.Groups...)
		gotCands = append(gotCands, pan.Candidates...)
		gotIgnored = append(gotIgnored, pan.IgnoredCandidates...)
		gotConfirmed = append(gotConfirmed, pan.ConfirmedCandidates...)
		gotPending = append(gotPending, pan.Pending...)
		gotWorks = append(gotWorks, pan.Works...)
		gotWorksets = append(gotWorksets, pan.Worksets...)
		gotDec.Assignments = append(gotDec.Assignments, resp.Decisions.Assignments...)
		gotDec.Ignored = append(gotDec.Ignored, resp.Decisions.Ignored...)
		gotDec.Selection = append(gotDec.Selection, resp.Decisions.Selection...)
		gotDiff.Changed = append(gotDiff.Changed, resp.Diff.Changed...)
		gotDiff.Added = append(gotDiff.Added, resp.Diff.Added...)
		gotDiff.Removed = append(gotDiff.Removed, resp.Diff.Removed...)
		pages = page + 1
		if p.Done {
			if p.NextCursor != "" {
				t.Fatal("末页不应携带续拉游标")
			}
			break
		}
		if p.NextCursor == "" {
			t.Fatal("非末页缺续拉游标")
		}
		cursor = p.NextCursor
	}
	if !straddled {
		t.Fatal("提示 2 条/页的清单序列应出现跨段页")
	}
	if pages < 5 {
		t.Fatalf("十四段序列提示 2 条/页应 ≥5 页，实际 %d 页", pages)
	}
	if !reflect.DeepEqual(gotDirs, want.Dirs) || !reflect.DeepEqual(gotGroups, want.Groups) ||
		!reflect.DeepEqual(gotCands, want.Candidates) || !reflect.DeepEqual(gotIgnored, want.IgnoredCandidates) ||
		!reflect.DeepEqual(gotConfirmed, want.ConfirmedCandidates) || !reflect.DeepEqual(gotPending, want.Pending) ||
		!reflect.DeepEqual(gotWorks, want.Works) || !reflect.DeepEqual(gotWorksets, want.Worksets) {
		t.Fatal("overview 逐页拼接与全量投影逐条不全等")
	}
	if !reflect.DeepEqual(gotDec, wantDec) {
		t.Fatalf("决策态逐页拼接与全量决策态不全等: %+v vs %+v", gotDec, wantDec)
	}
	if !reflect.DeepEqual(gotDiff, sessFull.LastDiff) {
		t.Fatalf("差异集逐页拼接与全量差异集不全等: %+v vs %+v", gotDiff, sessFull.LastDiff)
	}
}

// countOverviewPage overview 页回执条数复核：页内全景八段条目合计。
func countOverviewPage(pan *RecognitionSnapshot) int {
	return len(pan.Dirs) + len(pan.Groups) + len(pan.Candidates) +
		len(pan.IgnoredCandidates) + len(pan.ConfirmedCandidates) + len(pan.Pending) +
		len(pan.Works) + len(pan.Worksets)
}

// countDecisionsPage overview 页回执条数复核：页内决策态三清单条目合计。
func countDecisionsPage(dec *workbenchSessionDecisionsView) int {
	if dec == nil {
		return 0
	}
	return len(dec.Assignments) + len(dec.Ignored) + len(dec.Selection)
}

// countDiffPage overview 页回执条数复核：页内差异集三清单条目合计。
func countDiffPage(d *SnapDiff) int {
	if d == nil {
		return 0
	}
	return len(d.Changed) + len(d.Added) + len(d.Removed)
}

// TestGetPanoramaOverviewDecisionsDiffBudget 大载荷预算装配实证：decisions/diff
// 巨量条目（用户真实事故形态的 ≥2 倍——长期目录赋值逐文件合并累计的赋值
// 清单 + 重识别差异集；2026-10-31 用户环境 getPanorama overview 首页
// decisions/diff 按小载荷假设整答实测 67,321,044 字节，撞 64MB gRPC 应答
// 断路器致「恢复会话失败」，净室复测同根形态 110,951,071 字节三次。本夹具
// decisions 合成 ≥140MB 级（245k 条赋值 + 忽略/选择集各 4 万条 + 差异集
// 6 万条）。断言面：
//   - 每页整答 json.Marshal 实测 ≤ panoramaPageSoftBytes 软界（装配器页预算
//     设计上 64MB 硬门不可达）；
//   - 跨页拼接与全量决策态逐字节全等（赋值档案全量可达，语义零丢失）；差异集
//     与线上传输投影（头 panoramaDiffConclusionHead 条保留结论、其余仅路径——
//     护栏四瘦身）逐字节全等，存储态全量保全由
//     TestGetPanoramaDiffConclusionProjection 锚定；
//   - 回执 offset/count/total 含 decisions/diff 段合计，末页声明收敛。
func TestGetPanoramaOverviewDecisionsDiffBudget(t *testing.T) {
	root := t.TempDir()

	// 赋值条目形态对齐真实目录赋值（每赋值一目录=每文件一条，五维度+出处引用）；
	// 实测 ~613B/条 × 245k ≈ 150MB ≥ 140MB（用户真实 67MB 的 ≥2 倍）
	const assignTotal = 245000
	assigns := make(map[string]SessionAssignment, assignTotal)
	for i := 0; i < assignTotal; i++ {
		rel := fmt.Sprintf("库根目录甲/子目录乙/作品集丙长名占位段/卷次目录_%03d/文件名前段占位文段甲乙丙丁_%06d.jpg", i%40, i)
		assigns[rel] = SessionAssignment{
			Author:     fmt.Sprintf("作者名占位文段甲乙丙丁_%06d", i),
			AuthorRole: "画师",
			Title:      fmt.Sprintf("标题文段占位甲乙丙丁戊己庚辛_%06d_尾注文段", i),
			Tags: []string{
				fmt.Sprintf("标签甲乙丙_%06d", i), "公共标签占位文段一",
				fmt.Sprintf("标签丙丁戊_%06d", i%97), "公共标签占位文段二",
				fmt.Sprintf("标签己庚辛_%06d", i%31),
			},
			Collection:        fmt.Sprintf("集名占位文段甲乙丙_%06d", i%53),
			AuthorClueRef:     "dirLevelStripped[1]",
			CollectionClueRef: "filenameSeg[0]",
			UpdatedAtMs:       1700000000000 + int64(i),
		}
	}
	m, ctx := newRecognitionFixture(t, root, assigns)
	// 决策态另两清单入段：忽略/选择集各 4 万条（各 ~2MB 级）
	{
		sess, err := m.loadSession(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		ignored := make([]string, 0, 40000)
		selection := make([]string, 0, 40000)
		for i := 0; i < 40000; i++ {
			ignored = append(ignored, fmt.Sprintf("库根目录甲/子目录乙/忽略文件占位_%06d.jpg", i))
			selection = append(selection, fmt.Sprintf("f:库根目录甲/子目录乙/作品集丙长名占位段/卷次目录_%03d", i%40))
		}
		sess.Ignored = ignored
		sess.Selection = selection
		if err := m.saveSession(sess); err != nil {
			t.Fatalf("注入忽略/选择集失败: %v", err)
		}
	}

	// 快照本体保持小量（六段在场即可），差异集巨量：变更 5 万 + 新增/消失各 5 千
	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1700000000005,
		RootPath:      root,
		Dirs: []SnapDir{
			{RelKey: "库根目录甲", Name: "库根目录甲", Depth: 1, FileCount: assignTotal},
			{RelKey: "库根目录甲/子目录乙", Name: "子目录乙", Depth: 2, FileCount: assignTotal},
		},
		Stats: SnapStats{TotalFiles: assignTotal},
	}
	diff := &SnapDiff{
		Changed: make([]SnapDiffEntry, 0, 50000),
		Added:   make([]SnapDiffEntry, 0, 5000),
		Removed: make([]SnapDiffEntry, 0, 5000),
	}
	for i := 0; i < 50000; i++ {
		rel := fmt.Sprintf("库根目录甲/子目录乙/作品集丙长名占位段/卷次目录_%03d/变更文件占位文段甲乙丙_%06d.jpg", i%40, i)
		diff.Changed = append(diff.Changed, SnapDiffEntry{RelPath: rel,
			Before: &SnapConclusion{State: snapStatePlain, PendingDims: []string{"标题", "作者"},
				Final: []SnapDecl{{Dimension: "作者", Value: fmt.Sprintf("旧作者占位_%06d", i), Source: "rule", RoleName: "画师"}}},
			After: &SnapConclusion{State: snapStateIdentified,
				Final: []SnapDecl{{Dimension: "作者", Value: fmt.Sprintf("新作者占位_%06d", i), Source: "assign", RoleName: "画师"},
					{Dimension: "标题", Value: fmt.Sprintf("新标题占位_%06d", i), Source: "assign"}}}})
	}
	for i := 0; i < 5000; i++ {
		diff.Added = append(diff.Added, SnapDiffEntry{
			RelPath: fmt.Sprintf("库根目录甲/子目录乙/新增文件占位文段甲乙丙_%06d.jpg", i),
			After:   &SnapConclusion{State: snapStatePlain}})
		diff.Removed = append(diff.Removed, SnapDiffEntry{
			RelPath: fmt.Sprintf("库根目录甲/子目录乙/消失文件占位文段甲乙丙_%06d.jpg", i),
			Before:  &SnapConclusion{State: snapStateIdentified}})
	}
	if _, err := m.CompleteRecognitionWithDiff(root, snap, diff); err != nil {
		t.Fatalf("注入快照与差异集失败: %v", err)
	}
	sessFull, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取全会话失败: %v", err)
	}
	wantDec := decisionsViewOf(sessFull)
	wantDecJSON, err := json.Marshal(wantDec)
	if err != nil {
		t.Fatalf("全量决策态序列化失败: %v", err)
	}
	// 夹具量级自检：decisions ≥140MB（用户真实 67,321,044 字节的 ≥2 倍）
	if len(wantDecJSON) < 140<<20 {
		t.Fatalf("夹具量级不足：全量决策态 %d 字节 < 140MB（%d 条赋值）", len(wantDecJSON), assignTotal)
	}

	wantDirCount := len(snap.Dirs)
	gotDirs := 0
	gotDec := &workbenchSessionDecisionsView{
		Assignments: []workbenchAssignmentView{}, Ignored: []string{}, Selection: []string{},
	}
	gotDiff := &SnapDiff{Changed: []SnapDiffEntry{}, Added: []SnapDiffEntry{}, Removed: []SnapDiffEntry{}}
	total := len(snap.Dirs) + len(wantDec.Assignments) + len(wantDec.Ignored) + len(wantDec.Selection) +
		len(diff.Changed) + len(diff.Added) + len(diff.Removed)
	var lastMeasured int
	cursor := ""
	pages := 0
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(900 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionOverview, Cursor: cursor,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Panorama == nil || resp.Page == nil {
			t.Fatalf("overview 大载荷分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("页应答序列化失败: %v", err)
		}
		// 整答实测尺寸断言：≤12MB 软界（12MB 与 64MB 断路器之间的安全带，
		// 分页预算设计上排除硬门可达性）
		if len(data) > panoramaPageSoftBytes {
			t.Fatalf("第 %d 页整答实测 %d 字节超软界 %d", page+1, len(data), panoramaPageSoftBytes)
		}
		lastMeasured = len(data)
		p := resp.Page
		received := gotDirs + len(gotDec.Assignments) + len(gotDec.Ignored) + len(gotDec.Selection) +
			len(gotDiff.Changed) + len(gotDiff.Added) + len(gotDiff.Removed)
		count := countOverviewPage(resp.Panorama) + countDecisionsPage(resp.Decisions) + countDiffPage(resp.Diff)
		if p.Section != panoramaSectionOverview || p.Generation != snap.GeneratedAtMs ||
			p.Total != total || p.Offset != received || p.Count != count || count < 1 {
			t.Fatalf("overview 页回执不符（第 %d 页）: %+v（已收 %d 条，页计 %d）", page+1, p, received, count)
		}
		if resp.Decisions == nil || resp.Diff == nil {
			t.Fatalf("overview 页应每页随答决策态与差异集容器（第 %d 页）", page+1)
		}
		gotDirs += countOverviewPage(resp.Panorama)
		gotDec.Assignments = append(gotDec.Assignments, resp.Decisions.Assignments...)
		gotDec.Ignored = append(gotDec.Ignored, resp.Decisions.Ignored...)
		gotDec.Selection = append(gotDec.Selection, resp.Decisions.Selection...)
		gotDiff.Changed = append(gotDiff.Changed, resp.Diff.Changed...)
		gotDiff.Added = append(gotDiff.Added, resp.Diff.Added...)
		gotDiff.Removed = append(gotDiff.Removed, resp.Diff.Removed...)
		pages = page + 1
		if p.Done {
			if p.NextCursor != "" {
				t.Fatal("末页不应携带续拉游标")
			}
			break
		}
		if p.NextCursor == "" {
			t.Fatal("非末页缺续拉游标")
		}
		cursor = p.NextCursor
	}
	if pages < 15 {
		t.Fatalf("≥140MB 决策态 + 6 万差异条目按 8MB 页目标应 ≥15 页，实际 %d 页", pages)
	}
	if gotDirs != wantDirCount {
		t.Fatalf("全景六段逐页合计目录条数 = %d，期望 %d", gotDirs, wantDirCount)
	}
	// 跨页拼接语义全等锚：与全量决策态 JSON 逐字节全等（赋值档案全量可达，
	// 语义零丢失）；差异集与线上传输投影逐字节全等（见下，护栏四瘦身）
	gotDecJSON, err := json.Marshal(gotDec)
	if err != nil {
		t.Fatalf("拼接决策态序列化失败: %v", err)
	}
	if !bytes.Equal(gotDecJSON, wantDecJSON) {
		t.Fatalf("决策态跨页拼接与全量决策态 JSON 不逐字节全等（%d vs %d 字节）", len(gotDecJSON), len(wantDecJSON))
	}
	gotDiffJSON, err := json.Marshal(gotDiff)
	if err != nil {
		t.Fatalf("拼接差异集序列化失败: %v", err)
	}
	// 护栏四（差异巨表装载瘦身）：差异集线上传输投影——每清单头
	// panoramaDiffConclusionHead 条保留前后结论、其余仅路径；拼接与投影形态
	// 逐字节全等（路径全量可达；存储态全量保全由
	// TestGetPanoramaDiffConclusionProjection 锚定）。
	wantDiffJSON, err := json.Marshal(&SnapDiff{
		Changed: wireDiffEntriesOf(sessFull.LastDiff.Changed),
		Added:   wireDiffEntriesOf(sessFull.LastDiff.Added),
		Removed: wireDiffEntriesOf(sessFull.LastDiff.Removed),
	})
	if err != nil {
		t.Fatalf("差异集线上投影序列化失败: %v", err)
	}
	if !bytes.Equal(gotDiffJSON, wantDiffJSON) {
		t.Fatalf("差异集跨页拼接与线上投影 JSON 不逐字节全等（%d vs %d 字节）", len(gotDiffJSON), len(wantDiffJSON))
	}
	t.Logf("decisions=%d 字节 diff=%d 字节，%d 页拉完，末页整答 %d 字节",
		len(wantDecJSON), len(wantDiffJSON), pages, lastMeasured)
}

// TestGetPanoramaWorksWorksetsBudget 作品/作品集两清单的分节分页预算（大库回归
// 修复批·用户实报复现量级）：BE 退役目录聚合兜底后每文件≈一件单文件作品——
// 20 万级库的两清单本体 ~100MB 级（用户 dev 实报 getPanorama overview 单条目页
// 实测 104,712,355 字节超软界 12,582,912、撞 64MB gRPC 应答断路器致解析视图
// 整页载入失败；修复前两清单随 overview 每页整答——估算器/预算装配器/软界卸
// 条目三重纪律均不覆盖浅拷贝捎带的字段），修复后注册为共用下标空间第八/九段。
// 断言面：
//   - 夹具量级自检：works 清单整答 json.Marshal 实测 > 12MB 软界（≈旧实现任何
//     一页都超界的回归量级；量化锚=单件序列化字节 × 20 万件推用户库量级）；
//   - 逐页整答实测 ≤ 软界（万级 works 夹具下每页 ≤ 软界）、页回执 offset/
//     count/total 含两清单段合计、逐页拼接与全量投影逐条全等（游标稳定性）；
//   - 拉取中途快照世代前移 → 两清单段旧游标报「世代变更，请整轮重拉」。
func TestGetPanoramaWorksWorksetsBudget(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)

	const workTotal = 40000
	works := make([]SnapStructWork, 0, workTotal)
	for i := 0; i < workTotal; i++ {
		rel := fmt.Sprintf("库根目录甲/子目录乙/作品集丙长名占位段/卷次目录_%03d/单文件作品占位文段甲乙丙丁_%06d.jpg", i%40, i)
		works = append(works, SnapStructWork{Key: "f:" + rel, WorkType: "image", MainFile: rel})
	}
	// 作品集清单：一条巨集收全部作品键（成员键字节同为页预算本体）+ 两百小集
	allKeys := make([]string, 0, workTotal)
	for _, w := range works {
		allKeys = append(allKeys, w.Key)
	}
	sets := make([]SnapStructWorkset, 0, 201)
	sets = append(sets, SnapStructWorkset{RuleID: "rule-set-all", IdentityValue: "全集", Name: "全集占位文段甲乙丙丁", MemberWorkKeys: allKeys})
	for i := 0; i < 200; i++ {
		sets = append(sets, SnapStructWorkset{RuleID: "rule-set-part", IdentityValue: fmt.Sprintf("组_%03d", i),
			Name: fmt.Sprintf("组集名占位文段_%03d", i), MemberWorkKeys: []string{works[i].Key, works[workTotal-1-i].Key}})
	}
	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1700000000007,
		RootPath:      root,
		Dirs:          []SnapDir{{RelKey: "库根目录甲", Name: "库根目录甲", Depth: 1, FileCount: workTotal}},
		Works:         works,
		Worksets:      sets,
		RuleStats:     []SnapRuleStat{{ID: "rule-set-all", Description: "测试集规则", Source: string(RuleSourceManual), Enabled: true}},
		Stats:         SnapStats{TotalFiles: workTotal},
	}
	// 夹具量级自检：works 清单整答实测 > 软界（旧实现随页整答即每页超界的量级）
	worksJSON, err := json.Marshal(works)
	if err != nil {
		t.Fatalf("works 清单序列化失败: %v", err)
	}
	if len(worksJSON) <= panoramaPageSoftBytes {
		t.Fatalf("夹具量级不足：works 清单整答 %d 字节 ≤ 软界 %d", len(worksJSON), panoramaPageSoftBytes)
	}
	perWork := len(worksJSON) / len(works)
	t.Logf("量化锚：单件单文件作品序列化 %d 字节 × 20 万件 ≈ %d MB（用户实报 104,712,355 字节同量级）",
		perWork, perWork*200000/(1<<20))
	injectSessionSnapshot(t, m, root, snap)

	want := panoramaOverviewViewOf(snap)
	var gotWorks []SnapStructWork
	var gotWorksets []SnapStructWorkset
	total := len(snap.Dirs) + len(snap.Works) + len(snap.Worksets)
	var received int
	var measuredMax int
	cursor := ""
	firstCursor := ""
	pages := 0
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(1100 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionOverview, Cursor: cursor,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Panorama == nil || resp.Page == nil {
			t.Fatalf("overview 大库两清单分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("页应答序列化失败: %v", err)
		}
		if len(data) > panoramaPageSoftBytes {
			t.Fatalf("第 %d 页整答实测 %d 字节超软界 %d（两清单应分页随页携带）", page+1, len(data), panoramaPageSoftBytes)
		}
		if len(data) > measuredMax {
			measuredMax = len(data)
		}
		p := resp.Page
		count := countOverviewPage(resp.Panorama)
		if p.Section != panoramaSectionOverview || p.Generation != snap.GeneratedAtMs ||
			p.Total != total || p.Offset != received || p.Count != count || count < 1 {
			t.Fatalf("overview 页回执不符（第 %d 页）: %+v（已收 %d 条，页计 %d）", page+1, p, received, count)
		}
		// 小字段每页随答；文件明细恒不随答
		if len(resp.Panorama.RuleStats) == 0 || resp.Panorama.Stats.TotalFiles != workTotal || len(resp.Panorama.Files) != 0 {
			t.Fatalf("overview 页应每页随答小字段且不携带文件明细（第 %d 页）", page+1)
		}
		if page == 0 && p.NextCursor != "" {
			firstCursor = p.NextCursor
		}
		gotWorks = append(gotWorks, resp.Panorama.Works...)
		gotWorksets = append(gotWorksets, resp.Panorama.Worksets...)
		received += count
		pages = page + 1
		if p.Done {
			if p.NextCursor != "" {
				t.Fatal("末页不应携带续拉游标")
			}
			break
		}
		cursor = p.NextCursor
	}
	if len(gotWorks) != len(snap.Works) || len(gotWorksets) != len(snap.Worksets) {
		t.Fatalf("两清单逐页条数不符: works=%d/%d worksets=%d/%d",
			len(gotWorks), len(snap.Works), len(gotWorksets), len(snap.Worksets))
	}
	if !reflect.DeepEqual(gotWorks, want.Works) || !reflect.DeepEqual(gotWorksets, want.Worksets) {
		t.Fatal("两清单逐页拼接与全量投影逐条不全等")
	}
	if pages < 2 {
		t.Fatalf("超软界量级的两清单应 ≥2 页拉完，实际 %d 页", pages)
	}

	// 世代失效：拉取中途快照世代前移 → 两清单段旧游标报「世代变更，请整轮重拉」
	snap2 := *snap
	snap2.GeneratedAtMs = snap.GeneratedAtMs + 1
	snap2.Works = snap.Works[:1]
	injectSessionSnapshot(t, m, root, &snap2)
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
		Seq: 1200, Action: workbenchActionGetPanorama, Root: root,
		Section: panoramaSectionOverview, Cursor: firstCursor,
	}))
	resp := ctx.lastResponse(t)
	if resp.OK || !strings.Contains(resp.Error, "整轮重拉") {
		t.Fatalf("两清单段旧游标应报世代失效整轮重拉: ok=%v err=%q", resp.OK, resp.Error)
	}
	t.Logf("两清单 %d+%d 条 %d 页拉完，最大页整答实测 %d 字节 ≤ 软界 %d",
		len(snap.Works), len(snap.Worksets), pages, measuredMax, panoramaPageSoftBytes)
}

// previewBoundFixture 巨条目夹具（条目成员无界击穿页界的真实形态）：巨群 +
// 候选三仓各一条 giantMembers 成员（每成员带元素数组=目录来源候选的元素级
// 放大），另备落单目录 250 文件（domain 分节各成一件单文件作品）。
func previewBoundFixture(root string, giantMembers int) (snap *RecognitionSnapshot, loneFiles int) {
	bigElements := func(i int) []SnapEl {
		return []SnapEl{
			{Text: fmt.Sprintf("公共前缀文段_%05d_尾注文段甲乙丙丁", i), Kind: elKindTitle},
			{Text: "_", Kind: elKindSep},
			{Text: fmt.Sprintf("%05d", i), Kind: elKindSeq},
			{Text: "【作者名占位文段】", Kind: elKindAuthor},
			{Text: "（标题文段占位）", Kind: elKindTitle},
		}
	}
	groupMembers := make([]SnapGroupMember, 0, giantMembers)
	candMembers := make([]SnapCandMember, 0, giantMembers)
	files := make([]SnapFile, 0, giantMembers+250)
	for i := 0; i < giantMembers; i++ {
		rel := fmt.Sprintf("巨目录/成员_%05d.jpg", i)
		groupMembers = append(groupMembers, SnapGroupMember{
			RelPath: rel, Seq: i + 1, SeqText: fmt.Sprintf("%05d", i+1), Elements: bigElements(i),
		})
		candMembers = append(candMembers, SnapCandMember{
			RelPath: rel, SeqText: fmt.Sprintf("%05d", i+1), Elements: bigElements(i),
		})
		files = append(files, SnapFile{
			RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: "巨目录",
			State: snapStatePlain, GroupKey: "公共前缀文段", GroupSeq: i + 1,
		})
	}
	const loneFilesTotal = 250 // 落单目录文件数：各成一件单文件作品（domain 分节条目数面）
	for i := 0; i < loneFilesTotal; i++ {
		rel := fmt.Sprintf("落单目录/散件_%03d.jpg", i)
		files = append(files, SnapFile{
			RelPath: rel, FileName: fileNameOfRel(rel), DirRelKey: "落单目录", State: snapStatePlain,
		})
	}
	// 阶段6 机械修复：作品清单为选择域唯一来源——巨群 5000 成员 + 落单 250
	// 各成一件单文件作品（domain 分节的条目数面由此承载）。
	works := make([]SnapStructWork, 0, giantMembers+loneFilesTotal)
	for i := 0; i < giantMembers; i++ {
		rel := fmt.Sprintf("巨目录/成员_%05d.jpg", i)
		works = append(works, singleImageWork("f:"+rel, rel))
	}
	for i := 0; i < loneFilesTotal; i++ {
		rel := fmt.Sprintf("落单目录/散件_%03d.jpg", i)
		works = append(works, singleImageWork("f:"+rel, rel))
	}
	snap = &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		GeneratedAtMs: 1700000000004,
		RootPath:      root,
		Dirs: []SnapDir{
			{RelKey: "巨目录", Name: "巨目录", Depth: 1, FileCount: giantMembers},
			{RelKey: "落单目录", Name: "落单目录", Depth: 1, FileCount: loneFilesTotal},
		},
		Files:               files,
		Works:               works,
		Groups:              []SnapGroup{{DirRelKey: "巨目录", Key: "公共前缀文段", Size: giantMembers, Members: groupMembers}},
		Candidates:          []SnapCandidate{{Key: "公共前缀文段", Dir: "巨目录", Source: candSourceGroup, Size: giantMembers, Reason: "巨群候选", Members: candMembers}},
		IgnoredCandidates:   []SnapCandidate{{Key: "忽略巨候选", Dir: "巨目录", Source: candSourceDir, Size: giantMembers, Reason: "忽略分仓", Members: candMembers}},
		ConfirmedCandidates: []SnapCandidate{{Key: "确认巨候选", Dir: "巨目录", Source: candSourceDir, Size: giantMembers, Reason: "确认分仓", Members: candMembers}},
	}
	return snap, loneFilesTotal
}

// TestGetPanoramaMemberPreviewBound 条目成员预览截断（协议级页界修复）：overview
// 八段与 domain 分节的重载荷条目成员原本无界——清存储新库首用时巨目录候选
// 单条 ~3.8 万成员 × ~2KB ≈ 79MB 直撞 64MB 应答断路器。投影层按
// panoramaMemberPreviewLimit 截前 200 个（Size=真总数）：逐页 json.Marshal 实测
// 全 ≤ 软界、条目 Members ≤ 上限、逐页拼接与全量投影逐条全等（语义守卫两侧
// 同截断）、存储快照与推导域保持全量成员（服务端动作按目标键全量解析）。
func TestGetPanoramaMemberPreviewBound(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)

	const giantMembers = 5000
	snap, loneFiles := previewBoundFixture(root, giantMembers)
	injectSessionSnapshot(t, m, root, snap)
	want := panoramaOverviewViewOf(snap)

	// overview：提示 2 条/页逐页拉完（八段跨界页全覆盖）
	var gotGroups []SnapGroup
	var gotCands, gotIgnored, gotConfirmed []SnapCandidate
	cursor := ""
	pages := 0
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(700 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionOverview, Cursor: cursor, PageSizeHint: 2,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Panorama == nil || resp.Page == nil {
			t.Fatalf("overview 分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("页应答序列化失败: %v", err)
		}
		if len(data) > panoramaPageSoftBytes {
			t.Fatalf("第 %d 页实测 %d 字节超软界 %d", page+1, len(data), panoramaPageSoftBytes)
		}
		pan := resp.Panorama
		for _, g := range pan.Groups {
			if len(g.Members) > panoramaMemberPreviewLimit || g.Size != giantMembers {
				t.Fatalf("群条目应截 %d 成员且 Size=真总数: members=%d size=%d",
					panoramaMemberPreviewLimit, len(g.Members), g.Size)
			}
		}
		for _, c := range append(append(append([]SnapCandidate{}, pan.Candidates...),
			pan.IgnoredCandidates...), pan.ConfirmedCandidates...) {
			if len(c.Members) > panoramaMemberPreviewLimit || c.Size != giantMembers {
				t.Fatalf("候选条目应截 %d 成员且 Size=真总数: members=%d size=%d",
					panoramaMemberPreviewLimit, len(c.Members), c.Size)
			}
		}
		gotGroups = append(gotGroups, pan.Groups...)
		gotCands = append(gotCands, pan.Candidates...)
		gotIgnored = append(gotIgnored, pan.IgnoredCandidates...)
		gotConfirmed = append(gotConfirmed, pan.ConfirmedCandidates...)
		pages = page + 1
		if resp.Page.Done {
			if resp.Page.NextCursor != "" {
				t.Fatal("末页不应携带续拉游标")
			}
			break
		}
		cursor = resp.Page.NextCursor
	}
	if pages < 3 {
		t.Fatalf("提示 2 条/页的八段快照应多页，实际 %d 页", pages)
	}
	if len(gotGroups) != 1 || len(gotCands) != 1 || len(gotIgnored) != 1 || len(gotConfirmed) != 1 {
		t.Fatalf("逐页条目合计不符: groups=%d cands=%d ignored=%d confirmed=%d",
			len(gotGroups), len(gotCands), len(gotIgnored), len(gotConfirmed))
	}
	if len(gotGroups[0].Members) != panoramaMemberPreviewLimit {
		t.Fatalf("巨群应恰截 %d 成员，实际 %d", panoramaMemberPreviewLimit, len(gotGroups[0].Members))
	}
	if !reflect.DeepEqual(gotGroups, want.Groups) || !reflect.DeepEqual(gotCands, want.Candidates) ||
		!reflect.DeepEqual(gotIgnored, want.IgnoredCandidates) || !reflect.DeepEqual(gotConfirmed, want.ConfirmedCandidates) {
		t.Fatal("overview 逐页拼接与截断后全量投影逐条不全等")
	}

	// 存储快照成员保持全量（投影截断不回写会话；服务端动作按目标键全量解析）
	after, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(after.Snapshot.Groups[0].Members) != giantMembers || len(after.Snapshot.Candidates[0].Members) != giantMembers {
		t.Fatal("存储快照成员被投影截断意外改写")
	}

	// domain：5000 集成员作品 + 250 落单单文件作品 + 1 巨集，共 5251 条目；
	// 提示 2501 条/页 → 末页作品尾+集头同页（跨界页全覆盖）
	fullDomain := DeriveWorkDomain(snap, nil)
	if len(fullDomain.Sets) != 1 || len(fullDomain.Sets[0].Members) != giantMembers {
		t.Fatalf("推导域巨集形态不符: sets=%d members=%d", len(fullDomain.Sets), len(fullDomain.Sets[0].Members))
	}
	loneSeen := 0
	for _, w := range fullDomain.Works {
		if len(w.Files) != 1 {
			t.Fatalf("作品应恒单轨（每文件一件单文件作品）: %s files=%d", w.WorkID, len(w.Files))
		}
		if w.SetKey == "" {
			loneSeen++
		}
	}
	if loneSeen != loneFiles {
		t.Fatalf("落单单文件作品应 %d 件，实际 %d", loneFiles, loneSeen)
	}

	wantDomain := domainViewOf(fullDomain)
	var gotWorks []*SelectableWork
	var gotSets []*WorkSetView
	cursor = ""
	straddled := false
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(800 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionDomain, Cursor: cursor, PageSizeHint: 2501,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Domain == nil || resp.Page == nil || resp.Panorama != nil {
			t.Fatalf("domain 分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("页应答序列化失败: %v", err)
		}
		if len(data) > panoramaPageSoftBytes {
			t.Fatalf("domain 第 %d 页实测 %d 字节超软界 %d", page+1, len(data), panoramaPageSoftBytes)
		}
		for _, w := range resp.Domain.Works {
			if len(w.Files) > panoramaMemberPreviewLimit {
				t.Fatalf("作品条目轨道 %d 超预览上限 %d", len(w.Files), panoramaMemberPreviewLimit)
			}
		}
		for _, s := range resp.Domain.Sets {
			if len(s.Members) > panoramaMemberPreviewLimit {
				t.Fatalf("集条目成员 %d 超预览上限 %d", len(s.Members), panoramaMemberPreviewLimit)
			}
		}
		if len(resp.Domain.Works) > 0 && len(resp.Domain.Sets) > 0 {
			straddled = true
		}
		gotWorks = append(gotWorks, resp.Domain.Works...)
		gotSets = append(gotSets, resp.Domain.Sets...)
		if resp.Page.Done {
			break
		}
		cursor = resp.Page.NextCursor
	}
	if !straddled {
		t.Fatal("提示 2501 条/页的 5251 条目序列应出现作品→集跨界页")
	}
	if !reflect.DeepEqual(gotWorks, wantDomain.Works) || !reflect.DeepEqual(gotSets, wantDomain.Sets) {
		t.Fatal("domain 逐页拼接与截断后全量投影逐条不全等")
	}
	truncatedSet := false
	for _, s := range gotSets {
		if len(s.Members) == panoramaMemberPreviewLimit {
			truncatedSet = true
		}
	}
	if !truncatedSet {
		t.Fatalf("巨集应截至 %d 成员出线: set=%v", panoramaMemberPreviewLimit, truncatedSet)
	}
}

// TestCandidateActionsOnPreviewTruncatedCandidate 截断展示下的候选动作全量生效：
// 前端仅见前 panoramaMemberPreviewLimit 个成员，忽略/确认按目标键服务端解析
// 全量成员——忽略分仓携带完整成员、确认对全部成员写集维度赋值（affected=真
// 总数），识别刷新后快照分仓仍为全量成员。
func TestCandidateActionsOnPreviewTruncatedCandidate(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)

	// 真实磁盘树：250 个尾缀数字形态文件在单目录 → 结构群成集（成员=250 > 上限）
	const total = 250
	for i := 1; i <= total; i++ {
		p := filepath.Join(root, "巨目录", fmt.Sprintf("成员_%03d.jpg", i))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("建目录失败: %v", err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("建文件失败: %v", err)
		}
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	snapshotOf := func() *RecognitionSnapshot {
		t.Helper()
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		if sess.Snapshot == nil {
			t.Fatal("快照缺席")
		}
		return sess.Snapshot
	}
	snap := snapshotOf()
	var cand *SnapCandidate
	for i := range snap.Candidates {
		if len(snap.Candidates[i].Members) == total {
			cand = &snap.Candidates[i]
			break
		}
	}
	if cand == nil {
		t.Fatalf("应存在 %d 成员的巨候选，实际: %+v", total, snap.Candidates)
	}
	target := cand.target()

	// 出线仅预览前 200（Size=真总数）
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
		Seq: 901, Action: workbenchActionGetPanorama, Root: root,
	}))
	resp := ctx.lastResponse(t)
	if !resp.OK || resp.Panorama == nil {
		t.Fatalf("getPanorama 失败: %+v", resp)
	}
	var wire *SnapCandidate
	for i := range resp.Panorama.Candidates {
		if resp.Panorama.Candidates[i].target() == target {
			wire = &resp.Panorama.Candidates[i]
			break
		}
	}
	if wire == nil || len(wire.Members) != panoramaMemberPreviewLimit || wire.Size != total {
		t.Fatalf("出线候选应仅预览 %d 成员且 Size=真总数: %+v", panoramaMemberPreviewLimit, wire)
	}

	waitIdle := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			m.recogMu.Lock()
			idle := !m.recogRunning[root]
			m.recogMu.Unlock()
			if idle {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("候选动作触发的识别刷新超时未完成")
			}
			time.Sleep(2 * time.Millisecond)
		}
	}

	// 忽略 → 分仓携带完整成员（会话全量成员解析，不受出线截断影响）
	if _, err := m.SetCandidateIgnored(root, target, true); err != nil {
		t.Fatalf("忽略候选失败: %v", err)
	}
	waitIdle()
	snap = snapshotOf()
	if len(snap.IgnoredCandidates) != 1 || snap.IgnoredCandidates[0].target() != target ||
		len(snap.IgnoredCandidates[0].Members) != total {
		t.Fatalf("忽略分仓应携带完整 %d 成员: %+v", total, snap.IgnoredCandidates[0])
	}
	if _, err := m.SetCandidateIgnored(root, target, false); err != nil {
		t.Fatalf("恢复候选失败: %v", err)
	}
	waitIdle()

	// 确认 → 全量成员写集维度赋值（affected=真总数）
	sess, affected, err := m.ConfirmWorkSetCandidate(root, target, "确认巨集", 0)
	if err != nil || affected != total {
		t.Fatalf("确认候选应生效 %d 成员: err=%v affected=%d", total, err, affected)
	}
	assigned := 0
	for _, mem := range cand.Members {
		if a := sess.Assignments[mem.RelPath]; a.Collection == "确认巨集" {
			assigned++
		}
	}
	if assigned != total {
		t.Fatalf("确认应对全量 %d 成员写集维度赋值，实际 %d", total, assigned)
	}
	waitIdle()
	snap = snapshotOf()
	if len(snap.ConfirmedCandidates) != 1 || len(snap.ConfirmedCandidates[0].Members) != total {
		t.Fatalf("confirmed 分仓应携带完整 %d 成员: %+v", total, snap.ConfirmedCandidates[0])
	}
}

// TestDetectStructuralGroups 验证规则无关的兄弟群结构探测（元素4 结构面与
// 元素3 集名候选线索）：尾缀数字形态成群、序号形态单成员不成群、已识别成员
// 入群不加线索、规则群成员不参与。
func TestDetectStructuralGroups(t *testing.T) {
	snap := &RecognitionSnapshot{Files: []SnapFile{
		{RelPath: "画集 01.jpg", FileName: "画集 01.jpg", DirRelKey: "d", State: snapStatePlain},
		{RelPath: "画集 02.jpg", FileName: "画集 02.jpg", DirRelKey: "d", State: snapStatePlain},
		{RelPath: "fill_0001.jpg", FileName: "fill_0001.jpg", DirRelKey: "d", State: snapStatePlain},
		{RelPath: "作品甲 v1.jpg", FileName: "作品甲 v1.jpg", DirRelKey: "d", State: snapStatePlain},
		{RelPath: "成书 01.jpg", FileName: "成书 01.jpg", DirRelKey: "d", State: snapStateIdentified, Final: []SnapDecl{{Dimension: "title", Value: "x"}}},
		{RelPath: "规则群 03.jpg", FileName: "规则群 03.jpg", DirRelKey: "d", State: snapStatePlain, GroupKey: "已有"},
	}}
	detectStructuralGroups(snap)
	if len(snap.Groups) != 1 {
		t.Fatalf("结构群数量=%d，期望 1（画集 01/02）", len(snap.Groups))
	}
	g := snap.Groups[0]
	if g.Key != "画集" || g.Size != 2 || g.RuleID != "" || len(g.Members) != 2 {
		t.Fatalf("结构群字段不符：key=%q size=%d rule=%q members=%d", g.Key, g.Size, g.RuleID, len(g.Members))
	}
	if g.FormName != "尾缀数字" || g.FormKeyExpr != `^(.+?)[ _\-·.．]+\d{1,4}$` || g.FormSeqExpr != `(\d{1,4})$` {
		t.Fatalf("结构群形态标识不符：name=%q keyExpr=%q seqExpr=%q", g.FormName, g.FormKeyExpr, g.FormSeqExpr)
	}
	if g.Members[0].SeqText != "01" || g.Members[0].Seq != 1 || g.Members[1].Seq != 2 {
		t.Fatalf("成员序号形态不符：%+v", g.Members)
	}
	byPath := make(map[string]SnapFile, len(snap.Files))
	for _, f := range snap.Files {
		byPath[f.RelPath] = f
	}
	f := byPath["画集 01.jpg"]
	if f.State != snapStateClueful || f.GroupKey != "画集" || len(f.Clues) != 1 || f.Clues[0].Kind != clueGroupPrefix || f.Clues[0].Detail != "画集" {
		t.Fatalf("群组成员线索/升格不符：%+v", f)
	}
	if p := byPath["作品甲 v1.jpg"]; p.GroupKey != "" || p.State != snapStatePlain {
		t.Fatalf("直连序号形态单成员不应成群或升格：%+v", p)
	}
	if p := byPath["fill_0001.jpg"]; p.GroupKey != "" {
		t.Fatalf("落单文件不应入群：%+v", p)
	}
	if p := byPath["规则群 03.jpg"]; p.GroupKey != "已有" {
		t.Fatalf("规则群成员不应被结构群改写：%+v", p)
	}
	if p := byPath["成书 01.jpg"]; p.State != snapStateIdentified || len(p.Clues) != 0 {
		t.Fatalf("已识别成员仅入群呈现、不加线索：%+v", p)
	}
}

// newCrossCheckSnap 集名互证测试快照：规则群（键命中库内集名）、结构群（键未命中）、
// 已识别成员的命中群三群与对应文件记录。
func newCrossCheckSnap() *RecognitionSnapshot {
	plain := func(relPath, dirKey string) SnapFile {
		return SnapFile{RelPath: relPath, FileName: fileNameOfRel(relPath), DirRelKey: dirKey, State: snapStatePlain}
	}
	return &RecognitionSnapshot{
		Files: []SnapFile{
			plain("甲/既有画集_01.jpg", "甲"),
			plain("甲/既有画集_02.jpg", "甲"),
			plain("乙/新画集_01.jpg", "乙"),
			plain("乙/新画集_02.jpg", "乙"),
			{RelPath: "丙/既有画集_01.jpg", FileName: "既有画集_01.jpg", DirRelKey: "丙",
				State: snapStateIdentified, Final: []SnapDecl{{Dimension: "title", Value: "x"}}},
		},
		Groups: []SnapGroup{
			// 规则定群（RuleID 非空）：分群键命中库内集名
			{DirRelKey: "甲", Key: "既有画集", RuleID: "rule-x", Members: []SnapGroupMember{
				{RelPath: "甲/既有画集_01.jpg", Seq: 1, SeqText: "01"},
				{RelPath: "甲/既有画集_02.jpg", Seq: 2, SeqText: "02"},
			}},
			// 结构群（RuleID 空）：分群键未命中
			{DirRelKey: "乙", Key: "新画集", Members: []SnapGroupMember{
				{RelPath: "乙/新画集_01.jpg", Seq: 1, SeqText: "01"},
				{RelPath: "乙/新画集_02.jpg", Seq: 2, SeqText: "02"},
			}},
			// 已识别成员的命中群：补线索但不降格
			{DirRelKey: "丙", Key: "既有画集", Members: []SnapGroupMember{
				{RelPath: "丙/既有画集_01.jpg", Seq: 1, SeqText: "01"},
			}},
		},
	}
}

// TestAttachSetNameCrossCheck 集名互证三态：a) 分群键命中库内集名 → 全员（规则群与
// 结构群同权）补 set-name-match 线索、plain 升格 clueful、已识别成员补线索不降格、
// 同 Detail 去重；b) 未命中 → 无线索零作为；c) lib 为 nil 或集名索引为空 → 零作为。
func TestAttachSetNameCrossCheck(t *testing.T) {
	lib := &LibraryIndex{WorkSetNames: map[string]struct{}{"既有画集": {}}}

	// a) 命中
	snap := newCrossCheckSnap()
	attachSetNameCrossCheck(snap, lib)
	byPath := make(map[string]SnapFile, len(snap.Files))
	for _, f := range snap.Files {
		byPath[f.RelPath] = f
	}
	for _, rel := range []string{"甲/既有画集_01.jpg", "甲/既有画集_02.jpg"} {
		f := byPath[rel]
		if f.State != snapStateClueful {
			t.Fatalf("%s 应升格 clueful（plain 补线索），实际 %s（线索: %+v）", rel, f.State, f.Clues)
		}
		if len(f.Clues) != 1 || f.Clues[0].Kind != clueSetMatch || f.Clues[0].Detail != "既有画集" {
			t.Fatalf("%s 集名互证线索不符: %+v", rel, f.Clues)
		}
	}
	identified := byPath["丙/既有画集_01.jpg"]
	if identified.State != snapStateIdentified || len(identified.Clues) != 1 || identified.Clues[0].Kind != clueSetMatch {
		t.Fatalf("已识别成员应补线索不降格: state=%s clues=%+v", identified.State, identified.Clues)
	}
	// 去重：重复调用同 Detail 不再追加
	attachSetNameCrossCheck(snap, lib)
	if f := byPath["甲/既有画集_01.jpg"]; len(f.Clues) != 1 {
		t.Fatalf("同 Detail 的集名互证线索不应重复追加: %+v", f.Clues)
	}

	// b) 未命中 → 无线索、状态不动
	if f := byPath["乙/新画集_01.jpg"]; f.State != snapStatePlain || len(f.Clues) != 0 {
		t.Fatalf("分群键未命中不应加线索或升格: state=%s clues=%+v", f.State, f.Clues)
	}

	// c) lib 为 nil / 集名索引为空 → 零作为（全员无新线索、状态保持构造态）
	nilSnap := newCrossCheckSnap()
	attachSetNameCrossCheck(nilSnap, nil)
	emptySnap := newCrossCheckSnap()
	attachSetNameCrossCheck(emptySnap, &LibraryIndex{WorkSetNames: map[string]struct{}{}})
	for name, s := range map[string]*RecognitionSnapshot{"lib=nil": nilSnap, "空集名索引": emptySnap} {
		for _, f := range s.Files {
			if len(f.Clues) != 0 || (f.State != snapStatePlain && f.State != snapStateIdentified) {
				t.Fatalf("%s 时文件 %s 应零作为: state=%s clues=%+v", name, f.RelPath, f.State, f.Clues)
			}
		}
	}
}

// formBracketKey 乙（括号序号）样本的期望分群键（各成员剥尾 `_[NN]` 后一致）。
const formBracketKey = "[くろニャン＠仕事募集中]_[100423498]_C100新刊告知"

// formDirectKey 丙（直连序号）样本的期望分群键（`]` 后直连数字不入键）。
const formDirectKey = "[Isel] [92242473] [瞬間的に絡み合う]"

// formMidTitle 丁（中段序号）样本的期望分群键（page 前标题，随机码不入键）。
const formMidTitle = "industrial_becca"

// TestStructuralFormMatch 结构形态表逐条目的键/序号提取判定：各形态实测样本
// 提取正确、排除样本零命中、同文件命中多形态时按表序（括号 → 中段 → 尾缀 →
// 直连）取先者。
// TestElementAlign 元素对齐判定（批次二 F3）：任意位序号泛化正例（第N话/
// vol_N/industrial_N_becca/多数字位决策1 A）与反例（圆括号/纯数字/超长尾数流/
// 日期/随机码/同值序号/页级流水号）；`_?[NN]` 分隔容忍（带与不带 `_` 的同族
// 文件归同键的既有语义）。判定层退役后 matchStructuralForm 的表驱动用例由
// 本用例以群级语义承接。
func TestElementAlign(t *testing.T) {
	plain := func(relPath, dirKey string) SnapFile {
		return SnapFile{RelPath: relPath, FileName: fileNameOfRel(relPath), DirRelKey: dirKey, State: snapStatePlain}
	}
	run := func(files ...SnapFile) []SnapGroup {
		snap := &RecognitionSnapshot{Files: files}
		detectStructuralGroups(snap)
		return snap.Groups
	}

	// 正例：括号序号同族归键（`_?[NN]` 分隔容忍——带与不带 `_` 归同键）。
	g := run(plain("fam/同族画集_[01].jpg", "fam"), plain("fam/同族画集[12].jpg", "fam"))
	if len(g) != 1 || g[0].Key != "同族画集" || g[0].FormName != "括号序号" ||
		g[0].Members[0].SeqText != "01" || g[0].Members[1].SeqText != "12" {
		t.Fatalf("括号序号同族归键不符：%+v", g)
	}
	// 正例：第N话（词内直连数字的任意位序号，现状不识别的泛化目标；形态提取
	// 式不命中 → 键退公共元素拼接兜底）。
	g = run(plain("gen1/画集_第1话.jpg", "gen1"), plain("gen1/画集_第2话.jpg", "gen1"), plain("gen1/画集_第10话.jpg", "gen1"))
	if len(g) != 1 || g[0].FormName != "中段序号" || g[0].Key != "画集_第话" ||
		g[0].Members[0].Seq != 1 || g[0].Members[1].Seq != 2 || g[0].Members[2].Seq != 10 {
		t.Fatalf("第N话泛化成群不符：%+v", g)
	}
	// 正例：vol_N 尾缀（形态键提取式复原键）。
	g = run(plain("gen2/标题_vol_1.jpg", "gen2"), plain("gen2/标题_vol_2.jpg", "gen2"))
	if len(g) != 1 || g[0].FormName != "尾缀数字" || g[0].Key != "标题_vol" {
		t.Fatalf("vol_N 成群不符：%+v", g)
	}
	// 正例：industrial_N_becca（中段、键=公共元素拼接兜底）。
	g = run(plain("gen3/industrial_1_becca.jpg", "gen3"), plain("gen3/industrial_2_becca.jpg", "gen3"), plain("gen3/industrial_12_becca.jpg", "gen3"))
	if len(g) != 1 || g[0].FormName != "中段序号" || g[0].Key != "industrial_becca" ||
		g[0].Members[0].SeqText != "1" || g[0].Members[2].SeqText != "12" {
		t.Fatalf("industrial_N_becca 成群不符：%+v", g)
	}
	// 正例（决策1 A，2026-10-20 拍板）：多数字位并存取互异度最大位为序号、
	// 共同数字位入键（B 案下多数字位即不成群——本例锚定 A 案覆盖面）。
	g = run(plain("gen4/第1话_p7.jpg", "gen4"), plain("gen4/第2话_p7.jpg", "gen4"), plain("gen4/第3话_p7.jpg", "gen4"))
	if len(g) != 1 || g[0].Key != "第话_p7" ||
		g[0].Members[0].Seq != 1 || g[0].Members[2].Seq != 3 {
		t.Fatalf("决策1 A 多数字位成群不符：%+v", g)
	}

	// 反例：序号候选缺席或键互异的各种形态零成群。
	for name, files := range map[string][]SnapFile{
		"圆括号序号（浏览器重名后缀）": {plain("p/(15).jpg", "p"), plain("p/(38).jpg", "p")},
		"纯数字名":          {plain("p/12345.jpg", "p"), plain("p/12346.jpg", "p")},
		"尾部数字流超 4 位":    {plain("p/abc12345.jpg", "p"), plain("p/abc12346.jpg", "p")},
		"八位日期":          {plain("p/photo_20231001.jpg", "p"), plain("p/photo_20231002.jpg", "p")},
		"字母随机码":         {plain("p/img_deq5g43.jpg", "p"), plain("p/img_d8xq2v1.jpg", "p")},
		"同值序号（同基名异扩展名）": {plain("p/a_01.jpg", "p"), plain("p/a_01.png", "p")},
		"页级流水号":         {plain("p/00001_72019841_p0.jpg", "p"), plain("p/00002_72019841_p1.jpg", "p")},
	} {
		if g := run(files...); len(g) != 0 {
			t.Fatalf("%s：不应成群，实际 %+v", name, g)
		}
	}
}

// TestStructuralFormGroups 结构形态表驱动的结构群聚合：乙/丙/丁/戊四形态样本
// 各自成群（群键、序号原文零填充、群携带形态标识），排除样本零成群。
func TestStructuralFormGroups(t *testing.T) {
	plain := func(relPath, dirKey string) SnapFile {
		return SnapFile{RelPath: relPath, FileName: fileNameOfRel(relPath), DirRelKey: dirKey, State: snapStatePlain}
	}
	snap := &RecognitionSnapshot{Files: []SnapFile{
		// 乙 括号序号：4 成员，零填充序号原文。
		plain("乙/[くろニャン＠仕事募集中]_[100423498]_C100新刊告知_[01].jpg", "乙"),
		plain("乙/[くろニャン＠仕事募集中]_[100423498]_C100新刊告知_[02].jpg", "乙"),
		plain("乙/[くろニャン＠仕事募集中]_[100423498]_C100新刊告知_[03].jpg", "乙"),
		plain("乙/[くろニャン＠仕事募集中]_[100423498]_C100新刊告知_[04].jpg", "乙"),
		// 丙 直连序号：`]` 后直连数字，无分隔符。
		plain("丙/"+formDirectKey+"0.jpg", "丙"),
		plain("丙/"+formDirectKey+"1.jpg", "丙"),
		plain("丙/"+formDirectKey+"11.jpg", "丙"),
		// 丁 中段序号：尾部随机码各不相同，键取 page 前标题（若误取直连/尾缀
		// 形态，随机码入键即散群，成群本身即中段形态胜出的证明）。
		plain("丁/industrial_becca_page_10_by_jake__jaccobus_deq5g43.jpg", "丁"),
		plain("丁/industrial_becca_page_11_by_jake__jaccobus_d7abc12.jpg", "丁"),
		plain("丁/industrial_becca_page_16_by_jake__jaccobus_d9xyz98.jpg", "丁"),
		// 戊 尾缀数字：用户手工加尾缀的副本对成群（语义上是同图手工副本，
		// 成群可接受的既定边界）。
		plain("戊/[TsukijiTums]Finished 8$..._01.jpg", "戊"),
		plain("戊/[TsukijiTums]Finished 8$..._02.jpg", "戊"),
		plain("戊/00133_73989691_p2_1.jpg", "戊"),
		plain("戊/00133_73989691_p2_2.jpg", "戊"),

		// 排除：浏览器重名冲突的圆括号序号（末字符 `)` 零命中）。
		plain("排1/(15).jpg", "排1"),
		plain("排1/(38).jpg", "排1"),
		// 排除：DeviantArt 散图（无 `_page_N_` 中段序号，尾部随机码各不相同
		// → 直连形态键各异，各自落单）。
		plain("排2/landscape_by_jake__jaccobus_d8xq2v1.jpg", "排2"),
		plain("排2/portrait_by_jake__jaccobus_d7hk3m9.jpg", "排2"),
		// 排除：页级流水号（直连形态键含流水号 00001/00002 各异 → 天然不群；
		// 页级成群由内置规则负责）。
		plain("排3/00001_72019841_p0.jpg", "排3"),
		plain("排3/00002_72019841_p1.jpg", "排3"),

		// 直连形态的已知误群边界：无分隔符直连数字不做防误群守卫，`abc1` 与
		// `abc12` 同键 abc 成一群；误群由用户在解析面板修正处理。
		plain("边/abc1.jpg", "边"),
		plain("边/abc12.jpg", "边"),
	}}
	detectStructuralGroups(snap)

	groupByKey := make(map[string]*SnapGroup, len(snap.Groups))
	for i := range snap.Groups {
		groupByKey[snap.Groups[i].DirRelKey+"\x00"+snap.Groups[i].Key] = &snap.Groups[i]
	}
	mustGroup := func(dirKey, key string) *SnapGroup {
		g := groupByKey[dirKey+"\x00"+key]
		if g == nil {
			t.Fatalf("目录 %s 缺少键为 %q 的结构群（现有群: %+v）", dirKey, key, snap.Groups)
		}
		return g
	}

	// 乙：键=剥尾 `_[NN]` 的全前缀，序号原文保留零填充，形态标识=括号序号。
	bracket := mustGroup("乙", formBracketKey)
	if bracket.Size != 4 || bracket.RuleID != "" || bracket.FormName != "括号序号" ||
		bracket.FormKeyExpr != `^(.+?)_?\[\d{1,4}\]$` || bracket.FormSeqExpr != `\[(\d{1,4})\]$` {
		t.Fatalf("乙形态群不符：%+v", bracket)
	}
	if want := []string{"01", "02", "03", "04"}; len(bracket.Members) != 4 {
		t.Fatalf("乙形态群成员数 = %d，期望 4", len(bracket.Members))
	} else {
		for i, m := range bracket.Members {
			if m.SeqText != want[i] || m.Seq != i+1 {
				t.Fatalf("乙形态群成员 %d 序号不符：%+v（期望原文 %s）", i, m, want[i])
			}
		}
	}

	// 丙：键=直连数字前的全前缀，形态标识=直连序号。
	direct := mustGroup("丙", formDirectKey)
	if direct.Size != 3 || direct.FormName != "直连序号" ||
		direct.FormKeyExpr != `^(.+?[^\d]|[^\d])\d{1,4}$` || direct.FormSeqExpr != `(\d{1,4})$` {
		t.Fatalf("丙形态群不符：%+v", direct)
	}
	if len(direct.Members) != 3 || direct.Members[0].SeqText != "0" || direct.Members[2].SeqText != "11" {
		t.Fatalf("丙形态群成员序号不符：%+v", direct.Members)
	}

	// 丁：键=page 前标题，形态标识=中段序号（成员按集内序排列）。
	mid := mustGroup("丁", formMidTitle)
	if mid.Size != 3 || mid.FormName != "中段序号" ||
		mid.FormKeyExpr != `^(.+?)_page_` || mid.FormSeqExpr != `_page_(\d{1,4})_by_` {
		t.Fatalf("丁形态群不符：%+v", mid)
	}
	if len(mid.Members) != 3 || mid.Members[0].SeqText != "10" || mid.Members[1].SeqText != "11" || mid.Members[2].SeqText != "16" {
		t.Fatalf("丁形态群成员序号不符：%+v", mid.Members)
	}

	// 戊：两对手工副本各自成群，形态标识=尾缀数字（分隔 run 吞并 `..._`，键
	// 止于首个可成分隔段的切分点）。
	suffixSep := mustGroup("戊", "[TsukijiTums]Finished 8$")
	if suffixSep.Size != 2 || suffixSep.FormName != "尾缀数字" ||
		suffixSep.FormKeyExpr != `^(.+?)[ _\-·.．]+\d{1,4}$` || suffixSep.FormSeqExpr != `(\d{1,4})$` {
		t.Fatalf("戊形态群（手工副本）不符：%+v", suffixSep)
	}
	if len(suffixSep.Members) != 2 || suffixSep.Members[0].SeqText != "01" || suffixSep.Members[1].SeqText != "02" {
		t.Fatalf("戊形态群成员序号不符：%+v", suffixSep.Members)
	}
	if dup := mustGroup("戊", "00133_73989691_p2"); dup.Size != 2 || dup.FormName != "尾缀数字" {
		t.Fatalf("戊形态群（页级手工副本对）不符：%+v", dup)
	}

	// 边界：直连形态把 `abc1`/`abc12` 聚为同键 abc 的一群（已知误群边界，
	// 由用户在解析面板处理）。
	abc := mustGroup("边", "abc")
	if abc.Size != 2 || abc.FormName != "直连序号" {
		t.Fatalf("直连误群边界不符：%+v", abc)
	}

	// 排除样本零成群。
	if got := len(snap.Groups); got != 6 {
		t.Fatalf("结构群总数 = %d，期望 6（乙/丙/丁/戊×2/边界；排除目录零成群）：%+v", got, snap.Groups)
	}
	byPath := make(map[string]SnapFile, len(snap.Files))
	for _, f := range snap.Files {
		byPath[f.RelPath] = f
	}
	for _, rel := range []string{
		"排1/(15).jpg", "排1/(38).jpg",
		"排2/landscape_by_jake__jaccobus_d8xq2v1.jpg", "排2/portrait_by_jake__jaccobus_d7hk3m9.jpg",
		"排3/00001_72019841_p0.jpg", "排3/00002_72019841_p1.jpg",
	} {
		if p := byPath[rel]; p.GroupKey != "" || p.State != snapStatePlain {
			t.Fatalf("排除样本 %s 不应入群或升格：%+v", rel, p)
		}
	}

	// 成员侧效应：群组成员带「群组前缀=集名候选」线索并升格有线索态。
	member := byPath["乙/"+formBracketKey+"_[01].jpg"]
	if member.State != snapStateClueful || member.GroupKey != formBracketKey || member.GroupSeq != 1 {
		t.Fatalf("群组成员归属/升格不符：%+v", member)
	}
	if len(member.Clues) != 1 || member.Clues[0].Kind != clueGroupPrefix || member.Clues[0].Detail != formBracketKey {
		t.Fatalf("群组成员集名候选线索不符：%+v", member.Clues)
	}

	// 成员区间：结构群成员携带序列块区间（提取式单一事实源，乙=括号序号三块）
	if g := mustGroup("乙", formBracketKey); len(g.Members) == 0 {
		t.Fatal("乙群成员缺席")
	} else {
		els := g.Members[0].Elements
		kinds := make(map[string]int)
		for _, el := range els {
			if el.Kind != elKindSep {
				kinds[el.Kind]++
			}
		}
		if kinds[elKindAuthor] != 1 || kinds[elKindWorkId] != 1 || kinds[elKindSeq] != 1 || kinds[elKindTitle] != 3 {
			t.Fatalf("乙群成员元素类别不符（作者/作品号/公共×3/序号）：%+v（%v）", els, kinds)
		}
	}
}

// —— 结构群前置对齐与序列成员条件（规则群与结构群统一求值）—— //

// structuralCondRules 序列成员条件测试规则集：集名规则（捕获集名，群组序号
// ≥1 才产出——「仅序列成员产出」形态）与多成员规则（群组规模 ≥2 才产出常量
// 标题）。
func structuralCondRules(t *testing.T) []RuleEntry {
	t.Helper()
	num := func(v float64) *float64 { return &v }
	return []RuleEntry{
		{
			ID: "struct-cond-set", Description: "测试：仅序列成员产出集名", Source: RuleSourceManual, Enabled: true,
			Pattern: mustRegexPattern(t, `^(?P<setname>[^_]+)_(\d{1,4})\.jpg$`, []string{"setname"}),
			Extractions: []ExtractionAction{{
				Dimension: DimCollection, From: FromCapture, CaptureName: "setname",
				When: &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSeq}, Min: num(1)},
			}},
		},
		{
			ID: "struct-cond-size", Description: "测试：多成员才产出标题", Source: RuleSourceManual, Enabled: true,
			Pattern: mustRegexPattern(t, `^(?P<setname>[^_]+)_(\d{1,4})\.jpg$`, []string{"setname"}),
			Extractions: []ExtractionAction{{
				Dimension: DimTitle, From: FromConstant, Constant: "多成员作品",
				When: &CondExpr{Kind: ExprRange, Operand: &CondExpr{Kind: ExprGroupSize}, Min: num(2)},
			}},
		},
	}
}

// structuralCondFiles 序列成员条件测试文件：同目录结构群三成员 + 另一目录的
// 同形落单文件（同一条集名规则的匹配形态，目录内无同形兄弟）。
func structuralCondFiles() []ScanFile {
	return []ScanFile{
		{FileName: "路灯下的她们_01.jpg", DirNames: []string{"路灯"}, RelPath: "路灯/路灯下的她们_01.jpg"},
		{FileName: "路灯下的她们_02.jpg", DirNames: []string{"路灯"}, RelPath: "路灯/路灯下的她们_02.jpg"},
		{FileName: "路灯下的她们_03.jpg", DirNames: []string{"路灯"}, RelPath: "路灯/路灯下的她们_03.jpg"},
		{FileName: "孤行画集_07.jpg", DirNames: []string{"别处"}, RelPath: "别处/孤行画集_07.jpg"},
	}
}

// conclusionByRel 结论按相对路径索引。
func conclusionByRel(conclusions []FileConclusion) map[string]FileConclusion {
	byRel := make(map[string]FileConclusion, len(conclusions))
	for _, c := range conclusions {
		byRel[c.RelPath] = c
	}
	return byRel
}

// declKey 声明的多重集比对键（维度=值|来源）。
func declKey(d MetadataDeclaration) string {
	return string(d.Dimension) + "=" + d.Value + "|" + string(d.Source)
}

// assertSameDeclSet 断言两组声明为同一多重集。
func assertSameDeclSet(t *testing.T, label string, want, got []MetadataDeclaration) {
	t.Helper()
	seen := make(map[string]int, len(want))
	for _, d := range want {
		seen[declKey(d)]++
	}
	for _, d := range got {
		seen[declKey(d)]--
	}
	for k, count := range seen {
		if count != 0 {
			t.Fatalf("%s 声明集不一致（%s 差 %d；期望 %+v，实际 %+v）", label, k, count, want, got)
		}
	}
}

// TestStructuralGroupMemberCondition 结构群前置后的序列成员条件：结构群成员
// 的群组序号/规模操作数可取值（序号≥1 与规模≥2 的条件成立、集名与标题声明
// 产出，结论携带结构群键/序号/规模与序号原文）；同形落单文件的群组操作数取值
// 不可用——含它的区间比较一律为假（两条规则照常命中计数但不产出声明）。
func TestStructuralGroupMemberCondition(t *testing.T) {
	conclusions := MergedRecognition(structuralCondFiles(), structuralCondRules(t), nil, nil)
	byRel := conclusionByRel(conclusions)
	if len(conclusions) != 4 {
		t.Fatalf("结论数 = %d，期望 4", len(conclusions))
	}

	// 结构群成员：群组字段补位注入（无定群规则 ID）、条件成立、声明产出
	for rel, wantSeq := range map[string]int{
		"路灯/路灯下的她们_01.jpg": 1, "路灯/路灯下的她们_02.jpg": 2, "路灯/路灯下的她们_03.jpg": 3,
	} {
		c := byRel[rel]
		if c.Group == nil || c.GroupRuleID != "" || c.Group.Key != "路灯下的她们" ||
			c.Group.Seq != wantSeq || c.Group.Size != 3 || c.GroupSeqText != fmt.Sprintf("%02d", wantSeq) {
			t.Fatalf("%s 结构群补位字段不符：group=%+v seqText=%q", rel, c.Group, c.GroupSeqText)
		}
		var collection, title int
		for _, d := range c.Final {
			if d.Dimension == DimCollection && d.Value == "路灯下的她们" {
				collection++
			}
			if d.Dimension == DimTitle && d.Value == "多成员作品" {
				title++
			}
		}
		if collection != 1 || title != 1 {
			t.Fatalf("%s 序列成员条件应全部成立（集名与标题各一条声明），实际集名 %d 条、标题 %d 条（终选: %+v）", rel, collection, title, c.Final)
		}
	}

	// 同形落单文件：规则命中计数照常，群组操作数不可用 → 条件为假、零声明
	lone := byRel["别处/孤行画集_07.jpg"]
	if lone.Group != nil {
		t.Fatalf("落单文件不应有群组身份：%+v", lone.Group)
	}
	if len(lone.MatchedRuleIDs) != 2 {
		t.Fatalf("落单文件的两条规则应照常命中（计数不受条件影响），实际命中 %+v", lone.MatchedRuleIDs)
	}
	if len(lone.Final) != 0 {
		t.Fatalf("落单文件含群组操作数的比较为假，不应产出任何声明：%+v", lone.Final)
	}
}

// TestGroupFreeRulesUnaffectedByStructuralFill 无群组引用的规则零行为变化：
// 条件与动作均不引用群组操作数/群组前缀来源的规则，在结构群补位注入的合并
// 求值（批量干跑入口）与不含结构群补位的纯流水线（RunPipeline）下对同批
// 文件产出同一声明集——前置对齐只扩大群组引用规则的可表达面，不波及其余。
func TestGroupFreeRulesUnaffectedByStructuralFill(t *testing.T) {
	capture := func(id string, dim MetadataDimension, when *CondExpr) RuleEntry {
		return RuleEntry{
			ID: id, Description: "测试：无群组引用的提取", Source: RuleSourceManual, Enabled: true,
			Pattern: mustRegexPattern(t, `^(?P<setname>[^_]+)_(\d{1,4})\.jpg$`, []string{"setname"}),
			Extractions: []ExtractionAction{{
				Dimension: dim, From: FromCapture, CaptureName: "setname", When: when,
			}},
		}
	}
	// 两条规则分别声明不同维度（无条件标题 + 捕获相等条件的作者），合成层无冲突
	rules := []RuleEntry{
		capture("group-free-uncond", DimTitle, nil),
		capture("group-free-capture-eq", DimAuthor, &CondExpr{Kind: ExprEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "setname"},
			Right: &CondExpr{Kind: ExprString, Str: "路灯下的她们"}}),
	}
	files := structuralCondFiles()
	decisions, _ := RunPipeline(files, rules, nil)
	conclusions := MergedRecognition(files, rules, nil, nil)
	byRel := conclusionByRel(conclusions)
	for _, d := range decisions {
		c, ok := byRel[d.RelPath]
		if !ok {
			t.Fatalf("合并求值缺少 %s 的结论", d.RelPath)
		}
		assertSameDeclSet(t, "文件 "+d.RelPath, d.Declarations, c.Final)
		if fmt.Sprint(c.MatchedRuleIDs) != fmt.Sprint(d.MatchedRuleIDs) {
			t.Fatalf("文件 %s 命中规则不一致：%v vs %v", d.RelPath, d.MatchedRuleIDs, d.MatchedRuleIDs)
		}
		// 条件取值与群组在场与否无关：三份群成员与落单文件的捕获相等条件同判
		want := 1
		if strings.HasPrefix(d.FileName, "路灯下的她们_") {
			want = 2
		}
		if len(c.Final) != want {
			t.Fatalf("文件 %s 声明数 = %d，期望 %d（%+v）", d.RelPath, len(c.Final), want, c.Final)
		}
	}
}

// TestStructuralRecomputeMatchesBatch 单文件重算与批量干跑对同一目录结论一致：
// 重算通道以磁盘重扫的兄弟名单现场跑同一前置对齐，结构群成员身份与条件声明
// 与批量入口（每目录预计算）逐文件等价。
func TestStructuralRecomputeMatchesBatch(t *testing.T) {
	root := t.TempDir()
	rels := []string{
		"路灯/路灯下的她们_01.jpg", "路灯/路灯下的她们_02.jpg", "路灯/路灯下的她们_03.jpg",
		"别处/孤行画集_07.jpg",
	}
	entries := make([]FileEntry, 0, len(rels))
	for _, rel := range rels {
		writeTestFile(t, root+"/"+rel, "x")
		entries = append(entries, FileEntry{FullPath: root + "/" + rel, RelPath: rel})
	}
	rules := structuralCondRules(t)
	lib := BuildLibraryIndex(nil, nil)
	batch := MergedRecognition(buildScanFiles(entries), rules, lib, nil)
	byRel := conclusionByRel(batch)
	h := &LocalImportWorkFetcher{}
	for _, e := range entries {
		fp := &FilePluginData{FullPath: e.FullPath, RelPath: e.RelPath}
		recomputed, _ := h.recomputeFileDecision(fp, rules, lib)
		want := byRel[e.RelPath]
		if want.Group == nil {
			if recomputed.Group != nil {
				t.Fatalf("%s 重算不应有群组身份：%+v", e.RelPath, recomputed.Group)
			}
		} else if recomputed.Group == nil || recomputed.Group.Key != want.Group.Key ||
			recomputed.Group.Seq != want.Group.Seq || recomputed.Group.Size != want.Group.Size ||
			recomputed.GroupSeqText != want.GroupSeqText {
			t.Fatalf("%s 重算结构群身份与干跑不符：%+v/%q vs %+v/%q",
				e.RelPath, recomputed.Group, recomputed.GroupSeqText, want.Group, want.GroupSeqText)
		}
		assertSameDeclSet(t, "文件 "+e.RelPath, want.Final, recomputed.Final)
	}
}

// TestRunFullRecognitionStructuralPresentation 全量识别下结构群的快照呈现：
// 对齐判定前置到求值段后，快照组装消费结论携带的群组信息——群卡（键/规模/
// 序号原文/命中形态标识）、文件行群组键与「群组前缀=集名候选」线索、未识别
// 成员升格有线索态；异形落单文件不入群不升格。
func TestRunFullRecognitionStructuralPresentation(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	// 空格分隔形态：不落测试档案兄弟规则的下划线键形态，由结构群承接
	writeTestFile(t, root+"/路灯/路灯下的她们 01.jpg", "a")
	writeTestFile(t, root+"/路灯/路灯下的她们 02.jpg", "b")
	writeTestFile(t, root+"/路灯/路灯下的她们 03.jpg", "c")
	writeTestFile(t, root+"/路灯/孤本.jpg", "d")

	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, _ := m.SessionOf(root)
	snap := sess.Snapshot
	if len(snap.Groups) != 1 {
		t.Fatalf("序列群数量 = %d，期望 1（groups: %+v）", len(snap.Groups), snap.Groups)
	}
	g := snap.Groups[0]
	if g.DirRelKey != "路灯" || g.Key != "路灯下的她们" || g.Size != 3 || g.RuleID != "" ||
		g.FormName != "尾缀数字" || g.FormKeyExpr != `^(.+?)[ _\-·.．]+\d{1,4}$` || g.FormSeqExpr != `(\d{1,4})$` {
		t.Fatalf("结构群群卡不符: %+v", g)
	}
	if len(g.Members) != 3 {
		t.Fatalf("结构群成员数 = %d，期望 3（%+v）", len(g.Members), g.Members)
	}
	for i, mem := range g.Members {
		if wantSeq := i + 1; mem.Seq != wantSeq || mem.SeqText != fmt.Sprintf("%02d", wantSeq) {
			t.Fatalf("成员 %s 序号不符：%d/%q（期望 %d/%02d）", mem.RelPath, mem.Seq, mem.SeqText, wantSeq, wantSeq)
		}
		if len(mem.Elements) == 0 {
			t.Fatalf("成员 %s 缺少元素数组", mem.RelPath)
		}
	}
	fileByRel := make(map[string]SnapFile, len(snap.Files))
	for _, f := range snap.Files {
		fileByRel[f.RelPath] = f
	}
	member := fileByRel["路灯/路灯下的她们 01.jpg"]
	if member.State != snapStateClueful || member.GroupKey != "路灯下的她们" || member.GroupSeq != 1 {
		t.Fatalf("未识别成员文件行呈现不符：%+v", member)
	}
	if len(member.Clues) != 1 || member.Clues[0].Kind != clueGroupPrefix || member.Clues[0].Detail != "路灯下的她们" {
		t.Fatalf("未识别成员线索不符：%+v", member.Clues)
	}
	if lone := fileByRel["路灯/孤本.jpg"]; lone.State != snapStatePlain || lone.GroupKey != "" || len(lone.Clues) != 0 {
		t.Fatalf("异形落单文件不应入群或升格：%+v", lone)
	}
	if snap.Stats.TotalFiles != 4 || snap.Stats.Identified != 0 || snap.Stats.Clueful != 3 || snap.Stats.Plain != 1 || snap.Stats.GroupCount != 1 {
		t.Fatalf("汇总统计不符：%+v", snap.Stats)
	}
}

// —— 元素级内核 批次二：元素拆分基座 / 元素对齐判定 / 目录候选 / A 档库内集识别 / 候选动作 ——

// TestSplitElements 元素拆分基座：分隔 run/括号组双态/已知名保持/词内数字子段
// 与特征级类别推断（author/workId/seq/plain）；拼接还原正文（CJK 量纲根治
// 锚点——阶段0 的 TestSegProbeCJK 由本用例继承：标题括号组与直连尾缀数字都
// 是显式元素，无偏移可丢）。
func TestSplitElements(t *testing.T) {
	assert := func(base string, hints []string, want ...SnapEl) {
		t.Helper()
		got := splitFilenameElements(base, hints)
		var concat strings.Builder
		for i := range got {
			concat.WriteString(got[i].Text)
		}
		if concat.String() != base {
			t.Fatalf("%s：元素拼接不还原正文（%q）：%+v", base, concat.String(), got)
		}
		if len(got) != len(want) {
			t.Fatalf("%s：元素数 = %d，期望 %d：%+v", base, len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s：第 %d 元素不符 %+v，期望 %+v", base, i, got[i], want[i])
			}
		}
	}
	// CJK 实测文件名（用户实例）：作者/作品号/标题括号组/直连尾缀数字全显式携带。
	assert("[Isel] [92242473] [瞬間的に絡み合う]0", nil,
		SnapEl{Text: "[Isel]", Kind: "author", Shelled: true, Inner: "Isel"},
		SnapEl{Text: " ", Kind: "sep"},
		SnapEl{Text: "[92242473]", Kind: "workId", Shelled: true, Inner: "92242473"},
		SnapEl{Text: " ", Kind: "sep"},
		SnapEl{Text: "[瞬間的に絡み合う]", Kind: "plain", Shelled: true, Inner: "瞬間的に絡み合う"},
		SnapEl{Text: "0", Kind: "seq"},
	)
	// 词内数字子段（`abc1`→abc+1）与位数判类（5 位流水号 plain、8 位作品号
	// workId——宁缺勿滥口径）。
	assert("abc1", nil, SnapEl{Text: "abc", Kind: "plain"}, SnapEl{Text: "1", Kind: "seq"})
	assert("00133_73989691_p2_1", nil,
		SnapEl{Text: "00133", Kind: "plain"}, SnapEl{Text: "_", Kind: "sep"},
		SnapEl{Text: "73989691", Kind: "workId"}, SnapEl{Text: "_", Kind: "sep"},
		SnapEl{Text: "p", Kind: "plain"}, SnapEl{Text: "2", Kind: "seq"}, SnapEl{Text: "_", Kind: "sep"},
		SnapEl{Text: "1", Kind: "seq"})
	// 括号组保守性：首括号内名纯数字=作品号括号形态（无作者块）；圆括号数字
	// 不参与序号候选（浏览器重名后缀排除语义）。
	assert("[100423498]_标题_[02]", nil,
		SnapEl{Text: "[100423498]", Kind: "workId", Shelled: true, Inner: "100423498"},
		SnapEl{Text: "_", Kind: "sep"}, SnapEl{Text: "标题", Kind: "plain"},
		SnapEl{Text: "_", Kind: "sep"}, SnapEl{Text: "[02]", Kind: "seq", Shelled: true, Inner: "02"})
	assert("(15)", nil, SnapEl{Text: "(15)", Kind: "plain", Shelled: true, Inner: "15"})
	// 已知名保持：目录名提示的跨分隔符区间保持整段（jake__jaccobus 不拆）。
	assert("art_by_jake__jaccobus_d1", []string{"jake--jaccobus"},
		SnapEl{Text: "art", Kind: "plain"}, SnapEl{Text: "_", Kind: "sep"}, SnapEl{Text: "by", Kind: "plain"},
		SnapEl{Text: "_", Kind: "sep"}, SnapEl{Text: "jake__jaccobus", Kind: "plain"},
		SnapEl{Text: "_", Kind: "sep"}, SnapEl{Text: "d", Kind: "plain"}, SnapEl{Text: "1", Kind: "seq"})
	// 句点族分隔：`...` 与 `_` 聚为一个分隔 run（与形态表尾缀数字分隔类对齐）。
	assert("Finished 8$..._01", nil,
		SnapEl{Text: "Finished", Kind: "plain"}, SnapEl{Text: " ", Kind: "sep"},
		SnapEl{Text: "8", Kind: "seq"}, SnapEl{Text: "$", Kind: "plain"},
		SnapEl{Text: "..._", Kind: "sep"}, SnapEl{Text: "01", Kind: "seq"})
}

// （阶段0 的 utf16Slice/TestSegProbeCJK 已随 SnapSeg 区间退役——CJK 量纲
// 锚点由 TestSplitElements 与 TestElementAlign 的元素级断言继承：元素显式
// 携带原文文本，无偏移可丢。）

// TestDirCollectionCandidate 目录候选探测：目录名含作品号命中、单一结构群键
// 目录命中（理由「已成一集」）、剥壳目录名取内名为候选键、无信号与单文件目录
// 不出、规则定群覆盖目录不重复出（群来源已有卡）、成员=目录直接子文件全部且
// 区间现算。
func TestDirCollectionCandidate(t *testing.T) {
	plainFile := func(relPath, dirKey, name string) SnapFile {
		return SnapFile{RelPath: relPath, FileName: name, DirRelKey: dirKey, State: snapStatePlain}
	}
	snap := &RecognitionSnapshot{
		Dirs: []SnapDir{
			{RelKey: "", Name: "根", Depth: 0},
			{RelKey: "100423498", Name: "100423498", Depth: 1},
			{RelKey: "Artist[100423501]", Name: "Artist[100423501]", Depth: 1},
			{RelKey: "无信号目录", Name: "无信号目录", Depth: 1},
			{RelKey: "单文件目录", Name: "100423499", Depth: 1},
			{RelKey: "规则群目录", Name: "100423500", Depth: 1},
			{RelKey: "结构群目录", Name: "结构群目录", Depth: 1},
		},
		Files: []SnapFile{
			// 作品号目录：4 个散文件（无群归属）→ 命中
			plainFile("100423498/a.jpg", "100423498", "a.jpg"),
			plainFile("100423498/b_01.jpg", "100423498", "b_01.jpg"),
			plainFile("100423498/c_02.jpg", "100423498", "c_02.jpg"),
			plainFile("100423498/d.jpg", "100423498", "d.jpg"),
			// 剥壳目录名含作品号：候选键取内名
			plainFile("Artist[100423501]/x.jpg", "Artist[100423501]", "x.jpg"),
			plainFile("Artist[100423501]/y.jpg", "Artist[100423501]", "y.jpg"),
			// 无信号目录：不出
			plainFile("无信号目录/x.jpg", "无信号目录", "x.jpg"),
			plainFile("无信号目录/y.jpg", "无信号目录", "y.jpg"),
			// 直接子文件 <2：不出
			plainFile("单文件目录/only.jpg", "单文件目录", "only.jpg"),
			// 规则定群覆盖：不重复出（群来源已有卡）
			{RelPath: "规则群目录/g_1.jpg", FileName: "g_1.jpg", DirRelKey: "规则群目录", State: snapStatePlain, GroupKey: "g", GroupSeq: 1},
			{RelPath: "规则群目录/g_2.jpg", FileName: "g_2.jpg", DirRelKey: "规则群目录", State: snapStatePlain, GroupKey: "g", GroupSeq: 2},
			// 单一结构群键成集：出目录卡
			{RelPath: "结构群目录/散集 01.jpg", FileName: "散集 01.jpg", DirRelKey: "结构群目录", State: snapStatePlain, GroupKey: "散集", GroupSeq: 1},
			{RelPath: "结构群目录/散集 02.jpg", FileName: "散集 02.jpg", DirRelKey: "结构群目录", State: snapStatePlain, GroupKey: "散集", GroupSeq: 2},
		},
		Groups: []SnapGroup{
			{DirRelKey: "规则群目录", Key: "g", Size: 2, RuleID: "test-sibling-set"},
			{DirRelKey: "结构群目录", Key: "散集", Size: 2, FormName: "尾缀数字"},
		},
	}
	groups := detectDirGroups(snap)
	cands := dirGroupCandidates(groups)
	if len(cands) != 3 {
		t.Fatalf("目录候选 = %d，期望 3（作品号目录/剥壳目录/单一结构群目录）：%+v", len(cands), cands)
	}
	byDir := map[string]SnapCandidate{}
	for _, c := range cands {
		byDir[c.Dir] = c
	}
	// 作品号目录：理由含作品号与文件数；成员=直接子文件全部、区间现算
	c1 := byDir["100423498"]
	if c1.Source != candSourceDir || c1.Key != "100423498" || c1.Size != 4 ||
		!strings.Contains(c1.Reason, "目录名含作品号 100423498") || !strings.Contains(c1.Reason, "4 个文件") {
		t.Fatalf("作品号目录候选不符: %+v", c1)
	}
	if len(c1.Members) != 4 {
		t.Fatalf("成员应=目录直接子文件全部，实际: %+v", c1.Members)
	}
	seqText, hasSeqEl := "", false
	for _, mem := range c1.Members {
		if mem.RelPath != "100423498/b_01.jpg" {
			continue
		}
		seqText = mem.SeqText
		for _, el := range mem.Elements {
			if el.Kind == elKindSeq {
				hasSeqEl = true
			}
		}
	}
	if seqText != "01" || !hasSeqEl {
		t.Fatalf("目录候选成员元素应现算（b_01 序号 01），实际 seqText=%q hasSeqEl=%v", seqText, hasSeqEl)
	}
	// 剥壳目录：候选键取内名
	if c2 := byDir["Artist[100423501]"]; c2.Key != "100423501" || c2.Size != 2 {
		t.Fatalf("剥壳目录候选键应取内名: %+v", c2)
	}
	// 单一结构群键目录：理由「已成一集」
	if c3 := byDir["结构群目录"]; c3.Key != "结构群目录" || !strings.Contains(c3.Reason, "2 个文件已成一集") {
		t.Fatalf("单一结构群键目录候选不符: %+v", c3)
	}
}

// TestDirCandidateBareBracketKey 风险2 行为变化锚（声明11）：`[集名]` 裸括号
// 目录的集名候选键由整名改取内名——候选墙呈现变化（属改善）：键=100423502、
// 与库内集名的互证比对走内名口径（整名口径下 "[100423502]" 不等于集名
// "100423502"，互证不可能命中）。
func TestDirCandidateBareBracketKey(t *testing.T) {
	plainFile := func(relPath, dirKey, name string) SnapFile {
		return SnapFile{RelPath: relPath, FileName: name, DirRelKey: dirKey, State: snapStatePlain}
	}
	snap := &RecognitionSnapshot{
		RootPath: "G:/inner world/picture",
		Dirs: []SnapDir{
			{RelKey: "", Name: "picture", Depth: 0},
			{RelKey: "[100423502]", Name: "[100423502]", Depth: 1},
		},
		Files: []SnapFile{
			plainFile("[100423502]/无题_01.jpg", "[100423502]", "无题_01.jpg"),
			plainFile("[100423502]/无题_02.jpg", "[100423502]", "无题_02.jpg"),
		},
	}
	lib := &LibraryIndex{WorkSetNames: map[string]struct{}{"100423502": {}}}
	snap.DirGroups = detectDirGroups(snap)
	cands := buildWorkSetCandidates(snap, lib)
	if len(cands) != 1 {
		t.Fatalf("裸括号作品号目录应出 1 卡，实际 %d: %+v", len(cands), cands)
	}
	c := cands[0]
	if c.Source != candSourceDir || c.Dir != "[100423502]" || c.Key != "100423502" || c.Size != 2 {
		t.Fatalf("候选键应由整名改取内名: %+v", c)
	}
	if !c.CrossMatch {
		t.Fatalf("内名键应与库内集名全等互证: %+v", c)
	}
	if target := c.target(); target != "dir\x00[100423502]\x00100423502" {
		t.Fatalf("目标键不符: %q", target)
	}
}

// TestLibSetCandidate A 档库内集识别：候选键与库内集名全等 → 互证；候选键作品
// 号与集名内作品号唯一相等 → 既有集行 id+集名；零命中/多命中/键无作品号 →
// 留空；索引缺席零命中；注记经 buildWorkSetCandidates 落卡（群候选成员含区间）。
func TestLibSetCandidate(t *testing.T) {
	lib := &LibraryIndex{
		WorkSetNames: map[string]struct{}{
			"既有画集": {}, "100423498 C100新刊告知": {}, "100423498 别名": {},
		},
		WorkSetIDs: map[string]int64{"既有画集": 9, "100423498 C100新刊告知": 57, "100423498 别名": 88},
	}
	// 集名全等（键无作品号）→ 只出互证
	cross, id, name := matchExistingWorkSet("既有画集", lib)
	if !cross || id != 0 || name != "" {
		t.Fatalf("集名全等应只出互证: cross=%v id=%d name=%q", cross, id, name)
	}
	// 作品号零命中 → 留空
	if cross, id, name = matchExistingWorkSet("[作者]_[100423499]_标题", lib); cross || id != 0 || name != "" {
		t.Fatalf("作品号零命中应留空: cross=%v id=%d name=%q", cross, id, name)
	}
	// 作品号多命中（两集名同作品号）→ 留空
	if cross, id, name = matchExistingWorkSet("[作者]_[100423498]_标题", lib); cross || id != 0 || name != "" {
		t.Fatalf("作品号多命中应留空: cross=%v id=%d name=%q", cross, id, name)
	}
	// 作品号唯一命中 → 既有集行 id + 集名
	unique := &LibraryIndex{
		WorkSetNames: map[string]struct{}{"100423498 C100新刊告知": {}, "无关集": {}},
		WorkSetIDs:   map[string]int64{"100423498 C100新刊告知": 57},
	}
	if cross, id, name = matchExistingWorkSet("[作者]_[100423498]_标题", unique); cross || id != 57 || name != "100423498 C100新刊告知" {
		t.Fatalf("作品号唯一命中应出既有集: cross=%v id=%d name=%q", cross, id, name)
	}
	// 索引缺席 → 零命中
	if cross, id, name = matchExistingWorkSet("既有画集", nil); cross || id != 0 || name != "" {
		t.Fatalf("索引缺席应零命中: cross=%v id=%d name=%q", cross, id, name)
	}

	// 落卡：群候选键命中库内集名 → CrossMatch、成员（含区间）随卡携带
	snap := &RecognitionSnapshot{
		Dirs: []SnapDir{{RelKey: "", Name: "根", Depth: 0}, {RelKey: "序列", Name: "序列", Depth: 1}},
		Groups: []SnapGroup{{DirRelKey: "序列", Key: "既有画集", Size: 2, Members: []SnapGroupMember{
			{RelPath: "序列/a_01.jpg", Seq: 1, SeqText: "01", Elements: []SnapEl{{Text: "a"}, {Text: "_", Kind: "sep"}, {Text: "01", Kind: "seq"}}},
			{RelPath: "序列/a_02.jpg", Seq: 2, SeqText: "02"},
		}}},
	}
	cands := buildWorkSetCandidates(snap, lib)
	if len(cands) != 1 {
		t.Fatalf("群候选应出 1 卡，实际 %d", len(cands))
	}
	got := cands[0]
	if !got.CrossMatch || got.Source != candSourceGroup || got.Key != "既有画集" || got.Size != 2 {
		t.Fatalf("群候选注记不符: %+v", got)
	}
	if len(got.Members) != 2 || len(got.Members[0].Elements) != 3 {
		t.Fatalf("群候选成员应复用群成员（含区间）: %+v", got.Members)
	}
}

// TestWorkSetCandidateActions 候选动作三态：忽略 → 移出主清单进 ignored 分仓；
// 恢复 → 回主清单；确认（带既有集行 id）→ 成员逐文件写集维度赋值、终选声明
// 携带 collection、进 confirmed 分仓（带确认集名与既有 id）；已确认候选再确认
// 回可读错误。候选动作经识别刷新调度异步落快照，测试内等在途识别清零后断言
// （确定性锚点：StartRecognition 返回前同步置在途标记）。
func TestWorkSetCandidateActions(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	recognitionSampleTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	snapshotOf := func() *RecognitionSnapshot {
		t.Helper()
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		if sess.Snapshot == nil {
			t.Fatal("快照缺席")
		}
		return sess.Snapshot
	}
	// 样例树唯一候选：序列目录的规则群（键=库内作者名，A 档互证命中）
	snap := snapshotOf()
	if len(snap.Candidates) != 1 {
		t.Fatalf("候选主清单应恰 1 条，实际: %+v", snap.Candidates)
	}
	target, members := snap.Candidates[0].target(), snap.Candidates[0].Members
	if target != "group\x00序列\x00库内作者名" || !snap.Candidates[0].CrossMatch {
		t.Fatalf("候选目标键/注记不符: %q %+v", target, snap.Candidates[0])
	}
	if snap.IgnoredCandidates != nil || snap.ConfirmedCandidates != nil {
		t.Fatal("初始态分仓清单应为空")
	}

	// 候选动作触发的识别刷新在途标记清零（同步锚点后轮询）
	waitIdle := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			m.recogMu.Lock()
			idle := !m.recogRunning[root]
			m.recogMu.Unlock()
			if idle {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("候选动作触发的识别刷新超时未完成")
			}
			time.Sleep(2 * time.Millisecond)
		}
	}

	// 忽略 → 分仓（分仓卡携带原候选成员）
	if _, err := m.SetCandidateIgnored(root, target, true); err != nil {
		t.Fatalf("忽略候选失败: %v", err)
	}
	waitIdle()
	snap = snapshotOf()
	if len(snap.Candidates) != 0 || len(snap.IgnoredCandidates) != 1 {
		t.Fatalf("忽略后应移出主清单进分仓: main=%d ignored=%d", len(snap.Candidates), len(snap.IgnoredCandidates))
	}
	if snap.IgnoredCandidates[0].target() != target || len(snap.IgnoredCandidates[0].Members) != len(members) {
		t.Fatalf("分仓卡应携带原候选成员: %+v", snap.IgnoredCandidates[0])
	}

	// 恢复 → 回主清单
	if _, err := m.SetCandidateIgnored(root, target, false); err != nil {
		t.Fatalf("恢复候选失败: %v", err)
	}
	waitIdle()
	snap = snapshotOf()
	if len(snap.Candidates) != 1 || len(snap.IgnoredCandidates) != 0 {
		t.Fatalf("恢复后应回主清单: main=%d ignored=%d", len(snap.Candidates), len(snap.IgnoredCandidates))
	}

	// 确认（带既有集行 id）→ 成员赋值 + confirmed 分仓
	sess, affected, err := m.ConfirmWorkSetCandidate(root, target, "确认集名", 57)
	if err != nil || affected != len(members) {
		t.Fatalf("确认候选不符: %v %d", err, affected)
	}
	for _, mem := range members {
		if a := sess.Assignments[mem.RelPath]; a.Collection != "确认集名" {
			t.Fatalf("成员 %s 的集维度赋值未生效: %+v", mem.RelPath, a)
		}
	}
	if id := sess.ConfirmedSetIDs["确认集名"]; id != 57 {
		t.Fatalf("既有集行 id 旁路簿记不符: %d", id)
	}
	waitIdle()
	snap = snapshotOf()
	if len(snap.Candidates) != 0 || len(snap.ConfirmedCandidates) != 1 || len(snap.IgnoredCandidates) != 0 {
		t.Fatalf("确认后应进 confirmed 分仓: main=%d confirmed=%d ignored=%d",
			len(snap.Candidates), len(snap.ConfirmedCandidates), len(snap.IgnoredCandidates))
	}
	confirmed := snap.ConfirmedCandidates[0]
	if confirmed.ConfirmedSetName != "确认集名" || confirmed.ExistingSetID != 57 || !confirmed.CrossMatch {
		t.Fatalf("confirmed 卡应带确认集名与既有集行 id: %+v", confirmed)
	}
	// 成员终选声明含 collection=确认集名（赋值覆盖档案结论）且全员已识别
	byPath := map[string]SnapFile{}
	for _, f := range snap.Files {
		byPath[f.RelPath] = f
	}
	found := false
	for _, mem := range members {
		f := byPath[mem.RelPath]
		if f.State != snapStateIdentified || !f.Assigned {
			t.Fatalf("确认后成员应已识别并带赋值标记: %+v", f)
		}
		for _, d := range f.Final {
			if d.Dimension == string(DimCollection) && d.Value == "确认集名" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("成员终选声明未携带确认集名的 collection 声明")
	}

	// 已确认候选不在主清单：再确认回可读错误
	if _, _, err := m.ConfirmWorkSetCandidate(root, target, "再确认", 0); err == nil {
		t.Fatal("已确认候选再确认应回可读错误")
	}
}

// TestUnconfirmWorkSetCandidate 撤销归集（剧本2）：确认（带既有集行 id）后撤销——
// 只清成员的集维度赋值（其余维度原样保留、全维度剥空的赋值整条删除），目标移出
// confirmed 清单、既有集旁路簿记一并清理；随自动重识别候选回主清单（分仓重建按
// 会话清单）、成员终选声明不再携带 collection；目标不在已归集清单（会话已刷新/
// 结构已变）时回可读错误、状态不动。撤销动作经识别刷新调度异步落快照，测试内等
// 在途识别清零后断言（确定性锚点：StartRecognition 返回前同步置在途标记）。
func TestUnconfirmWorkSetCandidate(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	recognitionSampleTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	snapshotOf := func() *RecognitionSnapshot {
		t.Helper()
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		if sess.Snapshot == nil {
			t.Fatal("快照缺席")
		}
		return sess.Snapshot
	}
	waitIdle := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			m.recogMu.Lock()
			idle := !m.recogRunning[root]
			m.recogMu.Unlock()
			if idle {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("撤销动作触发的识别刷新超时未完成")
			}
			time.Sleep(2 * time.Millisecond)
		}
	}

	// 样例树唯一候选：序列目录的结构群（键=库内作者名）；先给首成员预置作者维度
	// 赋值（撤销清维语义的保留侧锚点）
	snap := snapshotOf()
	if len(snap.Candidates) != 1 {
		t.Fatalf("候选主清单应恰 1 条，实际: %+v", snap.Candidates)
	}
	target, members := snap.Candidates[0].target(), snap.Candidates[0].Members
	if _, err := m.SetAssignment(root, members[0].RelPath, SessionAssignment{Author: "保留作者"}); err != nil {
		t.Fatalf("预置作者维度赋值失败: %v", err)
	}
	if _, _, err := m.ConfirmWorkSetCandidate(root, target, "确认集名", 57); err != nil {
		t.Fatalf("确认候选失败: %v", err)
	}
	waitIdle()
	snap = snapshotOf()
	if len(snap.Candidates) != 0 || len(snap.ConfirmedCandidates) != 1 {
		t.Fatalf("确认后应进 confirmed 分仓: main=%d confirmed=%d",
			len(snap.Candidates), len(snap.ConfirmedCandidates))
	}
	if snap.ConfirmedCandidates[0].target() != target || len(snap.ConfirmedCandidates[0].Members) != len(members) {
		t.Fatalf("confirmed 分仓卡应携带完整成员: %+v", snap.ConfirmedCandidates[0])
	}

	// 撤销 → 只清集维度、清单移动、旁路簿记清理
	sess, affected, err := m.UnconfirmWorkSetCandidate(root, target)
	if err != nil || affected != len(members) {
		t.Fatalf("撤销归集不符: %v %d", err, affected)
	}
	if pos := slicePos(sess.ConfirmedCandidates, target); pos >= 0 {
		t.Fatalf("目标应移出 confirmed 清单: %+v", sess.ConfirmedCandidates)
	}
	if _, has := sess.ConfirmedSetIDs["确认集名"]; has {
		t.Fatal("既有集行 id 旁路簿记应一并清理")
	}
	for _, mem := range members {
		if assign := sess.Assignments[mem.RelPath]; assign.Collection != "" {
			t.Fatalf("成员 %s 的集维度赋值应清空: %+v", mem.RelPath, assign)
		}
	}
	if a := sess.Assignments[members[0].RelPath]; a.Author != "保留作者" {
		t.Fatalf("撤销只清集维度，其余维度应原样保留: %+v", a)
	}
	if _, has := sess.Assignments[members[1].RelPath]; has {
		t.Fatalf("全维度剥空的成员赋值应整条删除: %+v", sess.Assignments[members[1].RelPath])
	}

	// 随自动重识别：候选回主清单、成员终选声明不再携带 collection
	waitIdle()
	snap = snapshotOf()
	if len(snap.Candidates) != 1 || len(snap.ConfirmedCandidates) != 0 || len(snap.IgnoredCandidates) != 0 {
		t.Fatalf("撤销后候选应回主清单: main=%d confirmed=%d ignored=%d",
			len(snap.Candidates), len(snap.ConfirmedCandidates), len(snap.IgnoredCandidates))
	}
	if snap.Candidates[0].target() != target {
		t.Fatalf("回流候选目标键不符: %q（期望 %q）", snap.Candidates[0].target(), target)
	}
	byPath := map[string]SnapFile{}
	for _, f := range snap.Files {
		byPath[f.RelPath] = f
	}
	for _, mem := range members {
		for _, d := range byPath[mem.RelPath].Final {
			if d.Dimension == string(DimCollection) {
				t.Fatalf("撤销重识别后成员 %s 不应再携带 collection 声明: %+v",
					mem.RelPath, byPath[mem.RelPath].Final)
			}
		}
	}

	// 错误路径：目标不在已归集清单（撤销后重识别已完成、分仓已重建）→ 可读错误
	if _, _, err := m.UnconfirmWorkSetCandidate(root, target); err == nil {
		t.Fatal("目标不在已归集清单时撤销应回可读错误")
	}
}

// TestDirEntryOnlySnapshotConsumption 仅目录条目覆盖形态（无任何文件例外）的
// 快照消费断言（目录粒度表示·阶段3 新增锚）：目录条目供值的子树文件 Assigned
// 标记=就近解析非空（与旧展开形态「有条目」等值）、终选声明被目录条目维度覆
// 盖；无供值文件不标记；死路径判定按两类键分别落——文件键不在全量路径集、
// 目录键=目录不在快照目录树或子树无文件（空目录条目同样判死）；线视图按存储
// 原样直出目录条目（键带尾斜杠），不为被覆盖文件新造条目。
func TestDirEntryOnlySnapshotConsumption(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, map[string]SessionAssignment{
		// 唯一活赋值=目录条目（子树 3 文件全部仅由它覆盖）
		"画师目录/": {Author: "目录作者", Title: "目录标题", UpdatedAtMs: 5},
		// 死路径三形态：文件键路径不存在 / 目录键目录不在树 / 目录键子树无文件
		"不存在目录/旧文件.jpg": {Author: "死文件", UpdatedAtMs: 1},
		"不存在目录/":        {Author: "死目录", UpdatedAtMs: 2},
		"空目录/":          {Author: "空目录", UpdatedAtMs: 3},
	})
	writeTestFile(t, root+"/画师目录/pic_01.jpg", "a")
	writeTestFile(t, root+"/画师目录/pic_02.jpg", "b")
	writeTestFile(t, root+"/画师目录/嵌套/pic_01.jpg", "c")
	writeTestFile(t, root+"/无赋值/pic_01.jpg", "d")
	if err := os.MkdirAll(root+"/空目录", 0o755); err != nil {
		t.Fatalf("创建空目录失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	snap := sess.Snapshot
	byPath := make(map[string]SnapFile, len(snap.Files))
	for _, f := range snap.Files {
		byPath[f.RelPath] = f
	}
	authorOf := func(rel string) []string {
		var vals []string
		for _, d := range byPath[rel].Final {
			if d.Dimension == string(DimAuthor) {
				vals = append(vals, d.Value)
			}
		}
		return vals
	}
	// Assigned/终选声明：仅目录条目覆盖=已赋值（等值口径），author/title 维度
	// 由目录条目供值进终选
	for _, rel := range []string{
		"画师目录/pic_01.jpg", "画师目录/pic_02.jpg", "画师目录/嵌套/pic_01.jpg",
	} {
		f := byPath[rel]
		if !f.Assigned {
			t.Fatalf("%s 仅目录条目覆盖应带 assigned 标记", rel)
		}
		if got := authorOf(rel); len(got) != 1 || got[0] != "目录作者" {
			t.Fatalf("%s 终选 author = %v，期望仅 [目录作者]（目录条目供值）", rel, got)
		}
		var title string
		for _, d := range f.Final {
			if d.Dimension == string(DimTitle) {
				title = d.Value
			}
		}
		if title != "目录标题" {
			t.Fatalf("%s 终选 title = %q，期望 目录标题", rel, title)
		}
	}
	// 无供值文件：不标记、无作者声明
	if f := byPath["无赋值/pic_01.jpg"]; f.Assigned {
		t.Fatal("无供值文件不应带 assigned 标记")
	} else if got := authorOf("无赋值/pic_01.jpg"); len(got) != 0 {
		t.Fatalf("无供值文件不应有作者声明: %v", got)
	}
	// 死路径：三形态全部判死、活目录条目不判死（稳定序断言）
	wantStale := []string{"不存在目录/", "不存在目录/旧文件.jpg", "空目录/"}
	if len(snap.StaleAssignments) != len(wantStale) {
		t.Fatalf("死路径赋值报告不符: %+v", snap.StaleAssignments)
	}
	for i, key := range wantStale {
		if snap.StaleAssignments[i] != key {
			t.Fatalf("死路径赋值报告[%d] = %q，期望 %q（全量: %+v）", i, snap.StaleAssignments[i], key, snap.StaleAssignments)
		}
	}
	if snap.Stats.StaleAssignments != len(wantStale) {
		t.Fatalf("死路径计数 = %d，期望 %d", snap.Stats.StaleAssignments, len(wantStale))
	}
	// 线视图：按存储原样直出目录条目（键带尾斜杠），不为被覆盖文件新造条目
	view := decisionsViewOf(sess)
	entryByPath := make(map[string]workbenchAssignmentView, len(view.Assignments))
	for _, v := range view.Assignments {
		entryByPath[v.RelPath] = v
	}
	if entry, ok := entryByPath["画师目录/"]; !ok || entry.Author != "目录作者" {
		t.Fatalf("线视图应直出目录条目 画师目录/: %+v（在场 %v）", entry, ok)
	}
	if _, ok := entryByPath["画师目录/pic_01.jpg"]; ok {
		t.Fatal("线视图不应为仅目录条目覆盖的文件新造条目")
	}
}

// TestIncrementalReviveByAssignmentEntries 增量跳过修正的等值口径（阶段3 新增
// 锚）：mtime 未变目录被游标跳过后，赋值影响面整目录复活重算——目录条目供值
// 复活其子树全部目录（旧形态目录赋值展开为每文件条目=子树每目录都命中的等值
// 口径）、文件例外锚定其直属目录；无赋值影响面的跳过目录继续整目录复用旧结论。
func TestIncrementalReviveByAssignmentEntries(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	writeTestFile(t, root+"/目录A/f1.jpg", "a")
	writeTestFile(t, root+"/目录B/f2.jpg", "b")
	writeTestFile(t, root+"/目录C/f3.jpg", "c")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮全量识别失败: %v", err)
	}
	// 原位注入赋值（不经公开写点——不递增修订号，保持增量资格，专测跳过
	// 集修正通路）：目录A=目录条目、目录B=直属文件例外、目录C=无赋值
	sess, err := m.loadSession(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	sess.Assignments = map[string]SessionAssignment{
		"目录A/":       {Author: "目录作者", UpdatedAtMs: 2},
		"目录B/f2.jpg": {Author: "例外作者", UpdatedAtMs: 3},
	}
	if err := m.saveSession(sess); err != nil {
		t.Fatalf("注入会话赋值失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("增量识别失败: %v", err)
	}
	sess, err = m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	byPath := make(map[string]SnapFile, len(sess.Snapshot.Files))
	for _, f := range sess.Snapshot.Files {
		byPath[f.RelPath] = f
	}
	assertAuthor := func(rel, want string) {
		t.Helper()
		f := byPath[rel]
		if want == "" {
			if f.Assigned {
				t.Fatalf("%s 不应带 assigned 标记", rel)
			}
			for _, d := range f.Final {
				if d.Dimension == string(DimAuthor) {
					t.Fatalf("%s 不应有作者声明: %+v", rel, f.Final)
				}
			}
			return
		}
		if !f.Assigned {
			t.Fatalf("%s 应带 assigned 标记", rel)
		}
		var got []string
		for _, d := range f.Final {
			if d.Dimension == string(DimAuthor) {
				got = append(got, d.Value)
			}
		}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("%s 终选 author = %v，期望 [%s]", rel, got, want)
		}
	}
	// 目录A 经祖先链目录条目复活：终选被目录条目覆盖；目录B 经直属文件例外
	// 复活；目录C 无赋值影响面：继续整目录复用（无作者声明）
	assertAuthor("目录A/f1.jpg", "目录作者")
	assertAuthor("目录B/f2.jpg", "例外作者")
	assertAuthor("目录C/f3.jpg", "")
}

// —— 欠计数护栏（枚举欠计数拒覆盖）——

// undercountFixtureTree 构造欠计数护栏测试树：根 3 文件 + ArtistB 8 png +
// ArtistA/SetX 12 jpg 共 23 文件（对齐真机事故合成库形态），返回全部相对路径
// （'/' 分隔，删除模拟半可见用）。
func undercountFixtureTree(t *testing.T, root string) []string {
	t.Helper()
	rels := make([]string, 0, 23)
	for i := 1; i <= 3; i++ {
		rel := fmt.Sprintf("根文件_%02d.jpg", i)
		writeTestFile(t, root+"/"+rel, "r")
		rels = append(rels, rel)
	}
	for i := 1; i <= 8; i++ {
		rel := fmt.Sprintf("ArtistB/b_%02d.png", i)
		writeTestFile(t, root+"/"+rel, "b")
		rels = append(rels, rel)
	}
	for i := 1; i <= 12; i++ {
		rel := fmt.Sprintf("ArtistA/SetX/a_%03d.jpg", i)
		writeTestFile(t, root+"/"+rel, "a")
		rels = append(rels, rel)
	}
	return rels
}

// undercountRemoveExcept 删除 keep 之外的全部测试文件（模拟移动盘半可见：
// 枚举只能看到幸存者）。
func undercountRemoveExcept(t *testing.T, root string, rels []string, keep string) {
	t.Helper()
	for _, rel := range rels {
		if rel == keep {
			continue
		}
		if err := os.Remove(root + "/" + rel); err != nil {
			t.Fatalf("删除文件 %s 失败: %v", rel, err)
		}
	}
}

// waitUndercountRecognitionIdle 等库根识别在跑标记清零（标记在启动入口
// 返回前同步置位；终态事件先于标记清位发布，清零后事件必已可读）。
func waitUndercountRecognitionIdle(t *testing.T, m *SessionManager, root string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		m.recogMu.Lock()
		idle := !m.recogRunning[root]
		m.recogMu.Unlock()
		if idle {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("识别干跑超时未完成")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// lastUndercountDoneEvent 取库根最近一条识别终态事件并解出载荷。
func lastUndercountDoneEvent(t *testing.T, ctx *workbenchTestCtx, root string) workbenchFrontendEvent {
	t.Helper()
	events := ctx.publishedSnapshot()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].topic != workbenchTopicEvent {
			continue
		}
		var evt workbenchFrontendEvent
		if err := json.Unmarshal([]byte(events[i].data), &evt); err != nil {
			t.Fatalf("解析识别事件失败: %v", err)
		}
		if evt.Kind == workbenchEventRecognitionDone && evt.Root == root {
			return evt
		}
	}
	t.Fatalf("库根 %s 没有识别终态事件", root)
	return workbenchFrontendEvent{}
}

// undercountBlockedOf 读欠计数护栏放行簿记的当前位。
func undercountBlockedOf(m *SessionManager, root string) bool {
	m.recogMu.Lock()
	defer m.recogMu.Unlock()
	return m.undercountBlocked[root]
}

// snapshotTotalOf 读会话快照的文件计数（快照缺席即失败）。
func snapshotTotalOf(t *testing.T, m *SessionManager, root string) int {
	t.Helper()
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if sess.Snapshot == nil {
		t.Fatal("快照缺席")
	}
	return sess.Snapshot.Stats.TotalFiles
}

// TestUndercountGuardRejectsOverwrite 欠计数轮（上轮 23 文件 → 枚举 1）返回
// 护栏错误且会话快照未被覆盖：拒绝文案含两轮计数与二次点击指引，放行簿记
// 置位（任何来源的轮命中欠计数条件都拒绝）。
func TestUndercountGuardRejectsOverwrite(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	rels := undercountFixtureTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮全量识别失败: %v", err)
	}
	if got := snapshotTotalOf(t, m, root); got != 23 {
		t.Fatalf("首轮快照文件数 = %d，期望 23", got)
	}

	undercountRemoveExcept(t, root, rels, "ArtistA/SetX/a_001.jpg")
	err := m.runFullRecognition(root)
	if err == nil || !strings.Contains(err.Error(), "欠计数护栏拒绝覆盖") {
		t.Fatalf("欠计数轮应返回护栏错误，实际: %v", err)
	}
	for _, want := range []string{"23", "1", "再次点击重新识别强制覆盖"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("拒绝文案应含 %q，实际: %v", want, err)
		}
	}
	if got := snapshotTotalOf(t, m, root); got != 23 {
		t.Fatalf("被拦后快照应保全为 23 文件，实际 %d（会话被覆盖）", got)
	}
	if !undercountBlockedOf(m, root) {
		t.Fatal("护栏拒绝后放行簿记应置位")
	}
}

// TestUndercountGuardUserRetryOverrides 用户入口二次触发放行：被拦后再走
// StartRecognition（用户动作入口）——簿记被消费、护栏跳过、快照照常覆盖，
// 完成消息附注跳过说明。
func TestUndercountGuardUserRetryOverrides(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	rels := undercountFixtureTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮全量识别失败: %v", err)
	}
	undercountRemoveExcept(t, root, rels, "ArtistA/SetX/a_001.jpg")
	if err := m.runFullRecognition(root); err == nil {
		t.Fatal("欠计数轮应被护栏拒绝")
	}

	started, running, err := m.StartRecognition(root)
	if err != nil || !started || running {
		t.Fatalf("用户入口二次触发应启动新轮: started=%v running=%v err=%v", started, running, err)
	}
	waitUndercountRecognitionIdle(t, m, root)
	done := lastUndercountDoneEvent(t, ctx, root)
	if !done.Success {
		t.Fatalf("二次触发轮应放行成功，实际失败: %s", done.Message)
	}
	if !strings.Contains(done.Message, "本轮经再次触发跳过欠计数护栏") {
		t.Fatalf("完成消息应含跳过护栏附注: %s", done.Message)
	}
	if got := snapshotTotalOf(t, m, root); got != 1 {
		t.Fatalf("放行轮快照应按残缺枚举覆盖为 1 文件，实际 %d", got)
	}
	if undercountBlockedOf(m, root) {
		t.Fatal("用户入口消费后放行簿记应清位")
	}
}

// TestUndercountGuardAutoRefreshDoesNotConsumeOverride 自动链入口（刷新调度
// 路径）见簿记不消费、欠计数仍被拦：被拦后 scheduleRecognitionRefresh 启动
// 的自动轮再次被拦——快照保全、簿记仍在场。
func TestUndercountGuardAutoRefreshDoesNotConsumeOverride(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	rels := undercountFixtureTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮全量识别失败: %v", err)
	}
	undercountRemoveExcept(t, root, rels, "ArtistA/SetX/a_001.jpg")
	if err := m.runFullRecognition(root); err == nil {
		t.Fatal("欠计数轮应被护栏拒绝")
	}

	if !m.scheduleRecognitionRefresh(root) {
		t.Fatal("自动刷新轮应已启动")
	}
	waitUndercountRecognitionIdle(t, m, root)
	done := lastUndercountDoneEvent(t, ctx, root)
	if done.Success {
		t.Fatalf("自动轮见簿记不消费、欠计数应仍被拦，实际成功: %s", done.Message)
	}
	if !strings.Contains(done.Message, "欠计数护栏拒绝覆盖") {
		t.Fatalf("自动轮失败文案应为护栏拒绝: %s", done.Message)
	}
	if got := snapshotTotalOf(t, m, root); got != 23 {
		t.Fatalf("自动轮被拦后快照应保全为 23 文件，实际 %d", got)
	}
	if !undercountBlockedOf(m, root) {
		t.Fatal("自动轮不消费放行簿记，簿记应仍在场")
	}
}

// TestUndercountGuardSkippedWithoutPrevSnapshot prev 为空不设防：首轮识别
// （无既有结论可保护）即使仅 1 文件也照常完成，簿记不置位。
func TestUndercountGuardSkippedWithoutPrevSnapshot(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	writeTestFile(t, root+"/仅此一件.jpg", "x")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮识别不应设防: %v", err)
	}
	if got := snapshotTotalOf(t, m, root); got != 1 {
		t.Fatalf("首轮快照文件数 = %d，期望 1", got)
	}
	if undercountBlockedOf(m, root) {
		t.Fatal("无快照可保护的轮不应置放行簿记")
	}
}

// TestUndercountGuardModerateShrinkPasses 中等收缩（约 -30%）不拦：23 → 16
// 文件（绝对损失 7 达下限、但未少过半），照常覆盖、簿记不置位。
func TestUndercountGuardModerateShrinkPasses(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	rels := undercountFixtureTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮全量识别失败: %v", err)
	}
	for _, rel := range rels[:7] { // 根 3 + ArtistB 4，余 16（约 -30%）
		if err := os.Remove(root + "/" + rel); err != nil {
			t.Fatalf("删除文件 %s 失败: %v", rel, err)
		}
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("中等收缩不应被护栏拦截: %v", err)
	}
	if got := snapshotTotalOf(t, m, root); got != 16 {
		t.Fatalf("收缩轮快照文件数 = %d，期望 16", got)
	}
	if undercountBlockedOf(m, root) {
		t.Fatal("中等收缩轮不应置放行簿记")
	}
}

// TestApplyAssignmentToConclusionDropsAlsoRuleIDs 覆盖赋值覆盖对附属来源的
// 整体丢弃：显式维度清场替换后该维度只余赋值声明（无附属规则清单），
// 未覆盖维度的声明连同附属清单原样保留。
func TestApplyAssignmentToConclusionDropsAlsoRuleIDs(t *testing.T) {
	final := []MetadataDeclaration{
		{Dimension: DimAuthor, Value: "作者甲", Source: SourceDir, RuleID: "r1", AlsoRuleIDs: []string{"r2", "r3"}},
		{Dimension: DimTag, Value: "标签甲", Source: SourceFilename, RuleID: "r4", AlsoRuleIDs: []string{"r5"}},
	}
	got, _ := applyAssignmentToConclusion(final, nil, &SessionAssignment{Author: "修正作者"})
	var authorDecls, tagDecls []MetadataDeclaration
	for _, d := range got {
		switch d.Dimension {
		case DimAuthor:
			authorDecls = append(authorDecls, d)
		case DimTag:
			tagDecls = append(tagDecls, d)
		}
	}
	if len(authorDecls) != 1 || authorDecls[0].Source != SourceAssignment || authorDecls[0].Value != "修正作者" || len(authorDecls[0].AlsoRuleIDs) != 0 {
		t.Errorf("author 维应为无附属清单的赋值声明，实际 %+v", authorDecls)
	}
	if len(tagDecls) != 1 || tagDecls[0].Value != "标签甲" || len(tagDecls[0].AlsoRuleIDs) != 1 || tagDecls[0].AlsoRuleIDs[0] != "r5" {
		t.Errorf("未覆盖维应连同附属清单原样保留，实际 %+v", tagDecls)
	}
}

// TestConclusionKeyInsensitiveToAlsoRuleIDs 覆盖结论比较键口径：附属规则清单
// 不参与差异比较键，仅附属清单不同的两条结论键相等（差异轮零噪音）。
func TestConclusionKeyInsensitiveToAlsoRuleIDs(t *testing.T) {
	base := SnapConclusion{State: snapStateIdentified, Final: []SnapDecl{{
		Dimension: "author", Value: "作者甲", Source: "rule", RuleID: "r1",
	}}}
	withAlso := SnapConclusion{State: snapStateIdentified, Final: []SnapDecl{{
		Dimension: "author", Value: "作者甲", Source: "rule", RuleID: "r1",
		AlsoRuleIDs: []string{"r2", "r3"},
	}}}
	if conclusionKey(&base) != conclusionKey(&withAlso) {
		t.Errorf("仅附属规则清单不同的结论比较键应相等")
	}
}

// TestSnapDeclOfPassesAlsoRuleIDs 覆盖快照投影透传：声明的附属规则清单
// 原样进入紧凑形态。
func TestSnapDeclOfPassesAlsoRuleIDs(t *testing.T) {
	decl := MetadataDeclaration{
		Dimension: DimAuthor, Value: "作者甲", Source: SourceDir, RuleID: "r1",
		AlsoRuleIDs: []string{"r2"},
	}
	got := snapDeclOf(decl)
	if !reflect.DeepEqual(got.AlsoRuleIDs, []string{"r2"}) {
		t.Errorf("附属规则清单未透传，实际 %+v", got)
	}
}

// TestRecognitionDoneCarriesProfileReconcile 识别完成事件携带完成时点档案对账
// （「重识别完成后档案外变横幅不消失」缺陷锚定）：档案未被再变更与识别前被
// 外部变更后重识别两种形态，完成时点对账均为假（本轮求值所用指纹与完成时档案
// 当前指纹一致），前端据此撤销横幅；且会话指纹已随落库重捕，ActivateSession
// 亦不再提示。识别期间档案又被变更的真值路径由 TestProfileChangedSince 锚定。
func TestRecognitionDoneCarriesProfileReconcile(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	undercountFixtureTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮全量识别失败: %v", err)
	}
	done := lastUndercountDoneEvent(t, ctx, root)
	if !done.Success || done.ProfileChanged {
		t.Fatalf("档案未变更轮完成事件应为成功且对账为假: success=%v profileChanged=%v", done.Success, done.ProfileChanged)
	}

	// 外部变更档案（停库直写形态）后再识别：本轮求值已用新档案，完成时点对账
	// 仍为假——横幅同样应撤销（结果已与最新档案一致）
	store := m.store
	profile, errs := LoadProfile(store)
	if len(errs) != 0 || profile == nil {
		t.Fatalf("档案载入异常: %v %+v", errs, profile)
	}
	rule, err := testMarkerRule(RuleSourceManual, "banner-defect-fixture")
	if err != nil {
		t.Fatalf("构造外部变更规则失败: %v", err)
	}
	profile.Rules = append(profile.Rules, rule)
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("外部覆写档案失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("外部变更后重识别失败: %v", err)
	}
	done = lastUndercountDoneEvent(t, ctx, root)
	if !done.Success || done.ProfileChanged {
		t.Fatalf("外部变更后重识别轮完成事件对账应为假: success=%v profileChanged=%v", done.Success, done.ProfileChanged)
	}
	_, reconcile, err := m.ActivateSession(root)
	if err != nil {
		t.Fatalf("恢复会话失败: %v", err)
	}
	if reconcile.Changed {
		t.Fatalf("重识别落库后对账不应再提示重新识别: %+v", reconcile)
	}
}

// TestProfileChangedSince 完成时点对账的指纹比对口径：求值指纹缺席（空串）不
// 视为变更；与档案当前指纹不一致为真（识别期间档案又被变更的真值路径）；一致
// 为假。
func TestProfileChangedSince(t *testing.T) {
	store := newFakeSessionStore()
	mgr, _ := newTestManager(t, store)
	current := mgr.currentProfileDigest()
	if current == "" {
		t.Fatal("空档案的当前指纹不应为空串（口径前提）")
	}
	if mgr.profileChangedSince("") {
		t.Fatal("求值指纹缺席不应视为变更")
	}
	if !mgr.profileChangedSince("digest-mismatch") {
		t.Fatal("求值指纹与当前指纹不一致应为真")
	}
	if mgr.profileChangedSince(current) {
		t.Fatal("求值指纹与当前指纹一致应为假")
	}
}

// —— 结构匹配求值（多文件结构性匹配独立成层方案·阶段6 重写）：识别轮接线、
// 快照两清单、增量并入与并行确定性的求值侧测试锚 ——

// aggCompiledRule 为手建规则补编译模式缓存（档案载入路径会自动编译，测试内
// 直构条目须显式补齐——求值器消费 Pattern 缓存）。
func aggCompiledRule(t *testing.T, rule RuleEntry) RuleEntry {
	t.Helper()
	pat, err := CompileRuleConditions(rule.Conditions)
	if err != nil {
		t.Fatalf("编译规则 %q 条件行失败: %v", rule.ID, err)
	}
	rule.Pattern = pat
	return rule
}

// aggScanFiles 从 '/' 相对路径清单构造求值面文件（目录名按层拆分）。
func aggScanFiles(paths ...string) []ScanFile {
	files := make([]ScanFile, 0, len(paths))
	for _, p := range paths {
		parts := strings.Split(p, "/")
		files = append(files, ScanFile{
			FileName: parts[len(parts)-1],
			DirNames: parts[:len(parts)-1],
			RelPath:  p,
		})
	}
	return files
}

// aggDecisionOf 按相对路径取结论。
func aggDecisionOf(t *testing.T, decisions []FileDecision, relPath string) FileDecision {
	t.Helper()
	for i := range decisions {
		if decisions[i].RelPath == relPath {
			return decisions[i]
		}
	}
	t.Fatalf("未找到文件 %q 的结论", relPath)
	return FileDecision{}
}

// aggConclusionOf 按相对路径取合并求值结论。
func aggConclusionOf(t *testing.T, conclusions []FileConclusion, relPath string) *FileConclusion {
	t.Helper()
	for i := range conclusions {
		if conclusions[i].RelPath == relPath {
			return &conclusions[i]
		}
	}
	t.Fatalf("未找到文件 %q 的结论", relPath)
	return nil
}

// testAggTypeIndex 结构匹配锚测试的类型规约投影：video（videoMain 必含单例+
// subtitle 可选多例）与 article（document 必含+image 可选多例），另含 image
// （image 必含单例，供序列群键成组锚）。
func testAggTypeIndex() *resourceTypeIndex {
	return newResourceTypeIndex([]*sdkdto.ResourceTypeSpec{
		{ResourceType: sdkdto.ResourceTypeVideo, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleAudioTrack},
			{StoreType: contract.StoreTypeSubtitle, Min: 0, Max: 0},
		}},
		{ResourceType: sdkdto.ResourceTypeArticle, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleDocument, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleImage, Min: 0, Max: 0},
		}},
		{ResourceType: sdkdto.ResourceTypeImage, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleImage, Min: 1, Max: 1},
		}},
	})
}

// aggWorkRule 构造启用的作品规则（结构声明的求值侧形态；决策17——标识在各轨
// 的 Identity 上，调用方按新形态填；决策25——作品规则不带说明文件）。
func aggWorkRule(id, workType string, tracks []StructureTrack) RuleEntry {
	return RuleEntry{
		ID: id, Description: id, Source: RuleSourceManual, Enabled: true,
		Category:  RuleCategoryWork,
		Structure: &RuleStructure{WorkType: workType, Tracks: tracks},
	}
}

// aggWorksetRule 构造启用的作品集规则（决策20——归集依据三选一 grouping）。
func aggWorksetRule(id string, members []StructureMember, grouping *StructureGrouping, name []StructureIdentityPart) RuleEntry {
	return RuleEntry{
		ID: id, Description: id, Source: RuleSourceManual, Enabled: true,
		Category:  RuleCategoryWorkset,
		Structure: &RuleStructure{Members: members, Grouping: grouping, Name: name},
	}
}

// aggFileExtRow 构造带扩展名终结谓词的文件目标行。
func aggFileExtRow(tpl, ext string) CondxRow {
	return structureFileRow(tpl, CondxAttach{Kind: CondxAttachFileExt, Value: ext})
}

// aggStructWorksOf 求值结构清单按键索引（断言助手）。
func aggStructWorksOf(res *structureMatchResult) map[string]*structureWork {
	out := make(map[string]*structureWork, len(res.Works))
	for i := range res.Works {
		out[res.Works[i].Key] = &res.Works[i]
	}
	return out
}

// TestStructureEvalPipelineWorks 流水线求值侧的作品清单锚（旧标识等值成组正锚
// 与必含轨歧义锚的新模型对应物）：预置「视频+字幕」种子对同标识（{作品}=a）的
// 视频与多语言字幕并成一件作品（主文件=必含轨 videoMain 命中者，作品键
// f:{主文件相对路径}）；另一标识 b 的单视频成立（可选轨缺席=照常成件，不记
// 不完整）；同标识两份主文件各成一件（决策2——旧「恰一」歧义拦截的退役形态），
// 字幕两件共用；文件行注记按位落回结论（StructNote：轨名/作品键）。
func TestStructureEvalPipelineWorks(t *testing.T) {
	files := aggScanFiles("sub/a.mp4", "sub/a.mkv", "sub/a.zh.srt", "sub/a.en.srt", "sub/b.mp4")
	rules := PresetRules()
	decisions, res := RunPipelineWithTypes(files, rules, nil, testAggTypeIndex())

	works := aggStructWorksOf(res)
	if len(res.Works) != 3 {
		t.Fatalf("两份主文件各成一件+b.mp4 单文件形态应共 3 件，实际 %d（%v）", len(res.Works), works)
	}
	a1 := works[structureRuleWorkKey(presetAggVideoSubtitleID, "sub/a.mp4")]
	a2 := works[structureRuleWorkKey(presetAggVideoSubtitleID, "sub/a.mkv")]
	if a1 == nil || a2 == nil {
		t.Fatalf("同标识两份主文件应各成一件作品: %+v", res.Works)
	}
	for _, w := range []*structureWork{a1, a2} {
		if w.WorkType != sdkdto.ResourceTypeVideo || w.RuleID != presetAggVideoSubtitleID || w.Key != structureRuleWorkKey(w.RuleID, w.MainFile) {
			t.Fatalf("作品头部字段不符: %+v", *w)
		}
		if got := smTrackFiles2(w, contract.StoreTypeSubtitle); !reflect.DeepEqual(got, []string{"sub/a.zh.srt", "sub/a.en.srt"}) {
			t.Fatalf("字幕轨成员应两份共用: %v", got)
		}
		if len(w.Incomplete) != 0 {
			t.Fatalf("可选轨缺席不记不完整: %v", w.Incomplete)
		}
	}
	single := works[structureRuleWorkKey(presetAggVideoSubtitleID, "sub/b.mp4")]
	if single == nil || single.RuleID != presetAggVideoSubtitleID || single.WorkType != sdkdto.ResourceTypeVideo {
		t.Fatalf("无伴随的单视频应照常成规则作品（标识 b 独立一组）: %+v", single)
	}
	if got := smTrackFiles2(single, contract.StoreTypeSubtitle); got != nil {
		t.Fatalf("无伴随的视频不应有字幕成员: %v", got)
	}
	// 文件行注记按位落回结论：主文件=主文件轨、字幕=字幕轨、a.mkv 属两件作品。
	for _, tc := range []struct {
		rel   string
		role  string
		keysN int
	}{
		{"sub/a.mp4", sdkdto.StoreRoleVideoMain, 1},
		{"sub/a.mkv", sdkdto.StoreRoleVideoMain, 1},
		{"sub/a.zh.srt", contract.StoreTypeSubtitle, 2},
		{"sub/b.mp4", sdkdto.StoreRoleVideoMain, 1},
	} {
		d := aggDecisionOf(t, decisions, tc.rel)
		if d.StructNote.TrackRole != tc.role || len(d.StructNote.WorkKeys) != tc.keysN || !d.StructNote.InImportScope {
			t.Fatalf("%s 文件行注记不符: %+v", tc.rel, d.StructNote)
		}
	}
}

// smTrackFiles2 取作品某轨的成员相对路径（断言助手；缺轨 nil）。
func smTrackFiles2(w *structureWork, role string) []string {
	for i := range w.Tracks {
		if w.Tracks[i].Role == role {
			return w.Tracks[i].Files
		}
	}
	return nil
}

// TestStructureEvalSequenceGroupWorkset 流水线求值侧的序列群键与集锚（旧序列
// 群键成组锚与聚合+集叠加组合锚的新模型对应物；决策6——序列并组为作品的旧通道
// 退役，序列群归属只进作品集）：序列轨定群成员各自成单文件作品，作品集规则以
// 序列群键保留名为标识（行内群产物优先、库级群卡键兜底）归集成集——落单成员
// （不足成群下限）不入群卡、不入集。
func TestStructureEvalSequenceGroupWorkset(t *testing.T) {
	files := aggScanFiles("d/p_1.jpg", "d/p_2.jpg", "d/q_1.jpg")
	grouping := aggCompiledRule(t, RuleEntry{
		ID:         "grp",
		Enabled:    true,
		Conditions: []CondxRow{{Condition: &Condx{Target: CondxTargetSeq, Format: condxTpl("{公共段}_{序号}")}}},
	})
	setRule := aggWorksetRule("set-seq",
		[]StructureMember{
			{Rows: []CondxRow{aggFileExtRow(`{作品}`, ".jpg")}},
			{Rows: []CondxRow{structureSeqRow(`第{序号}话`)}},
		},
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		[]StructureIdentityPart{{Capture: "work"}})
	decisions, res := RunPipelineWithTypes(files, []RuleEntry{grouping, setRule}, nil, testAggTypeIndex())

	// 三件单文件作品照常成立（序列群归属不改变作品清单）。
	if len(res.Works) != 3 {
		t.Fatalf("三件单文件作品照常成立，实际 %d", len(res.Works))
	}
	if len(res.Worksets) != 1 {
		t.Fatalf("同群键两件应归入作品集规则的一个集，实际 %d 个集", len(res.Worksets))
	}
	set := res.Worksets[0]
	// 集名占位词 {作品} 在成员上取值互异（p_1/p_2）——组内不一致按兜底处理，
	// 集名=该组的标识取值并记「集名来自兜底」（方案·集名兜底细化）。
	if set.IdentityValue != "p" || set.Name != "p" || !set.NameFromFallback {
		t.Fatalf("集名应兜底为标识取值并记兜底: %+v", set)
	}
	if !reflect.DeepEqual(set.MemberWorkKeys, []string{"fs:d/p_1.jpg", "fs:d/p_2.jpg"}) {
		t.Fatalf("集成员不符: %v", set.MemberWorkKeys)
	}
	// 落单成员的结论不落群组键（群归属只在群卡），库级兜底索引由结论反查。
	lone := aggDecisionOf(t, decisions, "d/q_1.jpg")
	if lone.Group != nil {
		t.Fatalf("落单成员不应有群归属: %+v", lone.Group)
	}
}

// TestStructureEvalDirectoryCaptureIdentity 目录捕获标识锚（旧目录捕获成组锚的
// 新模型对应物）：轨行=目录行「{作品}」与文件行以 and 相连（目录门），目录行的
// 捕获值供标识——同目录文件共享目录捕获值并成一件作品，异目录独立成件。
func TestStructureEvalDirectoryCaptureIdentity(t *testing.T) {
	files := aggScanFiles("NovelA/a.txt", "NovelA/b.jpg", "NovelB/c.txt")
	docRows := []CondxRow{
		smDirRow2(`{作品}`),
		structureFileRow(`{作品}`, CondxAttach{Kind: CondxAttachFileExt, Value: ".txt"}),
	}
	docRows[1].Connector = "and"
	imgRows := []CondxRow{
		smDirRow2(`{作品}`),
		structureFileRow(`{作品}`, CondxAttach{Kind: CondxAttachFileExt, Value: ".jpg"}),
	}
	imgRows[1].Connector = "and"
	rule := aggWorkRule("agg-dir", sdkdto.ResourceTypeArticle,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleDocument, Rows: docRows, Identity: []StructureIdentityPart{{Capture: "work"}}},
			{Role: sdkdto.StoreRoleImage, Rows: imgRows, Identity: []StructureIdentityPart{{Capture: "work"}}},
		})
	_, res := RunPipelineWithTypes(files, []RuleEntry{rule}, nil, testAggTypeIndex())

	if len(res.Works) != 2 {
		t.Fatalf("NovelA 并一件、NovelB/c.txt 一件应共 2 件，实际 %d", len(res.Works))
	}
	w := aggStructWorksOf(res)["f:agg-dir:NovelA/a.txt"]
	if w == nil || w.WorkType != sdkdto.ResourceTypeArticle {
		t.Fatalf("同目录文件应共享目录捕获标识并成一件 article 作品: %+v", res.Works)
	}
	if got := smTrackFiles2(w, sdkdto.StoreRoleImage); !reflect.DeepEqual(got, []string{"NovelA/b.jpg"}) {
		t.Fatalf("图片轨成员不符: %v", got)
	}
	other := aggStructWorksOf(res)["f:agg-dir:NovelB/c.txt"]
	if other == nil || other.RuleID != "agg-dir" {
		t.Fatalf("异目录标识应独立成件: %+v", other)
	}
	if got := smTrackFiles2(other, sdkdto.StoreRoleImage); got != nil {
		t.Fatalf("异目录文件不应误挂: %v", got)
	}
}

// smDirRow2 构造目录目标行（测试内联助手，与 structure_matching_test.go 的
// smDirRow 同形——本文件不引用其夹具以保持两文件独立）。
func smDirRow2(tpl string) CondxRow {
	return CondxRow{Condition: &Condx{
		Target: CondxTargetDir,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
	}}
}

// TestStructureEvalScopeConstrainedTrack 作用域约束轨锚（旧作用域约束行锚的
// 新模型对应物）：轨行自身的附加条件（parentContains）限定字幕轨作用域——作
// 用域外的字幕不命中该轨行、挂不上作品，作用域内的照常并组；两目录
// 用不同标识（文件名标识等值跨目录并组——同名即同作品，作用域锚以异名隔离）。
func TestStructureEvalScopeConstrainedTrack(t *testing.T) {
	files := aggScanFiles("d1/one.mp4", "d1/one.zh.srt", "subs/two.mp4", "subs/two.en.srt")
	rule := aggWorkRule("agg-scope", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{aggFileExtRow(`{作品}`, ".mp4")}, Identity: []StructureIdentityPart{{Capture: "work"}}},
			{Role: contract.StoreTypeSubtitle, Rows: []CondxRow{structureFileRow(`{作品}.{任意}`,
				CondxAttach{Kind: CondxAttachFileExt, Value: ".srt"},
				CondxAttach{Kind: CondxAttachParentContains, Word: "subs"})},
				Identity: []StructureIdentityPart{{Capture: "work"}}},
		})
	_, res := RunPipelineWithTypes(files, []RuleEntry{rule}, nil, testAggTypeIndex())

	inScope := aggStructWorksOf(res)["f:agg-scope:subs/two.mp4"]
	if inScope == nil {
		t.Fatalf("作用域内字幕应并组（subs/two.mp4 成件）: %+v", res.Works)
	}
	if got := smTrackFiles2(inScope, contract.StoreTypeSubtitle); !reflect.DeepEqual(got, []string{"subs/two.en.srt"}) {
		t.Fatalf("作用域内字幕应挂上字幕轨: %v", got)
	}
	outScope := aggStructWorksOf(res)["f:agg-scope:d1/one.mp4"]
	if outScope == nil || len(outScope.Incomplete) != 0 {
		t.Fatalf("作用域外的视频应独立成件: %+v", outScope)
	}
	if got := smTrackFiles2(outScope, contract.StoreTypeSubtitle); got != nil {
		t.Fatalf("作用域外字幕不应挂上字幕轨: %v", got)
	}
}

// TestStructureStagePhaseAnchor 结构匹配段相位锚（旧聚合段相位锚的新模型对应
// 物）：结构匹配挂在汇流后的独立通道、与分组段同相位居其后——群归属（含定群
// 规则产出的群组分析）与元数据结论（命中规则清单与终选声明）不被结构匹配改写；
// 结构匹配只补落文件行注记，两清单随返回值交付。
func TestStructureStagePhaseAnchor(t *testing.T) {
	files := aggScanFiles("d/ep_1.mp4", "d/ep_1.zh.srt", "d/ep_2.mp4")
	grouping := aggCompiledRule(t, RuleEntry{
		ID:         "grp",
		Enabled:    true,
		Conditions: []CondxRow{{Condition: &Condx{Target: CondxTargetSeq, Format: condxTpl("{公共段}_{序号}")}}},
	})
	rules := []RuleEntry{grouping, PresetRules()[0]}

	base := MergedRecognition(files, rules, nil, nil)
	withStruct := MergedRecognition(files, rules, nil, nil)
	runStructureMatchingOnConclusions(withStruct, files, files, rules, nil, testAggTypeIndex(), nil)

	for i := range base {
		b, w := &base[i], &withStruct[i]
		if (b.Group == nil) != (w.Group == nil) {
			t.Fatalf("结构匹配段不应改写群归属的有无: %s", b.RelPath)
		}
		if b.Group != nil {
			if b.Group.Key != w.Group.Key || b.Group.Seq != w.Group.Seq || b.Group.Size != w.Group.Size {
				t.Fatalf("结构匹配段不应改写群组分析: %+v vs %+v", *b.Group, *w.Group)
			}
		}
		if !reflect.DeepEqual(b.MatchedRuleIDs, w.MatchedRuleIDs) {
			t.Fatalf("结构匹配段不应改写命中规则清单: %v vs %v", b.MatchedRuleIDs, w.MatchedRuleIDs)
		}
		if !reflect.DeepEqual(b.Final, w.Final) {
			t.Fatalf("结构匹配段不应改写终选声明: %v vs %v", b.Final, w.Final)
		}
		if b.StructNote.TrackRole != "" || len(b.StructNote.WorkKeys) != 0 {
			t.Fatalf("未经结构匹配段的结论不应带文件行注记: %s", b.RelPath)
		}
	}
	// 结构匹配段补落文件行注记：主文件=主文件轨（频道成员同权），群归属保留
	//（序列群归属只进作品集——决策6/声明14 的新形态）。
	video1 := aggConclusionOf(t, withStruct, "d/ep_1.mp4")
	if video1.StructNote.TrackRole != sdkdto.StoreRoleVideoMain || len(video1.StructNote.WorkKeys) != 1 {
		t.Fatalf("结构匹配段应补落文件行注记: %+v", video1.StructNote)
	}
	if video1.Group == nil || video1.Group.Key != "ep" {
		t.Fatalf("主文件应同时保有定群段的群归属: %+v", video1.Group)
	}
}

// TestStructureTypeDanglingAnchor 类型悬空停用+告警锚（旧类型悬空锚的新模型对
// 应物）：引用的作品类型不在注册表投影（悬空）→档案锚定停用该条目并告警；在
// 册条目不受影响；索引缺席（查询失败）时全部结构条目按悬空处理；悬空条目不求
// 值（matchStructures 跳过——锚定停用的双保险）。
func TestStructureTypeDanglingAnchor(t *testing.T) {
	profile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: PresetRules()}
	videoOnly := newResourceTypeIndex([]*sdkdto.ResourceTypeSpec{
		{ResourceType: sdkdto.ResourceTypeVideo, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleAudioTrack},
			{StoreType: contract.StoreTypeSubtitle, Min: 0, Max: 0},
		}},
	})
	warns := AnchorStructureRules(profile, videoOnly)
	if len(warns) != 1 {
		t.Fatalf("image 种子应按悬空停用告警（video 种子在册不受影响）: %v", warns)
	}
	if profile.Rules[0].Enabled != true || profile.Rules[1].Enabled != false {
		t.Fatalf("在册条目不受锚定影响、悬空条目停用: video=%v image=%v",
			profile.Rules[0].Enabled, profile.Rules[1].Enabled)
	}

	noIndex := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: PresetRules()}
	if warns := AnchorStructureRules(noIndex, nil); len(warns) != 2 {
		t.Fatalf("索引缺席时全部结构条目应按悬空停用: %d 条告警", len(warns))
	}

	// 求值跳过：悬空停用后 EffectiveRules 出局——悬空条目的轨不再产出注记与
	// 作品。范围表内的 jpg 照常回落单文件作品；a.txt 是预置说明规则（无作品类
	// 型，不悬空锚定、保持启用）的说明文件——认领不导入，不回落文档作品。
	files := aggScanFiles("w/a.txt", "w/a.jpg")
	decisions, res := RunPipelineWithTypes(files, EffectiveRules(noIndex), nil, nil)
	if len(res.Works) != 1 {
		t.Fatalf("悬空停用后仅范围表内的 jpg 成单文件作品（a.txt 被启用的说明规则认领不导入）: %+v", res.Works)
	}
	if got := aggDecisionOf(t, decisions, "w/a.jpg"); len(got.StructNote.WorkKeys) != 1 || got.StructNote.WorkKeys[0] != "fs:w/a.jpg" {
		t.Fatalf("悬空停用后 jpg 行注记应指向范围表作品: %+v", got.StructNote)
	}
	if got := aggDecisionOf(t, decisions, "w/a.txt"); len(got.StructNote.WorkKeys) != 0 || got.StructNote.InImportScope ||
		!slices.Equal(got.StructNote.NoteRuleIDs, []string{presetNoteCompanionTextID}) {
		t.Fatalf("a.txt 应为说明规则认领的说明文件（不导入）: %+v", got.StructNote)
	}
}

// TestStructurePresetSeedFirstInitToggleRestore 核对预置初始化、启停和按 ID 补缺。
func TestStructurePresetSeedFirstInitToggleRestore(t *testing.T) {
	store := newFakeProfileStore()
	seeded, err := EnsurePresetSeeded(store)
	if err != nil || !seeded {
		t.Fatalf("空档案首次初始化应写入预置种子: seeded=%v err=%v", seeded, err)
	}
	profile, errs := LoadProfile(store)
	if len(errs) != 0 || len(profile.Rules) != len(PresetRules()) {
		t.Fatalf("初始化后档案应含全部预置种子: errs=%v rules=%d", errs, len(profile.Rules))
	}
	for _, rule := range profile.Rules {
		if rule.Source != RuleSourcePreset || !rule.Enabled {
			t.Fatalf("预置种子应以预置来源启用入档: %+v", rule)
		}
	}

	// 启停生效：禁用视频种子后其轨不再产出作品。
	files := aggScanFiles("s/a.mp4", "s/a.zh.srt")
	withSeed, resWith := RunPipelineWithTypes(files, EffectiveRules(profile), nil, testAggTypeIndex())
	if w := aggStructWorksOf(resWith)[structureRuleWorkKey(presetAggVideoSubtitleID, "s/a.mp4")]; w == nil || w.RuleID != presetAggVideoSubtitleID {
		t.Fatalf("启用中的视频种子应产出作品: %+v", resWith.Works)
	}
	if d := aggDecisionOf(t, withSeed, "s/a.zh.srt"); d.StructNote.TrackRole != contract.StoreTypeSubtitle {
		t.Fatalf("字幕轨注记应在场: %+v", d.StructNote)
	}
	profile.Rules[0].Enabled = false
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("保存禁用态档案失败: %v", err)
	}
	disabled, _ := LoadProfile(store)
	_, resAfter := RunPipelineWithTypes(files, EffectiveRules(disabled), nil, testAggTypeIndex())
	// 禁用的种子不参与求值：mp4 应回落单文件作品（无规则产物、无字幕成员）。
	w := aggStructWorksOf(resAfter)["fs:s/a.mp4"]
	if w == nil || w.RuleID != "" || smTrackFiles2(w, contract.StoreTypeSubtitle) != nil {
		t.Fatalf("禁用的种子不应参与求值（回落单文件作品）: %+v", resAfter.Works)
	}

	// 补回缺席的视频种子并保留已有说明规则的改写与停用。
	for i := range disabled.Rules {
		if disabled.Rules[i].ID == presetNoteCompanionTextID {
			disabled.Rules[i].Description = "自定义说明规则"
			disabled.Rules[i].Enabled = false
			disabled.Rules[i].Structure.Notes[0].Link.SameDirectory = false
		}
	}
	trimmed := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: disabled.Rules[1:]}
	if err := SaveProfile(store, trimmed); err != nil {
		t.Fatalf("保存删减档案失败: %v", err)
	}
	added, err := RestorePresetRules(store)
	if err != nil || added != 1 {
		t.Fatalf("恢复预置应补回 1 条缺席种子: added=%d err=%v", added, err)
	}
	restored, _ := LoadProfile(store)
	if len(restored.Rules) != len(PresetRules()) {
		t.Fatalf("恢复后档案应回到全部种子: %d", len(restored.Rules))
	}

	for _, rule := range restored.Rules {
		if rule.ID == presetNoteCompanionTextID &&
			(rule.Enabled || rule.Description != "自定义说明规则" || rule.Structure.Notes[0].Link.SameDirectory) {
			t.Fatalf("恢复应保留在场说明规则的内容和停用状态: %+v", rule)
		}
	}
	if added, err := RestorePresetRules(store); err != nil || added != 0 {
		t.Fatalf("重复恢复应无缺项: added=%d err=%v", added, err)
	}

	// 已有档案不再重复初始化。
	again, err := EnsurePresetSeeded(store)
	if err != nil || again {
		t.Fatalf("已有档案不应再次初始化: again=%v err=%v", again, err)
	}
}

// TestRecognitionSnapshotV7StructRoundTrip 快照 v7 两清单读写往返+旧快照作废锚
// （v6 往返锚的新版本对应物）：结构版本=7（跨规则候选与识别——作品键=候选稳
// 定键、作品清单增每候选提取声明 Decls、冲突组与身份不可识别候选两分节）；
// 作品清单与作品集清单随快照 JSON 往返保真、文件行注记随 SnapFile.StructNote
// 保真、冲突组与未识别候选随新分节往返保真；旧版本快照（v6 形态，无新分节与
// 旧键形）读入按零值降级——版本闸门即整轮重识别。
func TestRecognitionSnapshotV7StructRoundTrip(t *testing.T) {
	if recognitionSnapshotSchemaVersion != 7 {
		t.Fatalf("快照结构版本应为 7: %d", recognitionSnapshotSchemaVersion)
	}
	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		Works: []SnapStructWork{
			{Key: "f:r1:a.mp4", RuleID: "r1", WorkType: sdkdto.ResourceTypeVideo, MainFile: "a.mp4",
				Tracks:              []SnapStructTrack{{Role: sdkdto.StoreRoleVideoMain, Files: []string{"a.mp4"}}},
				Notes:               []SnapStructNoteMembers{{Name: "说明", Files: []string{"a.txt"}, Content: []MetadataDimension{DimDescription}}},
				Incomplete:          []SnapStructIncomplete{{Role: contract.StoreTypeSubtitle, Kind: structureIncompleteMissing}},
				ThumbnailHasMembers: true,
				Decls:               []SnapDecl{{Dimension: string(DimTitle), Value: "a", Source: string(SourceFilename), RuleID: "r1"}}},
		},
		Worksets: []SnapStructWorkset{
			{RuleID: "ws", IdentityValue: "甲", Name: "甲集", NameFromFallback: true,
				MemberWorkKeys: []string{"f:r1:a.mp4"}},
		},
		Conflicts: []SnapStructConflict{
			{IdentityKey: "idk-甲", CandidateKeys: []string{"f:r1:a.mp4", "fs:a.mp4"}},
		},
		Unresolved: []SnapStructUnresolved{
			{CandidateKey: "f:r1:a.mp4", MainFile: "a.mp4", SourcePath: "C:/lib/a.mp4", Reason: "卷身份不可用"},
		},
		Files: []SnapFile{
			{RelPath: "a.mp4", FileName: "a.mp4", State: snapStateIdentified,
				StructNote: &SnapStructFileNote{WorkKeys: []string{"f:r1:a.mp4"}, TrackRole: sdkdto.StoreRoleVideoMain, InImportScope: true}},
			{RelPath: "a.zh.srt", FileName: "a.zh.srt", State: snapStatePlain,
				StructNote: &SnapStructFileNote{WorkKeys: []string{"f:r1:a.mp4"}, TrackRole: contract.StoreTypeSubtitle}},
		},
	}
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("序列化快照失败: %v", err)
	}
	var back RecognitionSnapshot
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("反序列化快照失败: %v", err)
	}
	if back.SchemaVersion != 7 || len(back.Works) != 1 || len(back.Worksets) != 1 {
		t.Fatalf("两清单应随快照往返保真: works=%d worksets=%d", len(back.Works), len(back.Worksets))
	}
	w := back.Works[0]
	if w.RuleID != "r1" || !w.ThumbnailHasMembers || len(w.Notes) != 1 || len(w.Incomplete) != 1 ||
		w.Incomplete[0].Kind != structureIncompleteMissing {
		t.Fatalf("作品清单字段应往返保真: %+v", w)
	}
	if len(w.Decls) != 1 || w.Decls[0].Dimension != string(DimTitle) || w.Decls[0].Value != "a" ||
		w.Decls[0].RuleID != "r1" {
		t.Fatalf("候选提取声明应随快照往返保真: %+v", w.Decls)
	}
	ws := back.Worksets[0]
	if ws.Name != "甲集" || !ws.NameFromFallback || !reflect.DeepEqual(ws.MemberWorkKeys, []string{"f:r1:a.mp4"}) {
		t.Fatalf("作品集清单字段应往返保真: %+v", ws)
	}
	if len(back.Conflicts) != 1 || back.Conflicts[0].IdentityKey != "idk-甲" ||
		!reflect.DeepEqual(back.Conflicts[0].CandidateKeys, []string{"f:r1:a.mp4", "fs:a.mp4"}) {
		t.Fatalf("冲突组应随快照往返保真: %+v", back.Conflicts)
	}
	if len(back.Unresolved) != 1 || back.Unresolved[0].CandidateKey != "f:r1:a.mp4" ||
		back.Unresolved[0].MainFile != "a.mp4" || back.Unresolved[0].SourcePath != "C:/lib/a.mp4" ||
		back.Unresolved[0].Reason != "卷身份不可用" {
		t.Fatalf("身份不可识别候选应随快照往返保真: %+v", back.Unresolved)
	}
	n := back.Files[1].StructNote
	if n == nil || n.TrackRole != contract.StoreTypeSubtitle || !reflect.DeepEqual(n.WorkKeys, []string{"f:r1:a.mp4"}) {
		t.Fatalf("文件行注记应随快照往返保真: %+v", back.Files[1].StructNote)
	}

	// 旧版本快照（v6 形态：无新分节、注记在册字段）读入按零值降级——新分节缺
	// 席、未知字段丢弃；版本闸门按等值守卫，非 7 即整轮重识别。
	legacyV6 := []byte(`{"schemaVersion":6,"works":[{"key":"f:a.mp4","ruleId":"r1","workType":"video","mainFile":"a.mp4"}],` +
		`"files":[{"relPath":"a.zh.srt","fileName":"a.zh.srt","state":"plain","structNote":{"trackRole":"subtitle"}}]}`)
	var old RecognitionSnapshot
	if err := json.Unmarshal(legacyV6, &old); err != nil {
		t.Fatalf("v6 快照读入失败: %v", err)
	}
	if len(old.Works) != 1 || len(old.Works[0].Decls) != 0 || len(old.Conflicts) != 0 || len(old.Unresolved) != 0 {
		t.Fatalf("v6 快照新分节应按零值降级（版本闸门作废整轮重识别）: %+v", old)
	}

	// 更早的旧版本快照（v2/v3/v4 形态，无两清单）读入按零值降级。
	legacy := []byte(`{"schemaVersion":4,"files":[{"relPath":"a.mp4","fileName":"a.mp4","state":"identified"}]}`)
	var older RecognitionSnapshot
	if err := json.Unmarshal(legacy, &older); err != nil {
		t.Fatalf("旧快照读入失败: %v", err)
	}
	if len(older.Works) != 0 || len(older.Worksets) != 0 || older.Files[0].StructNote != nil {
		t.Fatalf("旧版本快照应按零值降级（版本闸门即整轮重识别）: %+v", older)
	}
}

// TestSnapshotGroupMembersNaturalOrder 快照群卡成员自然序锚（序号自然排序的
// 呈现消费面）：字母数字序号成员（1a/1b/2/9/10 与无前缀 ova/sp）经 v4 序列
// 规则定群后，群卡成员按自然序排列——数值前缀主序（9<10，扫描字典序把 10
// 排在 1a 之前被纠正）、同前缀余文次之（1a<1b）、无前缀殿后（ova/sp 居末）。
func TestSnapshotGroupMembersNaturalOrder(t *testing.T) {
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	m := NewSessionManagerWithStore(ctx, nil, store)
	rows := []CondxRow{{Condition: &Condx{Target: CondxTargetSeq, Format: condxTpl("{公共段}_{序号}")}}}
	pat, err := CompileRuleConditions(rows)
	if err != nil {
		t.Fatalf("序列规则编译失败: %v", err)
	}
	profile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{{
		ID: "seq-natural-order", Description: "自然序定群", Source: RuleSourceManual, Enabled: true,
		Conditions: rows, Pattern: pat,
	}}}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("写入测试规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	for _, name := range []string{"集_10.png", "集_1a.png", "集_1b.png", "集_2.png", "集_9.png", "集_ova.png", "集_sp.png"} {
		writeTestFile(t, root+"/甲/"+name, name)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	snap := sess.Snapshot
	if snap == nil || len(snap.Groups) != 1 {
		t.Fatalf("应恰有一个序列群卡: %+v", snap)
	}
	g := snap.Groups[0]
	if g.RuleID != "seq-natural-order" || len(g.Members) != 7 {
		t.Fatalf("群卡形态不符: %+v", g)
	}
	want := []string{"1a", "1b", "2", "9", "10", "ova", "sp"}
	got := make([]string, 0, len(g.Members))
	for _, mem := range g.Members {
		got = append(got, mem.SeqText)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("群卡成员自然序不符: 得到 %v 期望 %v", got, want)
	}
}

// 【已随 CF 决策26/27 退役删除】TestStructureEvalCompanionRowGrouping（说明项
// 按自身行内取值挂同标识作品的混合规则并组锚）与 TestStructureEvalTrackNote
// DualIdentity（轨兼说明项的双重身份锚）——两者都建立在「说明项标识查已成立
// 作品」的旧关联方式上，随 applyNoteRule 一并退役；新语义（说明文件的正文按
// 文件间关系落为主文件上的内容声明）的场景断言由阶段2 重立。

// TestStructureSnapshotNoteMark 说明成员的快照行注记锚（旧说明成员快照标记锚的
// 新模型对应物）：说明成员的注记=作品键在场+轨名空；轨道成员注记带轨名；零值
// 注记不落键（nil）；注记随快照 JSON 往返保真。
func TestStructureSnapshotNoteMark(t *testing.T) {
	assignIdx := newAssignmentDirIndex(nil, nil)
	companion := snapFileOf(&FileConclusion{
		RelPath: "d/ep01.nfo", FileName: "ep01.nfo", DirRelKey: "d",
		StructNote: structureFileNote{RelPath: "d/ep01.nfo", WorkKeys: []string{"f:d/ep01.mp4"}},
	}, nil, assignIdx)
	if companion.StructNote == nil || !reflect.DeepEqual(companion.StructNote.WorkKeys, []string{"f:d/ep01.mp4"}) ||
		companion.StructNote.TrackRole != "" {
		t.Fatalf("说明成员的快照行注记不符（作品键在场+轨名空）: %+v", companion.StructNote)
	}
	track := snapFileOf(&FileConclusion{
		RelPath: "d/ep01.mp4", FileName: "ep01.mp4", DirRelKey: "d",
		StructNote: structureFileNote{RelPath: "d/ep01.mp4", WorkKeys: []string{"f:d/ep01.mp4"}, TrackRole: sdkdto.StoreRoleVideoMain},
	}, nil, assignIdx)
	if track.StructNote == nil || track.StructNote.TrackRole != sdkdto.StoreRoleVideoMain {
		t.Fatalf("轨道成员的注记应带轨名: %+v", track.StructNote)
	}
	data, err := json.Marshal(&RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion, Files: []SnapFile{companion},
	})
	if err != nil {
		t.Fatalf("序列化快照失败: %v", err)
	}
	var back RecognitionSnapshot
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("反序列化快照失败: %v", err)
	}
	if len(back.Files) != 1 || back.Files[0].StructNote == nil ||
		!reflect.DeepEqual(back.Files[0].StructNote.WorkKeys, []string{"f:d/ep01.mp4"}) {
		t.Fatalf("说明成员注记应随快照往返保真: %+v", back.Files[0].StructNote)
	}
	// 零值注记不落键：无作品键无轨名的注记在落档转换后为 nil（omitempty 形态）。
	if snapStructFileNoteOf(structureFileNote{}) != nil {
		t.Fatalf("零值注记应不落键（nil）")
	}
}

// TestStructureEvalPresetImageCompanionSeed 验证内建单图识别与预置说明规则。同名说明文本的正文落到 jpg（图片作品主文件）的描述；
// cover.txt 配对成功、notes.txt 配对零成——两份都是说明文件（source 模式命中）
// 认领不导入、不回落文档作品（CG：不再记未成件）。
func TestStructureEvalPresetImageCompanionSeed(t *testing.T) {
	files := aggScanFiles("img/cover.jpg", "img/cover.txt", "img/notes.txt", "另一目录/cover.jpg", "另一目录/cover.txt", "缺说明/cover.jpg")
	files[1].CompanionText = "简述：封面说明"
	files[4].CompanionText = "另一目录的说明"
	rules := PresetRules()
	conclusions := MergedRecognition(files, rules, nil, nil)
	res := runStructureMatchingOnConclusions(conclusions, files, files, rules, nil, testAggTypeIndex(), nil)
	applyNoteContentConclusions(conclusions, res, rules, nil)

	// jpg 是内建单文件识别产出的作品主文件，同名说明文本的正文落为它的描述（主导位终选）。
	cover := aggStructWorksOf(res)[structureSingleFileWorkKey("img/cover.jpg")]
	if cover == nil || cover.RuleID != "" || cover.WorkType != sdkdto.ResourceTypeImage {
		t.Fatalf("同名 jpg 应由内建单文件识别成图: %+v", res.Works)
	}
	coverConclusion := aggConclusionOf(t, conclusions, "img/cover.jpg")
	if !finalHasDecl2(coverConclusion.Final, DimDescription, "简述：封面说明", SourceContent) {
		t.Fatalf("说明文本正文应落为 jpg 的描述声明: %+v", coverConclusion.Final)
	}
	other := aggConclusionOf(t, conclusions, "另一目录/cover.jpg")
	if !finalHasDecl2(other.Final, DimDescription, "另一目录的说明", SourceContent) ||
		finalHasDecl2(other.Final, DimDescription, "简述：封面说明", SourceContent) ||
		finalHasDecl2(coverConclusion.Final, DimDescription, "另一目录的说明", SourceContent) {
		t.Fatalf("两张同名图应只读取各自目录的正文: %v / %v", coverConclusion.Final, other.Final)
	}
	missing := aggConclusionOf(t, conclusions, "缺说明/cover.jpg")
	for _, decl := range missing.Final {
		if decl.Dimension == DimDescription && decl.Source == SourceContent {
			t.Fatalf("缺少本目录说明的图片不应读取其他目录正文: %+v", missing.Final)
		}
	}
	// cover.txt 配对成功（NoteTargets=1）、notes.txt 配对零成（NoteTargets=0，
	// 解析视图注明「没有配到任何文件」的数据位）——两份都是说明文件：行注记
	// 登记说明规则、认领不导入（不回落文档作品）。
	for _, tc := range []struct {
		rel    string
		target int
	}{{"img/cover.txt", 1}, {"img/notes.txt", 0}} {
		lone := aggConclusionOf(t, conclusions, tc.rel)
		if !slices.Equal(lone.StructNote.NoteRuleIDs, []string{presetNoteCompanionTextID}) ||
			lone.StructNote.NoteTargets != tc.target {
			t.Fatalf("%s 行注记应登记说明规则与配对数 %d: %+v", tc.rel, tc.target, lone.StructNote)
		}
		if lone.StructNote.InImportScope || len(lone.StructNote.WorkKeys) != 0 {
			t.Fatalf("%s 应认领不导入（不回落文档单文件作品）: %+v", tc.rel, lone.StructNote)
		}
		if wb := aggStructWorksOf(res)[structureSingleFileWorkKey(tc.rel)]; wb != nil {
			t.Fatalf("%s 不应再回落为单文件作品: %+v", tc.rel, res.Works)
		}
	}
}

// TestStructureEvalSameDirectoryFanout 轨成员按 {所在目录} 等值挂到组内全部作
// 品的锚（说明规则的目录扇出在 CF 决策26/27 下改由关系「同一目录」承载——配
// 对求值随阶段2 接线；本锚保留轨侧语义）：同目录两件视频各成一件（决策2 多份
// 主文件各成一件），字幕按目录值挂到组内全部作品（等值挂靠以组为单位——组内
// 每件作品都记该成员）。
func TestStructureEvalSameDirectoryFanout(t *testing.T) {
	files := aggScanFiles("甲卷/a.mp4", "甲卷/a.zh.srt", "甲卷/b.mp4")
	dirIdentity := []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}
	rule := aggWorkRule("work-dir-fanout", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{aggFileExtRow(`{作品}`, ".mp4")}, Identity: dirIdentity},
			{Role: contract.StoreTypeSubtitle, Rows: []CondxRow{aggFileExtRow(`{作品}.{任意}`, ".srt")}, Identity: dirIdentity},
		})
	conclusions := MergedRecognition(files, []RuleEntry{rule}, nil, nil)
	res := runStructureMatchingOnConclusions(conclusions, files, files, []RuleEntry{rule}, nil, testAggTypeIndex(), nil)

	if len(res.Works) != 2 {
		t.Fatalf("同目录两件视频作品，实际 %d", len(res.Works))
	}
	sub := aggConclusionOf(t, conclusions, "甲卷/a.zh.srt")
	if sub.StructNote.TrackRole != contract.StoreTypeSubtitle || len(sub.StructNote.WorkKeys) != 2 {
		t.Fatalf("字幕按{所在目录}等值应挂到组内全部作品: %+v", sub.StructNote)
	}
}

// TestStructureEvalDirectoryKeysetOutScope 目录门限外的命中文件锚（旧目录绑定
// 键集锚的新模型对应物）：轨行=目录行「{集名}卷」与文件行「{作品}+扩展名」以
// and 相连——只有门内目录（甲卷）的命中文件成规则作品，门外（杂项）的命中文
// 件不入规则作品、各自回落单文件作品（在导入范围）——规则作品与范围表作品在
// 作品清单分立。
func TestStructureEvalDirectoryKeysetOutScope(t *testing.T) {
	files := aggScanFiles("甲卷/x.jpg", "杂项/y.jpg")
	rows := []CondxRow{
		smDirRow2(`{集名}卷`),
		structureFileRow(`{作品}`, CondxAttach{Kind: CondxAttachFileExt, Value: ".jpg"}),
	}
	rows[1].Connector = "and"
	// 标识占位词取目录行捕获（集名→setname：结构标识用英文组名——目录门行的
	// 捕获值即标识，门外目录的命中文件不进本规则）。
	rule := aggWorkRule("work-dir-keyset", sdkdto.ResourceTypeImage,
		[]StructureTrack{{Role: sdkdto.StoreRoleImage, Rows: rows,
			Identity: []StructureIdentityPart{{Capture: "setname"}}}})
	_, res := RunPipelineWithTypes(files, []RuleEntry{rule}, nil, testAggTypeIndex())

	if len(res.Works) != 2 {
		t.Fatalf("门内成规则作品、门外回落单文件作品应共 2 件: %+v", res.Works)
	}
	inSet := aggStructWorksOf(res)["f:work-dir-keyset:甲卷/x.jpg"]
	if inSet == nil || inSet.RuleID != "work-dir-keyset" || inSet.WorkType != sdkdto.ResourceTypeImage {
		t.Fatalf("门内目录的命中文件应按目录门成件: %+v", res.Works)
	}
	outSet := aggStructWorksOf(res)["fs:杂项/y.jpg"]
	if outSet == nil || outSet.RuleID != "" || outSet.WorkType != sdkdto.ResourceTypeImage {
		t.Fatalf("门外的命中文件应各自成单文件作品: %+v", res.Works)
	}
	if n := res.Files[1]; len(n.WorkKeys) != 1 || n.WorkKeys[0] != "fs:杂项/y.jpg" || !n.InImportScope {
		t.Fatalf("门外文件应回落单文件作品: %+v", n)
	}
}

// TestStructureIncrementalMergeCarriedWorks 增量轮两清单完整性锚（退出标准⑦
// 整库与增量结果一致的数据面基座）：两清单以完整候选组为验证单位——mtime 增量
// 轮对全量树面重导，跳过复用目录的作品由本轮匹配重新落定（成员轨逐位重验）；
// 已不在库的主文件不进清单（匹配面只含活文件）；同输入重导无重复条目。候选键
// =规则 ID＋主导文件相对路径的稳定键。
func TestStructureIncrementalMergeCarriedWorks(t *testing.T) {
	prev := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		RootPath:      "R",
		Dirs: []SnapDir{
			{RelKey: "", Name: "R", Depth: 0},
			{RelKey: "甲", Name: "甲", Depth: 1, FileCount: 2},
			{RelKey: "乙", Name: "乙", Depth: 1, FileCount: 1},
		},
		Files: []SnapFile{
			{RelPath: "甲/a.mp4", FileName: "a.mp4", DirRelKey: "甲", State: snapStateIdentified},
			{RelPath: "甲/a.srt", FileName: "a.srt", DirRelKey: "甲", State: snapStatePlain},
			{RelPath: "乙/b.mp4", FileName: "b.mp4", DirRelKey: "乙", State: snapStateIdentified},
			{RelPath: "gone/c.mp4", FileName: "c.mp4", DirRelKey: "gone", State: snapStateIdentified},
		},
		Works: []SnapStructWork{
			{Key: "f:r1:甲/a.mp4", RuleID: "r1", WorkType: sdkdto.ResourceTypeVideo, MainFile: "甲/a.mp4",
				Tracks: []SnapStructTrack{
					{Role: sdkdto.StoreRoleVideoMain, Files: []string{"甲/a.mp4"}},
					{Role: contract.StoreTypeSubtitle, Files: []string{"甲/a.srt"}},
				}, ThumbnailHasMembers: true},
			{Key: "f:r1:乙/b.mp4", RuleID: "r1", WorkType: sdkdto.ResourceTypeVideo, MainFile: "乙/b.mp4",
				Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleVideoMain, Files: []string{"乙/b.mp4"}}}},
			{Key: "f:r1:gone/c.mp4", RuleID: "r1", WorkType: sdkdto.ResourceTypeVideo, MainFile: "gone/c.mp4",
				Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleVideoMain, Files: []string{"gone/c.mp4"}}}},
		},
		Worksets: []SnapStructWorkset{
			{RuleID: "ws", IdentityValue: "集甲", Name: "集甲",
				MemberWorkKeys: []string{"f:r1:甲/a.mp4", "f:r1:乙/b.mp4"}},
		},
	}
	// 两清单以完整候选组为验证单位：mtime 增量轮对全量树面重导（不再按目录并
	// 入上轮条目）——跳过复用目录的作品由本轮匹配重新落定（成员轨逐位重验），
	// 已不在库的主文件不进清单（匹配面只含活文件）。
	rules := []RuleEntry{smWorkRule("r1", sdkdto.ResourceTypeVideo, []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()},
		{Role: contract.StoreTypeSubtitle, Rows: []CondxRow{smFileExtRow(`{作品}`, ".srt")}, Identity: smWorkIdentity()},
	})}
	enumRes := enumerateResultOfSnapshot(prev) // 全量文件清单=三件主文件+字幕
	var live []ScanFile
	for _, f := range enumRes.AllFiles {
		if f.RelPath == "gone/c.mp4" {
			continue // 死路径不再在库：真实增量轮的枚举面不含它，匹配面同口径
		}
		parts := splitRelPathForTest(f.RelPath)
		live = append(live, ScanFile{Path: "R/" + f.RelPath, FileName: parts[len(parts)-1], DirNames: parts[:len(parts)-1], RelPath: f.RelPath})
	}
	snap := &RecognitionSnapshot{SchemaVersion: recognitionSnapshotSchemaVersion}
	snap.Works = snapStructWorksOf(matchStructures(live, live, rules, nil, smTypeIndex(), nil))

	keys := make(map[string]bool, len(snap.Works))
	for _, w := range snap.Works {
		keys[w.Key] = true
	}
	// 跳过复用目录的作品在本轮清单（键=候选稳定键：规则 ID＋主导文件相对路径）。
	if !keys["f:r1:甲/a.mp4"] || !keys["f:r1:乙/b.mp4"] {
		t.Fatalf("跳过目录的作品应随全量树面重导在场: %+v", snap.Works)
	}
	// 已不在库的主文件不产生死条目。
	if keys["f:r1:gone/c.mp4"] {
		t.Fatalf("已不在库的主文件不应进清单: %+v", snap.Works)
	}
	// 甲目录作品的成员轨重验在场（字幕成员不因目录跳过而丢失）。
	for _, w := range snap.Works {
		if w.Key != "f:r1:甲/a.mp4" {
			continue
		}
		if len(w.Tracks) != 2 {
			t.Fatalf("重导条目应保真（字幕轨成员逐位重验）: %+v", w)
		}
	}
	// 同输入重导无重复条目。
	if len(snap.Works) != 2 {
		t.Fatalf("候选应恰两件（无并入无重复）: %+v", snap.Works)
	}
}

// TestRecognitionStructSnapshotFullRound 识别全景锚（退出标准②）：预置作品规则
// 全量识别后，快照作品清单与文件行注记在位（两清单为唯一来源的一半），全景投影
// 与持久快照的清单逐条全等（投影不改写持久记录）。
func TestRecognitionStructSnapshotFullRound(t *testing.T) {
	root := t.TempDir()
	store := newFakeSessionStore()
	// 注册表投影桩：预置种子的 video/subtitle 轨角色在册（缺席即悬空停用）。
	ctx := &workbenchTestCtx{store: store, resourceTypes: []*sdkdto.ResourceTypeSpec{
		{ResourceType: sdkdto.ResourceTypeVideo, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleAudioTrack},
			{StoreType: contract.StoreTypeSubtitle, Min: 0, Max: 0},
		}},
		{ResourceType: sdkdto.ResourceTypeImage, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleImage, Min: 1, Max: 1},
		}},
	}}
	m := NewSessionManagerWithStore(ctx, nil, store)
	if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: PresetRules()}); err != nil {
		t.Fatalf("写入预置规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	writeTestFile(t, root+"/剧集/ep01.mp4", "v")
	writeTestFile(t, root+"/剧集/ep01.zh.srt", "s")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	snap := mustSessionSnapshot(t, m, root)
	if len(snap.Works) != 1 || snap.Works[0].Key != "f:preset-agg-video-subtitle:剧集/ep01.mp4" ||
		snap.Works[0].WorkType != sdkdto.ResourceTypeVideo {
		t.Fatalf("识别全景应含预置作品: %+v", snap.Works)
	}
	w := snap.Works[0]
	if len(w.Tracks) != 2 || !reflect.DeepEqual(w.Tracks[1].Files, []string{"剧集/ep01.zh.srt"}) {
		t.Fatalf("作品轨成员不符: %+v", w.Tracks)
	}
	main := snapshotFileOf(snap, "剧集/ep01.mp4")
	sub := snapshotFileOf(snap, "剧集/ep01.zh.srt")
	if main == nil || main.StructNote == nil || main.StructNote.TrackRole != sdkdto.StoreRoleVideoMain ||
		!reflect.DeepEqual(main.StructNote.WorkKeys, []string{"f:preset-agg-video-subtitle:剧集/ep01.mp4"}) {
		t.Fatalf("主文件行注记不符: %+v", main.StructNote)
	}
	if sub == nil || sub.StructNote == nil || sub.StructNote.TrackRole != contract.StoreTypeSubtitle {
		t.Fatalf("字幕行注记不符: %+v", sub.StructNote)
	}
	// 全景投影的清单与持久快照逐条全等（投影不改写持久记录）。
	view := panoramaViewOf(snap)
	if !reflect.DeepEqual(view.Works, snap.Works) || !reflect.DeepEqual(view.Worksets, snap.Worksets) {
		t.Fatalf("全景投影两清单应与持久快照逐条全等")
	}
}

// TestRecognitionStructParallelDeterminism 并行确定性锚（退出标准②；识别求值
// 1 工作子与多工作子两模式互证）：同输入两模式的全量识别，快照作品清单、作品
// 集清单与文件行注记逐条深度相等（结构匹配为汇流后纯函数——并行度只作用于
// 逐文件求值相，两清单与注记不受并行度影响）。
func TestRecognitionStructParallelDeterminism(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root+"/剧集/ep01.mp4", "v")
	writeTestFile(t, root+"/剧集/ep01.zh.srt", "s")
	writeTestFile(t, root+"/剧集/ep02.mp4", "v2")

	buildFixture := func() *SessionManager {
		store := newFakeSessionStore()
		ctx := &workbenchTestCtx{store: store, resourceTypes: []*sdkdto.ResourceTypeSpec{
			{ResourceType: sdkdto.ResourceTypeVideo, Roles: []*sdkdto.StoreRoleSpec{
				{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
				{StoreType: sdkdto.StoreRoleAudioTrack},
				{StoreType: contract.StoreTypeSubtitle, Min: 0, Max: 0},
			}},
			{ResourceType: sdkdto.ResourceTypeImage, Roles: []*sdkdto.StoreRoleSpec{
				{StoreType: sdkdto.StoreRoleImage, Min: 1, Max: 1},
			}},
		}}
		m := NewSessionManagerWithStore(ctx, nil, store)
		if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: PresetRules()}); err != nil {
			t.Fatalf("写入预置规则档案失败: %v", err)
		}
		if _, err := m.CreateSession(root); err != nil {
			t.Fatalf("建立会话失败: %v", err)
		}
		return m
	}
	withEvalWorkers(t, 1)
	mA := buildFixture()
	if err := mA.runFullRecognition(root); err != nil {
		t.Fatalf("串行模式全量识别失败: %v", err)
	}
	snapA := parallelSnapOf(t, mA, root)

	withEvalWorkers(t, parallelWorkersMulti)
	mB := buildFixture()
	if err := mB.runFullRecognition(root); err != nil {
		t.Fatalf("并行模式全量识别失败: %v", err)
	}
	snapB := parallelSnapOf(t, mB, root)

	if !reflect.DeepEqual(snapA.Works, snapB.Works) || !reflect.DeepEqual(snapA.Worksets, snapB.Worksets) {
		t.Fatalf("两模式的作品清单/作品集清单应逐条深度相等:\n串行: %+v\n并行: %+v", snapA.Works, snapB.Works)
	}
	for i := range snapA.Files {
		a, b := snapA.Files[i].StructNote, snapB.Files[i].StructNote
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("两模式的文件行注记应逐条深度相等（%s）:\n串行: %+v\n并行: %+v",
				snapA.Files[i].RelPath, a, b)
		}
	}
}

// —— 伴随说明内容解析·消费面：作品级声明并入与全景投影 —— //

// TestMergeWorkDeclarations 作品级声明并入核心（主导文件终选 ∪ 成员内容声明）
// 的正反例：无冲突补位合成、同维同值去重保主导本体、同维异值挂主导待裁决
// （候选两值两来源、成员间互异同样进待裁决）、主导侧 union 多值遇内容异值
// 整维进待裁决、无成员声明零工作原样返回。
func TestMergeWorkDeclarations(t *testing.T) {
	lead := func(decls ...SnapDecl) SnapFile {
		return SnapFile{RelPath: "d/ep01.mp4", FileName: "ep01.mp4", Final: decls}
	}
	content := func(dim MetadataDimension, val, origin string) SnapDecl {
		return SnapDecl{Dimension: string(dim), Value: val, Source: string(SourceContent), OriginName: origin}
	}

	t.Run("无成员声明原样返回", func(t *testing.T) {
		l := lead(SnapDecl{Dimension: string(DimAuthor), Value: "Isel", Source: string(SourceFilename)})
		merged, conflicts := mergeWorkDeclarations(l.RelPath, l.FileName, l.Final, nil)
		if len(conflicts) != 0 || len(merged) != 1 || merged[0].Value != "Isel" {
			t.Fatalf("无成员声明应零工作原样返回: merged=%+v conflicts=%+v", merged, conflicts)
		}
	})

	t.Run("无冲突补位合成保来源标注", func(t *testing.T) {
		l := lead(SnapDecl{Dimension: string(DimAuthor), Value: "Isel", Source: string(SourceFilename)})
		member := content(DimDescription, "本字幕由个人制作", "ep01.nfo")
		member.Truncated = true
		merged, conflicts := mergeWorkDeclarations(l.RelPath, l.FileName, l.Final, []SnapDecl{member})
		if len(conflicts) != 0 || len(merged) != 2 {
			t.Fatalf("无冲突应合成两维零待裁决: merged=%+v conflicts=%+v", merged, conflicts)
		}
		desc := merged[1]
		if desc.Value != "本字幕由个人制作" || desc.Source != string(SourceContent) ||
			desc.OriginName != "ep01.nfo" || !desc.Truncated {
			t.Fatalf("补位声明应整条保真（值/来源/来源文件名/截断标注）: %+v", desc)
		}
	})

	t.Run("同维同值去重保主导本体", func(t *testing.T) {
		l := lead(SnapDecl{Dimension: string(DimAuthor), Value: "Isel", Source: string(SourceFilename)})
		member := content(DimAuthor, "Isel", "ep01.nfo")
		merged, conflicts := mergeWorkDeclarations(l.RelPath, l.FileName, l.Final, []SnapDecl{member})
		if len(conflicts) != 0 || len(merged) != 1 || merged[0].Source != string(SourceFilename) {
			t.Fatalf("同维同值应去重保主导声明本体: merged=%+v conflicts=%+v", merged, conflicts)
		}
	})

	t.Run("同维异值挂主导待裁决两值两来源", func(t *testing.T) {
		l := lead(SnapDecl{Dimension: string(DimAuthor), Value: "Isel", Source: string(SourceFilename)})
		member := content(DimAuthor, "いせる", "说明.txt")
		merged, conflicts := mergeWorkDeclarations(l.RelPath, l.FileName, l.Final, []SnapDecl{member})
		if len(merged) != 1 || merged[0].Value != "Isel" {
			t.Fatalf("冲突维并入结果应只留主导侧声明（创建按主导值落库）: %+v", merged)
		}
		if len(conflicts) != 1 || conflicts[0].RelPath != "d/ep01.mp4" || conflicts[0].Dimension != string(DimAuthor) {
			t.Fatalf("冲突应挂主导文件待裁决: %+v", conflicts)
		}
		cands := conflicts[0].Candidates
		if len(cands) != 2 || cands[0].Source != string(SourceFilename) || cands[0].Value != "Isel" ||
			cands[1].Source != string(SourceContent) || cands[1].Value != "いせる" || cands[1].OriginName != "说明.txt" {
			t.Fatalf("候选应为主导侧在前、成员侧携来源文件名的两值两来源: %+v", cands)
		}
		if !strings.Contains(conflicts[0].Reason, string(DimAuthor)) {
			t.Fatalf("冲突原因应点名维度: %q", conflicts[0].Reason)
		}
	})

	t.Run("成员间互异主导缺席同样进待裁决", func(t *testing.T) {
		members := []SnapDecl{
			content(DimDescription, "甲说明", "a.txt"),
			content(DimDescription, "乙说明", "b.txt"),
		}
		merged, conflicts := mergeWorkDeclarations("d/x.jpg", "x.jpg", nil, members)
		if len(merged) != 0 || len(conflicts) != 1 {
			t.Fatalf("主导缺席的成员互异应整维进待裁决（并入结果不含该维）: merged=%+v conflicts=%+v", merged, conflicts)
		}
		if len(conflicts[0].Candidates) != 2 || conflicts[0].Candidates[0].OriginName != "a.txt" || conflicts[0].Candidates[1].OriginName != "b.txt" {
			t.Fatalf("候选应按成员序去重保首: %+v", conflicts[0].Candidates)
		}
	})

	t.Run("主导侧多值遇内容异值整维进待裁决", func(t *testing.T) {
		l := lead(
			SnapDecl{Dimension: string(DimTag), Value: "画集", Source: string(SourceFilename)},
			SnapDecl{Dimension: string(DimTag), Value: "短篇", Source: string(SourceDir)},
		)
		merged, conflicts := mergeWorkDeclarations(l.RelPath, l.FileName, l.Final,
			[]SnapDecl{content(DimTag, "水彩", "无题.txt")})
		if len(conflicts) != 1 || conflicts[0].Dimension != string(DimTag) || len(conflicts[0].Candidates) != 3 {
			t.Fatalf("union 维度的跨文件互异应整维进待裁决（候选=主导侧+成员侧）: %+v", conflicts)
		}
		if len(merged) != 2 {
			t.Fatalf("并入结果保留主导侧该维声明本体: %+v", merged)
		}
	})
}

// TestMergeWorkDeclarationsAssignedLeadDim 主导侧已定值维度的冲突不重挂锚：
// 主导侧该维声明全为会话赋值来源（裁决/手工赋值写入、按维度覆盖）时，成员
// 内容声明互异不再进待裁决——并入只保主导值；主导侧含推导来源（未显式定值）
// 时冲突照旧挂主导文件。
func TestMergeWorkDeclarationsAssignedLeadDim(t *testing.T) {
	content := func(val string) SnapDecl {
		return SnapDecl{Dimension: string(DimAuthor), Value: val, Source: string(SourceContent)}
	}
	assigned := SnapDecl{Dimension: string(DimAuthor), Value: "いせる", Source: string(SourceAssignment)}
	derived := SnapDecl{Dimension: string(DimAuthor), Value: "Isel", Source: string(SourceFilename)}

	merged, conflicts := mergeWorkDeclarations("d/cover.jpg", "cover.jpg",
		[]SnapDecl{assigned}, []SnapDecl{content("别的取值")})
	if len(conflicts) != 0 || len(merged) != 1 || merged[0].Source != string(SourceAssignment) {
		t.Fatalf("已定值维度不应重挂待裁决（并入只保主导赋值声明）: merged=%+v conflicts=%+v", merged, conflicts)
	}

	merged, conflicts = mergeWorkDeclarations("d/cover.jpg", "cover.jpg",
		[]SnapDecl{derived}, []SnapDecl{content("いける")})
	if len(conflicts) != 1 || len(merged) != 1 || merged[0].Value != "Isel" {
		t.Fatalf("主导侧推导来源的互异冲突应照旧挂待裁决: merged=%+v conflicts=%+v", merged, conflicts)
	}

	_, conflicts = mergeWorkDeclarations("d/cover.jpg", "cover.jpg",
		[]SnapDecl{assigned, derived}, []SnapDecl{content("第三值")})
	if len(conflicts) != 1 {
		t.Fatalf("主导侧赋值与推导混居（未全显式定值）冲突应照旧: conflicts=%+v", conflicts)
	}
}

// TestPrevContentDeclarationsRecovery 上轮快照的内容声明复原：终选内容声明
// 与待裁决候选中的内容声明并集复原（两面按维度互斥），推导侧候选不带、截断
// 与规则出处随声明保真；无上轮快照复原为空。
func TestPrevContentDeclarationsRecovery(t *testing.T) {
	if got := prevContentDeclarations(nil); got != nil {
		t.Fatalf("无上轮快照应复原为空: %+v", got)
	}
	prev := &RecognitionSnapshot{
		Files: []SnapFile{
			{RelPath: "a.txt", Final: []SnapDecl{
				{Dimension: string(DimDescription), Value: "说明正文", Source: string(SourceContent), Truncated: true, RuleID: "r1"},
				{Dimension: string(DimAuthor), Value: "推导作者", Source: string(SourceFilename)},
			}},
		},
		Pending: []SnapPending{{RelPath: "b.txt", Dimension: string(DimTitle), Candidates: []SnapDecl{
			{Dimension: string(DimTitle), Value: "文件名推导标题", Source: string(SourceFilename)},
			{Dimension: string(DimTitle), Value: "正文标题", Source: string(SourceContent), RuleID: "r2"},
		}}},
	}
	got := prevContentDeclarations(prev)
	if len(got) != 2 {
		t.Fatalf("复原面应恰两个文件: %+v", got)
	}
	a := got["a.txt"]
	if len(a) != 1 || a[0].Dimension != DimDescription || a[0].Value != "说明正文" ||
		!a[0].Truncated || a[0].RuleID != "r1" || a[0].Source != SourceContent {
		t.Fatalf("终选内容声明应整条复原（截断/规则出处随行）: %+v", a)
	}
	b := got["b.txt"]
	if len(b) != 1 || b[0].Value != "正文标题" || b[0].RuleID != "r2" {
		t.Fatalf("待裁决候选中的内容声明应复原、推导侧候选不带: %+v", b)
	}
}

// workMergeConflictRules 跨文件并入冲突的规则组（CF 决策26/27·决策3 语义重造
// ——主文件主导位、成员轨候补位）：同名 mp4+srt 组成 video 作品；两条说明规则
// 各把一份说明文本的正文配到主导（mp4）与候补（srt）上，内容去向=作者；主导文
// 件另有常量作者规则（推导侧取值）。
func workMergeConflictRules(t *testing.T) []RuleEntry {
	t.Helper()
	extRow := func(tpl, ext string) CondxRow {
		return structureFileRow(tpl, CondxAttach{Kind: CondxAttachFileExt, Value: ext})
	}
	noteRule := func(id string, targetExt, sourceTpl string) RuleEntry {
		return RuleEntry{
			ID: id, Description: "测试：说明文本配 " + targetExt, Source: RuleSourceManual, Enabled: true,
			Category: RuleCategoryNote,
			Structure: &RuleStructure{
				Notes: []StructureNote{{
					Name:   "说明",
					Target: &StructureNotePattern{Rows: []CondxRow{extRow(`{作品}`, targetExt)}},
					Source: &StructureNotePattern{Rows: []CondxRow{extRow(sourceTpl, ".txt")}},
					Link: &StructureNoteLink{Equal: []StructureNoteLinkPair{{
						Target: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
						Source: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
					}}},
					Content: []MetadataDimension{DimAuthor},
				}},
			},
		}
	}
	return []RuleEntry{
		{
			ID: "merge-agg", Description: "测试：视频作品（主+字幕）",
			Source: RuleSourceManual, Enabled: true,
			Category: RuleCategoryWork,
			Structure: &RuleStructure{
				WorkType: sdkdto.ResourceTypeVideo,
				Tracks: []StructureTrack{
					{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{extRow(`{作品}`, ".mp4")},
						Identity: []StructureIdentityPart{{Capture: "work"}}},
					{Role: contract.StoreTypeSubtitle, Rows: []CondxRow{extRow(`{作品}`, ".srt")},
						Identity: []StructureIdentityPart{{Capture: "work"}}},
				},
			},
		},
		// 两份说明文本同名异后缀段（基名 cover.lead / cover.cand——模板去扩展名
		// 匹配基名，{作品} 段仍取 cover 与主/字幕轨同名等值）。
		noteRule("merge-note-lead", ".mp4", `{作品}.lead`),
		noteRule("merge-note-cand", ".srt", `{作品}.cand`),
		{
			ID: "merge-lead-author", Description: "测试：主导文件常量作者",
			Source: RuleSourceManual, Enabled: true,
			Pattern:     mustRegexPattern(t, `^cover\.mp4$`, nil),
			Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromConstant, Constant: "Isel"}},
		},
	}
}

// videoTypeSpec 视频类型的注册表投影（主文件必含单例+字幕轨）。
func videoTypeSpec() *sdkdto.ResourceTypeSpec {
	return &sdkdto.ResourceTypeSpec{
		ResourceType: sdkdto.ResourceTypeVideo,
		Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleAudioTrack},
			{StoreType: contract.StoreTypeSubtitle},
		},
	}
}

// newWorkMergeConflictSession 跨文件并入冲突会话环境（CF 决策3 语义）：主导
// mp4 的作者维=常量 Isel ∪ 内容 いせる（说明规则 merge-note-lead 配 cover.lead.txt），
// 候补字幕 srt 的作者维=内容 第三值（说明规则 merge-note-cand 配 cover.cand.txt）
// ——主导与候补互异，冲突只在全景投影呈现；返回完成首轮全量识别的管理器与库根。
func newWorkMergeConflictSession(t *testing.T) (*SessionManager, string) {
	t.Helper()
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store, resourceTypes: []*sdkdto.ResourceTypeSpec{videoTypeSpec()}}
	m := NewSessionManagerWithStore(ctx, nil, store)
	if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: workMergeConflictRules(t)}); err != nil {
		t.Fatalf("写入规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	writeTestFile(t, root+"/cover.mp4", "video")
	writeTestFile(t, root+"/cover.srt", "sub")
	writeTestFile(t, root+"/cover.lead.txt", "いせる")
	writeTestFile(t, root+"/cover.cand.txt", "第三值")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	return m, root
}

// TestAdjudicateWorkMergeConflictPickMember 聚合作品级并入冲突的裁决链（点选
// 成员侧候补声明值）：冲突只在全景投影呈现（持久快照待裁决清单不含），裁决按
// 投影层同址寻址不被拒；点选写入会话赋值，赋值增量重算轮后终选更新为所选
// 值、投影冲突消散、成员轨的候补内容声明保持在场；清除赋值后主导侧回推导值、
// 互异冲突随投影复现。
func TestAdjudicateWorkMergeConflictPickMember(t *testing.T) {
	m, root := newWorkMergeConflictSession(t)

	snap := mustSessionSnapshot(t, m, root)
	if len(snap.Pending) != 0 {
		t.Fatalf("文件级待裁决应为空（并入冲突只在投影层）: %+v", snap.Pending)
	}
	lead := snapshotFileOf(snap, "cover.mp4")
	if lead == nil || !finalHasDecl(lead, DimAuthor, "Isel", SourceConstant) {
		t.Fatalf("主导文件应含常量作者声明: %+v", lead)
	}
	// 决策3 终选/候补正位：主导 mp4 的内容声明（いせる）在其终选主导位；字幕
	// srt 的候补声明（第三值）留在成员文件上，不入主导终选。
	if !finalHasDecl(lead, DimAuthor, "いせる", SourceContent) {
		t.Fatalf("主导文件应含配对求值的内容作者声明（主导位终选）: %+v", lead)
	}
	member := snapshotFileOf(snap, "cover.srt")
	if member == nil || !finalHasDecl(member, DimAuthor, "第三值", SourceContent) ||
		member.StructNote == nil || member.StructNote.TrackRole != contract.StoreTypeSubtitle {
		t.Fatalf("字幕成员应携带候补内容作者声明: %+v %+v", member, member.StructNote)
	}
	overview := panoramaOverviewViewOf(snap)
	var item *SnapPending
	for i := range overview.Pending {
		if overview.Pending[i].RelPath == "cover.mp4" && overview.Pending[i].Dimension == string(DimAuthor) {
			item = &overview.Pending[i]
		}
	}
	if item == nil || len(item.Candidates) != 3 ||
		item.Candidates[0].Value != "Isel" || item.Candidates[1].Value != "いせる" || item.Candidates[2].Value != "第三值" {
		t.Fatalf("投影层应含主导作者并入冲突（主导两值在前、候补殿后）: %+v", item)
	}

	before := assignIncrementalTaken.Load()
	_, view, started, err := m.ApplyAdjudication(root, "cover.mp4", DimAuthor, adjudicationInput{
		Mode: adjudicateModePick, PickIndex: 2,
	})
	if err != nil {
		t.Fatalf("投影层并入冲突的裁决不应被拒: %v", err)
	}
	if !started {
		t.Fatalf("裁决后应排定识别刷新")
	}
	if view == nil || view.Author != "第三值" {
		t.Fatalf("裁决回执应为赋值呈现（author=第三值）: %+v", view)
	}
	sess := waitIncrementalRoundLanded(t, m, root)
	if got := assignIncrementalTaken.Load(); got < before+1 {
		t.Fatalf("裁决触发的刷新轮应走赋值增量: %d → %d", before, got)
	}
	lead = snapshotFileOf(sess.Snapshot, "cover.mp4")
	if !finalHasDecl(lead, DimAuthor, "第三值", SourceAssignment) || len(lead.PendingDims) != 0 {
		t.Fatalf("增量轮后主导终选应为裁决值且无待裁决维: %+v", lead)
	}
	member = snapshotFileOf(sess.Snapshot, "cover.srt")
	if !finalHasDecl(member, DimAuthor, "第三值", SourceContent) {
		t.Fatalf("增量轮后成员的候补内容声明应在场（上轮快照复原）: %+v", member)
	}
	for _, p := range panoramaOverviewViewOf(sess.Snapshot).Pending {
		if p.RelPath == "cover.mp4" && p.Dimension == string(DimAuthor) {
			t.Fatalf("取值一致后投影冲突应消散: %+v", p)
		}
	}

	// 清除赋值：主导侧回推导值，互异冲突随投影复现（可再改）
	if _, _, err := m.ApplyAssignment(root, "cover.mp4", SessionAssignment{}); err != nil {
		t.Fatalf("清除赋值失败: %v", err)
	}
	sess = waitIncrementalRoundLanded(t, m, root)
	found := false
	for _, p := range panoramaOverviewViewOf(sess.Snapshot).Pending {
		if p.RelPath == "cover.mp4" && p.Dimension == string(DimAuthor) {
			found = true
		}
	}
	if !found {
		t.Fatal("清除赋值后互异冲突应随推导值复现")
	}
}

// TestAdjudicateWorkMergeConflictPickLeadValue 点选主导侧候选值（两键等权）：
// 裁决写入会话赋值后主导该维为赋值声明（用户显式定值），并入不再重挂待裁决
// ——终选与投影主导行保持所选值；成员轨的候补内容声明照常在场。
func TestAdjudicateWorkMergeConflictPickLeadValue(t *testing.T) {
	m, root := newWorkMergeConflictSession(t)

	if _, _, _, err := m.ApplyAdjudication(root, "cover.mp4", DimAuthor, adjudicationInput{
		Mode: adjudicateModePick, PickIndex: 0,
	}); err != nil {
		t.Fatalf("点选主导侧候选值不应被拒: %v", err)
	}
	sess := waitIncrementalRoundLanded(t, m, root)
	lead := snapshotFileOf(sess.Snapshot, "cover.mp4")
	if !finalHasDecl(lead, DimAuthor, "Isel", SourceAssignment) || len(lead.PendingDims) != 0 {
		t.Fatalf("主导终选应为所选裁决值: %+v", lead)
	}
	if member := snapshotFileOf(sess.Snapshot, "cover.srt"); member == nil ||
		!finalHasDecl(member, DimAuthor, "第三值", SourceContent) {
		t.Fatalf("成员候补内容声明应在场: %+v", member)
	}
	for _, p := range panoramaOverviewViewOf(sess.Snapshot).Pending {
		if p.RelPath == "cover.mp4" && p.Dimension == string(DimAuthor) {
			t.Fatalf("显式定值维度的并入冲突不应重挂: %+v", p)
		}
	}
	view := panoramaViewOf(sess.Snapshot)
	vlead := snapshotFileOf(&view, "cover.mp4")
	if vlead == nil || !finalHasDecl(vlead, DimAuthor, "Isel", SourceAssignment) {
		t.Fatalf("投影主导行应保持所选值（冲突不双呈）: %+v", vlead)
	}
}

// TestAssignmentIncrementalContentDeclarationEquivalence 内容声明复原的赋值
// 增量等值锚：内容绑定产出声明在库时，赋值保存触发的增量重算轮与整库全量
// 重识别两侧快照逐字节全等（等值锚契约同 TestAssignmentIncrementalEquivalenceBins）
// ——复原面=上轮快照终选与待裁决候选的内容声明，差异轮零噪音。
func TestAssignmentIncrementalContentDeclarationEquivalence(t *testing.T) {
	root := t.TempDir()
	m0, ctx := newRecognitionFixture(t, root, nil)
	ctx.resourceTypes = []*sdkdto.ResourceTypeSpec{videoTypeSpec()}
	recognitionSampleTree(t, root)
	writeTestFile(t, root+"/cover.mp4", "video")
	writeTestFile(t, root+"/cover.srt", "sub")
	writeTestFile(t, root+"/cover.lead.txt", "いせる")
	writeTestFile(t, root+"/cover.cand.txt", "第三值")
	profile, errs := LoadProfile(m0.store)
	if len(errs) > 0 || profile == nil {
		t.Fatalf("载入规则档案失败: %v", errs)
	}
	profile.Rules = append(profile.Rules, workMergeConflictRules(t)...)
	if err := SaveProfile(m0.store, profile); err != nil {
		t.Fatalf("写入规则档案失败: %v", err)
	}
	if err := m0.runFullRecognition(root); err != nil {
		t.Fatalf("基准首轮识别失败: %v", err)
	}
	// 基准锚：成员轨的候补内容声明在场（复原面非空——防空转）
	if f := snapshotFileOf(mustSessionSnapshot(t, m0, root), "cover.srt"); f == nil ||
		!finalHasDecl(f, DimAuthor, "第三值", SourceContent) {
		t.Fatalf("基准快照应含成员轨的候补内容声明: %+v", f)
	}
	h := &assignIncrementalHarness{root: root}
	h.fast = NewSessionManagerWithStore(ctx, nil, cloneFakeStore(m0.store))
	h.full = NewSessionManagerWithStore(ctx, nil, cloneFakeStore(m0.store))
	for _, m := range []*SessionManager{h.fast, h.full} {
		warmAssignmentIncremental(t, m, root)
	}
	act := func(t *testing.T, m *SessionManager, root string) {
		if _, err := m.SetAssignment(root, "cover.mp4", SessionAssignment{Author: "いせる"}); err != nil {
			t.Fatalf("写入赋值失败: %v", err)
		}
		if err := m.runFullRecognition(root); err != nil {
			t.Fatalf("重识别失败: %v", err)
		}
	}
	before := assignIncrementalTaken.Load()
	act(t, h.fast, h.root)
	if got := assignIncrementalTaken.Load(); got < before+1 {
		t.Fatalf("增量侧应命中快分支: %d → %d", before, got)
	}
	fastCap := captureAssignIncremental(t, h.fast, h.root)
	restore := assignIncrementalDisabled
	assignIncrementalDisabled = true
	act(t, h.full, h.root)
	assignIncrementalDisabled = restore
	fullCap := captureAssignIncremental(t, h.full, h.root)
	assertAssignIncrementalEqual(t, "内容声明复原", fastCap, fullCap, []string{"cover.mp4"})
}

// companionProjectionSnap 全景投影测试快照（CF 决策3/26/27 语义重造）：结构作
// 品「主导+字幕轨」——主导 mp4 的终选自带配对求值的内容声明（主导位：描述来自
// 说明文本；作者维=常量推导，与字幕成员的候补内容声明互异）；说明文本两份
// （行注记登记说明规则：一份已配对、一份拒读态游标、一份未采集游标缺位）+
// 独立落单文件。
func companionProjectionSnap() *RecognitionSnapshot {
	videoKey := "f:inner/ep01.mp4"
	content := func(dim MetadataDimension, val string) SnapDecl {
		return SnapDecl{Dimension: string(dim), Value: val, Source: string(SourceContent)}
	}
	return &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion,
		Works: []SnapStructWork{{
			Key: videoKey, WorkType: sdkdto.ResourceTypeVideo, MainFile: "inner/ep01.mp4",
			Tracks: []SnapStructTrack{
				{Role: sdkdto.StoreRoleVideoMain, Files: []string{"inner/ep01.mp4"}},
				{Role: contract.StoreTypeSubtitle, Files: []string{"inner/ep01.zh.srt"}},
			},
		}},
		Files: []SnapFile{
			{RelPath: "inner/ep01.mp4", FileName: "ep01.mp4", DirRelKey: "inner", State: snapStateIdentified,
				Final: []SnapDecl{
					{Dimension: string(DimAuthor), Value: "Isel", Source: string(SourceFilename)},
					{Dimension: string(DimTitle), Value: "inner world", Source: string(SourceFilename)},
					content(DimDescription, "本字幕由个人制作，仅供学习交流"),
				},
				StructNote: &SnapStructFileNote{WorkKeys: []string{videoKey}, TrackRole: sdkdto.StoreRoleVideoMain, InImportScope: true}},
			{RelPath: "inner/ep01.zh.srt", FileName: "ep01.zh.srt", DirRelKey: "inner", State: snapStatePlain,
				Final:      []SnapDecl{content(DimAuthor, "いせる")},
				StructNote: &SnapStructFileNote{WorkKeys: []string{videoKey}, TrackRole: contract.StoreTypeSubtitle, InImportScope: true}},
			{RelPath: "inner/ep01.nfo", FileName: "ep01.nfo", DirRelKey: "inner", State: snapStatePlain,
				StructNote:  &SnapStructFileNote{NoteRuleIDs: []string{"note-x"}, NoteTargets: 1, InImportScope: false},
				ContentSize: 5, ContentModTime: 1700000000000000000},
			{RelPath: "inner/ep01.bin", FileName: "ep01.bin", DirRelKey: "inner", State: snapStatePlain,
				StructNote:  &SnapStructFileNote{NoteRuleIDs: []string{"note-x"}, NoteTargets: 1, InImportScope: false},
				ContentSize: 99, ContentModTime: 1700000000000000000},
			{RelPath: "inner/ep02.nfo", FileName: "ep02.nfo", DirRelKey: "inner", State: snapStatePlain,
				StructNote: &SnapStructFileNote{NoteRuleIDs: []string{"note-x"}, NoteTargets: 0, InImportScope: false}},
			{RelPath: "落单/readme.txt", FileName: "readme.txt", DirRelKey: "落单", State: snapStatePlain},
		},
	}
}

// TestPanoramaWorkMergeProjection 全景投影的作品级并入与说明文件数据位（CF 决
// 策3/26/27 语义）：主文件自己的内容声明在其终选主导位（配对求值落位——描述
// 在终选、来源=内容）；成员轨候补声明并入（冲突维移出终选并落待裁决维度标记、
// 候选=主导在前候补殿后、来源成员文件名随候选）；说明文件行附内容采集状态位
// （未采集可辨、采集过不带）；overview 待裁决清单追加并入冲突明细（挂主导文
// 件、两值两来源）；files 分节逐页拼接与全量投影逐条全等；持久快照记录不被投
// 影改写。
func TestPanoramaWorkMergeProjection(t *testing.T) {
	snap := companionProjectionSnap()
	view := panoramaViewOf(snap)

	filesByRel := make(map[string]SnapFile, len(view.Files))
	for _, f := range view.Files {
		filesByRel[f.RelPath] = f
	}
	lead := filesByRel["inner/ep01.mp4"]
	if lead.Final == nil {
		t.Fatalf("主导文件投影应含终选声明: %+v", lead)
	}
	// 决策3 主导位：主文件自己的内容描述声明在终选（来源=内容，配对求值落位）；
	// 冲突维度：作者移出终选呈现（主导常量推导 vs 字幕候补内容声明）、落待裁
	// 决维度标记；无冲突既有维度照旧
	var desc, title, author *SnapDecl
	for i := range lead.Final {
		switch lead.Final[i].Dimension {
		case string(DimDescription):
			desc = &lead.Final[i]
		case string(DimTitle):
			title = &lead.Final[i]
		case string(DimAuthor):
			author = &lead.Final[i]
		}
	}
	if desc == nil || desc.Source != string(SourceContent) || desc.Value != "本字幕由个人制作，仅供学习交流" {
		t.Fatalf("主文件的内容描述声明应在终选主导位（来源=内容）: %+v", desc)
	}
	if title == nil || title.Value != "inner world" {
		t.Fatalf("无冲突既有维度应照旧在场: %+v", title)
	}
	if author != nil {
		t.Fatalf("冲突维度应移出终选呈现（既有待裁决口径不双呈值）: %+v", author)
	}
	if len(lead.PendingDims) != 1 || lead.PendingDims[0] != string(DimAuthor) {
		t.Fatalf("冲突维度应落主导文件待裁决维度标记: %+v", lead.PendingDims)
	}
	// 说明文件行状态位：采集过不带（细分归主文件声明面）、无游标标未采集
	if s := filesByRel["inner/ep01.nfo"].ContentState; s != "" {
		t.Fatalf("采集过的说明文件不应带采集状态位: %q", s)
	}
	if s := filesByRel["inner/ep01.bin"].ContentState; s != "" {
		t.Fatalf("采集过（含拒读）的说明文件细分归主文件声明面，行不带状态位: %q", s)
	}
	if s := filesByRel["inner/ep02.nfo"].ContentState; s != snapCompanionContentUncollected {
		t.Fatalf("无游标应标未采集态: %q", s)
	}
	// 非说明文件不带状态位
	if s := filesByRel["inner/ep01.zh.srt"].ContentState; s != "" {
		t.Fatalf("轨道成员不应带采集状态位: %q", s)
	}
	// 持久快照不被投影改写（并入只发生在投影层）
	if raw := snap.Files[0]; len(raw.PendingDims) != 0 ||
		len(raw.Final) != 3 || raw.Final[1].Dimension != string(DimTitle) {
		t.Fatalf("持久快照的主导文件记录不应被投影改写: %+v", raw)
	}

	// overview 待裁决清单追加并入冲突明细（挂主导文件、主导在前候补殿后两值两
	// 来源——候补候选带来源成员文件名）
	overview := panoramaOverviewViewOf(snap)
	found := false
	for _, p := range overview.Pending {
		if p.RelPath == "inner/ep01.mp4" && p.Dimension == string(DimAuthor) {
			found = true
			if len(p.Candidates) != 2 || p.Candidates[0].Value != "Isel" || p.Candidates[1].Value != "いせる" ||
				p.Candidates[1].OriginName != "ep01.zh.srt" {
				t.Fatalf("并入冲突候选应为主导在前、候补殿后（来源成员文件名随候选）: %+v", p.Candidates)
			}
		}
	}
	if !found {
		t.Fatalf("overview 待裁决清单应含并入冲突明细: %+v", overview.Pending)
	}

	// files 分节逐页拼接与全量投影逐条全等（并入与状态位在两路径同一实现）
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	injectSessionSnapshot(t, m, root, snap)
	var paged []SnapFile
	cursor := ""
	for page := 0; ; page++ {
		m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
			Seq: int64(300 + page), Action: workbenchActionGetPanorama, Root: root,
			Section: panoramaSectionFiles, Cursor: cursor, PageSizeHint: 2,
		}))
		resp := ctx.lastResponse(t)
		if !resp.OK || resp.Panorama == nil || resp.Page == nil {
			t.Fatalf("files 分页拉取失败（第 %d 页）: %+v", page+1, resp)
		}
		paged = append(paged, resp.Panorama.Files...)
		if resp.Page.Done {
			break
		}
		cursor = resp.Page.NextCursor
	}
	if !reflect.DeepEqual(paged, view.Files) {
		t.Fatal("files 分节逐页拼接与全量投影逐条不全等")
	}
}

// TestCompanionDeclTruncatedRoundTrip 截断标注随声明的快照投影往返：声明级
// Truncated 经 snapDeclOf/declOfSnap 保真（投影与创建载荷共用的紧凑形态）。
func TestCompanionDeclTruncatedRoundTrip(t *testing.T) {
	decl := MetadataDeclaration{
		Dimension: DimDescription, Value: "超长说明…", Source: SourceContent, Truncated: true,
	}
	snap := snapDeclOf(decl)
	if !snap.Truncated {
		t.Fatalf("紧凑形态应携带截断标注: %+v", snap)
	}
	back := declOfSnap(snap)
	if back.Dimension != decl.Dimension || back.Value != decl.Value ||
		back.Source != decl.Source || !back.Truncated {
		t.Fatalf("声明往返应保真: %+v", back)
	}
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if !strings.Contains(string(data), `"truncated":true`) {
		t.Fatalf("截断标注应随 JSON 序列化在场: %s", data)
	}
}

// TestStructureExtractionSynthesisPendingAssignment 提取求值一步·合成面（决策22
// 第 4/6 条）：结构提取声明并入成员文件原始声明，走现行合成与待裁决——与元
// 数据规则同维度不同值进待裁决（候选对照含两源、不另立一套）；会话赋值指定
// 维度覆盖照旧（赋值=终选，冲突随覆盖消解）。元数据规则的 v4 行号提取路径在
// 同一批求值里零回退（其声明照常在场）。
func TestStructureExtractionSynthesisPendingAssignment(t *testing.T) {
	metaRows := []CondxRow{{Condition: &Condx{
		Target: CondxTargetFile, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `【{作者}】{作品}`},
	}}}
	metaPat, err := CompileRuleConditions(metaRows)
	if err != nil {
		t.Fatalf("构造元数据规则失败: %v", err)
	}
	meta := RuleEntry{
		ID: "meta-line", Description: "元数据规则：括号作者", Source: RuleSourceManual, Enabled: true,
		Conditions: metaRows, Pattern: metaPat,
		Extractions: []ExtractionAction{{
			Dimension: DimAuthor, From: FromCapture, CaptureName: condxVocab["作者"], Row: 1,
		}},
		// 作者维高可信择一：同维多源不同值进待裁决（现行合成口径的冲突面）。
		Synthesis: SynthesisPolicy{DimPolicies: []DimPolicy{{Dimension: DimAuthor, Strategy: StrategyHighTrust}}},
	}
	work := aggWorkRule("work-synth", sdkdto.ResourceTypeVideo,
		[]StructureTrack{{Role: sdkdto.StoreRoleVideoMain,
			Rows:     []CondxRow{aggFileExtRow(`【{作者}】{作品}`, ".mp4")},
			Identity: []StructureIdentityPart{{Capture: "work"}, {Capture: "author"}}}})
	// 结构卡提取作者维的值取自 {作品} 段（"01"）——与元数据规则的作者段（"甲"）
	// 同维不同值，进待裁决的冲突面由此成立。
	work.Extractions = []ExtractionAction{{
		Dimension: DimAuthor, From: FromCapture, CaptureName: "work",
		Card: &StructureCardRef{TrackRole: sdkdto.StoreRoleVideoMain},
	}}
	files := aggScanFiles("video/【甲】01.mp4")
	rules := []RuleEntry{meta, work}

	run := func(assigns map[string]SessionAssignment) []FileConclusion {
		conclusions := MergedRecognition(files, rules, nil, assigns)
		structs := runStructureMatchingOnConclusions(conclusions, files, files, rules, nil, testAggTypeIndex(), nil)
		applyStructureExtractionConclusions(conclusions, files, structs, rules, assigns)
		return conclusions
	}
	declsOf := func(c *FileConclusion, dim MetadataDimension) []string {
		var vals []string
		for _, d := range c.Final {
			if d.Dimension == dim {
				vals = append(vals, d.Value+"("+string(d.Source)+"@"+d.RuleID+")")
			}
		}
		return vals
	}

	// 无赋值：作者维两源（元数据=甲、结构=甲）同维不同值→待裁决（候选两枚，
	// 元数据在前=档案序）；结构声明并入原始声明（rawDecls 增量在合成输入内）。
	conclusions := run(nil)
	c := aggConclusionOf(t, conclusions, "video/【甲】01.mp4")
	if len(c.Pending) != 1 || c.Pending[0].Dimension != DimAuthor || len(c.Pending[0].Candidates) != 2 {
		t.Fatalf("作者维应进待裁决（两源候选）: pending=%+v final=%v", c.Pending, declsOf(c, DimAuthor))
	}
	if c.Pending[0].Candidates[0].RuleID != "meta-line" || c.Pending[0].Candidates[1].RuleID != "work-synth" {
		t.Fatalf("候选应按档案序两源对照: %+v", c.Pending[0].Candidates)
	}
	// 前置事实：两源值确实互异（甲 vs 甲——同维不同值才进待裁决）。
	if c.Pending[0].Candidates[0].Value == c.Pending[0].Candidates[1].Value {
		t.Fatalf("夹具缺损：两源值应互异: %+v", c.Pending[0].Candidates)
	}

	// 会话赋值覆盖：作者维指定 → 终选=赋值、作者维待裁决消解；结构声明不再
	// 出现在作者维终选（覆盖照旧——技术要点十第 6 条）。
	assigned := run(map[string]SessionAssignment{"video/【甲】01.mp4": {Author: "手工作者"}})
	c2 := aggConclusionOf(t, assigned, "video/【甲】01.mp4")
	if got := declsOf(c2, DimAuthor); len(got) != 1 || got[0] != "手工作者(assignment@)" {
		t.Fatalf("作者维应被赋值覆盖为终选: %v", got)
	}
	for _, p := range c2.Pending {
		if p.Dimension == DimAuthor {
			t.Fatalf("作者维待裁决应随赋值覆盖消解: %+v", c2.Pending)
		}
	}
}

// —— 一文件多作品归属（路径别名与整库/增量一致）——

// smConflictScanFiles 扫描面构造：同一实际文件的两个扫描入口（扫描完整路径
// 各异、相对路径各异），配单规则 {所在目录} 标识——两个入口各成候选主导。
func smConflictScanFiles(t *testing.T, entries [2][2]string) []ScanFile {
	t.Helper()
	files := make([]ScanFile, 0, 2)
	for _, e := range entries {
		parts := splitRelPathForTest(e[1])
		files = append(files, ScanFile{Path: e[0], FileName: parts[len(parts)-1], DirNames: parts[:len(parts)-1], RelPath: e[1]})
	}
	return files
}

// smAliasConflictRule 路径别名冲突夹具的规则：主导轨 {任意}.mp4、标识 {所在
// 目录}——两个入口的目录值各成候选，主导文件经身份解析归入同一冲突组。
func smAliasConflictRule() RuleEntry {
	return smWorkRule("rule-alias", sdkdto.ResourceTypeVideo, []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")},
			Identity: []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}},
	})
}

func TestStructConflictSameTargetViaSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "实际", "ep.mp4")
	writeTestFile(t, target, "v")
	link := filepath.Join(root, "链接", "ep.mp4")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("环境不支持创建符号链接: %v", err)
	}
	files := smConflictScanFiles(t, [2][2]string{
		{target, "实际/ep.mp4"},
		{link, "链接/ep.mp4"},
	})
	_, res := RunPipelineWithTypes(files, []RuleEntry{smAliasConflictRule()}, nil, smTypeIndex())
	if len(res.Works) != 2 {
		t.Fatalf("两个入口应各成候选主导，实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	if len(res.Conflicts) != 0 {
		t.Fatalf("指向同一文件的不同相对路径分别识别: %+v", res.Conflicts)
	}
	first, second := smAliasConflictRule(), smAliasConflictRule()
	second.ID = "rule-alias-2"
	_, res = RunPipelineWithTypes(files, []RuleEntry{first, second}, nil, smTypeIndex())
	if len(res.Conflicts) != 2 || res.Conflicts[1].IdentityKey != "rel:链接/ep.mp4" ||
		!slices.Equal(res.Conflicts[1].CandidateKeys, []string{"f:rule-alias:链接/ep.mp4", "f:rule-alias-2:链接/ep.mp4"}) {
		t.Fatalf("同一链接路径的规则候选应归同组: %+v", res.Conflicts)
	}
}

// TestStructureIncrementalMatchesFullRecognition 整库与增量结果一致（退出标准
// ⑦）：候选组跨目录共享轨（字幕在另一目录）时，mtime 增量轮（成员目录跳过
// 复用）与强制整库轮的两清单、冲突分节逐条全等——两清单以完整候选组为验证
// 单位逐轮全量重导。
func TestStructureIncrementalMatchesFullRecognition(t *testing.T) {
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store, resourceTypes: []*sdkdto.ResourceTypeSpec{
		{ResourceType: sdkdto.ResourceTypeVideo, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleAudioTrack},
			{StoreType: contract.StoreTypeSubtitle, Min: 0, Max: 0},
		}},
	}}
	m := NewSessionManagerWithStore(ctx, nil, store)
	crossRule := smWorkRule("rule-cross", sdkdto.ResourceTypeVideo, []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()},
		{Role: contract.StoreTypeSubtitle, Rows: []CondxRow{smFileExtRow(`{作品}.{任意}`, ".srt")}, Identity: smWorkIdentity()},
	})
	if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{crossRule}}); err != nil {
		t.Fatalf("写入规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	writeTestFile(t, root+"/剧集/ep01.mp4", "v1")
	writeTestFile(t, root+"/剧集/ep01.zh.srt", "s")
	// 跨目录成员：另一目录的英文字幕按 {作品} 标识挂上同一作品。
	writeTestFile(t, root+"/字幕/ep01.en.srt", "e")

	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("首轮识别失败: %v", err)
	}
	full1, _ := m.SessionOf(root)
	if len(full1.Snapshot.Works) != 1 {
		t.Fatalf("应成一件作品: %+v", full1.Snapshot.Works)
	}
	w := full1.Snapshot.Works[0]
	if w.Key != "f:rule-cross:剧集/ep01.mp4" || len(w.Tracks) != 2 ||
		!reflect.DeepEqual(w.Tracks[1].Files, []string{"剧集/ep01.zh.srt", "字幕/ep01.en.srt"}) {
		t.Fatalf("跨目录共享轨应并入同一候选（字幕轨两份）: %+v", w)
	}

	// 增量轮：改写主导文件（其目录重求值），字幕目录 mtime 未变=跳过复用。
	time.Sleep(2 * time.Millisecond)
	writeTestFile(t, root+"/剧集/ep01.mp4", "v2")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("增量识别失败: %v", err)
	}
	incr, _ := m.SessionOf(root)
	if incr.Snapshot.Stats.SkippedDirs == 0 {
		t.Fatal("增量轮应跳过未变目录（字幕目录）")
	}

	// 强制整库轮：求值器换版闸门迫使全量重算。
	stampEvaluatorBuild(t, ctx, "build-full")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("整库识别失败: %v", err)
	}
	full2, _ := m.SessionOf(root)

	// 两清单与冲突分节逐条全等（完整候选组为验证单位）。
	if !reflect.DeepEqual(incr.Snapshot.Works, full2.Snapshot.Works) {
		t.Fatalf("增量与整库的作品清单应逐条全等:\n增量 %+v\n整库 %+v", incr.Snapshot.Works, full2.Snapshot.Works)
	}
	if !reflect.DeepEqual(incr.Snapshot.Worksets, full2.Snapshot.Worksets) {
		t.Fatalf("增量与整库的作品集清单应逐条全等:\n增量 %+v\n整库 %+v", incr.Snapshot.Worksets, full2.Snapshot.Worksets)
	}
	if !reflect.DeepEqual(incr.Snapshot.Conflicts, full2.Snapshot.Conflicts) {
		t.Fatalf("增量与整库的冲突分节应逐条全等:\n增量 %+v\n整库 %+v", incr.Snapshot.Conflicts, full2.Snapshot.Conflicts)
	}
	if len(full2.Snapshot.Works) != 1 || len(full2.Snapshot.Works[0].Tracks) != 2 {
		t.Fatalf("整库轮作品形态不符: %+v", full2.Snapshot.Works)
	}
}
func TestRecognitionSnapshotLegacyEmptyConflictsRequiresScan(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	writeTestFile(t, filepath.Join(root, "one.txt"), "one")
	writeTestFile(t, filepath.Join(root, "two.txt"), "two")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}
	if _, err := m.mutateSessionFull(root, func(s *WorkbenchSession) error {
		s.Snapshot.ConflictGrouping = ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetAssignment(root, "one.txt", SessionAssignment{Title: "assigned"}); err != nil {
		t.Fatal(err)
	}
	before := len(ctx.publishedSnapshot())
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}
	for _, published := range ctx.publishedSnapshot()[before:] {
		var event workbenchFrontendEvent
		if published.topic == workbenchTopicEvent && json.Unmarshal([]byte(published.data), &event) == nil &&
			event.Kind == workbenchEventRecognitionProgress && event.Phase == recogPhaseScan {
			if event.Done != 2 || event.Total != 2 {
				t.Fatalf("旧快照应重新扫描全部文件: %+v", event)
			}
			got, err := m.loadSessionFresh(root)
			if err != nil {
				t.Fatal(err)
			}
			if got.Snapshot.ConflictGrouping != conflictGroupingRelativePath || len(got.Snapshot.Conflicts) != 0 {
				t.Fatalf("空冲突快照未保存新口径: %+v", got.Snapshot)
			}
			return
		}
	}
	t.Fatal("缺少实际扫描事件")
}

func TestAssignmentIncrementalPreservesScannedConflicts(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	ctx.resourceTypes = []*sdkdto.ResourceTypeSpec{videoTypeSpec()}
	first := smAliasConflictRule()
	second := first
	second.ID = "rule-conflict-second"
	if err := SaveProfile(m.store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{first, second}}); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(root, "video", "clip.mp4")
	writeTestFile(t, video, "video")
	writeTestFile(t, filepath.Join(root, "assign.txt"), "assignment")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}
	foundation := m.cachedFoundation(root)
	if foundation == nil || !foundation.fromScan || len(foundation.snapshot.Conflicts) != 1 {
		t.Fatalf("首轮未产生冲突: %+v", foundation)
	}
	conflict := foundation.snapshot.Conflicts[0]
	if _, err := m.ArbitrateConflict(root, conflict.IdentityKey, conflict.CandidateKeys[0]); err != nil {
		t.Fatal(err)
	}
	before, err := m.loadSessionFresh(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Arbitrations) != 1 {
		t.Fatalf("首轮裁决未保存: %+v", before.Arbitrations)
	}
	if err := os.Remove(video); err != nil {
		t.Fatal(err)
	}
	beforeEvents := len(ctx.publishedSnapshot())
	probes := assignIncrementalTaken.Load()
	if _, err := m.SetAssignment(root, "assign.txt", SessionAssignment{Title: "assigned"}); err != nil {
		t.Fatal(err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}
	if assignIncrementalTaken.Load() != probes+1 {
		t.Fatal("已扫描候选未变时应完成赋值增量")
	}
	for _, published := range ctx.publishedSnapshot()[beforeEvents:] {
		if published.topic != workbenchTopicEvent {
			continue
		}
		var evt workbenchFrontendEvent
		if err := json.Unmarshal([]byte(published.data), &evt); err != nil {
			t.Fatal(err)
		}
		if evt.Kind == workbenchEventRecognitionProgress && evt.Phase == recogPhaseConflict {
			t.Fatalf("赋值增量不发布冲突检查进度: %+v", evt)
		}
	}
	reopened := NewSessionManagerWithStore(ctx, nil, cloneFakeStore(m.store))
	got, err := reopened.loadSessionFresh(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Arbitrations, before.Arbitrations) ||
		!reflect.DeepEqual(got.Snapshot.Conflicts, []SnapStructConflict{conflict}) ||
		len(got.Snapshot.Unresolved) != 0 {
		t.Fatalf("回读裁决、冲突组、路径错误: %+v %+v %+v", got.Arbitrations, got.Snapshot.Conflicts, got.Snapshot.Unresolved)
	}
}

func TestAssignmentIncrementalCandidateMismatchFallsBack(t *testing.T) {
	for _, mismatch := range []string{"source", "additional"} {
		t.Run(mismatch, func(t *testing.T) {
			root := t.TempDir()
			m, _ := newRecognitionFixture(t, root, nil)
			recognitionSampleTree(t, root)
			if err := m.runFullRecognition(root); err != nil {
				t.Fatal(err)
			}
			foundation := m.cachedFoundation(root)
			switch mismatch {
			case "source":
				foundation.fromScan = false
			default:
				work := SnapStructWork{Key: "changed-key", RuleID: "changed-rule", MainFile: "changed-main"}
				foundation.snapshot.Works = append([]SnapStructWork{work}, foundation.snapshot.Works...)
			}
			probes := assignIncrementalTaken.Load()
			if _, err := m.SetAssignment(root, "顶层说明.txt", SessionAssignment{Title: "assigned"}); err != nil {
				t.Fatal(err)
			}
			if err := m.runFullRecognition(root); err != nil {
				t.Fatal(err)
			}
			if assignIncrementalTaken.Load() != probes || m.cachedFoundation(root) == foundation {
				t.Fatal("扫描来源或规则候选变化时应回退整库")
			}
		})
	}
}

// —— 全量识别原算法基线（全量识别作品集序列匹配加速方案·阶段1）——
//
// 基线宿主 = 固定合成树（临时目录自建，零本机路径依赖）+ 仓库内既有规则声明
// 源（PresetRules 全量预置：三条图集作品集规则的序列成员条件即阶段2 的缓存
// 优化面；冲突夹具视频规则两条与预置视频规则同主文件成真实冲突组）+ 类型注
// 册投影（video/videoTypeSpec、image 同构投影）。识别结果断言形态稳定（非空
// 冲突组、作品集分组与成员构成、作品清单构成），分段计时从识别日志汇总——
// 「结构匹配与候选声明」段即阶段3 的复测口径。换机重放（clone 后同口径）：
//
//	go -C library-squirrel-plugin-local test -run TestRunFullRecognitionBaseline -count=1 -v
//
// 耗时数值随机器浮动，形态断言与冲突组结构稳定。

const (
	// baselineDirsPerShape 三种图集形状（pixiv/twitter/fanbox 预置形状）各自
	// 的目录数，一目录一投稿键一集。目录数取小、单目录成员数取大：序列条件
	// 的兄弟扫描工作量随单目录成员数平方增长，同量级工作量下少写文件。
	baselineDirsPerShape = 4
	// baselineImagesPerDir 每目录序列成员文件数：作品集序列条件对每件作品重扫
	// 全目录兄弟，工作量随目录成员数平方增长（阶段2 按条件+目录缓存的优化面）。
	baselineImagesPerDir = 600
	// baselineVideoDirs / baselineVideosPerDir 剧场目录与每目录视频数：冲突组
	// 载体（预置视频规则 + 两条冲突夹具规则同主文件 → 每视频一组三候选）。
	baselineVideoDirs    = 2
	baselineVideosPerDir = 15
	// baselineDumpEnvVar 基线证据落盘目录的环境变量名：指向已存在目录时写出
	// 快照与基线摘要 JSON（证据采集用；缺省零磁盘写入）。
	baselineDumpEnvVar = "RECOGNITION_BASELINE_DUMP"
	// baselineStageStructural 结构匹配段的识别日志段名（阶段3 复测口径）。
	baselineStageStructural = "结构匹配与候选声明"
)

// baselineSampleTree 基线合成树（固定形状、零随机）：
//
//	<root>/pixiv/pixiv投稿NN/12345NNN_pI.jpg   pixiv 投稿多页形状（预置规则命中）
//	<root>/twitter/画师NN/userNNN_IIII.jpg     X 同帖形状（预置规则命中）
//	<root>/fanbox/赞助NN/postNNN_IIII.jpg      FANBOX 同帖形状（预置规则命中）
//	<root>/剧场版甲|乙/剧场版X NN.mp4           预置视频规则 + 两条冲突夹具规则同主文件
//
// 图集每目录成员同键（{公共段} 相同）；三形状目录链首段互异，视频名不含
// 下划线，序列模板均不误配。返回写入文件总数。
func baselineSampleTree(t *testing.T, root string) int {
	t.Helper()
	for d := 0; d < baselineDirsPerShape; d++ {
		series := fmt.Sprintf("%03d", d)
		for i := 0; i < baselineImagesPerDir; i++ {
			writeTestFile(t, fmt.Sprintf("%s/pixiv/pixiv投稿%02d/12345%s_p%d.jpg", root, d, series, i), "p")
			writeTestFile(t, fmt.Sprintf("%s/twitter/画师%02d/user%s_%04d.jpg", root, d, series, i+1), "t")
			writeTestFile(t, fmt.Sprintf("%s/fanbox/赞助%02d/post%s_%04d.jpg", root, d, series, i+1), "f")
		}
	}
	for d := 0; d < baselineVideoDirs; d++ {
		venue := []string{"甲", "乙"}[d]
		for i := 1; i <= baselineVideosPerDir; i++ {
			writeTestFile(t, fmt.Sprintf("%s/剧场版%s/剧场版%s %02d.mp4", root, venue, venue, i), "v")
		}
	}
	files := baselineDirsPerShape*baselineImagesPerDir*3 + baselineVideoDirs*baselineVideosPerDir
	return files
}

// baselineImageTypeSpec 图片类型的注册表投影（主文件必含单例+缩略图可选单例，
// 与结构锚测试 smTypeIndex 的 image 行同构）。
func baselineImageTypeSpec() *sdkdto.ResourceTypeSpec {
	return &sdkdto.ResourceTypeSpec{
		ResourceType: sdkdto.ResourceTypeImage,
		Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleImage, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleThumbnail, Min: 0, Max: 1},
		},
	}
}

// baselineLogCapture 识别日志捕获桩：Infof 汇总分段计时与冲突检查行的解析面，
// Warn/Error 留档（基线轮不应有告警，失败时随错误输出）。
type baselineLogCapture struct {
	mu   sync.Mutex
	info []string
	warn []string
}

func (l *baselineLogCapture) Debugf(string, ...any) {}

func (l *baselineLogCapture) Infof(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.info = append(l.info, fmt.Sprintf(format, args...))
}

func (l *baselineLogCapture) Warnf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.warn = append(l.warn, fmt.Sprintf(format, args...))
}

func (l *baselineLogCapture) Errorf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.warn = append(l.warn, fmt.Sprintf(format, args...))
}

func (l *baselineLogCapture) Named(string) sdkdto.Logger { return l }

// baselineStageRe 分段计时行的解析式（识别日志「识别分段 X 耗时 Y」）。
var baselineStageRe = regexp.MustCompile(`识别分段 (.+) 耗时 (.+)$`)

// baselineConflictRe 冲突检查行（recognition.go 干跑尾段）的解析式。
var baselineConflictRe = regexp.MustCompile(`作品冲突检查完成（候选 (\d+) 个，主文件路径 (\d+) 条，冲突组 (\d+) 组，耗时 (.+?)）`)

// baselineStageDurations 全部分段计时（段名 → 时长；同段多行取首行，解析失败
// 的行跳过）。
func (l *baselineLogCapture) baselineStageDurations() map[string]time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string]time.Duration, len(l.info))
	for _, line := range l.info {
		if m := baselineStageRe.FindStringSubmatch(line); m != nil {
			if _, seen := out[m[1]]; seen {
				continue
			}
			if d, err := time.ParseDuration(m[2]); err == nil {
				out[m[1]] = d
			}
		}
	}
	return out
}

// baselineConflictMatches 全部冲突检查行的解析结果（候选数, 主路径数, 冲突组
// 数, 耗时）——基线断言恰好一轮识别恰一行。
func (l *baselineLogCapture) baselineConflictMatches() (matches [][4]string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.info {
		if m := baselineConflictRe.FindStringSubmatch(line); m != nil {
			matches = append(matches, [4]string{m[1], m[2], m[3], m[4]})
		}
	}
	return matches
}

// baselineWarnLines 捕获的告警与错误行（基线轮应恒空）。
func (l *baselineLogCapture) baselineWarnLines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.warn...)
}

// baselineSummary 基线摘要（证据落盘的 JSON 形态；数值口径与 -v 输出一致）。
type baselineSummary struct {
	GeneratedAtMs    int64            `json:"generatedAtMs"`
	TreeDirs         int              `json:"treeDirs"`
	TreeImagesPerDir int              `json:"treeImagesPerDir"`
	TreeVideos       int              `json:"treeVideos"`
	TreeFiles        int              `json:"treeFiles"`
	RuleCount        int              `json:"ruleCount"`
	RuleIDs          []string         `json:"ruleIds"`
	ResourceTypes    []string         `json:"resourceTypes"`
	FileCount        int              `json:"fileCount"`
	WorkCount        int              `json:"workCount"`
	WorksetCount     int              `json:"worksetCount"`
	ConflictGroups   int              `json:"conflictGroups"`
	ConflictCands    int              `json:"conflictCandidates"`
	StageTimingsMs   map[string]int64 `json:"stageTimingsMs"`
	TotalMs          int64            `json:"totalMs"`
}

// TestRunFullRecognitionBaseline 原算法基线：固定输入跑完整全量识别，断言
// 非空冲突组与结果形态，输出分段计时（详见文件头块注释）。
func TestRunFullRecognitionBaseline(t *testing.T) {
	root := t.TempDir()
	treeFiles := baselineSampleTree(t, root)

	store := newFakeSessionStore()
	logs := &baselineLogCapture{}
	ctx := &workbenchTestCtx{store: store, resourceTypes: []*sdkdto.ResourceTypeSpec{
		videoTypeSpec(), baselineImageTypeSpec(),
	}}
	m := NewSessionManagerWithStore(ctx, logs, store)

	preset := PresetRules()
	aliasA, aliasB := smAliasConflictRule(), smAliasConflictRule()
	aliasA.ID, aliasB.ID = "baseline-alias-a", "baseline-alias-b"
	rules := append(append([]RuleEntry{}, preset...), aliasA, aliasB)
	if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: rules}); err != nil {
		t.Fatalf("写入基线规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立基线会话失败: %v", err)
	}

	start := time.Now()
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("基线全量识别失败: %v", err)
	}
	total := time.Since(start)
	snap := mustSessionSnapshot(t, m, root)

	// —— 识别日志面：恰一轮识别、冲突检查统计与快照一致、无告警 ——
	conflictRows := logs.baselineConflictMatches()
	if len(conflictRows) != 1 {
		t.Fatalf("冲突检查行应恰一条（一轮识别）, 实际 %d 条: %v", len(conflictRows), conflictRows)
	}
	logCandidates, _ := strconv.Atoi(conflictRows[0][0])
	logMainPaths, _ := strconv.Atoi(conflictRows[0][1])
	logGroups, _ := strconv.Atoi(conflictRows[0][2])
	if warns := logs.baselineWarnLines(); len(warns) > 0 {
		t.Fatalf("基线轮不应有告警: %v", warns)
	}
	stages := logs.baselineStageDurations()
	structStage, ok := stages[baselineStageStructural]
	if !ok || structStage <= 0 {
		t.Fatalf("识别日志缺少 %s 分段计时（基线复测口径）: %v", baselineStageStructural, stages)
	}

	// —— 非空冲突组（阶段1 退出标准）：每视频一组三候选（预置+两条夹具）——
	wantConflicts := baselineVideoDirs * baselineVideosPerDir
	if len(snap.Conflicts) == 0 || len(snap.Conflicts) != wantConflicts {
		t.Fatalf("冲突组 %d 组, want %d（非空且每视频一组）", len(snap.Conflicts), wantConflicts)
	}
	conflictCandidates := 0
	for i := range snap.Conflicts {
		if len(snap.Conflicts[i].CandidateKeys) != 3 {
			t.Fatalf("冲突组 %s 候选数 %d, want 3（预置+两夹具规则同主文件）: %v",
				snap.Conflicts[i].IdentityKey, len(snap.Conflicts[i].CandidateKeys), snap.Conflicts[i].CandidateKeys)
		}
		if !strings.HasPrefix(snap.Conflicts[i].IdentityKey, "rel:") {
			t.Fatalf("冲突组键应按主文件相对路径归组: %+v", snap.Conflicts[i])
		}
		conflictCandidates += len(snap.Conflicts[i].CandidateKeys)
	}
	if logGroups != len(snap.Conflicts) || logCandidates != conflictCandidates || logMainPaths != wantConflicts {
		t.Fatalf("冲突检查日志（候选 %d/主路径 %d/冲突组 %d）与快照（候选 %d/冲突组 %d）不一致",
			logCandidates, logMainPaths, logGroups, conflictCandidates, len(snap.Conflicts))
	}

	// —— 作品集分组：三形状各一目录一集，全员入集，集名取归集依据兜底 ——
	wantWorksets := baselineDirsPerShape * 3
	if len(snap.Worksets) != wantWorksets {
		t.Fatalf("作品集 %d 个, want %d（三形状各目录一集）", len(snap.Worksets), wantWorksets)
	}
	for i := range snap.Worksets {
		ws := &snap.Worksets[i]
		if len(ws.MemberWorkKeys) != baselineImagesPerDir {
			t.Fatalf("集 %s（%s）成员 %d 件, want %d（同目录同键全员入集）",
				ws.IdentityValue, ws.RuleID, len(ws.MemberWorkKeys), baselineImagesPerDir)
		}
		if !ws.NameFromFallback || ws.Name == "" || ws.Name != ws.IdentityValue {
			t.Fatalf("集 %s 集名应取归集依据兜底: name=%q fallback=%t", ws.IdentityValue, ws.Name, ws.NameFromFallback)
		}
	}

	// —— 作品清单构成：每视频三件规则作品 + 每图页一件单文件作品 ——
	wantWorks := wantConflicts*3 + wantWorksets*baselineImagesPerDir
	if len(snap.Works) != wantWorks {
		t.Fatalf("作品 %d 件, want %d（规则作品 %d + 单文件作品 %d）",
			len(snap.Works), wantWorks, wantConflicts*3, wantWorksets*baselineImagesPerDir)
	}

	// —— 基线记录：-v 输出即基线报告 ——
	ruleIDs := make([]string, 0, len(rules))
	for i := range rules {
		ruleIDs = append(ruleIDs, rules[i].ID)
	}
	typeNames := make([]string, 0, len(ctx.resourceTypes))
	for _, spec := range ctx.resourceTypes {
		typeNames = append(typeNames, spec.ResourceType)
	}
	t.Logf("基线规则 %d 条（预置 %d + 冲突夹具 2）: %v", len(rules), len(preset), ruleIDs)
	t.Logf("资源类型投影: %v；合成树 %d 文件（图集 %d 目录 × %d 件 × 3 形状 + 视频 %d 目录 × %d 件）",
		typeNames, treeFiles, baselineDirsPerShape, baselineImagesPerDir, baselineVideoDirs, baselineVideosPerDir)
	stageOrder := []string{"合并求值", "说明内容采集", "群索引", baselineStageStructural, "冲突归组",
		"说明声明合成", "结构提取", "全景汇总", "摘要与快照差异", "会话持久化", "预览数据构建"}
	for _, name := range stageOrder {
		if d, ok := stages[name]; ok {
			t.Logf("分段 %-10s %s", name, d)
		}
	}
	t.Logf("结构匹配段（复测口径）%s；全量识别墙钟 %s", structStage, total)
	t.Logf("结果：文件 %d、作品 %d、作品集 %d、冲突候选 %d、冲突组 %d",
		len(snap.Files), len(snap.Works), len(snap.Worksets), conflictCandidates, len(snap.Conflicts))

	// —— 可选证据落盘：快照与基线摘要 JSON（采集方指定目录，测试本体零写入）——
	if dir := os.Getenv(baselineDumpEnvVar); dir != "" {
		summary := baselineSummary{
			GeneratedAtMs:    time.Now().UnixMilli(),
			TreeDirs:         baselineDirsPerShape,
			TreeImagesPerDir: baselineImagesPerDir,
			TreeVideos:       baselineVideoDirs * baselineVideosPerDir,
			TreeFiles:        treeFiles,
			RuleCount:        len(rules),
			RuleIDs:          ruleIDs,
			ResourceTypes:    typeNames,
			FileCount:        len(snap.Files),
			WorkCount:        len(snap.Works),
			WorksetCount:     len(snap.Worksets),
			ConflictGroups:   len(snap.Conflicts),
			ConflictCands:    conflictCandidates,
			StageTimingsMs:   map[string]int64{},
			TotalMs:          total.Milliseconds(),
		}
		for name, d := range stages {
			summary.StageTimingsMs[name] = d.Milliseconds()
		}
		summaryJSON, err := json.MarshalIndent(summary, "", "  ")
		if err != nil {
			t.Fatalf("基线摘要序列化失败: %v", err)
		}
		snapshotJSON, err := json.MarshalIndent(snap, "", "  ")
		if err != nil {
			t.Fatalf("快照序列化失败: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "baseline.json"), summaryJSON, 0o644); err != nil {
			t.Fatalf("基线摘要落盘失败: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), snapshotJSON, 0o644); err != nil {
			t.Fatalf("快照落盘失败: %v", err)
		}
		t.Logf("基线证据已落盘 %s（baseline.json + snapshot.json）", dir)
	}
}

// —— 阶段3 性能采样（全量识别作品集序列匹配加速方案·阶段3）——
//
// 固定输入（阶段1 同款合成树与规则档案）预热一轮，随后整库采样三轮：每轮全新
// 存储/管理器/会话（prev 快照缺席 → 整库重算路径，口径与阶段1 基线单轮一致，
// 不落 mtime 增量复用）。每轮报告识别日志「结构匹配与候选声明」分段（阶段1
// 复测口径）、全量识别墙钟、堆峰值与轮内分配总量；三轮快照以
// assertSnapshotsCongruent 全等互证，冲突组另作定向 DeepEqual。匹配段作用域
// CPU profile 以识别进度相事件为边界（匹配相首拍开档、终拍或冲突相首拍收档，
// 两拍恰夹住 matchStructuresOnConclusions 调用），预热轮另采整轮 profile 供
// 归因对照。RECOGNITION_BASELINE_DUMP 指向已有目录时额外落盘 perf.json、
// snapshot-final.json 与两份 pprof（证据采集用，缺省零磁盘写入）。重放：
//
//	go -C library-squirrel-plugin-local test -run 'TestRunFullRecognition|TestRecognitionSnapshot' -count=1 -v
//
// 阶段1 基线（同机 2026-12-07，runs/20261207-fullrec-baseline）：结构匹配段
// 三次 2.903/2.916/3.124s，中位 2.916s——阶段3 门槛=中位下降 ≥50%。

// perfBaselineMedianMs 阶段1 基线结构匹配段中位（同机 2026-12-07 实测，仅供
// -v 报告对照，不参与断言）。
const perfBaselineMedianMs = 2916

// perfSampleCtx 事件驱动的匹配段 CPU profile 闸：PublishToFrontend 同步拦截
// （桩的发布路径即同步调用），匹配相首拍（相位切换拍，先于匹配调用发布）开
// 档；匹配相终拍（done=total——阶段结束前不提前显示完成的不变量保证其为匹
// 配收尾拍）或冲突相首拍（兜底）收档。
type perfSampleCtx struct {
	*workbenchTestCtx
	profilePath string
	file        *os.File
	started     bool
	stopped     bool
	err         error
}

func (c *perfSampleCtx) PublishToFrontend(topic string, data []byte) error {
	if topic == workbenchTopicEvent && c.profilePath != "" && !c.stopped {
		var evt workbenchFrontendEvent
		if json.Unmarshal(data, &evt) == nil && evt.Kind == workbenchEventRecognitionProgress {
			if c.started && (evt.Phase == recogPhaseConflict ||
				(evt.Phase == recogPhaseMatch && evt.Total > 0 && evt.Done >= evt.Total)) {
				pprof.StopCPUProfile()
				c.file.Close()
				c.stopped = true
			}
			if !c.started && evt.Phase == recogPhaseMatch {
				f, err := os.Create(c.profilePath)
				if err != nil {
					c.err = err
				} else if err := pprof.StartCPUProfile(f); err != nil {
					f.Close()
					c.err = err
				} else {
					c.file, c.started = f, true
				}
			}
		}
	}
	return c.workbenchTestCtx.PublishToFrontend(topic, data)
}

// stopProfile 兜底收档（冲突相首拍缺席时由调用方在轮末调用）。
func (c *perfSampleCtx) stopProfile() {
	if c.started && !c.stopped {
		pprof.StopCPUProfile()
		c.file.Close()
		c.stopped = true
	}
}

// perfMemSampler 单轮堆观测：ReadMemStats 周期采样 HeapAlloc 峰值（ReadMemStats
// 短暂 STW，采样间隔的计时扰动可忽略）；stop 返回（峰值, 轮内分配总量——
// TotalAlloc 差值，精确口径）。
func perfMemSampler(interval time.Duration) (stop func() (peak, allocTotal uint64)) {
	var (
		ms     runtime.MemStats
		peak   uint64
		alloc0 uint64
		alloc1 uint64
	)
	runtime.ReadMemStats(&ms)
	peak, alloc0 = ms.HeapAlloc, ms.TotalAlloc
	done := make(chan struct{})
	finished := make(chan struct{})
	ticker := time.NewTicker(interval)
	go func() {
		defer close(finished)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				runtime.ReadMemStats(&ms)
				if ms.HeapAlloc > peak {
					peak = ms.HeapAlloc
				}
				alloc1 = ms.TotalAlloc
				return
			case <-ticker.C:
				runtime.ReadMemStats(&ms)
				if ms.HeapAlloc > peak {
					peak = ms.HeapAlloc
				}
			}
		}
	}()
	return func() (uint64, uint64) {
		close(done)
		<-finished
		return peak, alloc1 - alloc0
	}
}

// perfRunRecord 单轮采样记录（perf.json 落盘形态；毫秒取整与日志口径一致）。
type perfRunRecord struct {
	Index              int              `json:"index"`
	StructuralMatchMs  int64            `json:"structuralMatchMs"`
	TotalWallMs        int64            `json:"totalWallMs"`
	PeakHeapAllocBytes uint64           `json:"peakHeapAllocBytes"`
	TotalAllocBytes    uint64           `json:"totalAllocBytes"`
	LiveHeapAfterGc    uint64           `json:"liveHeapAfterGcBytes"`
	ConflictGroups     int              `json:"conflictGroups"`
	ConflictCands      int              `json:"conflictCandidates"`
	StageTimingsMs     map[string]int64 `json:"stageTimingsMs"`
}

// TestRunFullRecognitionPerf 固定输入预热一轮 + 整库采样三轮（详见文件头块注释）。
func TestRunFullRecognitionPerf(t *testing.T) {
	dumpDir := os.Getenv(baselineDumpEnvVar)
	root := t.TempDir()
	treeFiles := baselineSampleTree(t, root)

	// runOnce 单轮完整识别（全新存储/管理器/会话=整库路径）；matchProfilePath
	// 非空时对匹配段作用域采 CPU profile（事件边界）。
	runOnce := func(index int, matchProfilePath string) (*RecognitionSnapshot, perfRunRecord) {
		store := newFakeSessionStore()
		var logs baselineLogCapture
		pctx := &perfSampleCtx{workbenchTestCtx: &workbenchTestCtx{
			store:         store,
			resourceTypes: []*sdkdto.ResourceTypeSpec{videoTypeSpec(), baselineImageTypeSpec()},
		}, profilePath: matchProfilePath}
		m := NewSessionManagerWithStore(pctx, &logs, store)

		preset := PresetRules()
		aliasA, aliasB := smAliasConflictRule(), smAliasConflictRule()
		aliasA.ID, aliasB.ID = "baseline-alias-a", "baseline-alias-b"
		rules := append(append([]RuleEntry{}, preset...), aliasA, aliasB)
		if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: rules}); err != nil {
			t.Fatalf("写入采样规则档案失败: %v", err)
		}
		if _, err := m.CreateSession(root); err != nil {
			t.Fatalf("建立采样会话失败: %v", err)
		}

		runtime.GC() // 轮前归零垃圾面，堆峰值口径跨轮可比
		stopMem := perfMemSampler(100 * time.Millisecond)
		start := time.Now()
		if err := m.runFullRecognition(root); err != nil {
			t.Fatalf("采样全量识别失败: %v", err)
		}
		total := time.Since(start)
		peakHeap, allocTotal := stopMem()
		pctx.stopProfile()
		if pctx.err != nil {
			t.Fatalf("匹配段 CPU profile 失败: %v", pctx.err)
		}

		snap := mustSessionSnapshot(t, m, root)
		rows := logs.baselineConflictMatches()
		if len(rows) != 1 {
			t.Fatalf("冲突检查行应恰一条（一轮识别）, 实际 %d 条: %v", len(rows), rows)
		}
		logCands, _ := strconv.Atoi(rows[0][0])
		logGroups, _ := strconv.Atoi(rows[0][2])
		if warns := logs.baselineWarnLines(); len(warns) > 0 {
			t.Fatalf("采样轮不应有告警: %v", warns)
		}
		stages := logs.baselineStageDurations()
		structStage, ok := stages[baselineStageStructural]
		if !ok || structStage <= 0 {
			t.Fatalf("识别日志缺少 %s 分段计时（复测口径）: %v", baselineStageStructural, stages)
		}

		// —— 形态断言（阶段1 基线同款口径，锚结果等价）——
		wantConflicts := baselineVideoDirs * baselineVideosPerDir
		wantWorksets := baselineDirsPerShape * 3
		wantWorks := wantConflicts*3 + wantWorksets*baselineImagesPerDir
		if len(snap.Files) != treeFiles {
			t.Fatalf("文件 %d 行, want %d", len(snap.Files), treeFiles)
		}
		if len(snap.Worksets) != wantWorksets {
			t.Fatalf("作品集 %d 个, want %d（三形状各目录一集）", len(snap.Worksets), wantWorksets)
		}
		for i := range snap.Worksets {
			if len(snap.Worksets[i].MemberWorkKeys) != baselineImagesPerDir {
				t.Fatalf("集 %s 成员 %d 件, want %d", snap.Worksets[i].IdentityValue,
					len(snap.Worksets[i].MemberWorkKeys), baselineImagesPerDir)
			}
		}
		if len(snap.Works) != wantWorks {
			t.Fatalf("作品 %d 件, want %d", len(snap.Works), wantWorks)
		}
		if len(snap.Conflicts) != wantConflicts || logGroups != wantConflicts || logCands != wantConflicts*3 {
			t.Fatalf("冲突组 %d（日志 %d 组）候选 %d, want %d 组 %d 候选",
				len(snap.Conflicts), logGroups, logCands, wantConflicts, wantConflicts*3)
		}
		for i := range snap.Conflicts {
			if len(snap.Conflicts[i].CandidateKeys) != 3 {
				t.Fatalf("冲突组 %s 候选数 %d, want 3", snap.Conflicts[i].IdentityKey, len(snap.Conflicts[i].CandidateKeys))
			}
		}

		stageMs := make(map[string]int64, len(stages))
		for name, d := range stages {
			stageMs[name] = d.Milliseconds()
		}
		runtime.GC() // 轮后 GC 的活跃堆（含会话内快照，辅助口径）
		var post runtime.MemStats
		runtime.ReadMemStats(&post)
		return snap, perfRunRecord{
			Index:              index,
			StructuralMatchMs:  structStage.Milliseconds(),
			TotalWallMs:        total.Milliseconds(),
			PeakHeapAllocBytes: peakHeap,
			TotalAllocBytes:    allocTotal,
			LiveHeapAfterGc:    post.HeapAlloc,
			ConflictGroups:     len(snap.Conflicts),
			ConflictCands:      logCands,
			StageTimingsMs:     stageMs,
		}
	}

	// —— 预热轮：整轮 CPU profile（归因对照，不进入门槛统计）——
	warmStart := time.Now()
	var warmProfileFile *os.File
	if dumpDir != "" {
		var err error
		warmProfileFile, err = os.Create(filepath.Join(dumpDir, "full-run.pprof"))
		if err != nil {
			t.Fatalf("整轮 profile 建档失败: %v", err)
		}
		if err := pprof.StartCPUProfile(warmProfileFile); err != nil {
			t.Fatalf("整轮 CPU profile 启动失败: %v", err)
		}
	}
	runOnce(0, "")
	warmWall := time.Since(warmStart)
	if warmProfileFile != nil {
		pprof.StopCPUProfile()
		warmProfileFile.Close()
	}

	// —— 采样三轮（第 3 轮携带匹配段作用域 CPU profile）——
	snaps := make([]*RecognitionSnapshot, 0, 3)
	records := make([]perfRunRecord, 0, 3)
	structurals := make([]time.Duration, 0, 3)
	for i := 1; i <= 3; i++ {
		matchProfile := ""
		if dumpDir != "" && i == 3 {
			matchProfile = filepath.Join(dumpDir, "match-segment.pprof")
		}
		snap, rec := runOnce(i, matchProfile)
		snaps = append(snaps, snap)
		records = append(records, rec)
		structurals = append(structurals, time.Duration(rec.StructuralMatchMs)*time.Millisecond)
		t.Logf("采样轮 %d：结构匹配段 %dms（墙钟 %dms，堆峰值 %.1f MiB，轮内分配 %.2f GiB）",
			i, rec.StructuralMatchMs, rec.TotalWallMs,
			float64(rec.PeakHeapAllocBytes)/(1<<20), float64(rec.TotalAllocBytes)/(1<<30))
	}

	// —— 等价互证：三轮快照全等（排除且仅排除生成时间/跳过目录数）+ 冲突组定向等 ——
	assertSnapshotsCongruent(t, snaps[0], snaps[1])
	assertSnapshotsCongruent(t, snaps[0], snaps[2])
	if !reflect.DeepEqual(snaps[0].Conflicts, snaps[1].Conflicts) ||
		!reflect.DeepEqual(snaps[0].Conflicts, snaps[2].Conflicts) {
		t.Fatal("三轮冲突组不一致")
	}

	slices.Sort(structurals)
	median := structurals[1]
	t.Logf("预热墙钟 %s；三轮结构匹配段中位 %s（阶段1 基线中位 %dms，同机 2026-12-07）",
		warmWall, median, perfBaselineMedianMs)
	t.Logf("结果：文件 %d、作品 %d、作品集 %d、冲突候选 %d、冲突组 %d（三轮互等，快照全等）",
		treeFiles, len(snaps[0].Works), len(snaps[0].Worksets), records[0].ConflictCands, records[0].ConflictGroups)

	// —— 可选证据落盘：perf 摘要 + 末轮快照（测试本体零写入，同基线钩子口径）——
	if dumpDir != "" {
		summary := struct {
			GeneratedAtMs      int64           `json:"generatedAtMs"`
			TreeFiles          int             `json:"treeFiles"`
			WarmupWallMs       int64           `json:"warmupWallMs"`
			Runs               []perfRunRecord `json:"runs"`
			MedianStructuralMs int64           `json:"medianStructuralMs"`
			BaselineMedianMs   int64           `json:"baselineMedianMs"`
		}{
			GeneratedAtMs:      time.Now().UnixMilli(),
			TreeFiles:          treeFiles,
			WarmupWallMs:       warmWall.Milliseconds(),
			Runs:               records,
			MedianStructuralMs: median.Milliseconds(),
			BaselineMedianMs:   perfBaselineMedianMs,
		}
		summaryJSON, err := json.MarshalIndent(summary, "", "  ")
		if err != nil {
			t.Fatalf("perf 摘要序列化失败: %v", err)
		}
		snapshotJSON, err := json.MarshalIndent(snaps[2], "", "  ")
		if err != nil {
			t.Fatalf("快照序列化失败: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dumpDir, "perf.json"), summaryJSON, 0o644); err != nil {
			t.Fatalf("perf 摘要落盘失败: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dumpDir, "snapshot-final.json"), snapshotJSON, 0o644); err != nil {
			t.Fatalf("快照落盘失败: %v", err)
		}
		t.Logf("采样证据已落盘 %s（perf.json + snapshot-final.json + match-segment.pprof + full-run.pprof）", dumpDir)
	}
}
