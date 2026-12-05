// 结构匹配纯函数测试（多文件结构性匹配独立成层方案·阶段2，第八版·决策17 至
// 决策21 返工）：断言覆盖立项简档『对账结论』表（第 3 节 3.1/3.2 逐行）、方案
// 十五个用户场景、两轮同输入结果全等（确定性）、各轨各说明项各算各的标识且
// 等值才挂、{所在目录}成件、说明文件标识为空不挂、缩略图轨有无成员的标记、
// 作品集三种归集选法各自成集、集名兜底与「集名来自兜底」标记、必含轨缺失记
// 「不完整」，以及单文件作品范围表的数据化取值（决策8）。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 构造助手（行级助手复用 rule_profile_structure_test.go 的
// structureFileRow / structureSeqRow）——

// smDirRow 构造目录目标行（目录名格式模板）。
func smDirRow(tpl string) CondxRow {
	return CondxRow{Condition: &Condx{
		Target: CondxTargetDir,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
	}}
}

// smFileExtRow 构造带扩展名终结谓词的文件目标行（收敛档 R6：模板匹配去扩展名
// 的基名，扩展名由 fileExt 谓词承载——模板内写「.扩展名」永不命中）。
func smFileExtRow(tpl, ext string) CondxRow {
	return structureFileRow(tpl, CondxAttach{Kind: CondxAttachFileExt, Value: ext})
}

// smFile 从相对路径构造扫描条目（末段=文件名，其余=目录链）。
func smFile(rel string) ScanFile {
	parts := splitRelPathForTest(rel)
	return ScanFile{Path: rel, FileName: parts[len(parts)-1], DirNames: parts[:len(parts)-1], RelPath: rel}
}

// splitRelPathForTest 按 '/' 切相对路径（测试助手，避免依赖路径库的平台差异）。
func splitRelPathForTest(rel string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(rel); i++ {
		if rel[i] == '/' {
			parts = append(parts, rel[start:i])
			start = i + 1
		}
	}
	return append(parts, rel[start:])
}

// smTypeIndex 测试类型规约投影：video（videoMain 必含单例+subtitle 可选+
// thumbnail 单例上界 1）、image（image 必含单例+thumbnail 单例上界 1）、
// duo（自定义类型：两个必含轨——缺下界轨的「不完整」断言用）。
func smTypeIndex() *resourceTypeIndex {
	return newResourceTypeIndex([]*sdkdto.ResourceTypeSpec{
		{ResourceType: sdkdto.ResourceTypeVideo, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleVideoMain, Min: 1, Max: 1},
			{StoreType: "subtitle", Min: 0, Max: 0},
			{StoreType: sdkdto.StoreRoleThumbnail, Min: 0, Max: 1},
		}},
		{ResourceType: sdkdto.ResourceTypeImage, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: sdkdto.StoreRoleImage, Min: 1, Max: 1},
			{StoreType: sdkdto.StoreRoleThumbnail, Min: 0, Max: 1},
		}},
		{ResourceType: "duo", Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: "duoMain", Min: 1, Max: 1},
			{StoreType: "duoExtra", Min: 1, Max: 1},
		}},
	})
}

// smWorkRule 构造启用的作品规则（决策17：标识在各轨上——tracks 自带 Identity；
// 决策25：作品规则不带说明文件）。
func smWorkRule(id, workType string, tracks []StructureTrack) RuleEntry {
	return RuleEntry{
		ID: id, Description: id, Source: RuleSourceManual, Enabled: true,
		Category:  RuleCategoryWork,
		Structure: &RuleStructure{WorkType: workType, Tracks: tracks},
	}
}

// smWorksetRule 构造启用的作品集规则（决策20：归集依据三选一 grouping）。
func smWorksetRule(id string, members []StructureMember, grouping *StructureGrouping, name []StructureIdentityPart) RuleEntry {
	return RuleEntry{
		ID: id, Description: id, Source: RuleSourceManual, Enabled: true,
		Category:  RuleCategoryWorkset,
		Structure: &RuleStructure{Members: members, Grouping: grouping, Name: name},
	}
}

// smWorkIdentity 占位词 {作品} 的标识（各轨通用的单占位项标识）。
func smWorkIdentity() []StructureIdentityPart {
	return []StructureIdentityPart{{Capture: "work"}}
}

// smWorkOf 按作品键取作品清单条目。
func smWorkOf(t *testing.T, res *structureMatchResult, key string) *structureWork {
	t.Helper()
	for i := range res.Works {
		if res.Works[i].Key == key {
			return &res.Works[i]
		}
	}
	t.Fatalf("作品清单缺少 %s（现有 %d 件）", key, len(res.Works))
	return nil
}

// smFileNoteOf 按相对路径取文件行注记。
func smFileNoteOf(t *testing.T, res *structureMatchResult, rel string) *structureFileNote {
	t.Helper()
	for i := range res.Files {
		if res.Files[i].RelPath == rel {
			return &res.Files[i]
		}
	}
	t.Fatalf("文件行注记缺少 %s（现有 %d 行）", rel, len(res.Files))
	return nil
}

// smWorksetOf 按规则与归集依据取值取作品集清单条目。
func smWorksetOf(t *testing.T, res *structureMatchResult, ruleID, identity string) *structureWorkset {
	t.Helper()
	for i := range res.Worksets {
		ws := &res.Worksets[i]
		if ws.RuleID == ruleID && ws.IdentityValue == identity {
			return ws
		}
	}
	t.Fatalf("作品集清单缺少 规则 %s 标识 %s（现有 %d 个）", ruleID, identity, len(res.Worksets))
	return nil
}

// smTrackFiles 取作品某轨的成员相对路径。
func smTrackFiles(t *testing.T, w *structureWork, role string) []string {
	t.Helper()
	for i := range w.Tracks {
		if w.Tracks[i].Role == role {
			return w.Tracks[i].Files
		}
	}
	t.Fatalf("作品 %s 缺少轨 %s", w.Key, role)
	return nil
}

// 场景1 的共享夹具：视频作品规则（视频主体/字幕/缩略图），各轨标识={作品}。
// CF 决策26/27 起说明规则挂靠步已随说明项标识退役删除（配对求值随阶段2 落位），
// 夹具剥离说明规则成分；001 全套；002 只有视频（无字幕封面）；003 只有字幕。
func smScenario1Rules() []RuleEntry {
	tracks := []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()},
		{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{作品}`, ".srt")}, Identity: smWorkIdentity()},
		{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{smFileExtRow(`{作品}`, ".jpg")}, Identity: smWorkIdentity()},
	}
	return []RuleEntry{smWorkRule("work-video", sdkdto.ResourceTypeVideo, tracks)}
}

func smScenario1Files() []ScanFile {
	return []ScanFile{smFile("001.mp4"), smFile("001.srt"), smFile("001.jpg"), smFile("002.mp4"), smFile("003.srt")}
}

// TestStructureScenario1VideoSuite 场景1（视频+字幕+封面）＋对账结论 3.1「视
// 频文件必须在场」「封面可选」＋3.2「封面必须在场→明确不做」＋缩略图轨有无成
// 员的标记（说明文件的对账点随 CF 挂靠步退役移出，阶段2 以新场景重建）。
func TestStructureScenario1VideoSuite(t *testing.T) {
	res := matchStructures(smScenario1Files(), smScenario1Files(), smScenario1Rules(), nil, smTypeIndex(), nil)
	if len(res.Works) != 2 {
		t.Fatalf("应成 2 件作品（003 组缺视频主体不成件），实际 %d", len(res.Works))
	}
	w1 := smWorkOf(t, res, "f:work-video:001.mp4")
	if w1.WorkType != sdkdto.ResourceTypeVideo || w1.RuleID != "work-video" || w1.MainFile != "001.mp4" {
		t.Fatalf("作品1 头部字段不符: %+v", *w1)
	}
	// 各轨成员：主文件轨=主文件、字幕、缩略图。
	if got := smTrackFiles(t, w1, sdkdto.StoreRoleVideoMain); !reflect.DeepEqual(got, []string{"001.mp4"}) {
		t.Fatalf("视频主体轨成员不符: %v", got)
	}
	if got := smTrackFiles(t, w1, "subtitle"); !reflect.DeepEqual(got, []string{"001.srt"}) {
		t.Fatalf("字幕轨成员不符: %v", got)
	}
	if got := smTrackFiles(t, w1, sdkdto.StoreRoleThumbnail); !reflect.DeepEqual(got, []string{"001.jpg"}) {
		t.Fatalf("缩略图轨成员不符: %v", got)
	}
	if len(w1.Incomplete) != 0 {
		t.Fatalf("全套作品不应有不完整原因: %v", w1.Incomplete)
	}
	// 缩略图轨有无成员的标记：001 有封面=有成员；002 无封面=无成员。
	if !w1.ThumbnailHasMembers {
		t.Fatalf("作品1 有封面，缩略图轨标记应为有成员")
	}
	w2 := smWorkOf(t, res, "f:work-video:002.mp4")
	if got := smTrackFiles(t, w2, sdkdto.StoreRoleVideoMain); !reflect.DeepEqual(got, []string{"002.mp4"}) {
		t.Fatalf("作品2 主文件轨成员不符: %v", got)
	}
	if len(w2.Incomplete) != 0 {
		t.Fatalf("封面可选：无封面的作品不应记不完整（3.1 封面可选 / 3.2 必须在场明确不做）: %v", w2.Incomplete)
	}
	if w2.ThumbnailHasMembers {
		t.Fatalf("作品2 无封面，缩略图轨标记应为无成员")
	}
	// 3.1 视频必须在场：003 组只有字幕——没有作品，字幕不挂任何作品（CG：
	// 未成件注记退役，不再标）、不在导入范围。
	note := smFileNoteOf(t, res, "003.srt")
	if len(note.WorkKeys) != 0 {
		t.Fatalf("003.srt 不应入任何作品: %v", note.WorkKeys)
	}
	if note.TrackRole != "" {
		t.Fatalf("003.srt 未挂上轨成员，不应带轨名: %+v", note)
	}
	if note.InImportScope {
		t.Fatalf("003.srt 不在单文件作品范围，不应在导入范围")
	}
}

// TestStructureScenario2ImagePreset 场景2（单图）＋对账结论 3.1「图片必须在
// 场」：jpg 成图片作品；CF 阶段1 过渡态（说明规则挂靠步已随标识退役删除、配
// 对求值随阶段2 落位）txt 不被认领——a.txt/b.txt 各按范围表回落文档单文件作
// 品（CG：不再记未成件）。
func TestStructureScenario2ImagePreset(t *testing.T) {
	files := []ScanFile{smFile("a.jpg"), smFile("a.txt"), smFile("b.txt")}
	rules := []RuleEntry{
		smWorkRule("work-image", sdkdto.ResourceTypeImage,
			[]StructureTrack{{Role: sdkdto.StoreRoleImage, Rows: []CondxRow{smFileExtRow(`{作品}`, ".jpg")}, Identity: smWorkIdentity()}}),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 3 {
		t.Fatalf("应成 3 件作品（a.jpg 图片作品 + a.txt/b.txt 回落文档作品），实际 %d", len(res.Works))
	}
	w := smWorkOf(t, res, "f:work-image:a.jpg")
	if w.WorkType != sdkdto.ResourceTypeImage {
		t.Fatalf("a.jpg 作品类型应为 image: %+v", *w)
	}
	if got := smTrackFiles(t, w, sdkdto.StoreRoleImage); !reflect.DeepEqual(got, []string{"a.jpg"}) {
		t.Fatalf("图片轨成员不符: %v", got)
	}
	if len(w.Incomplete) != 0 {
		t.Fatalf("图文作品不应记不完整: %v", w.Incomplete)
	}
	// a.txt/b.txt：按范围表回落为文档单文件作品，行注记带文档轨名、在导入范围。
	for _, rel := range []string{"a.txt", "b.txt"} {
		wb := smWorkOf(t, res, structureSingleFileWorkKey(rel))
		if wb.RuleID != "" || wb.WorkType != sdkdto.ResourceTypeDocument || wb.MainFile != rel {
			t.Fatalf("%s 应回落为文档单文件作品: %+v", rel, *wb)
		}
		nb := smFileNoteOf(t, res, rel)
		if nb.TrackRole != sdkdto.StoreRoleDocument || !nb.InImportScope {
			t.Fatalf("%s 行注记不符（已按单文件作品处理）: %+v", rel, *nb)
		}
	}
}

// TestStructureScenario4SingleFileWorksSet 场景4：单文件作品成集（作品集规则
// 单用）——归集依据=手动拼接 {集名}（决策20），集名={集名}。
func TestStructureScenario4SingleFileWorksSet(t *testing.T) {
	files := []ScanFile{smFile("第foo话 01.mp4"), smFile("第foo话 02.mp4"), smFile("第bar话 01.mp4")}
	rules := []RuleEntry{smWorksetRule("set-ep",
		[]StructureMember{{Rows: []CondxRow{structureFileRow(`第{集名}话 {序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "setname"}}},
		[]StructureIdentityPart{{Capture: "setname"}})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 3 {
		t.Fatalf("三件单文件作品，实际 %d", len(res.Works))
	}
	foo := smWorksetOf(t, res, "set-ep", "foo")
	if foo.Name != "foo" || foo.NameFromFallback {
		t.Fatalf("foo 集名应取自占位词且非兜底: %+v", *foo)
	}
	if !reflect.DeepEqual(foo.MemberWorkKeys, []string{"fs:第foo话 01.mp4", "fs:第foo话 02.mp4"}) {
		t.Fatalf("foo 集成员不符: %v", foo.MemberWorkKeys)
	}
	bar := smWorksetOf(t, res, "set-ep", "bar")
	if bar.Name != "bar" || bar.NameFromFallback || !reflect.DeepEqual(bar.MemberWorkKeys, []string{"fs:第bar话 01.mp4"}) {
		t.Fatalf("bar 集不符: %+v", *bar)
	}
	if len(res.Worksets) != 2 {
		t.Fatalf("应成 2 个作品集，实际 %d", len(res.Worksets))
	}
}

// TestStructureScenario5WorksetOverMultiFileWorks 场景5＋对账结论 3.2「成员是
// 多文件作品的作品集」：作品集规则的成员条件以作品的主文件判断。
func TestStructureScenario5WorksetOverMultiFileWorks(t *testing.T) {
	files := []ScanFile{smFile("x01.mp4"), smFile("x01.srt"), smFile("x02.mp4"), smFile("x02.srt")}
	rules := []RuleEntry{
		smWorkRule("work-video", sdkdto.ResourceTypeVideo,
			[]StructureTrack{
				{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()},
				{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{作品}`, ".srt")}, Identity: smWorkIdentity()},
			}),
		smWorksetRule("set-x",
			[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}}},
			&StructureGrouping{Mode: StructureGroupingManual, Parts: smWorkIdentity()},
			smWorkIdentity()),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	// 两件多文件作品（各=主文件+字幕）。
	for _, key := range []string{"f:work-video:x01.mp4", "f:work-video:x02.mp4"} {
		w := smWorkOf(t, res, key)
		if got := smTrackFiles(t, w, "subtitle"); len(got) != 1 {
			t.Fatalf("%s 应为多文件作品（带字幕成员），轨成员 %v", key, got)
		}
	}
	if len(res.Worksets) != 2 {
		t.Fatalf("应成 2 个作品集，实际 %d", len(res.Worksets))
	}
	s1 := smWorksetOf(t, res, "set-x", "x01")
	if !reflect.DeepEqual(s1.MemberWorkKeys, []string{"f:work-video:x01.mp4"}) || s1.Name != "x01" || s1.NameFromFallback {
		t.Fatalf("x01 集应以多文件作品为成员: %+v", *s1)
	}
}

// TestStructureScenario6NoRules 场景6：不写任何规则——范围表内的文件各自成
// 单文件作品；范围外文件不生成任务（不在导入范围）。
func TestStructureScenario6NoRules(t *testing.T) {
	files := []ScanFile{smFile("a.jpg"), smFile("b.srt"), smFile("c.xyz")}
	res := matchStructures(files, files, nil, nil, smTypeIndex(), nil)
	if len(res.Works) != 1 {
		t.Fatalf("只有范围表内的 a.jpg 成件，实际 %d 件", len(res.Works))
	}
	w := smWorkOf(t, res, "fs:a.jpg")
	if w.WorkType != sdkdto.ResourceTypeImage || w.RuleID != "" {
		t.Fatalf("单文件作品头部不符: %+v", *w)
	}
	for _, rel := range []string{"b.srt", "c.xyz"} {
		n := smFileNoteOf(t, res, rel)
		if len(n.WorkKeys) != 0 || n.InImportScope {
			t.Fatalf("%s 应不列作品、不在导入范围: %+v", rel, n)
		}
	}
	if na := smFileNoteOf(t, res, "a.jpg"); !na.InImportScope || na.TrackRole != sdkdto.StoreRoleImage {
		t.Fatalf("a.jpg 行注记不符: %+v", na)
	}
}

// TestStructureScenario7MetadataExtractionRideAlong 场景7：作品规则同时声明
// 提取元数据——结构匹配的产出与提取声明互不干扰（「成员文件的元数据」照常
// 随规则存在，求值接线在调用位置切换阶段接入）。
func TestStructureScenario7MetadataExtractionRideAlong(t *testing.T) {
	withExtraction := smScenario1Rules()
	withExtraction[0].Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "work"}}
	plain := smScenario1Rules()
	files := smScenario1Files()
	a := matchStructures(files, files, withExtraction, nil, smTypeIndex(), nil)
	b := matchStructures(files, files, plain, nil, smTypeIndex(), nil)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("提取声明不应改变结构匹配产出（两轮应全等）")
	}
	if len(a.Works) != 2 || len(a.Worksets) != 0 {
		t.Fatalf("结构匹配产出不符: works=%d worksets=%d", len(a.Works), len(a.Worksets))
	}
}

// TestStructureScenario8WorksetWithSeqGroup 场景8：序列定群机制维持现状，作品
// 集规则的候选是一切作品（含有序列群归属的）——归集依据选「序列群键」（决策
// 20）：行内群产物缺席时按库级群卡键兜底取值，集归属以作品集规则为准；落单
// 成员（无库级群归属）不入集。
func TestStructureScenario8WorksetWithSeqGroup(t *testing.T) {
	files := []ScanFile{smFile("m1.mp4"), smFile("m2.mp4"), smFile("m3.mp4"), smFile("n.mp4")}
	rules := []RuleEntry{
		smWorkRule("work-video", sdkdto.ResourceTypeVideo,
			[]StructureTrack{{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()}}),
		smWorksetRule("set-seq",
			[]StructureMember{
				{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}},
				{Rows: []CondxRow{structureSeqRow(`第{序号}话`)}},
			},
			&StructureGrouping{Mode: StructureGroupingSeqKey},
			smWorkIdentity()),
	}
	groupKeys := libraryGroupKeyIndex{"m1.mp4": "seqA", "m2.mp4": "seqA", "m3.mp4": "seqA"}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), groupKeys)
	// 四件作品照常成立（序列群归属不改变作品清单——序列定群维持现状）。
	if len(res.Works) != 4 {
		t.Fatalf("四件作品照常成立，实际 %d", len(res.Works))
	}
	if len(res.Worksets) != 1 {
		t.Fatalf("应成 1 个作品集，实际 %d", len(res.Worksets))
	}
	set := smWorksetOf(t, res, "set-seq", "seqA")
	if !reflect.DeepEqual(set.MemberWorkKeys, []string{"f:work-video:m1.mp4", "f:work-video:m2.mp4", "f:work-video:m3.mp4"}) {
		t.Fatalf("有库级群归属的三件作品应归入作品集规则: %v", set.MemberWorkKeys)
	}
	// 组内集名取值（m1/m2/m3）不一致——集名=该组归集依据取值并记兜底。
	if set.Name != "seqA" || !set.NameFromFallback {
		t.Fatalf("集名应兜底为归集依据取值: %+v", *set)
	}
	if smFileNoteOf(t, res, "n.mp4") == nil {
		t.Fatalf("n.mp4 行注记应存在")
	}
}

// TestStructureScenario9TwoContainersSharedMembers 场景9＋对账结论 3.2「视频
// 至少一件、可多件→多份主文件各成一件」：同一作品两种封装各成一件，字幕、
// 封面两件共用（文件行属 N 件作品）。
func TestStructureScenario9TwoContainersSharedMembers(t *testing.T) {
	files := []ScanFile{smFile("001.mp4"), smFile("001.mkv"), smFile("001.srt"), smFile("001.jpg")}
	rules := []RuleEntry{
		smWorkRule("work-video", sdkdto.ResourceTypeVideo,
			[]StructureTrack{
				{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{
					smFileExtRow(`{作品}`, ".mp4"),
					{Connector: "or", Condition: &Condx{
						Target: CondxTargetFile, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `{作品}`},
						Attach: []CondxAttach{{Kind: CondxAttachFileExt, Value: ".mkv"}},
					}},
				}, Identity: smWorkIdentity()},
				{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{作品}`, ".srt")}, Identity: smWorkIdentity()},
				{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{smFileExtRow(`{作品}`, ".jpg")}, Identity: smWorkIdentity()},
			}),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 2 {
		t.Fatalf("标识值相同的多份主文件应各成一件，实际 %d", len(res.Works))
	}
	for _, key := range []string{"f:work-video:001.mp4", "f:work-video:001.mkv"} {
		w := smWorkOf(t, res, key)
		if got := smTrackFiles(t, w, "subtitle"); !reflect.DeepEqual(got, []string{"001.srt"}) {
			t.Fatalf("%s 字幕成员不符: %v", key, got)
		}
		if got := smTrackFiles(t, w, sdkdto.StoreRoleThumbnail); !reflect.DeepEqual(got, []string{"001.jpg"}) {
			t.Fatalf("%s 封面成员不符: %v", key, got)
		}
		if len(w.Incomplete) != 0 {
			t.Fatalf("%s 不应记不完整: %v", key, w.Incomplete)
		}
	}
	// 共用的文件行属 2 件作品。
	for _, rel := range []string{"001.srt", "001.jpg"} {
		n := smFileNoteOf(t, res, rel)
		if !reflect.DeepEqual(n.WorkKeys, []string{"f:work-video:001.mp4", "f:work-video:001.mkv"}) {
			t.Fatalf("%s 应属 2 件作品: %v", rel, n.WorkKeys)
		}
	}
}

// TestStructureScenario10TwoCoversOverBound 场景10＋对账结论 3.2「封面至多
// 一件→不拦截、超上界记不完整」：一个视频两张封面，缩略图轨两份都挂上，
// 作品标「不完整」并照常成件。
func TestStructureScenario10TwoCoversOverBound(t *testing.T) {
	files := []ScanFile{smFile("001.mp4"), smFile("001.jpg"), smFile("001.png")}
	rules := []RuleEntry{smWorkRule("work-video", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()},
			{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{
				smFileExtRow(`{作品}`, ".jpg"),
				{Connector: "or", Condition: &Condx{
					Target: CondxTargetFile, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `{作品}`},
					Attach: []CondxAttach{{Kind: CondxAttachFileExt, Value: ".png"}},
				}},
			}, Identity: smWorkIdentity()},
		})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 1 {
		t.Fatalf("越界照常成件，实际 %d 件", len(res.Works))
	}
	w := smWorkOf(t, res, "f:work-video:001.mp4")
	if got := smTrackFiles(t, w, sdkdto.StoreRoleThumbnail); !reflect.DeepEqual(got, []string{"001.jpg", "001.png"}) {
		t.Fatalf("缩略图轨两份都挂上: %v", got)
	}
	if len(w.Incomplete) != 1 {
		t.Fatalf("应记一条不完整原因: %v", w.Incomplete)
	}
	ic := w.Incomplete[0]
	if ic.Role != sdkdto.StoreRoleThumbnail || ic.Kind != structureIncompleteOver || ic.Count != 2 || ic.Bound != 1 {
		t.Fatalf("不完整结构化字段不符: %+v", ic)
	}
	if got := w.incompleteReasons(); !reflect.DeepEqual(got, []string{"不完整：thumbnail 2 份（上界 1）"}) {
		t.Fatalf("不完整文案不符: %v", got)
	}
	if !w.ThumbnailHasMembers {
		t.Fatalf("两张封面在场，缩略图轨标记应为有成员")
	}
	for _, rel := range []string{"001.jpg", "001.png"} {
		if n := smFileNoteOf(t, res, rel); n.TrackRole != sdkdto.StoreRoleThumbnail || !n.InImportScope {
			t.Fatalf("%s 行注记不符（照常可导入）: %+v", rel, n)
		}
	}
}

// TestStructureScenario11SetNameFallback 场景11＋「集名兜底与集名来自兜底」
// 标记：按编号归集（归集依据=手动拼接 {作品号}）、集名另取（{标题}）——取不
// 到集名占位词的组与组内取值不一致的组都兜底为该组的归集依据取值，并记
// 「集名来自兜底」。
func TestStructureScenario11SetNameFallback(t *testing.T) {
	files := []ScanFile{smFile("[甲] 01.mp4"), smFile("[甲] 02.mp4"), smFile("[乙] 01.mp4"), smFile("03.mp4")}
	rules := []RuleEntry{smWorksetRule("set-no",
		[]StructureMember{
			{Rows: []CondxRow{smFileExtRow(`[{标题}] {作品号}`, ".mp4")}},
			{Rows: []CondxRow{smFileExtRow(`{作品号}`, ".mp4")}},
		},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "workid"}}},
		[]StructureIdentityPart{{Capture: "title"}})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 4 {
		t.Fatalf("四件单文件作品，实际 %d", len(res.Works))
	}
	// 组「01」：两件作品的标题取值不一致（甲/乙）——兜底为归集依据取值 01。
	s01 := smWorksetOf(t, res, "set-no", "01")
	if !reflect.DeepEqual(s01.MemberWorkKeys, []string{"fs:[甲] 01.mp4", "fs:[乙] 01.mp4"}) {
		t.Fatalf("01 组成员不符: %v", s01.MemberWorkKeys)
	}
	if s01.Name != "01" || !s01.NameFromFallback {
		t.Fatalf("标题不一致的组应兜底并记「集名来自兜底」: %+v", *s01)
	}
	// 组「02」：标题取得到——集名=甲，非兜底。
	s02 := smWorksetOf(t, res, "set-no", "02")
	if s02.Name != "甲" || s02.NameFromFallback {
		t.Fatalf("取得到集名的组不应兜底: %+v", *s02)
	}
	// 组「03」：成员条件只命中裸文件名组，标题占位词取不到——兜底。
	s03 := smWorksetOf(t, res, "set-no", "03")
	if s03.Name != "03" || !s03.NameFromFallback || !reflect.DeepEqual(s03.MemberWorkKeys, []string{"fs:03.mp4"}) {
		t.Fatalf("取不到集名的组应兜底为归集依据取值: %+v", *s03)
	}
}

// TestStructureScenario12DirectoryWork 场景12（第八版新增）：一个目录一件作
// 品，文件名里没有可用段落——各轨标识={所在目录}（决策19），同一目录下命中
// 的文件拼出同一个值，成一件作品；异目录独立成件。
func TestStructureScenario12DirectoryWork(t *testing.T) {
	files := []ScanFile{smFile("剧A/正片.mp4"), smFile("剧A/中文字幕.srt"), smFile("剧A/封面.jpg"), smFile("剧B/正片.mp4")}
	dirIdentity := []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}
	rules := []RuleEntry{smWorkRule("work-dir", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")}, Identity: dirIdentity},
			{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{任意}`, ".srt")}, Identity: dirIdentity},
			{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{smFileExtRow(`{任意}`, ".jpg")}, Identity: dirIdentity},
		})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 2 {
		t.Fatalf("两目录各成一件作品，实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	wa := smWorkOf(t, res, "f:work-dir:剧A/正片.mp4")
	if got := smTrackFiles(t, wa, "subtitle"); !reflect.DeepEqual(got, []string{"剧A/中文字幕.srt"}) {
		t.Fatalf("字幕按{所在目录}等值挂上: %v", got)
	}
	if got := smTrackFiles(t, wa, sdkdto.StoreRoleThumbnail); !reflect.DeepEqual(got, []string{"剧A/封面.jpg"}) {
		t.Fatalf("封面按{所在目录}等值挂上: %v", got)
	}
	if len(wa.Incomplete) != 0 {
		t.Fatalf("目录内全套作品不应记不完整: %v", wa.Incomplete)
	}
	wb := smWorkOf(t, res, "f:work-dir:剧B/正片.mp4")
	if got := smTrackFiles2(wb, "subtitle"); got != nil {
		t.Fatalf("异目录文件不应误挂: %v", got)
	}
	if n := smFileNoteOf(t, res, "剧A/中文字幕.srt"); !reflect.DeepEqual(n.WorkKeys, []string{"f:work-dir:剧A/正片.mp4"}) || n.TrackRole != "subtitle" {
		t.Fatalf("目录成员行注记不符: %+v", n)
	}
}

// TestStructureScenario13DifferentCaptureNames 场景13（第八版新增）：各轨占位
// 词名字不同——视频主体模板「{作者}_{作品号}.mp4」、标识 {作者}+字面+{作品号}；
// 缩略图模板「{标题}-{作品号}.jpg」、标识 {标题}+字面+{作品号}。两轨各用自己
// 的占位词（author/title），拼出的值相等即同一件作品（技术要点二：字面项按原
// 文拼接、等值口径——两侧取同一字面「_」，模板分隔「-」只影响行匹配不进标识）；
// 值不等的命中挂不上（等值才挂的反锚）。
func TestStructureScenario13DifferentCaptureNames(t *testing.T) {
	files := []ScanFile{smFile("张三_01.mp4"), smFile("张三-01.jpg"), smFile("张三-02.jpg")}
	rules := []RuleEntry{smWorkRule("work-cross", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作者}_{作品号}`, ".mp4")},
				Identity: []StructureIdentityPart{{Capture: "author"}, {Literal: "_"}, {Capture: "workid"}}},
			{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{smFileExtRow(`{标题}-{作品号}`, ".jpg")},
				Identity: []StructureIdentityPart{{Capture: "title"}, {Literal: "_"}, {Capture: "workid"}}},
		})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 2 {
		t.Fatalf("视频作品+值不等的 jpg 回落单文件作品（决策7 范围表）应共 2 件，实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	w := smWorkOf(t, res, "f:work-cross:张三_01.mp4")
	if got := smTrackFiles(t, w, sdkdto.StoreRoleThumbnail); !reflect.DeepEqual(got, []string{"张三-01.jpg"}) {
		t.Fatalf("缩略图轨应按自己的占位词拼出等值挂上: %v", got)
	}
	// 值不等（张三_02）的命中挂不上视频作品（等值才挂；CG：不再记未成件）：
	// jpg 在范围表内回落单文件图片作品——只入自己的单文件作品、轨名=image。
	n := smFileNoteOf(t, res, "张三-02.jpg")
	if len(n.WorkKeys) != 1 || n.WorkKeys[0] != "fs:张三-02.jpg" || n.TrackRole != sdkdto.StoreRoleImage {
		t.Fatalf("值不等的命中不应挂上视频作品（等值才挂）: %+v", n)
	}
	wj := smWorkOf(t, res, "fs:张三-02.jpg")
	if wj.RuleID != "" || wj.WorkType != sdkdto.ResourceTypeImage {
		t.Fatalf("值不等的 jpg 应回落图片单文件作品: %+v", *wj)
	}
}

// TestStructureScenario14DirectorySet 场景14（第八版新增）：一个目录一个集——
// 归集依据=所属目录（成员作品主文件的直接父目录，从库根算起的完整路径；决策
// 20），集名留空走兜底（=该目录路径），同一目录下的视频归成一个集。
func TestStructureScenario14DirectorySet(t *testing.T) {
	files := []ScanFile{smFile("动画/第一季/e1.mp4"), smFile("动画/第一季/e2.mp4"), smFile("动画/第二季/o.mp4")}
	rules := []RuleEntry{smWorksetRule("set-dir",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingDirectory},
		nil)}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 3 {
		t.Fatalf("三件单文件作品，实际 %d", len(res.Works))
	}
	if len(res.Worksets) != 2 {
		t.Fatalf("两个目录应各成一集，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	s1 := smWorksetOf(t, res, "set-dir", "动画/第一季")
	if !reflect.DeepEqual(s1.MemberWorkKeys, []string{"fs:动画/第一季/e1.mp4", "fs:动画/第一季/e2.mp4"}) {
		t.Fatalf("第一季集成员不符: %v", s1.MemberWorkKeys)
	}
	if s1.Name != "动画/第一季" || !s1.NameFromFallback {
		t.Fatalf("集名留空应兜底为目录路径并记兜底: %+v", *s1)
	}
	s2 := smWorksetOf(t, res, "set-dir", "动画/第二季")
	if !reflect.DeepEqual(s2.MemberWorkKeys, []string{"fs:动画/第二季/o.mp4"}) || s2.Name != "动画/第二季" || !s2.NameFromFallback {
		t.Fatalf("第二季集不符: %+v", *s2)
	}
}

// TestStructureScenario15SeqKeySet 场景15（第八版新增）：按成套归集——归集依
// 据=序列群键（成员条件含序列行，取成员作品主文件那一条序列行求值得到的群
// 键；决策20），集名取不到时兜底为群键。同一套的各话归成一个集；落单成员（不
// 足成群下限）不成集。
func TestStructureScenario15SeqKeySet(t *testing.T) {
	files := []ScanFile{smFile("第集A话_01.mp4"), smFile("第集A话_02.mp4"), smFile("第集A话_03.mp4"), smFile("第集B话_01.mp4")}
	rules := []RuleEntry{smWorksetRule("set-seq",
		[]StructureMember{{Rows: []CondxRow{structureSeqRow(`第{公共段}话_{序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		[]StructureIdentityPart{{Capture: "seq"}})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 4 {
		t.Fatalf("四件单文件作品，实际 %d", len(res.Works))
	}
	if len(res.Worksets) != 1 {
		t.Fatalf("同群键三话应归成一个集、落单成员不成集，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	set := smWorksetOf(t, res, "set-seq", "集A")
	if !reflect.DeepEqual(set.MemberWorkKeys, []string{"fs:第集A话_01.mp4", "fs:第集A话_02.mp4", "fs:第集A话_03.mp4"}) {
		t.Fatalf("集A 成员不符: %v", set.MemberWorkKeys)
	}
	// 集名占位词 {序号} 组内逐话互异——兜底为群键并记「集名来自兜底」。
	if set.Name != "集A" || !set.NameFromFallback {
		t.Fatalf("集名应兜底为序列群键: %+v", *set)
	}
	if n := smFileNoteOf(t, res, "第集B话_01.mp4"); len(n.WorkKeys) != 1 {
		t.Fatalf("落单成员按范围表自成单文件作品: %+v", n)
	}
}

// TestStructureScenario15SeqKeyTwoSetsInDirectory 场景15 补断言（决策24 两档
// 语义复核）：同目录内成套（缺省）键=目录键加序列各段——同一目录里两套序列
// 按各段分成两个集；纯 {序号} 序列行（行内群键空串）在嵌套目录里由目录锚承
// 载键——一目录一集、兜底集名=直接父目录名；落单（同目录同键成员数不足下
// 限）照旧不成集。
func TestStructureScenario15SeqKeyTwoSetsInDirectory(t *testing.T) {
	// （a）同目录两套命名序列（{公共段}_{序号}）分成两个集，兜底集名=各段。
	files := []ScanFile{
		smFile("动画/第一季/集A_01.mp4"), smFile("动画/第一季/集A_02.mp4"),
		smFile("动画/第一季/集B_01.mp4"), smFile("动画/第一季/集B_02.mp4"),
	}
	rules := []RuleEntry{smWorksetRule("set-two",
		[]StructureMember{{Rows: []CondxRow{structureSeqRow(`{公共段}_{序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		nil)}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Worksets) != 2 {
		t.Fatalf("同目录两套序列应按各段分成两个集，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	setA := smWorksetOf(t, res, "set-two", "集A")
	if !reflect.DeepEqual(setA.MemberWorkKeys, []string{"fs:动画/第一季/集A_01.mp4", "fs:动画/第一季/集A_02.mp4"}) ||
		setA.Name != "集A" || !setA.NameFromFallback {
		t.Fatalf("集A 应独立成集、集名兜底为各段: %+v", *setA)
	}
	smWorksetOf(t, res, "set-two", "集B")

	// （b）纯 {序号} 序列行（行内群键空串）在嵌套目录里一目录一集、兜底集名
	// =直接父目录名（场景15——模板只有 {序号} 时集名=目录名）；隔壁目录独苗
	// 成员数不足下限（数同目录兄弟两档都不动）不成集。
	pure := []ScanFile{
		smFile("画集/第一季/01.jpg"), smFile("画集/第一季/02.jpg"),
		smFile("画集/第一季/03.jpg"), smFile("画集/第二季/01.jpg"),
	}
	pureRules := []RuleEntry{smWorksetRule("set-pure",
		[]StructureMember{{Rows: []CondxRow{structureSeqRow(`{序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		nil)}
	pureRes := matchStructures(pure, pure, pureRules, nil, smTypeIndex(), nil)
	if len(pureRes.Works) != 4 {
		t.Fatalf("四件单文件作品，实际 %d", len(pureRes.Works))
	}
	if len(pureRes.Worksets) != 1 {
		t.Fatalf("纯序列应一目录一集（第一季三件成套），实际 %d（%+v）", len(pureRes.Worksets), pureRes.Worksets)
	}
	set := smWorksetOf(t, pureRes, "set-pure", "第一季")
	if set.Name != "第一季" || !set.NameFromFallback {
		t.Fatalf("纯序列兜底集名应为直接父目录名: %+v", *set)
	}
	if !reflect.DeepEqual(set.MemberWorkKeys, []string{"fs:画集/第一季/01.jpg", "fs:画集/第一季/02.jpg", "fs:画集/第一季/03.jpg"}) {
		t.Fatalf("第一季集成员不符: %v", set.MemberWorkKeys)
	}
	if n := smFileNoteOf(t, pureRes, "画集/第二季/01.jpg"); len(n.WorkKeys) != 1 {
		t.Fatalf("落单成员照旧不成集: %+v", n)
	}
}

// TestStructureScenario16CrossDirectorySeqSet 场景16（第十版新增，决策24）：
// 同一作品的文件被错放进不同目录——两个目录里同名序列的文件选「跨目录成套」
// 并成一个集（键=序列各段、不含目录）；同形态选缺省的「同目录内成套」分成两
// 个集（键含目录锚）。代价知情（方案场景16 行）：跨目录档键与兜底集名都不含
// 目录，两部同名作品的序列也会并成一个集。
func TestStructureScenario16CrossDirectorySeqSet(t *testing.T) {
	files := []ScanFile{
		smFile("上部/错放A 第01话.mp4"), smFile("上部/错放A 第02话.mp4"), smFile("上部/错放A 第03话.mp4"),
		smFile("下部/错放A 第01话.mp4"), smFile("下部/错放A 第02话.mp4"), smFile("下部/错放A 第03话.mp4"),
	}
	members := []StructureMember{{Rows: []CondxRow{structureSeqRow(`{集名} 第{序号}话`)}}}
	cross := []RuleEntry{smWorksetRule("set-cross", members,
		&StructureGrouping{Mode: StructureGroupingSeqKey, Scope: StructureGroupingScopeCrossDir}, nil)}
	crossRes := matchStructures(files, files, cross, nil, smTypeIndex(), nil)
	if len(crossRes.Works) != 6 {
		t.Fatalf("六件单文件作品，实际 %d", len(crossRes.Works))
	}
	if len(crossRes.Worksets) != 1 {
		t.Fatalf("跨目录成套应把两目录同名序列并成一个集，实际 %d（%+v）", len(crossRes.Worksets), crossRes.Worksets)
	}
	set := smWorksetOf(t, crossRes, "set-cross", "错放A")
	if !reflect.DeepEqual(set.MemberWorkKeys, []string{
		"fs:上部/错放A 第01话.mp4", "fs:上部/错放A 第02话.mp4", "fs:上部/错放A 第03话.mp4",
		"fs:下部/错放A 第01话.mp4", "fs:下部/错放A 第02话.mp4", "fs:下部/错放A 第03话.mp4"}) {
		t.Fatalf("跨目录集成员应含两目录全部六件: %v", set.MemberWorkKeys)
	}
	if set.Name != "错放A" || !set.NameFromFallback {
		t.Fatalf("兜底集名应取序列各段（不含目录）: %+v", *set)
	}

	// 同形态缺省档（同目录内成套）：键含目录锚——两目录各成一集。
	def := []RuleEntry{smWorksetRule("set-def", members,
		&StructureGrouping{Mode: StructureGroupingSeqKey}, nil)}
	defRes := matchStructures(files, files, def, nil, smTypeIndex(), nil)
	if len(defRes.Worksets) != 2 {
		t.Fatalf("同目录内成套应分成两个集，实际 %d（%+v）", len(defRes.Worksets), defRes.Worksets)
	}
	up := smWorksetOf(t, defRes, "set-def", "错放A")
	if !reflect.DeepEqual(up.MemberWorkKeys, []string{"fs:上部/错放A 第01话.mp4", "fs:上部/错放A 第02话.mp4", "fs:上部/错放A 第03话.mp4"}) {
		t.Fatalf("上部集成员不符: %v", up.MemberWorkKeys)
	}
	if n := smFileNoteOf(t, defRes, "下部/错放A 第01话.mp4"); len(n.WorkKeys) != 1 {
		t.Fatalf("下部作品照常成件、各自归集: %+v", n)
	}
}

// TestStructureExtraGroupingConditions 对账结论 3.2「两个成员之间的额外归组
// 条件」：标识支持多个占位词与字面拼接（目录名加文件名的复合标识，场景13 同
// 源）；序列条件行命中的文件，标识直接写它模板里的占位词，不另设「序列群键」
// 成分（决策19）。
func TestStructureExtraGroupingConditions(t *testing.T) {
	// （a）目录名+文件名的复合标识（占位词×2+字面分隔）：同名文件按目录拆开。
	files := []ScanFile{smFile("作者甲/a.jpg"), smFile("作者甲/b.jpg"), smFile("作者乙/a.jpg")}
	rules := []RuleEntry{smWorkRule("work-image", sdkdto.ResourceTypeImage,
		[]StructureTrack{{Role: sdkdto.StoreRoleImage, Rows: []CondxRow{
			smDirRow(`{作者}`),
			{Connector: "and", Condition: &Condx{
				Target: CondxTargetFile, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `{作品}`},
				Attach: []CondxAttach{{Kind: CondxAttachFileExt, Value: ".jpg"}},
			}},
		}, Identity: []StructureIdentityPart{{Capture: "author"}, {Literal: "_"}, {Capture: "work"}}}})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 3 {
		t.Fatalf("复合标识应拆出 3 件作品，实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	for _, key := range []string{"f:work-image:作者甲/a.jpg", "f:work-image:作者甲/b.jpg", "f:work-image:作者乙/a.jpg"} {
		smWorkOf(t, res, key)
	}
	if n := smFileNoteOf(t, res, "作者乙/a.jpg"); !reflect.DeepEqual(n.WorkKeys, []string{"f:work-image:作者乙/a.jpg"}) {
		t.Fatalf("同名文件不应跨目录误挂: %+v", n)
	}

	// （b）序列行的模板占位词直接作标识（决策19）：主文件轨与字幕轨都以序列
	// 行命中、标识={公共段}——同公共段的几份各成一件、字幕两份共用。主文件
	// 轨以成员类型过滤只认视频类成员；字幕轨不过滤（字幕扩展名不在类型词表
	// 内，未认领的文件才流入该轨）。
	mainSeq := structureSeqRow(`{公共段}_{序号}`)
	mainSeq.Condition.Attach = []CondxAttach{{Kind: CondxAttachSeqMemberType, Types: []string{"video"}}}
	keyIdentity := []StructureIdentityPart{{Capture: "key"}}
	seqFiles := []ScanFile{smFile("第seqA_01.mp4"), smFile("第seqA_02.mp4"), smFile("第seqA_01.srt"), smFile("第seqA_02.srt")}
	seqRules := []RuleEntry{smWorkRule("work-video", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{mainSeq}, Identity: keyIdentity},
			{Role: "subtitle", Rows: []CondxRow{structureSeqRow(`{公共段}_{序号}`)}, Identity: keyIdentity},
		})}
	seqRes := matchStructures(seqFiles, seqFiles, seqRules, nil, smTypeIndex(), nil)
	if len(seqRes.Works) != 2 {
		t.Fatalf("同公共段的两份主文件应各成一件作品（两集各一件），实际 %d", len(seqRes.Works))
	}
	for _, key := range []string{"f:work-video:第seqA_01.mp4", "f:work-video:第seqA_02.mp4"} {
		w := smWorkOf(t, seqRes, key)
		if got := smTrackFiles(t, w, "subtitle"); !reflect.DeepEqual(got, []string{"第seqA_01.srt", "第seqA_02.srt"}) {
			t.Fatalf("%s 字幕按公共段等值共用两份: %v", key, got)
		}
	}
}

// TestStructureIncompleteMissingRequiredTrack 必含轨缺失记「不完整」：自定义
// 类型第二个必含轨没有成员——作品照常成件并记「不完整：缺少」。
func TestStructureIncompleteMissingRequiredTrack(t *testing.T) {
	files := []ScanFile{smFile("001.mp4")}
	rules := []RuleEntry{smWorkRule("work-duo", "duo",
		[]StructureTrack{
			{Role: "duoMain", Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()},
			{Role: "duoExtra", Rows: []CondxRow{smFileExtRow(`{作品}`, ".ini")}, Identity: smWorkIdentity()},
		})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 1 {
		t.Fatalf("缺下界轨照常成件，实际 %d 件", len(res.Works))
	}
	w := smWorkOf(t, res, "f:work-duo:001.mp4")
	if len(w.Incomplete) != 1 {
		t.Fatalf("应记一条不完整原因: %v", w.Incomplete)
	}
	ic := w.Incomplete[0]
	if ic.Role != "duoExtra" || ic.Kind != structureIncompleteMissing {
		t.Fatalf("缺失必含轨的结构化字段不符: %+v", ic)
	}
	if got := w.incompleteReasons(); !reflect.DeepEqual(got, []string{"不完整：缺少 duoExtra"}) {
		t.Fatalf("缺失文案不符: %v", got)
	}
	if smFileNoteOf(t, res, "001.mp4").TrackRole != "duoMain" {
		t.Fatalf("主文件轨角色不符")
	}
}

// TestStructureDeterminism 两轮同输入结果全等（确定性）。
func TestStructureDeterminism(t *testing.T) {
	files := smScenario1Files()
	rules := append(smScenario1Rules(), smWorksetRule("set-ep",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: smWorkIdentity()},
		smWorkIdentity()))
	first := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	second := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("两轮同输入的结构匹配产出应全等")
	}
	if len(first.Files) != len(files) {
		t.Fatalf("文件行注记应与输入同长: %d vs %d", len(first.Files), len(files))
	}
	// 增量轮形态：求值面与全量树清单不同也不影响两轮各自的全等。
	mixed1 := matchStructures(files, append(append([]ScanFile{}, files...), smFile("z.tmp")), rules, nil, smTypeIndex(), nil)
	mixed2 := matchStructures(files, append(append([]ScanFile{}, files...), smFile("z.tmp")), rules, nil, smTypeIndex(), nil)
	if !reflect.DeepEqual(mixed1, mixed2) {
		t.Fatalf("增量形态两轮同输入应全等")
	}
	if !reflect.DeepEqual(mixed1.Works, first.Works) {
		t.Fatalf("树面清单只供求值面构造，不应改变作品清单")
	}
}

// TestDefaultSingleFileScope 单文件作品范围表数据化（决策8）：.bmp/.tiff/.tif
// 不再自动成作品、unknown 类型不再自动成作品、.md 归专栏正文；范围表是
// 「类型、主角色、扩展名集合」的按类型数据。
func TestDefaultSingleFileScope(t *testing.T) {
	// 三类图片文件退出范围表。
	for _, ext := range []string{".bmp", ".tiff", ".tif"} {
		if _, ok := singleFileScopeOfName("x" + ext); ok {
			t.Fatalf("%s 不应再在单文件作品范围表内（决策8）", ext)
		}
		if got := classifyResourceType("x" + ext); got != sdkdto.ResourceTypeUnknown {
			t.Fatalf("classifyResourceType(x%s) = %q，应为 unknown", ext, got)
		}
	}
	// .md 归专栏正文：类型 article、主角色 document（正文）。
	row, ok := singleFileScopeOfName("x.md")
	if !ok || row.resourceType != sdkdto.ResourceTypeArticle || row.mainRole != sdkdto.StoreRoleDocument {
		t.Fatalf(".md 范围表行不符: %+v ok=%v", row, ok)
	}
	if got := classifyResourceType("x.md"); got != sdkdto.ResourceTypeArticle {
		t.Fatalf("classifyResourceType(x.md) = %q，应为 article", got)
	}
	// 视频保留既有 12 种扩展名（与 thumbnail.go 同源）。
	if len(videoExtensions) != 12 {
		t.Fatalf("videoExtensions 应为 12 种，实际 %d", len(videoExtensions))
	}
	for ext := range videoExtensions {
		if row, ok := singleFileScopeOfName("x" + ext); !ok || row.resourceType != sdkdto.ResourceTypeVideo || row.mainRole != sdkdto.StoreRoleVideoMain {
			t.Fatalf("视频扩展名 %s 应在范围表内且主角色 videoMain: %+v ok=%v", ext, row, ok)
		}
	}
	// 其余类型的主角色映射。
	cases := []struct {
		rt   string
		role string
	}{
		{sdkdto.ResourceTypeImage, sdkdto.StoreRoleImage},
		{sdkdto.ResourceTypeAudio, sdkdto.StoreRoleAudioMain},
		{sdkdto.ResourceTypeDocument, sdkdto.StoreRoleDocument},
		{sdkdto.ResourceTypeArticle, sdkdto.StoreRoleDocument},
	}
	for _, c := range cases {
		if got := mainStoreRole(c.rt); got != c.role {
			t.Fatalf("mainStoreRole(%q) = %q，应为 %q", c.rt, got, c.role)
		}
	}
	// unknown 不在表内：类型判 unknown、主角色为空串（旧 image 兜底退役）。
	if got := mainStoreRole(sdkdto.ResourceTypeUnknown); got != "" {
		t.Fatalf("unknown 不再兜底 image，实际 %q", got)
	}
	if _, ok := singleFileScopeOfName("x.xyz"); ok {
		t.Fatalf("范围外扩展名不应在表内")
	}
	// 求值侧：范围表内各自成件（.md=article 作品）、范围外与 bmp 不成件。
	files := []ScanFile{smFile("a.jpg"), smFile("b.md"), smFile("c.bmp"), smFile("d.xyz")}
	res := matchStructures(files, files, nil, nil, smTypeIndex(), nil)
	if len(res.Works) != 2 {
		t.Fatalf("应成 2 件单文件作品（jpg+md），实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	wj := smWorkOf(t, res, "fs:a.jpg")
	if wj.WorkType != sdkdto.ResourceTypeImage {
		t.Fatalf("a.jpg 作品类型不符: %+v", *wj)
	}
	wm := smWorkOf(t, res, "fs:b.md")
	if wm.WorkType != sdkdto.ResourceTypeArticle {
		t.Fatalf("b.md 应为专栏单文件作品: %+v", *wm)
	}
	if got := smTrackFiles(t, wm, sdkdto.StoreRoleDocument); !reflect.DeepEqual(got, []string{"b.md"}) {
		t.Fatalf("专栏正文轨成员不符: %v", got)
	}
	for _, rel := range []string{"c.bmp", "d.xyz"} {
		if n := smFileNoteOf(t, res, rel); n.InImportScope || len(n.WorkKeys) != 0 {
			t.Fatalf("%s 不应自动成作品（范围外）: %+v", rel, n)
		}
	}
}

// workKeysForTest 作品键清单（失败信息用）。
func workKeysForTest(res *structureMatchResult) []string {
	out := make([]string, 0, len(res.Works))
	for i := range res.Works {
		out = append(out, res.Works[i].Key)
	}
	return out
}

// TestStructureWorksetArchiveOrderFirstCome 作品集档案序先到先得（对账：旧
// TestWorkSetAggArchiveOrderFirstCome）：两条作品集规则命中同一批作品时，档案
// 序居前者先归集、被归属的作品不再改判（takenSets 先到先得——structure_matching
// 的集归属先后）；居后规则只得剩余作品。
func TestStructureWorksetArchiveOrderFirstCome(t *testing.T) {
	files := []ScanFile{smFile("x01.mp4"), smFile("x02.mp4"), smFile("x03.mp4")}
	rules := []RuleEntry{
		smWorksetRule("set-first",
			[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}}},
			&StructureGrouping{Mode: StructureGroupingManual, Parts: smWorkIdentity()},
			smWorkIdentity()),
		smWorksetRule("set-second",
			[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}}},
			&StructureGrouping{Mode: StructureGroupingManual, Parts: smWorkIdentity()},
			smWorkIdentity()),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	// 档案序居前的规则先归集：它把三个标识值（x01/x02/x03）各成集并全部占位，
	// 居后规则无可归作品（先到先得）。
	if len(res.Worksets) != 3 {
		t.Fatalf("档案序居前的规则应把三个标识值各成一集，实际 %d", len(res.Worksets))
	}
	for _, w := range res.Worksets {
		if w.RuleID != "set-first" {
			t.Fatalf("全部作品已被在先规则归属，居后规则不应产出集: %+v", res.Worksets)
		}
	}
	if got := smWorksetOf(t, res, "set-first", "x01"); !reflect.DeepEqual(got.MemberWorkKeys, []string{"fs:x01.mp4"}) {
		t.Fatalf("集成员不符: %+v", got)
	}
}

// TestStructureTrackBooleanShapeGate 轨成员判定读布尔形态字面（对账：旧
// TestAggregationBooleanShapeGate/TestConnectorLiteralMembership 的成员判定
// 内核锚）：轨行支持括号子组、行级非与行间 and——主文件轨 =（{作品}.mp4）且
// 非 {任意}.md：门内文件照常落主文件轨、门不过的文件（草稿 .md）不入命中面；
// 行级非把整行命中取反；行间 and 按字面生效；字幕轨独立照常。
func TestStructureTrackBooleanShapeGate(t *testing.T) {
	files := []ScanFile{smFile("d/a.mp4"), smFile("d/a.zh.srt"), smFile("d/草稿.md")}
	rule := smWorkRule("work-gate", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{
				{Group: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}},
				{Connector: "and", Negated: true, Condition: &Condx{
					Target: CondxTargetFile, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `{任意}`},
					Attach: []CondxAttach{{Kind: CondxAttachFileExt, Value: ".md"}},
				}},
			}, Identity: smWorkIdentity()},
			{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{作品}.{任意}`, ".srt")}, Identity: smWorkIdentity()},
		})
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Works) != 2 {
		t.Fatalf("门内视频应照常成件（md 按决策8 回落专栏单文件作品），实际 %d", len(res.Works))
	}
	w := smWorkOf(t, res, "f:work-gate:d/a.mp4")
	if got := smTrackFiles(t, w, "subtitle"); !reflect.DeepEqual(got, []string{"d/a.zh.srt"}) {
		t.Fatalf("字幕轨成员不符: %v", got)
	}
	// 布尔门不过的文件不入轨命中面；md 在范围表内（专栏）→ 回落单文件作品。
	md := smWorkOf(t, res, "fs:d/草稿.md")
	if md.RuleID != "" || md.WorkType != sdkdto.ResourceTypeArticle {
		t.Fatalf("门外的 md 应按范围表回落专栏单文件作品: %+v", md)
	}
	if smTrackFiles2(md, "subtitle") != nil {
		t.Fatalf("门外的 md 不应进任何轨: %+v", md)
	}
}

// —— 提取求值一步（决策22·技术要点十）——
//
// smExtractDeclsOf 流水线结论按键取声明清单（断言助手：决策 相对路径 → 该文件
// 的声明「维度=值」清单）。
func smExtractDeclsOf(t *testing.T, decisions []FileDecision, rel string) map[string]string {
	t.Helper()
	for i := range decisions {
		if decisions[i].RelPath == rel {
			out := make(map[string]string, len(decisions[i].Declarations))
			for _, d := range decisions[i].Declarations {
				out[string(d.Dimension)+"="+d.Value] = d.RuleID
			}
			return out
		}
	}
	t.Fatalf("未找到文件 %q 的结论", rel)
	return nil
}

// TestStructureExtractionMemberValues 提取求值一步·取值面（决策22 第 2/3/4
// 条）：提取动作按卡引用，成员文件各自从「它实际命中的那一行」的卡命中上下文
// 取值——主文件取主文件卡、字幕成员取字幕卡；单文件作品即它自己；非成员文件
// （003.srt 无主文件成组，挂不上）不产声明；声明归属产出规则、来源=文件名解析。
func TestStructureExtractionMemberValues(t *testing.T) {
	rules := smScenario1Rules()
	rules[0].Extractions = []ExtractionAction{
		{Dimension: DimTitle, From: FromCapture, CaptureName: "work",
			Card: &StructureCardRef{TrackRole: sdkdto.StoreRoleVideoMain}},
		{Dimension: DimAuthor, From: FromCapture, CaptureName: "work",
			Card: &StructureCardRef{TrackRole: "subtitle"}},
	}
	files := smScenario1Files()
	decisions, res := RunPipelineWithTypes(files, rules, nil, smTypeIndex())
	if len(res.Works) != 2 {
		t.Fatalf("结构匹配产出不符: works=%d", len(res.Works))
	}
	// 主文件=主文件卡命中行取值（001.mp4 命中 .mp4 行、002.mp4 同）。
	if got := smExtractDeclsOf(t, decisions, "001.mp4"); got["title=001"] != "work-video" {
		t.Fatalf("001.mp4 应有 主文件卡提取 title=001（归属 work-video）: %v", got)
	}
	if got := smExtractDeclsOf(t, decisions, "002.mp4"); got["title=002"] != "work-video" {
		t.Fatalf("002.mp4 单文件作品应取自身主文件卡值 title=002: %v", got)
	}
	// 字幕成员=字幕卡取值。
	if got := smExtractDeclsOf(t, decisions, "001.srt"); got["author=001"] != "work-video" {
		t.Fatalf("001.srt 字幕成员应取字幕卡值 author=001: %v", got)
	}
	// 非成员文件不产声明（003.srt 无主文件成组——挂不上作品轨）。
	if got := smExtractDeclsOf(t, decisions, "003.srt"); len(got) != 0 {
		t.Fatalf("003.srt 非成员不应有任何声明: %v", got)
	}
	// 声明落成员文件、来源=文件名解析（取自命中行捕获）。
	for i := range decisions {
		for _, d := range decisions[i].Declarations {
			if d.RuleID == "work-video" && d.Source != SourceFilename {
				t.Fatalf("%s 的结构提取声明来源应为 filename: %+v", decisions[i].RelPath, d)
			}
		}
	}
}

// TestStructureExtractionMultiRowCardAnyHit 多行卡命中任行都取得到值（决策22
// 第 3 条·验收12）：主文件卡两行（.mp4 与 .mkv），两种封装各成一件作品，各从
// 「它实际命中的那一行」取同名的占位词值——不必每行各配一个动作。
func TestStructureExtractionMultiRowCardAnyHit(t *testing.T) {
	rule := smWorkRule("work-anyrow", sdkdto.ResourceTypeVideo,
		[]StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{
				smFileExtRow(`{作品}`, ".mp4"),
				{Connector: "or", Condition: &Condx{
					Target: CondxTargetFile, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `{作品}`},
					Attach: []CondxAttach{{Kind: CondxAttachFileExt, Value: ".mkv"}},
				}},
			}, Identity: smWorkIdentity()},
		})
	rule.Extractions = []ExtractionAction{{Dimension: DimTitle, From: FromCapture, CaptureName: "work",
		Card: &StructureCardRef{TrackRole: sdkdto.StoreRoleVideoMain}}}
	files := []ScanFile{smFile("甲.mp4"), smFile("乙.mkv")}
	decisions, res := RunPipelineWithTypes(files, []RuleEntry{rule}, nil, smTypeIndex())
	if len(res.Works) != 2 {
		t.Fatalf("两种封装各成一件，实际 %d", len(res.Works))
	}
	if got := smExtractDeclsOf(t, decisions, "甲.mp4"); got["title=甲"] != "work-anyrow" {
		t.Fatalf(".mp4 行命中应取值 title=甲: %v", got)
	}
	if got := smExtractDeclsOf(t, decisions, "乙.mkv"); got["title=乙"] != "work-anyrow" {
		t.Fatalf(".mkv 行命中（同卡另一行）应取值 title=乙: %v", got)
	}
}

// TestStructureExtractionWorksetMainFiles 集规则取成员作品的主文件（决策22 第
// 2 条·作品集分支）：成员条件卡按组序引用，声明落在各成员作品的主文件上——
// 非主文件成员（此处无）与未入集作品不产声明。
func TestStructureExtractionWorksetMainFiles(t *testing.T) {
	work := smWorkRule("work-video", sdkdto.ResourceTypeVideo,
		[]StructureTrack{{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()}})
	work.Extractions = []ExtractionAction{{Dimension: DimTitle, From: FromCapture, CaptureName: "work",
		Card: &StructureCardRef{TrackRole: sdkdto.StoreRoleVideoMain}}}
	ws := smWorksetRule("set-dir",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingDirectory}, nil)
	ws.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "work",
		Card: &StructureCardRef{MemberGroup: 1}}}
	files := []ScanFile{smFile("甲/m1.mp4"), smFile("甲/m2.mp4"), smFile("乙/n.mp4")}
	decisions, res := RunPipelineWithTypes(files, []RuleEntry{work, ws}, nil, smTypeIndex())
	if len(res.Works) != 3 || len(res.Worksets) != 2 {
		t.Fatalf("两目录各成集（甲 2 件、乙 1 件），实际 works=%d worksets=%d", len(res.Works), len(res.Worksets))
	}
	// 作品规则声明照常落在各主文件；集规则声明落在同批主文件（成员作品主文件）。
	for _, rel := range []string{"甲/m1.mp4", "甲/m2.mp4", "乙/n.mp4"} {
		base := strings.TrimSuffix(strings.Split(rel, "/")[1], ".mp4")
		got := smExtractDeclsOf(t, decisions, rel)
		if got["title="+base] != "work-video" {
			t.Fatalf("%s 应有作品规则 title 声明: %v", rel, got)
		}
		if got["author="+base] != "set-dir" {
			t.Fatalf("%s 应有集规则成员条件卡 author 声明: %v", rel, got)
		}
	}
}

// TestStructureExtractionDeterminismWithRules 提取登记面不改变结构匹配产出
// （对账：场景7 的全等锚在带提取动作的规则上仍成立——两轮同输入含登记面的
// 整个产出全等）。
func TestStructureExtractionDeterminismWithRules(t *testing.T) {
	rules := smScenario1Rules()
	rules[0].Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "work",
		Card: &StructureCardRef{TrackRole: sdkdto.StoreRoleVideoMain}}}
	files := smScenario1Files()
	a := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	b := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("两轮同输入（含提取登记面）应全等")
	}
	plain := smScenario1Rules()
	c := matchStructures(files, files, plain, nil, smTypeIndex(), nil)
	if !reflect.DeepEqual(a.Works, c.Works) || !reflect.DeepEqual(a.Files, c.Files) || !reflect.DeepEqual(a.Worksets, c.Worksets) {
		t.Fatalf("提取动作不应改变结构匹配清单与行注记（场景7 对账）")
	}
}

// —— 说明规则的配对求值（CF 决策26/27——主文件模式×说明文件模式×文件间关系，
// 在成件之前求值、产出主文件上的内容声明）——

// smNoteRule 构造启用的说明规则（CF 决策26/27 落档形：主文件模式 target＋说明
// 文件模式 source＋文件间关系 link；content 为内容去向）。
func smNoteRule(id string, notes []StructureNote) RuleEntry {
	return RuleEntry{
		ID: id, Description: id, Source: RuleSourceManual, Enabled: true,
		Category:  RuleCategoryNote,
		Structure: &RuleStructure{Notes: notes},
	}
}

// smNote 构造一份说明项（target/source 各为一行条件；equal 单对 target/source
// 拼接行、可另加 sameDirectory）。
func smNote(name, targetTpl, targetExt, sourceTpl, sourceExt string,
	targetParts, sourceParts []StructureNoteLinkPart, sameDir bool) StructureNote {
	row := func(tpl, ext string) CondxRow {
		return smFileExtRow(tpl, ext)
	}
	link := &StructureNoteLink{SameDirectory: sameDir}
	if targetParts != nil {
		link.Equal = []StructureNoteLinkPair{{Target: targetParts, Source: sourceParts}}
	}
	return StructureNote{
		Name:    name,
		Target:  &StructureNotePattern{Rows: []CondxRow{row(targetTpl, targetExt)}},
		Source:  &StructureNotePattern{Rows: []CondxRow{row(sourceTpl, sourceExt)}},
		Link:    link,
		Content: []MetadataDimension{DimDescription},
	}
}

// smCap 占位项（捕获＋位次）；smLit 字面项。
func smCap(name string, occur int) StructureNoteLinkPart {
	return StructureNoteLinkPart{Capture: name, Occur: occur}
}

func smLit(v string) StructureNoteLinkPart {
	return StructureNoteLinkPart{Literal: v}
}

// smNoteDeclsOf 按相对路径取配对求值产出的内容声明序列。
func smNoteDeclsOf(t *testing.T, res *structureMatchResult, rel string) []MetadataDeclaration {
	t.Helper()
	decls, ok := res.NoteDecls[rel]
	if !ok || len(decls) == 0 {
		t.Fatalf("配对求值应有 %s 上的内容声明（现有 %d 个落点）", rel, len(res.NoteDecls))
	}
	return decls
}

// TestCFScenario1SameNameSingleFile 场景1（同名配对·单文件作品）：a.jpg 配
// a.txt，{名} 相等——描述进 a.jpg；a.jpg 单文件成件；a.txt 认领不导入。
func TestCFScenario1SameNameSingleFile(t *testing.T) {
	files := []ScanFile{smFile("a.jpg"), smFile("a.txt")}
	files[0].CompanionText = ""
	files[1].CompanionText = "封面说明正文"
	rules := []RuleEntry{smNoteRule("note-pair", []StructureNote{
		smNote("说明", `{作品}`, ".jpg", `{作品}`, ".txt",
			[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
	})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	decls := smNoteDeclsOf(t, res, "a.jpg")
	if len(decls) != 1 || decls[0].Dimension != DimDescription || decls[0].Value != "封面说明正文" ||
		decls[0].Source != SourceContent || decls[0].RuleID != "note-pair" {
		t.Fatalf("a.jpg 应得到说明文件正文的描述声明: %+v", decls)
	}
	// a.jpg 单文件成件（范围表 image 作品）。
	w := smWorkOf(t, res, "fs:a.jpg")
	if w.WorkType != sdkdto.ResourceTypeImage || w.MainFile != "a.jpg" {
		t.Fatalf("a.jpg 应单文件成件: %+v", *w)
	}
	// a.txt 认领不导入（说明文件与作品解耦）。
	note := smFileNoteOf(t, res, "a.txt")
	if len(note.WorkKeys) != 0 || note.InImportScope || len(note.NoteRuleIDs) != 1 || note.NoteTargets != 1 {
		t.Fatalf("a.txt 应认领不导入并登记配对: %+v", note)
	}
}

// TestCFScenario2SameNameMultiFileWork 场景2（同名配对·多文件作品）：001.mp4
// 为作品主文件——描述落在主文件上；001.txt 认领不导入、不进作品轨。
func TestCFScenario2SameNameMultiFileWork(t *testing.T) {
	files := []ScanFile{smFile("001.mp4"), smFile("001.srt"), smFile("001.txt")}
	files[2].CompanionText = "第一话梗概"
	rules := []RuleEntry{
		smScenario1Rules()[0],
		smNoteRule("note-pair", []StructureNote{
			smNote("说明", `{作品}`, ".mp4", `{作品}`, ".txt",
				[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
		}),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	decls := smNoteDeclsOf(t, res, "001.mp4")
	if len(decls) != 1 || decls[0].Value != "第一话梗概" {
		t.Fatalf("描述应落主文件 001.mp4: %+v", decls)
	}
	// 主文件与字幕轨照常成件（配对求值不认领主文件）；001.txt 不进任何轨。
	w := smWorkOf(t, res, "f:work-video:001.mp4")
	if got := smTrackFiles(t, w, sdkdto.StoreRoleVideoMain); !reflect.DeepEqual(got, []string{"001.mp4"}) {
		t.Fatalf("主文件轨成员不符: %v", got)
	}
	note := smFileNoteOf(t, res, "001.txt")
	if len(note.WorkKeys) != 0 || note.InImportScope || note.TrackRole != "" {
		t.Fatalf("001.txt 认领不导入（不在导入范围、不入任何轨）: %+v", note)
	}
	if len(note.NoteRuleIDs) != 1 || note.NoteTargets != 1 {
		t.Fatalf("001.txt 行注记应登记说明规则与配对数: %+v", note)
	}
}

// TestCFScenario3OneNoteWholeDirectory 场景3（一份说明给全目录）：关系只有
// 「同一目录」——目录下每张图都得到这份说明的描述；跨目录的图片配不到。
func TestCFScenario3OneNoteWholeDirectory(t *testing.T) {
	files := []ScanFile{smFile("卷一/说明.txt"), smFile("卷一/01.jpg"), smFile("卷一/02.jpg"), smFile("卷二/03.jpg")}
	files[0].CompanionText = "全目录总说明"
	rules := []RuleEntry{smNoteRule("note-dir", []StructureNote{
		smNote("说明", `{任意}`, ".jpg", `说明`, ".txt", nil, nil, true),
	})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	for _, rel := range []string{"卷一/01.jpg", "卷一/02.jpg"} {
		decls := smNoteDeclsOf(t, res, rel)
		if len(decls) != 1 || decls[0].Value != "全目录总说明" {
			t.Fatalf("%s 应得到同目录说明的描述: %+v", rel, decls)
		}
	}
	if _, ok := res.NoteDecls["卷二/03.jpg"]; ok {
		t.Fatalf("跨目录图片不应配到（同一目录关系不成立）: %+v", res.NoteDecls["卷二/03.jpg"])
	}
	// 说明文件自身（命中 source）认领不导入；notes 行注记登记两条配对。
	note := smFileNoteOf(t, res, "卷一/说明.txt")
	if note.NoteTargets != 2 || len(note.WorkKeys) != 0 || note.InImportScope {
		t.Fatalf("说明文件应登记两条配对且不导入: %+v", note)
	}
}

// TestCFScenario4CompositeConcatLink 场景4（同目录且两段拼接相等）：主文件
// `{集名} 第{序号}话.mp4`（捕获 setname/seq）配说明 `{作品}.txt`（捕获 work=
// 整段基名「甲-01」）——两边没有同名占位词，靠拼接行对上（target={集名}+字面
// -+{序号} 与 source={work} 各自拼出同值）；「同一目录」防跨目录误配。
func TestCFScenario4CompositeConcatLink(t *testing.T) {
	files := []ScanFile{
		smFile("甲卷/甲 第01话.mp4"), smFile("甲卷/甲 第02话.mp4"),
		smFile("甲卷/甲-01.txt"), smFile("甲卷/甲-02.txt"),
		smFile("乙卷/甲-01.txt"),
	}
	files[2].CompanionText = "第一话说明"
	files[3].CompanionText = "第二话说明"
	files[4].CompanionText = "乙卷同名说明"
	rules := []RuleEntry{smNoteRule("note-concat", []StructureNote{
		smNote("说明", `{集名} 第{序号}话`, ".mp4", `{作品}`, ".txt",
			[]StructureNoteLinkPart{smCap("setname", 1), smLit("-"), smCap("seq", 1)},
			[]StructureNoteLinkPart{smCap("work", 1)}, true),
	})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	d1 := smNoteDeclsOf(t, res, "甲卷/甲 第01话.mp4")
	if len(d1) != 1 || d1[0].Value != "第一话说明" {
		t.Fatalf("拼接+同目录应配到第一话: %+v", d1)
	}
	d2 := smNoteDeclsOf(t, res, "甲卷/甲 第02话.mp4")
	if len(d2) != 1 || d2[0].Value != "第二话说明" {
		t.Fatalf("拼接+同目录应配到第二话: %+v", d2)
	}
	// 乙卷/甲-01.txt：拼接等值成立但「同一目录」不成立——不配（防跨目录误配）。
	if note := smFileNoteOf(t, res, "乙卷/甲-01.txt"); note.NoteTargets != 0 {
		t.Fatalf("跨目录同名说明不应配对（同一目录关系不成立）: %+v", note)
	}
}

// TestCFScenario4bOccurPosition 占位项位次（CF 决策5·自决）：同一模板里同一
// 占位词出现多次时按位次区分——target 取位2+位1 拼出的值与 source 取位1+位2
// 相同才配对；位次寻址错位（都取同位）则配不上（模板语法要求相邻占位词之间有
// 分隔字面，两侧各用不同分隔形）。
func TestCFScenario4bOccurPosition(t *testing.T) {
	files := []ScanFile{smFile("1x2.mp4"), smFile("2-1.txt")}
	files[1].CompanionText = "位次说明"
	rules := []RuleEntry{smNoteRule("note-occur", []StructureNote{
		smNote("说明", `{集名}x{集名}`, ".mp4", `{集名}-{集名}`, ".txt",
			[]StructureNoteLinkPart{smCap("setname", 2), smCap("setname", 1)},
			[]StructureNoteLinkPart{smCap("setname", 1), smCap("setname", 2)}, false),
	})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	// target 位1=1 位2=2，拼接行取位2+位1 拼出 "21"；source 位1=2 位2=1，拼接行
	// 取位1+位2 拼出 "21"——相等才配对。
	decls := smNoteDeclsOf(t, res, "1x2.mp4")
	if len(decls) != 1 || decls[0].Value != "位次说明" {
		t.Fatalf("位次寻址应对上（两边拼出同值 21）: %+v", decls)
	}
}

// TestCFScenario5ManyToManyPending 场景5（一份说明配多件、一件配多份）：一份
// 说明文件配两个主文件（多对多的「一对多」侧）；同一主文件被两条说明规则配上
// 同一维度——两个值并存（声明落位两条），落位接线后进待裁决（声明7）。
func TestCFScenario5ManyToManyPending(t *testing.T) {
	files := []ScanFile{smFile("a.mp4"), smFile("a甲.txt"), smFile("a乙.txt")}
	files[1].CompanionText = "甲说明"
	files[2].CompanionText = "乙说明"
	rules := []RuleEntry{
		smNoteRule("note-1", []StructureNote{
			smNote("说明甲", `{作品}`, ".mp4", `{作品}甲`, ".txt",
				[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
		}),
		smNoteRule("note-2", []StructureNote{
			smNote("说明乙", `{作品}`, ".mp4", `{作品}乙`, ".txt",
				[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
		}),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	decls := smNoteDeclsOf(t, res, "a.mp4")
	if len(decls) != 2 || decls[0].Value != "甲说明" || decls[1].Value != "乙说明" ||
		decls[0].RuleID != "note-1" || decls[1].RuleID != "note-2" {
		t.Fatalf("同一主文件配多份说明应按规则序各得一条声明: %+v", decls)
	}
	// 落位接线（现行合成）：同维两值进待裁决（description 为 union 维——两值
	// 并存于终选；进待裁决的是 highTrust 维。此断言锚「两条声明都落位」——
	// 待裁决路径由 union/策略面承载）。
	conclusions := MergedRecognition(files, rules, nil, nil)
	applyNoteContentConclusions(conclusions, res, rules, nil)
	c := aggConclusionOf(t, conclusions, "a.mp4")
	count := 0
	for _, d := range c.Final {
		if d.Source == SourceContent {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("两份说明的正文都应落主文件终选（union 并存）: %+v", c.Final)
	}
	// 高可信维的两份说明正文互异进待裁决（声明7）——用 title 维的说明规则补锚。
	titleRules := []RuleEntry{
		smNoteRule("note-t1", []StructureNote{{
			Name:   "标题甲",
			Target: &StructureNotePattern{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}},
			Source: &StructureNotePattern{Rows: []CondxRow{smFileExtRow(`{作品}甲`, ".txt")}},
			Link: &StructureNoteLink{Equal: []StructureNoteLinkPair{{
				Target: []StructureNoteLinkPart{smCap("work", 1)},
				Source: []StructureNoteLinkPart{smCap("work", 1)},
			}}},
			Content: []MetadataDimension{DimTitle},
		}}),
		smNoteRule("note-t2", []StructureNote{{
			Name:   "标题乙",
			Target: &StructureNotePattern{Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}},
			Source: &StructureNotePattern{Rows: []CondxRow{smFileExtRow(`{作品}乙`, ".txt")}},
			Link: &StructureNoteLink{Equal: []StructureNoteLinkPair{{
				Target: []StructureNoteLinkPart{smCap("work", 1)},
				Source: []StructureNoteLinkPart{smCap("work", 1)},
			}}},
			Content: []MetadataDimension{DimTitle},
		}}),
	}
	conclusions = MergedRecognition(files, titleRules, nil, nil)
	resT := matchStructures(files, files, titleRules, nil, smTypeIndex(), nil)
	applyNoteContentConclusions(conclusions, resT, titleRules, nil)
	c = aggConclusionOf(t, conclusions, "a.mp4")
	if len(c.Pending) != 1 || c.Pending[0].Dimension != DimTitle || len(c.Pending[0].Candidates) != 2 {
		t.Fatalf("高可信维两份说明正文互异应进待裁决（声明7）: %+v", c.Pending)
	}
}

// TestCFScenario6NoteTargetHitsSubtitle 场景6（主文件模式命中字幕）：target 模
// 式只写 .srt——描述落在字幕轨成员上（作品主文件没有这份声明）；决策3 的候补
// 语义由消费面锚（recognition_test.go 的并入冲突裁决链）。
func TestCFScenario6NoteTargetHitsSubtitle(t *testing.T) {
	files := []ScanFile{smFile("001.mp4"), smFile("001.srt")}
	files[1].CompanionText = "字幕组备注"
	rules := []RuleEntry{
		smScenario1Rules()[0],
		smNoteRule("note-srt", []StructureNote{
			smNote("说明", `{作品}`, ".srt", `{作品}`, ".txt",
				[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
		}),
	}
	// 说明文件 .txt 不在场——声明只走另一条 target=.txt 的规则不成立；这里让
	// 001.txt 也补上（.txt 同时是字幕的说明来源）。
	files = append(files, func() ScanFile { f := smFile("001.txt"); f.CompanionText = "字幕组备注"; return f }())
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	decls := smNoteDeclsOf(t, res, "001.srt")
	if len(decls) != 1 || decls[0].Value != "字幕组备注" {
		t.Fatalf("主文件模式命中的字幕应得到内容声明: %+v", decls)
	}
	if _, ok := res.NoteDecls["001.mp4"]; ok {
		t.Fatal("作品主文件不应得到本规则的声明（模式只写了 .srt）")
	}
	// 字幕轨成员身份照常（配对求值不认领主文件命中）。
	sub := smFileNoteOf(t, res, "001.srt")
	if sub.TrackRole != "subtitle" || len(sub.WorkKeys) != 1 {
		t.Fatalf("字幕应照常成轨成员: %+v", sub)
	}
}

// TestCFScenario7NoteFileAsTarget 场景7（说明文件自己被当成主文件）：a.txt 是
// 规则甲的说明文件、又是规则乙的主文件——两路声明都落 a.txt，照常合成；a.txt
// 认领不导入（说明文件身份）。
func TestCFScenario7NoteFileAsTarget(t *testing.T) {
	files := []ScanFile{smFile("a.txt")}
	files[0].CompanionText = "a 自身正文"
	rules := []RuleEntry{
		// 规则甲：a.txt 是自己的说明文件（target=source=同模式、{作品} 相等——
		// 场景7 的自配形态：值取它自己的正文）。
		smNoteRule("note-self", []StructureNote{
			smNote("说明", `{作品}`, ".txt", `{作品}`, ".txt",
				[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
		}),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	decls := smNoteDeclsOf(t, res, "a.txt")
	if len(decls) != 1 || decls[0].Value != "a 自身正文" {
		t.Fatalf("说明文件自己被当成主文件：声明落 a.txt、值取自己的正文: %+v", decls)
	}
	note := smFileNoteOf(t, res, "a.txt")
	if len(note.NoteRuleIDs) != 1 || note.NoteTargets != 1 || note.InImportScope {
		t.Fatalf("a.txt 说明文件身份照常登记且不导入: %+v", note)
	}
}

// TestCFScenario8TargetOutOfImportScope 场景8（主文件不在导入范围）：a.log 命
// 中主文件模式——描述落在它上面；它不成件、不导入；声明随之不产生任何效果。
func TestCFScenario8TargetOutOfImportScope(t *testing.T) {
	files := []ScanFile{smFile("a.log"), smFile("a.txt")}
	files[0].CompanionText = "日志说明"
	files[1].CompanionText = "同名说明"
	rules := []RuleEntry{smNoteRule("note-log", []StructureNote{
		smNote("说明", `{作品}`, ".log", `{作品}`, ".txt",
			[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
	})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	decls := smNoteDeclsOf(t, res, "a.log")
	if len(decls) != 1 || decls[0].Value != "同名说明" {
		t.Fatalf("导入范围外的主文件也应得到配对声明（声明无效果不报错）: %+v", decls)
	}
	note := smFileNoteOf(t, res, "a.log")
	if len(note.WorkKeys) != 0 || note.InImportScope {
		t.Fatalf("a.log 不成件不导入: %+v", note)
	}
}

// TestCFScenarioLinkNegativeAndEmptyBody 配对负例与正文空（取不到值语义）：
// equal 不等值不配；sameDirectory 跨目录不配；说明文件正文空/全空白=零声明
// （配对事实照记）；声明序确定（两轮同输入 NoteDecls 全等）。
func TestCFScenarioLinkNegativeAndEmptyBody(t *testing.T) {
	files := []ScanFile{
		smFile("d1/a.mp4"), smFile("d1/b.txt"), // 名不等：equal 不成立
		smFile("d1/c.mp4"), smFile("d2/c.txt"), // 名等但跨目录：sameDirectory 不成立
		smFile("d1/e.mp4"), smFile("d1/e.txt"), // 正文空：零声明
		smFile("d1/f.mp4"), smFile("d1/f.txt"), // 正文全空白：零声明
	}
	files[1].CompanionText = "b 正文"
	files[3].CompanionText = "c 正文"
	files[6].CompanionText = "   "
	rules := []RuleEntry{smNoteRule("note-neg", []StructureNote{
		smNote("说明", `{作品}`, ".mp4", `{作品}`, ".txt",
			[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, true),
	})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.NoteDecls) != 0 {
		t.Fatalf("负例形态都不应产出声明（名不等/跨目录/正文空/全空白）: %+v", res.NoteDecls)
	}
	for _, rel := range []string{"d1/b.txt", "d2/c.txt", "d1/e.txt", "d1/f.txt"} {
		note := smFileNoteOf(t, res, rel)
		if len(note.NoteRuleIDs) != 1 {
			t.Fatalf("%s 的 source 命中应照记（配对成败不裁剪命中登记）: %+v", rel, note)
		}
	}
	if note := smFileNoteOf(t, res, "d2/c.txt"); note.NoteTargets != 0 {
		t.Fatalf("跨目录说明文件配对数应为 0: %+v", note)
	}
	// 确定性：两轮同输入整个产物全等（含配对声明与行注记）。
	a := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	b := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("两轮同输入应全等（含配对求值产物）")
	}
}

// —— 决策3 的终选/候补（作品级消费面断言——投影层把成员轨候补并入，主文件
// 的内容声明在主导位）：场景1 至场景6 的落位锚在本文件，并入链的裁决与冲突
// 锚在 recognition_test.go（TestAdjudicateWorkMergeConflictPickMember /
// TestPanoramaWorkMergeProjection——主文件声明主导位、字幕成员候补位、值等价
// 去重与冲突清单走 mergeWorkDeclarations 既有面）。

// —— 说明规则挂靠步（决策25·技术要点十）——
// 【已随 CF 决策26/27 退役删除】本节的决策25 补断言（跨类型挂靠、档案序无关、
// 先到先得、并组键等值、双重身份）全部建立在「说明项标识查已成立作品」的旧关
// 联方式上，随 applyNoteRule 一并退役；新语义（主文件模式×说明文件模式×文件
// 间关系的配对求值与声明落位）的场景1 至场景8 断言由阶段2 重立。

// —— 一文件多作品归属（跨规则候选与识别）——

// smSharedCrossRules 共享轨两种组合的共用夹具：目录 X 内 a.mp4（rule-a 主导）、
// a.srt、b1.mkv、b2.mkv（rule-b 两份主文件）；rule-a=mp4 主导+srt 字幕、rule-b=
// mkv 主导+srt/mp4 字幕，各轨标识都是 {所在目录}。组合一=a.mp4（rule-a 主导）
// 同时是 rule-b 两件作品的字幕轨；组合二=a.srt 同属三件作品的字幕轨。
func smSharedCrossRules() ([]ScanFile, []RuleEntry) {
	dirIdentity := []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}
	files := []ScanFile{smFile("X/a.mp4"), smFile("X/a.srt"), smFile("X/b1.mkv"), smFile("X/b2.mkv")}
	rules := []RuleEntry{
		smWorkRule("rule-a", sdkdto.ResourceTypeVideo, []StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")}, Identity: dirIdentity},
			{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{任意}`, ".srt")}, Identity: dirIdentity},
		}),
		smWorkRule("rule-b", sdkdto.ResourceTypeVideo, []StructureTrack{
			{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{任意}`, ".mkv")}, Identity: dirIdentity},
			{Role: "subtitle", Rows: []CondxRow{
				smFileExtRow(`{任意}`, ".srt"),
				{Connector: "or", Condition: &Condx{
					Target: CondxTargetFile, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `{任意}`},
					Attach: []CondxAttach{{Kind: CondxAttachFileExt, Value: ".mp4"}},
				}},
			}, Identity: dirIdentity},
		}),
	}
	return files, rules
}

// TestStructureSharedMainAsCrossRuleTrack 组合一（A 的主导文件同时是 B 的非主导
// 轨）：作品规则之间不互斥——a.mp4 既是 rule-a 作品的主导，又挂上 rule-b 两件
// 作品的字幕轨；文件行注记属全部三件作品；默认单文件成件被排除（无 fs 候选）。
func TestStructureSharedMainAsCrossRuleTrack(t *testing.T) {
	files, rules := smSharedCrossRules()
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 3 {
		t.Fatalf("rule-a 一件+rule-b 两件应共 3 件，实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	ka, kb1, kb2 := "f:rule-a:X/a.mp4", "f:rule-b:X/b1.mkv", "f:rule-b:X/b2.mkv"
	wa := smWorkOf(t, res, ka)
	if got := smTrackFiles(t, wa, sdkdto.StoreRoleVideoMain); !reflect.DeepEqual(got, []string{"X/a.mp4"}) {
		t.Fatalf("rule-a 作品主导轨不符: %v", got)
	}
	for _, key := range []string{kb1, kb2} {
		wb := smWorkOf(t, res, key)
		if got := smTrackFiles(t, wb, "subtitle"); !reflect.DeepEqual(got, []string{"X/a.mp4", "X/a.srt"}) {
			t.Fatalf("%s 字幕轨应含 rule-a 主导文件与共享字幕: %v", key, got)
		}
	}
	// a.mp4 属三件作品（主导一件+非主导两件）；a.srt 同属三件（组合二：两件以上
	// 作品共用非主导轨）。
	for rel, wantKeys := range map[string][]string{
		"X/a.mp4": {ka, kb1, kb2},
		"X/a.srt": {ka, kb1, kb2},
	} {
		n := smFileNoteOf(t, res, rel)
		if !reflect.DeepEqual(n.WorkKeys, wantKeys) {
			t.Fatalf("%s 应属三件作品: %+v", rel, n)
		}
	}
	// 被纳入作品的文件不再默认单文件成件（mp4/mkv/srt 各就其位，无 fs 候选）。
	for i := range res.Works {
		if strings.HasPrefix(res.Works[i].Key, "fs:") {
			t.Fatalf("已入作品轨的文件不应默认单文件成件: %+v", res.Works[i])
		}
	}
}

// TestStructureNonMainTrackExcludesDefaultSingleFile 默认成件排除：jpg 已入视频
// 作品的缩略图轨（扩展名在单文件范围表内）不再默认成图片单文件作品；范围表外
// 的对照组文件照常回落。
func TestStructureNonMainTrackExcludesDefaultSingleFile(t *testing.T) {
	dirIdentity := []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}
	files := []ScanFile{smFile("Y/v.mp4"), smFile("Y/cover.jpg"), smFile("Z/落单.jpg")}
	rules := []RuleEntry{smWorkRule("rule-cover", sdkdto.ResourceTypeVideo, []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")}, Identity: dirIdentity},
		{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{smFileExtRow(`{任意}`, ".jpg")}, Identity: dirIdentity},
	})}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 2 {
		t.Fatalf("视频作品+范围表对照组应共 2 件，实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	smWorkOf(t, res, "f:rule-cover:Y/v.mp4")
	w := smWorkOf(t, res, "fs:Z/落单.jpg") // 对照组：未被任何作品纳入的照常回落
	if w.WorkType != sdkdto.ResourceTypeImage {
		t.Fatalf("对照组应为图片单文件作品: %+v", *w)
	}
	for i := range res.Works {
		if res.Works[i].Key == "fs:Y/cover.jpg" {
			t.Fatalf("已入非主导轨的 cover.jpg 不应默认单文件成件: %+v", res.Works[i])
		}
	}
	n := smFileNoteOf(t, res, "Y/cover.jpg")
	if n.TrackRole != sdkdto.StoreRoleThumbnail || !n.InImportScope {
		t.Fatalf("cover.jpg 应为缩略图轨成员且在导入范围: %+v", n)
	}
}

// TestStructureSamePathCandidatesAndRuleReorder 同路径候选与规则重排：同一字面
// 主导路径经两条规则各自成件、候选分别保留（候选稳定键=规则 ID＋主导文件相对
// 路径）；交换档案序候选仍分别保留，冲突归组（按规范化主导文件身份的比较键）
// 仍现同组。
func TestStructureSamePathCandidatesAndRuleReorder(t *testing.T) {
	files := []ScanFile{smFile("001.mp4"), smFile("001.a.srt"), smFile("001.b.srt")}
	mainTrack := func() StructureTrack {
		return StructureTrack{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()}
	}
	ruleA := smWorkRule("rule-a", sdkdto.ResourceTypeVideo, []StructureTrack{
		mainTrack(),
		{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{作品}.a`, ".srt")}, Identity: smWorkIdentity()},
	})
	ruleB := smWorkRule("rule-b", sdkdto.ResourceTypeVideo, []StructureTrack{
		mainTrack(),
		{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{作品}.b`, ".srt")}, Identity: smWorkIdentity()},
	})
	ka, kb := "f:rule-a:001.mp4", "f:rule-b:001.mp4"
	sameActual := func(string) (string, error) { return "actual-001", nil }

	for _, order := range [][]RuleEntry{{ruleA, ruleB}, {ruleB, ruleA}} {
		res := matchStructures(files, files, order, nil, smTypeIndex(), nil)
		if len(res.Works) != 2 {
			t.Fatalf("同一字面主导路径应保留两条规则候选，实际 %d（%v）", len(res.Works), workKeysForTest(res))
		}
		wa := smWorkOf(t, res, ka)
		if got := smTrackFiles(t, wa, "subtitle"); !reflect.DeepEqual(got, []string{"001.a.srt"}) {
			t.Fatalf("rule-a 候选应保留自己的字幕: %v", got)
		}
		wb := smWorkOf(t, res, kb)
		if got := smTrackFiles(t, wb, "subtitle"); !reflect.DeepEqual(got, []string{"001.b.srt"}) {
			t.Fatalf("rule-b 候选应保留自己的字幕: %v", got)
		}
		// 冲突归组按比较键汇集（与本地作品 ID 同源——测试以桩解析器供键）。
		res.resolveStructConflicts(files, sameActual)
		if len(res.Conflicts) != 1 || res.Conflicts[0].IdentityKey != "actual-001" {
			t.Fatalf("同路径双候选应归入一个冲突组: %+v", res.Conflicts)
		}
		got := map[string]bool{}
		for _, key := range res.Conflicts[0].CandidateKeys {
			got[key] = true
		}
		if !got[ka] || !got[kb] || len(got) != 2 {
			t.Fatalf("冲突组应含两条候选: %+v", res.Conflicts)
		}
	}
}

// TestStructConflictGroupingByIdentityAndUnresolved 冲突组按规范化主导文件身份
// 归组（比较键与本地作品 ID 同源）：字面路径不同、比较键相同的候选归同组；身份
// 不可识别的候选不进组、保留具体源路径（数据面）；单文件候选不参与归组。
func TestStructConflictGroupingByIdentityAndUnresolved(t *testing.T) {
	pathed := func(rel string) ScanFile {
		f := smFile(rel)
		f.Path = "C:/lib/" + rel // 扫描完整路径（身份比较键的解析入口）
		return f
	}
	files := []ScanFile{pathed("p1.mp4"), pathed("p2.mp4"), pathed("p3.mp4"), smFile("z.jpg")}
	mainTrack := StructureTrack{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()}
	rules := []RuleEntry{
		smWorkRule("rule-a", sdkdto.ResourceTypeVideo, []StructureTrack{mainTrack}),
		smWorkRule("rule-b", sdkdto.ResourceTypeVideo, []StructureTrack{mainTrack}),
		smWorkRule("rule-c", sdkdto.ResourceTypeVideo, []StructureTrack{mainTrack}),
	}
	res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
	if len(res.Works) != 10 {
		t.Fatalf("三规则各三份主导候选+范围表回落应共 10 件，实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	// 桩解析器：p1/p2 同一实际文件（路径别名形态）；p3 不可识别；其余各归各键。
	var calls sync.Map
	res.resolveStructConflicts(files, func(full string) (string, error) {
		if _, repeated := calls.LoadOrStore(full, true); repeated {
			t.Errorf("重复查询主导路径 %q", full)
		}
		switch {
		case strings.HasSuffix(full, "p1.mp4"), strings.HasSuffix(full, "p2.mp4"):
			return "same-actual", nil
		case strings.HasSuffix(full, "p3.mp4"):
			return "", fmt.Errorf("卷身份不可用")
		}
		return full, nil
	})
	if len(res.Conflicts) != 1 || res.Conflicts[0].IdentityKey != "same-actual" ||
		!reflect.DeepEqual(res.Conflicts[0].CandidateKeys, []string{
			"f:rule-a:p1.mp4", "f:rule-a:p2.mp4",
			"f:rule-b:p1.mp4", "f:rule-b:p2.mp4",
			"f:rule-c:p1.mp4", "f:rule-c:p2.mp4"}) {
		t.Fatalf("比较键相同的候选应归同组: %+v", res.Conflicts)
	}
	if len(res.Unresolved) != 3 {
		t.Fatalf("身份不可识别的候选应记入未识别清单: %+v", res.Unresolved)
	}
	for i := range res.Unresolved {
		u := res.Unresolved[i]
		if u.MainFile != "p3.mp4" || u.SourcePath == "" || !strings.Contains(u.Reason, "卷身份不可用") ||
			!strings.HasPrefix(u.CandidateKey, "f:rule-") {
			t.Fatalf("未识别候选应保留候选键、主导相对路径与具体源路径: %+v", u)
		}
	}
	// 单文件候选不参与归组与未识别清单。
	for i := range res.Conflicts {
		for _, key := range res.Conflicts[i].CandidateKeys {
			if strings.HasPrefix(key, "fs:") {
				t.Fatalf("单文件候选不应进冲突组: %+v", res.Conflicts[i])
			}
		}
	}
	for i := range res.Unresolved {
		if strings.HasPrefix(res.Unresolved[i].CandidateKey, "fs:") {
			t.Fatalf("单文件候选不应进未识别清单: %+v", res.Unresolved[i])
		}
	}
}

func TestStructConflictSharedQuerySlots(t *testing.T) {
	limit := cap(structConflictQuerySlots)
	started := make(chan struct{}, 2*limit)
	release := make(chan struct{})
	var active, peak atomic.Int64
	resolve := func(path string) (string, error) {
		inFlight := active.Add(1)
		for previous := peak.Load(); inFlight > previous; previous = peak.Load() {
			if peak.CompareAndSwap(previous, inFlight) {
				break
			}
		}
		started <- struct{}{}
		<-release
		active.Add(-1)
		if strings.HasSuffix(path, "/0") {
			return "", fmt.Errorf("文件不可访问")
		}
		return path, nil
	}
	var wg sync.WaitGroup
	for _, root := range []string{"one", "two"} {
		files := make([]ScanFile, limit)
		res := &structureMatchResult{}
		for i := range files {
			rel := fmt.Sprint(i)
			files[i] = ScanFile{RelPath: rel, Path: root + "/" + rel}
			res.Works = append(res.Works, structureWork{Key: rel, RuleID: "rule", MainFile: rel})
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			res.resolveStructConflicts(files, resolve)
			if len(res.Unresolved) != 1 || res.Unresolved[0].SourcePath != root+"/0" {
				t.Errorf("%s 的错误投影不正确: %+v", root, res.Unresolved)
			}
		}()
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for range limit {
		select {
		case <-started:
		case <-timer.C:
			close(release)
			t.Fatal("查询未能占满共享名额")
		}
	}
	select {
	case <-started:
		t.Error("两个库的查询超过共享上限")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-timer.C:
		t.Fatal("查询返回后未释放名额")
	}
	if peak.Load() != int64(limit) || len(structConflictQuerySlots) != 0 {
		t.Fatalf("峰值 %d，残留名额 %d，预期限额 %d", peak.Load(), len(structConflictQuerySlots), limit)
	}
}

func TestStructConflictReusesIdentityAfterFileDeletionWithinRound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.mp4")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	files := []ScanFile{{RelPath: "main.mp4", Path: path}}
	works := []structureWork{
		{Key: "first", RuleID: "rule-a", MainFile: "main.mp4"},
		{Key: "second", RuleID: "rule-b", MainFile: "main.mp4"},
	}
	first := &structureMatchResult{Works: works}
	first.resolveStructConflicts(files, func(full string) (string, error) {
		key, err := workIdentityCompareKey(full)
		if err != nil {
			return "", err
		}
		return key, os.Remove(full)
	})
	if len(first.Conflicts) != 1 || !slices.Equal(first.Conflicts[0].CandidateKeys, []string{"first", "second"}) || len(first.Unresolved) != 0 {
		t.Fatalf("本轮应复用删除前的身份: 冲突 %+v，错误 %+v", first.Conflicts, first.Unresolved)
	}
	second := &structureMatchResult{Works: works}
	second.resolveStructConflicts(files, workIdentityCompareKey)
	if len(second.Conflicts) != 0 || len(second.Unresolved) != 2 ||
		second.Unresolved[0].CandidateKey != "first" || second.Unresolved[1].CandidateKey != "second" {
		t.Fatalf("下轮应重新查询并按候选原序登记删除后的错误: 冲突 %+v，错误 %+v", second.Conflicts, second.Unresolved)
	}
}

// TestStructureNoteSourceDualUse 说明来源双用途：说明文件模式的命中只排除默认
// 单文件成件——显式作品规则仍可将其用作资源轨（缩略图轨），亦可作为候选主导，
// 且照常查主导冲突（两条规则的主导同落该文件即进同一冲突组）。
func TestStructureNoteSourceDualUse(t *testing.T) {
	files := []ScanFile{smFile("a.jpg"), smFile("a.txt")}
	files[1].CompanionText = "说明正文"
	noteRule := smNoteRule("note-pair", []StructureNote{
		smNote("说明", `{作品}`, ".jpg", `{作品}`, ".txt",
			[]StructureNoteLinkPart{smCap("work", 1)}, []StructureNoteLinkPart{smCap("work", 1)}, false),
	})
	dirIdentity := []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}
	txtMainTrack := func() StructureTrack {
		// duo 型的主导轨（smTypeIndex 无 article 投影——.txt 主导挂自定义类型
		// 的必含主轨；duoExtra 缺席只记不完整，不影响本测断言面）。
		return StructureTrack{Role: "duoMain", Rows: []CondxRow{smFileExtRow(`{任意}`, ".txt")}, Identity: dirIdentity}
	}
	ruleTxtMain := smWorkRule("rule-txt-1", "duo", []StructureTrack{txtMainTrack()})
	ruleTxtMain2 := smWorkRule("rule-txt-2", "duo", []StructureTrack{txtMainTrack()})
	ruleImage := smWorkRule("rule-img", sdkdto.ResourceTypeImage, []StructureTrack{
		{Role: sdkdto.StoreRoleImage, Rows: []CondxRow{smFileExtRow(`{任意}`, ".jpg")}, Identity: dirIdentity},
		{Role: sdkdto.StoreRoleThumbnail, Rows: []CondxRow{smFileExtRow(`{任意}`, ".txt")}, Identity: dirIdentity},
	})
	res := matchStructures(files, files, []RuleEntry{noteRule, ruleTxtMain, ruleTxtMain2, ruleImage}, nil, smTypeIndex(), nil)
	// 说明来源被显式规则用作主导（两条候选）与资源轨（图片作品的缩略图轨）。
	wt := smWorkOf(t, res, "f:rule-txt-1:a.txt")
	if wt.WorkType != "duo" || wt.MainFile != "a.txt" {
		t.Fatalf("说明来源应可作显式作品规则的主导: %+v", *wt)
	}
	smWorkOf(t, res, "f:rule-txt-2:a.txt")
	wi := smWorkOf(t, res, "f:rule-img:a.jpg")
	if got := smTrackFiles(t, wi, sdkdto.StoreRoleThumbnail); !reflect.DeepEqual(got, []string{"a.txt"}) {
		t.Fatalf("说明来源应可用作资源轨（缩略图轨成员）: %v", got)
	}
	// 说明来源命中只排除默认单文件成件：无 fs:a.txt 候选（双规则主导在位本已
	// 排除——单说明规则形态的排除锚在 TestCFScenario1SameNameSingleFile）。
	for i := range res.Works {
		if res.Works[i].Key == "fs:a.txt" {
			t.Fatalf("说明来源不应默认单文件成件: %+v", res.Works[i])
		}
	}
	note := smFileNoteOf(t, res, "a.txt")
	if !slices.Contains(note.NoteRuleIDs, "note-pair") {
		t.Fatalf("说明来源的命中登记应保留: %+v", note)
	}
	// 主导冲突照常查：同一实际文件的 txt 主导双候选归入同一冲突组（其余候选
	// 各归各键、不成组）。
	res.resolveStructConflicts(files, func(full string) (string, error) {
		if strings.HasSuffix(full, "a.txt") {
			return "actual-txt", nil
		}
		return full, nil
	})
	if len(res.Conflicts) != 1 || res.Conflicts[0].IdentityKey != "actual-txt" ||
		!reflect.DeepEqual(res.Conflicts[0].CandidateKeys, []string{"f:rule-txt-1:a.txt", "f:rule-txt-2:a.txt"}) {
		t.Fatalf("说明来源作主导的候选应照常进冲突组: %+v", res.Conflicts)
	}
}

// TestStructureExtractionIsolationSharedTrack 提取值按候选隔离：同一共享轨文件
// 被两条规则各自提取同维度不同值——各候选的提取声明只取本规则的值（WorkDecls
// 按候选稳定键寻址），文件级归集面维持双值并存的现行行为。
func TestStructureExtractionIsolationSharedTrack(t *testing.T) {
	files := []ScanFile{smFile("001.mp4"), smFile("001.mkv"), smFile("001.zh.srt")}
	sharedSubtitle := func() StructureTrack {
		return StructureTrack{Role: "subtitle", Rows: []CondxRow{smFileExtRow(`{作品}.{作者}`, ".srt")}, Identity: smWorkIdentity()}
	}
	ruleA := smWorkRule("rule-a", sdkdto.ResourceTypeVideo, []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mp4")}, Identity: smWorkIdentity()},
		sharedSubtitle(),
	})
	ruleA.Extractions = []ExtractionAction{
		{Dimension: DimTitle, From: FromCapture, CaptureName: "work", Card: &StructureCardRef{TrackRole: sdkdto.StoreRoleVideoMain}},
		{Dimension: DimAuthor, From: FromCapture, CaptureName: "work", Card: &StructureCardRef{TrackRole: "subtitle"}},
	}
	ruleB := smWorkRule("rule-b", sdkdto.ResourceTypeVideo, []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow(`{作品}`, ".mkv")}, Identity: smWorkIdentity()},
		sharedSubtitle(),
	})
	ruleB.Extractions = []ExtractionAction{
		{Dimension: DimTitle, From: FromCapture, CaptureName: "work", Card: &StructureCardRef{TrackRole: sdkdto.StoreRoleVideoMain}},
		{Dimension: DimAuthor, From: FromCapture, CaptureName: "author", Card: &StructureCardRef{TrackRole: "subtitle"}},
	}
	decisions, res := RunPipelineWithTypes(files, []RuleEntry{ruleA, ruleB}, nil, smTypeIndex())
	if len(res.Works) != 2 {
		t.Fatalf("两规则各自成一件（共享字幕轨），实际 %d（%v）", len(res.Works), workKeysForTest(res))
	}
	// 候选隔离面：各候选只取本规则的值（001.zh.srt 的字幕卡在 rule-a 取 {作品}=
	// 001、在 rule-b 取 {作者}=zh——同文件同维不同值各归其候选）。
	da := res.WorkDecls["f:rule-a:001.mp4"]
	if len(da) != 2 || da[0].Dimension != DimTitle || da[0].Value != "001" ||
		da[1].Dimension != DimAuthor || da[1].Value != "001" || da[1].RuleID != "rule-a" {
		t.Fatalf("rule-a 候选提取声明应只含本规则取值: %+v", da)
	}
	db := res.WorkDecls["f:rule-b:001.mkv"]
	if len(db) != 2 || db[0].Dimension != DimTitle || db[0].Value != "001" ||
		db[1].Dimension != DimAuthor || db[1].Value != "zh" || db[1].RuleID != "rule-b" {
		t.Fatalf("rule-b 候选提取声明应只含本规则取值: %+v", db)
	}
	// 文件级归集面（现行接线）：共享文件上双规则的声明并存（RuleID 可辨）。
	fileDecls := smExtractDeclsOf(t, decisions, "001.zh.srt")
	if fileDecls["author=001"] != "rule-a" || fileDecls["author=zh"] != "rule-b" {
		t.Fatalf("共享文件的文件级声明应双规则并存: %v", fileDecls)
	}
}
