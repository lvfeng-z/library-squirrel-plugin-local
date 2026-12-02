// 作品集归集取值的空值语义与成套范围两档（集名/归集缺陷修复批＋决策24 两档）：
// 缺省档（同目录内成套）纯序列行内群键空串由目录锚承载键——一目录一集、兜底
// 集名取直接父目录名；跨目录档键=序列各段（不含目录），空键同取不到不归集；
// 库根直下文件的所属目录、归集依据换成员条件组、集名占位词跨成员条件组取值
// 各有断言。
package main

import (
	"reflect"
	"testing"
)

// wsnameFixture 用户实报同形夹具：嵌套目录 普通/Artist[作者]/[作者] 标题，
// 目录直下为纯序列图片（文件名只有序号、无命名段），另造第二标题目录作对照。
func wsnameFixture() []ScanFile {
	return []ScanFile{
		smFile("普通/Artist[よーさい]/[よーさい] キアラ×主人公/001.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] キアラ×主人公/002.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] キアラ×主人公/003.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] 第二作品/001.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] 第二作品/002.jpg"),
	}
}

// wsnameMultiRowMembers 多行成员条件：目录行（标题目录，捕获 {标题}）+ 纯序列
// 行（{序号}），行间且连接——同一成员条件组内两行都命中才入候选。
func wsnameMultiRowMembers() []StructureMember {
	return []StructureMember{{Rows: []CondxRow{
		smDirRow(`[{任意}] {标题}`),
		{Connector: "and", Condition: structureSeqRow(`{序号}`).Condition},
	}}}
}

// TestWorksetPureSeqDefaultScopeDirectoryAnchor 归集依据=序列群键·同目录内成
// 套（缺省，决策24）、成员条件是纯序列（只有 {序号}、无命名段——行内群键为
// 空串）时目录锚承载键：一目录一集，兜底集名（归集依据取值）取直接父目录名；
// 集名占位词 {标题} 在目录行里取得到则照用（非兜底）。（决策24 前：空群键不
// 归集——彼时空键曾把两目录作品并进一个空名集；缺省档键含目录后该缺陷形态由
// 目录锚根治，跨目录档的防御见下一测试。）
func TestWorksetPureSeqDefaultScopeDirectoryAnchor(t *testing.T) {
	files := wsnameFixture()
	rule := smWorksetRule("ws-pure-seq", wsnameMultiRowMembers(),
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		[]StructureIdentityPart{{Capture: "title"}})
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Works) != 5 {
		t.Fatalf("五件单文件作品照常成件，实际 %d", len(res.Works))
	}
	if len(res.Worksets) != 2 {
		t.Fatalf("两个标题目录应各成一集（纯序列由目录锚承载键），实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	s1 := smWorksetOf(t, res, "ws-pure-seq", "[よーさい] キアラ×主人公")
	if s1.Name != "キアラ×主人公" || s1.NameFromFallback {
		t.Fatalf("集名应为目录行捕获的标题: %+v", *s1)
	}
	if !reflect.DeepEqual(s1.MemberWorkKeys, []string{
		"fs:普通/Artist[よーさい]/[よーさい] キアラ×主人公/001.jpg",
		"fs:普通/Artist[よーさい]/[よーさい] キアラ×主人公/002.jpg",
		"fs:普通/Artist[よーさい]/[よーさい] キアラ×主人公/003.jpg"}) {
		t.Fatalf("集成员不符: %v", s1.MemberWorkKeys)
	}
	s2 := smWorksetOf(t, res, "ws-pure-seq", "[よーさい] 第二作品")
	if s2.Name != "第二作品" || s2.NameFromFallback {
		t.Fatalf("第二集名应为目录行捕获的标题: %+v", *s2)
	}
}

// TestWorksetPureSeqCrossDirScopeNotCollected 归集依据=序列群键·跨目录成套、
// 纯序列行内群键为空串时不归集：跨目录档键=序列各段（不含目录），空键同取
// 不到（cb-wsname 判空修复在跨目录档保留——该形态已被保存校验拦截，求值侧
// 防御兜住旧档直构）。
func TestWorksetPureSeqCrossDirScopeNotCollected(t *testing.T) {
	files := wsnameFixture()
	rule := smWorksetRule("ws-cross-pure", wsnameMultiRowMembers(),
		&StructureGrouping{Mode: StructureGroupingSeqKey, Scope: StructureGroupingScopeCrossDir},
		nil)
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Works) != 5 {
		t.Fatalf("五件单文件作品照常成件，实际 %d", len(res.Works))
	}
	if len(res.Worksets) != 0 {
		t.Fatalf("跨目录档空群键不得聚成集（修复前全库纯序列并进一个空名集），实际 %+v", res.Worksets)
	}
}

// TestWorksetSameShapeDirectoryGroupingNamed 同形夹具的对照面：归集依据=所属
// 目录时照常成集——每标题目录一集，集名取目录行捕获的 {标题}（成员条件多行
// 时占位词在命中行里取值），无兜底标记。
func TestWorksetSameShapeDirectoryGroupingNamed(t *testing.T) {
	files := wsnameFixture()
	rule := smWorksetRule("ws-dir", wsnameMultiRowMembers(),
		&StructureGrouping{Mode: StructureGroupingDirectory},
		[]StructureIdentityPart{{Capture: "title"}})
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Worksets) != 2 {
		t.Fatalf("两个标题目录应各成一集，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	s1 := smWorksetOf(t, res, "ws-dir", "普通/Artist[よーさい]/[よーさい] キアラ×主人公")
	if s1.Name != "キアラ×主人公" || s1.NameFromFallback {
		t.Fatalf("集名应为目录行捕获的标题: %+v", *s1)
	}
	if !reflect.DeepEqual(s1.MemberWorkKeys, []string{
		"fs:普通/Artist[よーさい]/[よーさい] キアラ×主人公/001.jpg",
		"fs:普通/Artist[よーさい]/[よーさい] キアラ×主人公/002.jpg",
		"fs:普通/Artist[よーさい]/[よーさい] キアラ×主人公/003.jpg"}) {
		t.Fatalf("集成员不符: %v", s1.MemberWorkKeys)
	}
	s2 := smWorksetOf(t, res, "ws-dir", "普通/Artist[よーさい]/[よーさい] 第二作品")
	if s2.Name != "第二作品" || s2.NameFromFallback {
		t.Fatalf("第二集名应为目录行捕获的标题: %+v", *s2)
	}
}

// TestWorksetSeqKeyNamedSeqStillForms 归集依据=序列群键、序列行带命名段（{标题}
// _{序号}）时照常成集：群键非空、按套归集，集名占位词 {序号} 组内互异走兜底
// （兜底=群键、记「集名来自兜底」）——非空取值面的既有语义不变。
func TestWorksetSeqKeyNamedSeqStillForms(t *testing.T) {
	files := []ScanFile{
		smFile("普通/Artist[よーさい]/[よーさい] キアラ×主人公/キアラ×主人公_001.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] キアラ×主人公/キアラ×主人公_002.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] 第二作品/第二作品_001.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] 第二作品/第二作品_002.jpg"),
	}
	rule := smWorksetRule("ws-named-seq",
		[]StructureMember{{Rows: []CondxRow{structureSeqRow(`{标题}_{序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		[]StructureIdentityPart{{Capture: "seq"}})
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Worksets) != 2 {
		t.Fatalf("两套各成一集，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	s1 := smWorksetOf(t, res, "ws-named-seq", "キアラ×主人公")
	if s1.Name != "キアラ×主人公" || !s1.NameFromFallback {
		t.Fatalf("集名应兜底为群键并记兜底: %+v", *s1)
	}
	smWorksetOf(t, res, "ws-named-seq", "第二作品")
}

// TestWorksetGroupingValueFallsToNextMemberGroup 归集依据=序列群键、首成员条件
// 组不含序列行（目录行独组）时换下一组取值：首组命中但群键取不到，取值面随
// 次组（含序列行、群键非空）——集照常成立、集名取次组命中行的捕获。
func TestWorksetGroupingValueFallsToNextMemberGroup(t *testing.T) {
	files := []ScanFile{
		smFile("普通/Artist[よーさい]/[よーさい] キアラ×主人公/キアラ×主人公_001.jpg"),
		smFile("普通/Artist[よーさい]/[よーさい] キアラ×主人公/キアラ×主人公_002.jpg"),
	}
	rule := smWorksetRule("ws-two-groups",
		[]StructureMember{
			{Rows: []CondxRow{smDirRow(`[{任意}] {标题}`)}},
			{Rows: []CondxRow{structureSeqRow(`{标题}_{序号}`)}},
		},
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		[]StructureIdentityPart{{Capture: "seq"}})
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Worksets) != 1 {
		t.Fatalf("次组群键非空应成集，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	set := &res.Worksets[0]
	if set.IdentityValue != "キアラ×主人公" || set.Name != "キアラ×主人公" {
		t.Fatalf("取值面应随次命中组: %+v", *set)
	}
}

// TestWorksetRootFileDirectoryGroupingNotCollected 归集依据=所属目录、作品主文
// 件在库根直下（无父目录名）时不归集：空目录链不作归集依据，嵌套目录作品照常。
func TestWorksetRootFileDirectoryGroupingNotCollected(t *testing.T) {
	files := []ScanFile{smFile("e0.mp4"), smFile("动画/第一季/e1.mp4"), smFile("动画/第一季/e2.mp4")}
	rule := smWorksetRule("ws-root",
		[]StructureMember{{Rows: []CondxRow{smFileExtRow(`{任意}`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingDirectory},
		nil)
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	if len(res.Works) != 3 {
		t.Fatalf("三件单文件作品，实际 %d", len(res.Works))
	}
	if len(res.Worksets) != 1 {
		t.Fatalf("库根直下作品不得聚成空名集，仅嵌套目录成集，实际 %+v", res.Worksets)
	}
	if got := smWorksetOf(t, res, "ws-root", "动画/第一季"); got.Name != "动画/第一季" || !got.NameFromFallback {
		t.Fatalf("嵌套目录集名应兜底为目录路径: %+v", *got)
	}
	if n := smFileNoteOf(t, res, "e0.mp4"); len(n.WorkKeys) != 1 {
		t.Fatalf("库根直下作品照常成件、不入集: %+v", n)
	}
}

// TestWorksetEmptyInlineKeyUsesDirectoryAnchor 行内群键空串（纯序列）时缺省档
// 走目录锚、不经库级兜底：行内群产物在场即以行内求值为准，纵然库级索引备有该
// 文件的非空群键条目也不取——缺省档键=目录键（一目录一集），兜底集名=直接父
// 目录名。库级键与目录名在此夹具可区分（末段目录名带 [よーさい] 前缀），断言
// 兜底集名取的是目录名而非库级群键。
func TestWorksetEmptyInlineKeyUsesDirectoryAnchor(t *testing.T) {
	files := wsnameFixture()
	rule := smWorksetRule("ws-lib-fb", wsnameMultiRowMembers(),
		&StructureGrouping{Mode: StructureGroupingSeqKey},
		nil)
	groupKeys := libraryGroupKeyIndex{
		"普通/Artist[よーさい]/[よーさい] キアラ×主人公/001.jpg": "キアラ×主人公",
	}
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), groupKeys)
	if len(res.Worksets) != 2 {
		t.Fatalf("缺省档空行内键应由目录锚承载成两集，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	s1 := smWorksetOf(t, res, "ws-lib-fb", "[よーさい] キアラ×主人公")
	if s1.Name != "[よーさい] キアラ×主人公" || !s1.NameFromFallback {
		t.Fatalf("集名应兜底为直接父目录名（而非库级群键「キアラ×主人公」）: %+v", *s1)
	}
	smWorksetOf(t, res, "ws-lib-fb", "[よーさい] 第二作品")
}
