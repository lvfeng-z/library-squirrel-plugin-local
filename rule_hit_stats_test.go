package main

// 定群规则命中计数回归锚（2026-10-29 用户拍板修复存量缺口）：纯定群规则
// （v4 全 seq 条件行、零提取动作）不进提取段/MatchedRuleIDs，命中数应按
// 定群成员文件数计——SnapRuleStat.HitCount 的字段契约一直如此声明，但存量
// 实现只数 MatchedRuleIDs，令一切纯定群规则（含单行）命中计数恒 0。修复=
// 元素6 统计在 MatchedRuleIDs 之外对规则群卡（RuleID 非空）按成员文件数
// 单点汇总；结构群（RuleID 空）不计；定群（分组段独占）与提取（提取段
// 独占）两类通道按规则构造互斥，无重复计数面。
import (
	"path/filepath"
	"testing"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

func TestRuleStatsCountGroupingRuleMembers(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"たじ_001.jpg", "たじ_002.jpg", "たじ_003.jpg"} {
		writeTestFile(t, filepath.Join(root, "序列", name), "x")
	}

	rows := []CondxRow{{Condition: &Condx{
		Target: CondxTargetSeq,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "{任意}_{序号}"},
		Attach: []CondxAttach{{Kind: CondxAttachSeqMinLength, MinCount: 2}},
	}}}
	pattern, err := CompileRuleConditions(rows)
	if err != nil {
		t.Fatalf("构造序列定群规则失败: %v", err)
	}

	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	m := NewSessionManagerWithStore(ctx, nil, store)
	profile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{{
		ID: "seq-group-rule", Description: "测试：纯定群序列规则（零提取动作）",
		Source: RuleSourceManual, Enabled: true,
		Conditions: rows, Pattern: pattern,
	}}}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("写入测试规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	snap := sess.Snapshot
	if snap == nil {
		t.Fatal("识别完成后快照不在场")
	}

	// 前置事实：三成员被该规则定群（规则群卡 RuleID 非空、成员 3）。
	var ruleGroup *SnapGroup
	for i := range snap.Groups {
		if snap.Groups[i].RuleID == "seq-group-rule" {
			ruleGroup = &snap.Groups[i]
			break
		}
	}
	if ruleGroup == nil {
		t.Fatalf("应存在规则群卡（RuleID=seq-group-rule），实际群卡: %+v", snap.Groups)
	}
	if len(ruleGroup.Members) != 3 {
		t.Fatalf("规则群成员数 = %d，期望 3: %+v", len(ruleGroup.Members), ruleGroup)
	}

	// 命中统计：定群成员文件数（存量缺陷下恒 0）。
	for _, stat := range snap.RuleStats {
		if stat.ID == "seq-group-rule" {
			if stat.HitCount != 3 {
				t.Fatalf("纯定群规则命中数 = %d，期望 3（按定群成员文件数计）", stat.HitCount)
			}
			return
		}
	}
	t.Fatalf("规则统计缺 seq-group-rule: %+v", snap.RuleStats)
}

// 【已删除·决策6 改判】TestRuleStatsDirLevelAnchor（层级锚规则的命中计数通道
// 用例，原声明5 第 5 路 AE 阶段5 核验）随 dirLevel 词条退役删除：词条白名单
// 已移除、携带即校验拒绝（退役断言见 rule_condition_dirseg_multi_test.go 的
// TestDirLevelRetiredAssertions），锚定层计数语义失去构造入口；多段目录模板
// 的命中计数由后续阶段的通道用例承接（DirHit 记落地段层，计数面零扰动——
// 自决6）。

// TestRuleStatsCountStructureRuleMembers 结构规则命中计数锚（阶段12 缺陷修复·
// live-test 缺陷3 收口）：work / workset / note 条目不进提取段/MatchedRuleIDs
// 也不定群，命中计数改读两张清单与行注记——作品规则=其名下作品的成员文件去
// 重件数（CG：只算成件成员，未成件注记行不再并入——注记已退役）；作品集规则=
// 各集成员作品的主文件件数；说
// 明规则（CF 决策26/27）=配对求值触及的文件件数（主文件模式与说明文件模式命中
// 并集——带该规则内容声明的主文件 + 行注记说明规则登记的说明文件）。夹具：甲
// 话四件套（主/字幕/封面，标识值同「甲」成一件作品）+ 说明规则同名配对（甲.mp4
// 得甲.txt 的内容声明、甲.txt 认领不导入）+ 乙字幕落单（标识值无主文件成组，
// 不挂任何作品）→ 作品规则 3 件（三成件成员，乙.srt 不计入）、说明规则 2 件（主
// 文件+说明文件）；目录成集规则收甲话一件 → 1 件（成员作品主文件）。
func TestRuleStatsCountStructureRuleMembers(t *testing.T) {
	root := t.TempDir()
	// 夹具落在子目录（库根直下文件的所属目录链为空、归集依据取值为空串不归
	// 集——空值不成集的收紧口径，TestWorksetRootFileDirectoryGroupingNotCollected
	// 锚定）；命中计数语义与目录无关，落子目录后同一夹具照常成立。
	for _, name := range []string{"甲.mp4", "甲.srt", "甲.jpg", "甲.txt", "乙.srt"} {
		writeTestFile(t, filepath.Join(root, "套一", name), "x")
	}
	extRow := func(tpl, ext string) CondxRow {
		return structureFileRow(tpl, CondxAttach{Kind: CondxAttachFileExt, Value: ext})
	}
	videoSpec := []*sdkdto.ResourceTypeSpec{{
		ResourceType: sdkdto.ResourceTypeVideo,
		Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: contract.StoreTypeSubtitle},
			{StoreType: sdkdto.StoreRoleThumbnail, Min: 0, Max: 1},
		},
	}}
	workRule := RuleEntry{
		ID: "st-hit-work", Description: "测试：视频作品规则", Source: RuleSourceManual, Enabled: true,
		Category: RuleCategoryWork,
		Structure: &RuleStructure{
			WorkType: sdkdto.ResourceTypeVideo,
			Tracks: []StructureTrack{
				{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{extRow(`{作品}`, ".mp4")}, Identity: []StructureIdentityPart{{Capture: "work"}}},
				{Role: contract.StoreTypeSubtitle, Rows: []CondxRow{extRow(`{作品}`, ".srt")}, Identity: []StructureIdentityPart{{Capture: "work"}}},
				{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{extRow(`{作品}`, ".jpg")}, Identity: []StructureIdentityPart{{Capture: "work"}}},
			},
		},
	}
	noteRule := RuleEntry{
		ID: "st-hit-note", Description: "测试：说明文本说明规则", Source: RuleSourceManual, Enabled: true,
		Category: RuleCategoryNote,
		Structure: &RuleStructure{
			Notes: []StructureNote{{
				Name:   "说明",
				Target: &StructureNotePattern{Rows: []CondxRow{extRow(`{作品}`, ".mp4")}},
				Source: &StructureNotePattern{Rows: []CondxRow{extRow(`{作品}`, ".txt")}},
				Link: &StructureNoteLink{Equal: []StructureNoteLinkPair{{
					Target: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
					Source: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
				}}},
				Content: []MetadataDimension{DimDescription},
			}},
		},
	}
	wsRule := RuleEntry{
		ID: "st-hit-ws", Description: "测试：目录成集规则", Source: RuleSourceManual, Enabled: true,
		Category: RuleCategoryWorkset,
		Structure: &RuleStructure{
			Members:  []StructureMember{{Rows: []CondxRow{extRow(`{任意}`, ".mp4")}}},
			Grouping: &StructureGrouping{Mode: StructureGroupingDirectory},
		},
	}
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store, resourceTypes: videoSpec}
	m := NewSessionManagerWithStore(ctx, nil, store)
	profile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{workRule, noteRule, wsRule}}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("写入测试规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	snap := sess.Snapshot
	if snap == nil {
		t.Fatal("识别完成后快照不在场")
	}

	// 前置事实：甲话成一件（主/字幕/封面三成员——甲.txt 是说明文件，不进轨）；
	// 乙.srt 落单不挂任何作品、不在导入范围——行注记无内容（CG：未成件注记
	// 退役，不再指向作品规则）。
	if len(snap.Works) != 1 {
		t.Fatalf("应成 1 件作品，实际 %d: %+v", len(snap.Works), snap.Works)
	}
	w := &snap.Works[0]
	if w.RuleID != "st-hit-work" || len(w.Tracks) != 3 {
		t.Fatalf("甲话作品形态不符: %+v", *w)
	}
	noteOf := func(rel string) *SnapStructFileNote {
		for i := range snap.Files {
			if snap.Files[i].RelPath == rel && snap.Files[i].StructNote != nil {
				return snap.Files[i].StructNote
			}
		}
		return nil
	}
	if n := noteOf("套一/乙.srt"); n == nil || n.TrackRole != "" || len(n.WorkKeys) != 0 ||
		n.InImportScope || len(n.NoteRuleIDs) != 0 || n.NoteTargets != 0 {
		t.Fatalf("乙.srt 落单不应带任何行注记内容（未成件注记已退役）: %+v", n)
	}
	if len(snap.Worksets) != 1 || snap.Worksets[0].RuleID != "st-hit-ws" || len(snap.Worksets[0].MemberWorkKeys) != 1 {
		t.Fatalf("目录成集规则应收甲话一件: %+v", snap.Worksets)
	}

	// 命中统计：作品规则=3（主/字幕/封面成件成员——CG：乙.srt 落单不再计入）、
	// 说明规则=2（配对触及
	// 的主文件甲.mp4〔带内容声明〕+说明文件甲.txt〔行注记登记〕——CF 决策26/27
	// 两边模式命中并集口径）、作品集规则=1（成员作品主文件）；修复前两值恒 0
	//（结构规则不进 MatchedRuleIDs/规则群卡）。
	want := map[string]int{"st-hit-work": 3, "st-hit-note": 2, "st-hit-ws": 1}
	for _, stat := range snap.RuleStats {
		if expect, ok := want[stat.ID]; ok {
			if stat.HitCount != expect {
				t.Fatalf("规则 %s 命中数 = %d，期望 %d（两清单+行注记口径）", stat.ID, stat.HitCount, expect)
			}
			delete(want, stat.ID)
		}
	}
	for id := range want {
		t.Fatalf("规则统计缺 %s: %+v", id, snap.RuleStats)
	}
}
