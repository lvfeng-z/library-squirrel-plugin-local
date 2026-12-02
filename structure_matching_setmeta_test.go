// 作品集规则产出站点侧元数据（CE·阶段2 前半·识别期求值）测试：
// A 正文采集相纳入作品集说明文件（contentBindingPlans）；
// B 集成立之后求值四项——集的元数据（setMetadata）、集的说明文件（setNotes）、
// 封面（cover）、父集（parent）与父集本批存在性；
// C 作品级站点时间（资源轨文件创建时间最小值/修改时间最大值，毫秒输出）；
// D 快照落档——作品集清单新字段、作品行站点时间、说明文件行配集计数。
package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// ceDirRow 构造目录条件行（目录名模板，行前连接词由调用方补）。
func ceDirRow(tpl string) CondxRow {
	return smDirRow(tpl)
}

// ceSetNote 构造一条作品集说明文件（source=文件条件行、link 各对为说明文件侧
// 拼接行）。
func ceSetNote(name string, sourceRows []CondxRow, equal [][]StructureNoteLinkPart, sameDir bool) StructureSetNote {
	return StructureSetNote{
		Name:   name,
		Source: &StructureNotePattern{Rows: sourceRows},
		Link:   &StructureSetNoteLink{Equal: equal, SameDirectory: sameDir},
		Content: []StructureSetNoteContent{
			StructureSetNoteContentWorksetDescription,
		},
	}
}

// TestCESetMetadataFromMemberDirectory 场景1：归集依据=所属目录，「集的元数据」
// 取成员条件所在目录的 {集名}——集的站点简介=目录名；来源=提取。
func TestCESetMetadataFromMemberDirectory(t *testing.T) {
	files := []ScanFile{smFile("画集/甲.jpg"), smFile("画集/乙.jpg")}
	rules := []RuleEntry{smWorksetRule("set-dir-desc",
		[]StructureMember{{Rows: []CondxRow{
			smFileExtRow(`{作品}`, ".jpg"),
			ceDirRow(`{集名}`),
		}}},
		&StructureGrouping{Mode: StructureGroupingDirectory}, nil)}
	rules[0].Structure.Members[0].Rows[1].Connector = "and"
	rules[0].Structure.SetMetadata = []StructureSetMetadata{
		{Dimension: DimDescription, From: FromCapture, Capture: "setname", Occur: 1},
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	set := smWorksetOf(t, res, "set-dir-desc", "画集")
	if set.SetDescription != "画集" || set.SetDescriptionFromNote {
		t.Fatalf("集简介应取目录名且来源为提取: %+v", *set)
	}
}

// TestCESetNotesDescriptionPriority 场景2/场景3/简介优先级：一份说明文件对上
// 整个集（集内多件成员只产一份简介），正文优先于集的元数据提取值；正文空/全
// 空白时回退提取值。
func TestCESetNotesDescriptionPriority(t *testing.T) {
	baseFiles := func(body string) []ScanFile {
		files := []ScanFile{smFile("无题 第1话.mp4"), smFile("无题 第2话.mp4"), smFile("无题.txt")}
		files[2].CompanionText = body
		return files
	}
	makeRule := func() RuleEntry {
		rule := smWorksetRule("set-note",
			[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{集名} 第{序号}话`, ".mp4")}}},
			&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "setname"}}},
			nil)
		rule.Structure.SetMetadata = []StructureSetMetadata{
			{Dimension: DimDescription, From: FromCapture, Capture: "setname", Occur: 1},
		}
		rule.Structure.SetNotes = []StructureSetNote{
			ceSetNote("集的说明文件", []CondxRow{smFileExtRow(`{集名}`, ".txt")},
				[][]StructureNoteLinkPart{{smCap("setname", 1)}}, false),
		}
		return rule
	}
	t.Run("场景2/场景3 正文进集简介且只进一次", func(t *testing.T) {
		res := matchStructures(baseFiles("无题简介正文"), baseFiles("无题简介正文"), []RuleEntry{makeRule()}, nil, smTypeIndex(), nil)
		set := smWorksetOf(t, res, "set-note", "无题")
		if !reflect.DeepEqual(set.MemberWorkKeys, []string{"fs:无题 第1话.mp4", "fs:无题 第2话.mp4"}) {
			t.Fatalf("集成员不符: %v", set.MemberWorkKeys)
		}
		if set.SetDescription != "无题简介正文" || !set.SetDescriptionFromNote {
			t.Fatalf("集简介应取说明文件正文且来源为说明文件: %+v", *set)
		}
		if set.NoteFileCount != 1 {
			t.Fatalf("配到本集的说明文件应记 1 份，实际 %d", set.NoteFileCount)
		}
		// 说明文件被认领（不导入、不成单文件作品），行注记记规则与配集数。
		note := smFileNoteOf(t, res, "无题.txt")
		if len(note.WorkKeys) != 0 || note.InImportScope {
			t.Fatalf("说明文件不应导入: %+v", *note)
		}
		if !reflect.DeepEqual(note.WorksetNoteRuleIDs, []string{"set-note"}) || note.WorksetNoteSets != 1 {
			t.Fatalf("说明文件行注记不符: %+v", *note)
		}
		for i := range res.Works {
			if res.Works[i].Key == "fs:无题.txt" {
				t.Fatalf("说明文件不应成为单文件作品")
			}
		}
	})
	t.Run("正文空回退提取值", func(t *testing.T) {
		files := baseFiles("   ")
		res := matchStructures(files, files, []RuleEntry{makeRule()}, nil, smTypeIndex(), nil)
		set := smWorksetOf(t, res, "set-note", "无题")
		if set.SetDescription != "无题" || set.SetDescriptionFromNote {
			t.Fatalf("正文空时应回退集的元数据提取值: %+v", *set)
		}
	})
	t.Run("说明文件与集同目录条件", func(t *testing.T) {
		rule := makeRule()
		rule.Structure.SetNotes[0].Link.SameDirectory = true
		files := baseFiles("同目录正文")
		res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
		set := smWorksetOf(t, res, "set-note", "无题")
		if set.SetDescription != "同目录正文" {
			t.Fatalf("同目录说明文件应配上本集: %+v", *set)
		}
	})
}

// TestCESetNoteNoSetMatched 场景4：说明文件没对上任何集——说明文件自身仍不导
// 入、不报错；行注记记规则 ID 且配集数为 0（解析视图据此注明「没有配到任何
// 集」）。
func TestCESetNoteNoSetMatched(t *testing.T) {
	files := []ScanFile{smFile("无题.txt")}
	files[0].CompanionText = "没有集的正文"
	rule := smWorksetRule("set-note-lone",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{集名} 第{序号}话`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "setname"}}},
		nil)
	rule.Structure.SetNotes = []StructureSetNote{
		ceSetNote("集的说明文件", []CondxRow{smFileExtRow(`{集名}`, ".txt")},
			[][]StructureNoteLinkPart{{smCap("setname", 1)}}, false),
	}
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Works) != 0 || len(res.Worksets) != 0 {
		t.Fatalf("说明文件不应成件、不应成集: works=%d worksets=%d", len(res.Works), len(res.Worksets))
	}
	note := smFileNoteOf(t, res, "无题.txt")
	if !reflect.DeepEqual(note.WorksetNoteRuleIDs, []string{"set-note-lone"}) {
		t.Fatalf("说明文件应登记作品集说明文件模式规则 ID: %+v", *note)
	}
	if note.WorksetNoteSets != 0 || note.InImportScope {
		t.Fatalf("说明文件应配到 0 个集且不导入: %+v", *note)
	}
}

// TestCECoverSingleAndMulti 场景5/场景6：封面条件命中一件→送该件；命中多件→
// 按成员序取第一件并记命中件数（>1 供解析视图提示）。
func TestCECoverSingleAndMulti(t *testing.T) {
	makeRule := func() RuleEntry {
		rule := smWorksetRule("set-cover",
			[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{作品}`, ".jpg")}}},
			&StructureGrouping{Mode: StructureGroupingDirectory}, nil)
		rule.Structure.Cover = &StructureCover{Rows: []CondxRow{smFileExtRow(`{任意}`, ".jpg")}}
		return rule
	}
	t.Run("场景5 命中一件", func(t *testing.T) {
		rule := makeRule()
		rule.Structure.Cover.Rows = []CondxRow{smFileExtRow(`cover`, ".jpg")}
		files := []ScanFile{smFile("集/1.jpg"), smFile("集/cover.jpg")}
		res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
		set := smWorksetOf(t, res, "set-cover", "集")
		if set.CoverWorkKey != "fs:集/cover.jpg" || set.CoverHitCount != 1 {
			t.Fatalf("封面应命中 cover.jpg 一件: %+v", *set)
		}
	})
	t.Run("场景6 命中多件取第一件", func(t *testing.T) {
		files := []ScanFile{smFile("集/b.jpg"), smFile("集/a.jpg"), smFile("集/c.jpg")}
		res := matchStructures(files, files, []RuleEntry{makeRule()}, nil, smTypeIndex(), nil)
		set := smWorksetOf(t, res, "set-cover", "集")
		if set.CoverWorkKey != "fs:集/b.jpg" || set.CoverHitCount != 3 {
			t.Fatalf("封面应取成员序第一件并记命中 3 件: %+v", *set)
		}
	})
}

// TestCEParentValueAndMissing 场景7/场景8（识别期数据面）：父集标识对上本批某
// 集的归集依据取值→不标「本批未出现」；对不上→标记——父子关系经拉取通道送达
// 属阶段3/创建链，本测只锁识别期数据。
func TestCEParentValueAndMissing(t *testing.T) {
	parentRule := smWorksetRule("set-parent",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{任意}`, ".jpg")}}},
		&StructureGrouping{Mode: StructureGroupingDirectory}, nil)
	childRule := smWorksetRule("set-child",
		[]StructureMember{{Rows: []CondxRow{
			ceDirRow(`{作者}`),
			smFileExtRow(`{集名} 第{序号}话`, ".mp4"),
		}}},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "setname"}}},
		nil)
	childRule.Structure.Members[0].Rows[1].Connector = "and"
	childRule.Structure.Parent = []StructureIdentityPart{{Capture: "author"}}
	rules := []RuleEntry{parentRule, childRule}
	childFiles := []ScanFile{smFile("作者甲/画集 第1话.mp4"), smFile("作者甲/画集 第2话.mp4")}
	t.Run("场景7 父集对上", func(t *testing.T) {
		files := append([]ScanFile{smFile("作者甲/作品.jpg")}, childFiles...)
		res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
		child := smWorksetOf(t, res, "set-child", "画集")
		if child.ParentValue != "作者甲" || child.ParentMissing {
			t.Fatalf("父集值应取成员目录的 {作者} 且本批存在: %+v", *child)
		}
	})
	t.Run("场景8 父集对不上", func(t *testing.T) {
		res := matchStructures(childFiles, childFiles, rules, nil, smTypeIndex(), nil)
		child := smWorksetOf(t, res, "set-child", "画集")
		if child.ParentValue != "作者甲" || !child.ParentMissing {
			t.Fatalf("父集值应取到但标记本批未出现: %+v", *child)
		}
	})
}

// TestCEWorkSiteTimes 场景9（识别期数据面）：作品的上传时间=资源轨各文件创建
// 时间最小值、更新时间=修改时间最大值（读不到的文件不参与；全 0 不设），输出
// 毫秒。作品集不赋值（本测以集条目无时间字段锁死契约）。
func TestCEWorkSiteTimes(t *testing.T) {
	files := []ScanFile{
		smFile("001.mp4"), smFile("001.srt"), smFile("001.jpg"), smFile("002.mp4"),
	}
	files[0].CreatedTime, files[0].ModTime = 3_000_000_000, 4_000_000_000
	files[1].CreatedTime, files[1].ModTime = 1_000_000_000, 8_000_000_000
	files[2].CreatedTime, files[2].ModTime = 0, 9_000_000_000
	rules := smScenario1Rules()
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	w := smWorkOf(t, res, "f:work-video:001.mp4")
	if w.SiteUploadTimeMs != 1000 || w.SiteUpdateTimeMs != 9000 {
		t.Fatalf("作品站点时间应为最旧创建 1000ms / 最新修改 9000ms: %+v", *w)
	}
	if w2 := smWorkOf(t, res, "f:work-video:002.mp4"); w2.SiteUploadTimeMs != 0 || w2.SiteUpdateTimeMs != 0 {
		t.Fatalf("全部时间读不到的作品应不设时间: %+v", *w2)
	}
}

// TestCESetMetadataUniformOnly 场景10：集的元数据多值——成员上取值不一致不采
// 用；全组一致才采用。
func TestCESetMetadataUniformOnly(t *testing.T) {
	makeRule := func() RuleEntry {
		rule := smWorksetRule("set-meta-uniform",
			[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{标题} {序号}`, ".jpg")}}},
			&StructureGrouping{Mode: StructureGroupingDirectory}, nil)
		rule.Structure.SetMetadata = []StructureSetMetadata{
			{Dimension: DimDescription, From: FromCapture, Capture: "title", Occur: 1},
		}
		return rule
	}
	t.Run("一致才采用", func(t *testing.T) {
		files := []ScanFile{smFile("集/作品 1.jpg"), smFile("集/作品 2.jpg")}
		res := matchStructures(files, files, []RuleEntry{makeRule()}, nil, smTypeIndex(), nil)
		set := smWorksetOf(t, res, "set-meta-uniform", "集")
		if set.SetDescription != "作品" || set.SetDescriptionFromNote {
			t.Fatalf("成员取值一致应采收集简介: %+v", *set)
		}
	})
	t.Run("不一致不采用", func(t *testing.T) {
		files := []ScanFile{smFile("集/甲 1.jpg"), smFile("集/乙 2.jpg")}
		res := matchStructures(files, files, []RuleEntry{makeRule()}, nil, smTypeIndex(), nil)
		set := smWorksetOf(t, res, "set-meta-uniform", "集")
		if set.SetDescription != "" || set.SetDescriptionFromNote {
			t.Fatalf("成员取值不一致不应设集简介: %+v", *set)
		}
	})
}

// TestCEMultipleSetNotesFirstWins 多份说明文件配到同一集：首份正文作简介，配
// 集份数记 2（解析视图提示「有多份说明文件配到本集」的数据面）。
func TestCEMultipleSetNotesFirstWins(t *testing.T) {
	files := []ScanFile{
		smFile("集/1.mp4"), smFile("集/2.mp4"), smFile("集/a.txt"), smFile("集/b.txt"),
	}
	files[2].CompanionText = "A 正文"
	files[3].CompanionText = "B 正文"
	rule := smWorksetRule("set-multi-note",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingDirectory}, nil)
	rule.Structure.SetNotes = []StructureSetNote{
		ceSetNote("集的说明文件", []CondxRow{smFileExtRow(`{任意}`, ".txt")},
			[][]StructureNoteLinkPart{{{Literal: "集"}}}, false),
	}
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	set := smWorksetOf(t, res, "set-multi-note", "集")
	if set.SetDescription != "A 正文" || !set.SetDescriptionFromNote {
		t.Fatalf("多份说明文件时应取输入序第一份正文: %+v", *set)
	}
	if set.NoteFileCount != 2 {
		t.Fatalf("配到本集的说明文件应记 2 份，实际 %d", set.NoteFileCount)
	}
	for _, rel := range []string{"集/a.txt", "集/b.txt"} {
		note := smFileNoteOf(t, res, rel)
		if note.WorksetNoteSets != 1 || note.InImportScope {
			t.Fatalf("%s 行注记应记配到 1 个集且不导入: %+v", rel, *note)
		}
	}
}

// TestCEWorksetSetNotesContentBindingPlan A 段：作品集规则的 setNotes[].source
// 进正文采集预案——命中集返回说明文件；说明规则行为不变（无 setNotes 的作品
// 集规则零预案）。
func TestCEWorksetSetNotesContentBindingPlan(t *testing.T) {
	rule := smWorksetRule("set-content",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{集名} 第{序号}话`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "setname"}}},
		nil)
	rule.Structure.SetNotes = []StructureSetNote{
		ceSetNote("集的说明文件", []CondxRow{smFileExtRow(`{集名}`, ".txt")},
			[][]StructureNoteLinkPart{{smCap("setname", 1)}}, false),
	}
	rules := []RuleEntry{rule}
	if plans := contentBindingPlans(rules); len(plans) != 1 {
		t.Fatalf("作品集说明文件模式应进正文采集预案，实际预案 %d 条", len(plans))
	}
	conclusions := []FileConclusion{
		{RelPath: "无题.txt", FileName: "无题.txt"},
		{RelPath: "无题 第1话.mp4", FileName: "无题 第1话.mp4"},
	}
	hits := companionContentHitSet(rules, conclusions)
	if !reflect.DeepEqual(hits, []string{"无题.txt"}) {
		t.Fatalf("正文采集命中集应只含说明文件: %v", hits)
	}
	// 未配 setNotes 的作品集规则不产预案（说明规则之外的既有行为零改动）。
	plain := smWorksetRule("set-plain",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingDirectory}, nil)
	if plans := contentBindingPlans([]RuleEntry{plain}); len(plans) != 0 {
		t.Fatalf("未配 setNotes 的作品集规则不应产采集预案: %d", len(plans))
	}
}

// TestCEWorksetSetNoteBodyFlow A+B 端到端（采集 → 注入 → 配对求值）：作品集规
// 则的 setNotes 命中集采到正文、注入求值面后成为集的简介——验证采集预案与配对
// 求值两段接得上（正文来源不读盘）。
func TestCEWorksetSetNoteBodyFlow(t *testing.T) {
	rule := smWorksetRule("set-body",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{集名} 第{序号}话`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "setname"}}},
		nil)
	rule.Structure.SetNotes = []StructureSetNote{
		ceSetNote("集的说明文件", []CondxRow{smFileExtRow(`{集名}`, ".txt")},
			[][]StructureNoteLinkPart{{smCap("setname", 1)}}, false),
	}
	rules := []RuleEntry{rule}
	files := aggScanFiles("无题 第1话.mp4", "无题 第2话.mp4", "无题.txt")
	conclusions := MergedRecognition(files, rules, nil, nil)
	if hits := companionContentHitSet(rules, conclusions); !reflect.DeepEqual(hits, []string{"无题.txt"}) {
		t.Fatalf("作品集说明文件应进采集命中集: %v", hits)
	}
	applyCompanionContent(files, map[string]CompanionContent{"无题.txt": {Text: "采集到的正文"}})
	res := runStructureMatchingOnConclusions(conclusions, files, files, rules, nil, nil, nil)
	set := smWorksetOf(t, res, "set-body", "无题")
	if set.SetDescription != "采集到的正文" || !set.SetDescriptionFromNote {
		t.Fatalf("采集注入的正文应成为集简介: %+v", *set)
	}
}

// TestCERestorePrevStructSiteMeta 赋值增量快路径的站点侧元数据回填：基座子层
// 不携扫描时间与说明文件正文，站点时间与「说明文件正文来源」的集简介自上轮
// 快照回填；提取值来源的集简介不覆盖本轮可重算结果。
func TestCERestorePrevStructSiteMeta(t *testing.T) {
	prev := &RecognitionSnapshot{
		Works: []SnapStructWork{
			{Key: "f:a.jpg", SiteUploadTimeMs: 111, SiteUpdateTimeMs: 222},
		},
		Worksets: []SnapStructWorkset{
			{RuleID: "r", IdentityValue: "集", SetDescription: "正文简介", SetDescriptionFromNote: true},
			{RuleID: "r", IdentityValue: "集2", SetDescription: "提取简介"},
		},
	}
	res := &structureMatchResult{
		Works: []structureWork{{Key: "f:a.jpg"}},
		Worksets: []structureWorkset{
			{RuleID: "r", IdentityValue: "集", SetDescription: "本轮元数据兜底"},
			{RuleID: "r", IdentityValue: "集2", SetDescription: "重算简介"},
		},
	}
	restorePrevStructSiteMeta(res, prev)
	if res.Works[0].SiteUploadTimeMs != 111 || res.Works[0].SiteUpdateTimeMs != 222 {
		t.Fatalf("作品站点时间应自上轮快照回填: %+v", res.Works[0])
	}
	if res.Worksets[0].SetDescription != "正文简介" || !res.Worksets[0].SetDescriptionFromNote {
		t.Fatalf("说明文件正文来源的集简介应回填: %+v", res.Worksets[0])
	}
	if res.Worksets[1].SetDescription != "重算简介" {
		t.Fatalf("提取值来源的集简介不应被上轮覆盖: %+v", res.Worksets[1])
	}
}

// TestCEFinalizeSnapWorksetParents 增量并入后的父集存在性重判：父集由复用条目
// 承载时（本轮 matcher 未求值到它）不得误标「本批未出现」。
func TestCEFinalizeSnapWorksetParents(t *testing.T) {
	snap := &RecognitionSnapshot{Worksets: []SnapStructWorkset{
		{RuleID: "parent", IdentityValue: "作者甲"},
		{RuleID: "child", IdentityValue: "画集", ParentValue: "作者甲", ParentMissing: true},
		{RuleID: "child", IdentityValue: "画集2", ParentValue: "不存在"},
	}}
	finalizeSnapWorksetParents(snap)
	if snap.Worksets[1].ParentMissing {
		t.Fatalf("父集在本批（复用条目）不应标未出现: %+v", snap.Worksets[1])
	}
	if !snap.Worksets[2].ParentMissing {
		t.Fatalf("父集不在本批应标未出现: %+v", snap.Worksets[2])
	}
}

// TestCESnapshotProjectionWorksetDiagnostics D 段：快照落档字段与 JSON 键（阶
// 段4 读的四类诊断数据面）——集的简介/来源/封面键/封面命中数/配集说明文件数/
// 父集值/父集未出现；作品行站点时间；说明文件行规则 ID 集与配集数。
func TestCESnapshotProjectionWorksetDiagnostics(t *testing.T) {
	res := &structureMatchResult{
		Works: []structureWork{{
			Key: "f:a.jpg", WorkType: "image", MainFile: "a.jpg",
			SiteUploadTimeMs: 111, SiteUpdateTimeMs: 222,
		}},
		Worksets: []structureWorkset{{
			RuleID: "r", IdentityValue: "集", Name: "集",
			SetDescription: "简介", SetDescriptionFromNote: true,
			CoverWorkKey: "f:a.jpg", CoverHitCount: 2, NoteFileCount: 3,
			ParentValue: "父", ParentMissing: true,
		}},
		Files: []structureFileNote{{
			RelPath: "a.txt", WorksetNoteRuleIDs: []string{"r"}, WorksetNoteSets: 1,
		}},
	}
	works := snapStructWorksOf(res)
	if len(works) != 1 || works[0].SiteUploadTimeMs != 111 || works[0].SiteUpdateTimeMs != 222 {
		t.Fatalf("作品快照应携带站点时间: %+v", works)
	}
	sets := snapStructWorksetsOf(res)
	if len(sets) != 1 {
		t.Fatalf("作品集快照条数不符: %+v", sets)
	}
	got := sets[0]
	if got.SetDescription != "简介" || !got.SetDescriptionFromNote || got.CoverWorkKey != "f:a.jpg" ||
		got.CoverHitCount != 2 || got.NoteFileCount != 3 || got.ParentValue != "父" || !got.ParentMissing {
		t.Fatalf("作品集快照诊断字段不符: %+v", got)
	}
	note := snapStructFileNoteOf(res.Files[0])
	if note == nil || !reflect.DeepEqual(note.WorksetNoteRuleIDs, []string{"r"}) || note.WorksetNoteSets != 1 {
		t.Fatalf("说明文件行注记快照不符: %+v", note)
	}
	// JSON 键（阶段4 契约）：四个诊断数据字段与作品站点时间。
	raw, err := json.Marshal(sets[0])
	if err != nil {
		t.Fatalf("作品集快照序列化失败: %v", err)
	}
	for _, key := range []string{
		`"setDescription"`, `"setDescriptionFromNote"`, `"coverWorkKey"`,
		`"coverHitCount"`, `"noteFileCount"`, `"parentValue"`, `"parentMissing"`,
	} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("作品集快照缺少 JSON 键 %s: %s", key, raw)
		}
	}
	fraw, _ := json.Marshal(note)
	for _, key := range []string{`"worksetNoteRuleIds"`, `"worksetNoteSets"`} {
		if !strings.Contains(string(fraw), key) {
			t.Fatalf("说明文件行快照缺少 JSON 键 %s: %s", key, fraw)
		}
	}
	wraw, _ := json.Marshal(works[0])
	for _, key := range []string{`"siteUploadTimeMs"`, `"siteUpdateTimeMs"`} {
		if !strings.Contains(string(wraw), key) {
			t.Fatalf("作品快照缺少 JSON 键 %s: %s", key, wraw)
		}
	}
}
