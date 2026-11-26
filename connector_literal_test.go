// 聚合成员判定读连接词的内核锚：三种产出（聚合成作品/元数据文件/作品集聚合）
// 与识别阶段读同一条整条式子——行间 and 按字面生效（没有文件能同时命中扩展名
// 互斥的两行，不产生归属）、纯「或」行走行命中池等值路、括号子组与行级非照
// 常整条进门；空连接词对聚合类规则按非法处理（与元数据类同一错误）；被三种
// 产出收为成员的文件其「命中规则」必含该规则（单向一致性）。
package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 测试构造件 ——

// connLiteralFileRow 构造文件目标条件行（模板 + 扩展名谓词）。
func connLiteralFileRow(tpl, ext string) CondxRow {
	row := CondxRow{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
	}}
	row.Condition.Attach = []CondxAttach{{Kind: CondxAttachFileExt, Value: ext}}
	return row
}

// connLiteralAnyDirRow 构造目录目标条件行（模板 {任意}：任一非空目录名即命中）。
func connLiteralAnyDirRow() CondxRow {
	return CondxRow{Condition: &Condx{
		Target: CondxTargetDir,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "{任意}"},
	}}
}

// connLiteralOr / connLiteralAnd / connLiteralNot 为行补「或」「且」连接词与
// 行级非（行级非取反整行命中）。
func connLiteralOr(row CondxRow) CondxRow  { row.Connector = "or"; return row }
func connLiteralAnd(row CondxRow) CondxRow { row.Connector = "and"; return row }
func connLiteralNot(row CondxRow) CondxRow { row.Negated = true; return row }

// connLiteralShape 同一组行模板的四种连接词写法。
type connLiteralShape int

const (
	connLitOr     connLiteralShape = iota // 甲 or 乙
	connLitAnd                            // 甲 and 乙
	connLitParen                          // (甲 and 乙) or 丙
	connLitNegate                         // 甲 or 非 乙
)

// connLiteralShapeName 形态的规则 ID 后缀（各形态夹具互不同名）。
func connLiteralShapeName(shape connLiteralShape) string {
	switch shape {
	case connLitOr:
		return "or"
	case connLitAnd:
		return "and"
	case connLitParen:
		return "paren"
	case connLitNegate:
		return "negate"
	}
	return "unknown"
}

// connLiteralRows 按形态组装条件行（甲乙丙为行模板；paren 形态的丙行作「或」
// 余臂出场，其余形态丙行不出场）。
func connLiteralRows(shape connLiteralShape, first, second, third CondxRow) []CondxRow {
	switch shape {
	case connLitOr:
		return []CondxRow{first, connLiteralOr(second)}
	case connLitAnd:
		return []CondxRow{first, connLiteralAnd(second)}
	case connLitParen:
		return []CondxRow{{Group: []CondxRow{first, connLiteralAnd(second)}}, connLiteralOr(third)}
	case connLitNegate:
		return []CondxRow{first, connLiteralNot(connLiteralOr(second))}
	}
	panic("未知连接词形态")
}

// connLiteralProfileRules 把内存规则经档案 JSON 往返载入（走生产构造管线编译
// 模式树缓存——识别段与三段成员判定共用的规则形态；载入拒绝或带告警即测试
// 中止）。夹具档案带行间「且」点名提醒的已办记录——点名告警由专项测试覆盖，
// 不混入本文件的载入告警断言。
func connLiteralProfileRules(t *testing.T, rules ...RuleEntry) []RuleEntry {
	t.Helper()
	data, err := json.Marshal(&RuleProfile{SchemaVersion: CurrentSchemaVersion, ConnectorLiteralNoticed: true, Rules: rules})
	if err != nil {
		t.Fatalf("序列化测试档案失败: %v", err)
	}
	profile, errs := ParseProfile(data)
	if profile == nil || len(errs) != 0 {
		t.Fatalf("测试档案载入失败或带告警: %v", errs)
	}
	return EffectiveRules(profile)
}

// connLiteralRun 对同一文件面跑一种形态的三条产出规则（聚合成作品/元数据文件/
// 作品集聚合各一条），返回合并求值+聚合/扇出/归集三段后的结论。
func connLiteralRun(t *testing.T, shape connLiteralShape, files []ScanFile) []FileConclusion {
	t.Helper()
	rules := connLiteralProfileRules(t,
		connLiteralAggRule(shape),
		connLiteralFanoutRule(shape),
		connLiteralWorkSetRule(shape),
	)
	conclusions := MergedRecognition(files, rules, nil, nil)
	runAggregationOnConclusions(conclusions, files, files, rules, nil, testAggTypeIndex(), nil)
	return conclusions
}

// connLiteralAggRule 聚合成作品规则的形态夹具：甲=视频行（.mp4）、乙=字幕行
// （.srt）、丙=目录行 {任意}（paren 形态的「或」余臂）。标识=行甲 {作品}，
// 分轨=videoMain（行甲，必含）+ subtitle（行乙）。
func connLiteralAggRule(shape connLiteralShape) RuleEntry {
	rows := connLiteralRows(shape,
		connLiteralFileRow("{作品}", ".mp4"),
		connLiteralFileRow("{作品}.{任意}", ".srt"),
		connLiteralAnyDirRow(),
	)
	return RuleEntry{
		ID:          "conn-agg-" + connLiteralShapeName(shape),
		Description: "测试：成员判定读连接词（聚合成作品）",
		Source:      RuleSourceManual,
		Enabled:     true,
		Category:    RuleCategoryAggregate,
		Conditions:  rows,
		Identity:    []IdentityPart{{Row: 1, Capture: "work"}},
		Aggregate: &AggregateProduction{
			WorkType: sdkdto.ResourceTypeVideo,
			Tracks: []TrackAssign{
				{Row: 1, Role: sdkdto.StoreRoleVideoMain},
				{Row: 2, Role: contract.StoreTypeSubtitle},
			},
		},
	}
}

// connLiteralFanoutRule 元数据文件规则的形态夹具：甲=图片行（.png，内容落点）、
// 乙=说明行（.txt，内容绑定→描述）、丙=第三说明行（.md，paren 形态的「或」
// 余臂，兼内容落点）；分组=标识 {作品}（手写拼接，说明行从自己命中的行取同名
// 捕获）。
func connLiteralFanoutRule(shape connLiteralShape) RuleEntry {
	rows := connLiteralRows(shape,
		connLiteralFileRow("{作品}", ".png"),
		connLiteralFileRow("{作品}", ".txt"),
		connLiteralFileRow("{作品}", ".md"),
	)
	return RuleEntry{
		ID:          "conn-fanout-" + connLiteralShapeName(shape),
		Description: "测试：成员判定读连接词（元数据文件）",
		Source:      RuleSourceManual,
		Enabled:     true,
		Conditions:  rows,
		MetadataFile: &MetadataFileProduction{
			Grouping: &GroupingBinding{Mode: GroupingModeIdentity, Identity: []IdentityPart{
				{Row: 1, Capture: "work"},
			}},
			ContentBindings: []ContentBinding{{Row: 2, Dimension: DimDescription}},
		},
	}
}

// connLiteralWorkSetRule 作品集聚合规则的形态夹具：甲=png 行、乙=txt 行、丙=
// log 行（paren 形态的「或」余臂），三行同模板 {集名}_{序号}、各限一种扩展名；
// 条目=标识分组（集名捕获）+ 集名来源（paren 取行丙，其余取行甲）。
func connLiteralWorkSetRule(shape connLiteralShape) RuleEntry {
	rows := connLiteralRows(shape,
		connLiteralFileRow("{集名}_{序号}", ".png"),
		connLiteralFileRow("{集名}_{序号}", ".txt"),
		connLiteralFileRow("{集名}_{序号}", ".log"),
	)
	nameRow := 1
	if shape == connLitParen {
		nameRow = 3
	}
	return RuleEntry{
		ID:          "conn-workset-" + connLiteralShapeName(shape),
		Description: "测试：成员判定读连接词（作品集聚合）",
		Source:      RuleSourceManual,
		Enabled:     true,
		Conditions:  rows,
		WorkSetAggregation: []WorkSetAggregationProduction{{
			Grouping: &GroupingBinding{Mode: GroupingModeIdentity, Identity: []IdentityPart{
				{Row: nameRow, Capture: condxVocab["集名"]},
			}},
			NameExtraction: &NameExtraction{Row: nameRow, Capture: condxVocab["集名"]},
		}},
	}
}

// connLiteralFiles 四种形态共用的文件面：三段夹具各占一组目录/扩展名，互不
// 串扰（聚合段 x/、元数据文件段 p/、作品集聚合段 s/）。
func connLiteralFiles() []ScanFile {
	return aggScanFiles(
		"x/a.mp4", "x/a.zh.srt", // 聚合段：视频行/字幕行文件
		"p/a.png", "p/a.txt", "p/n.md", // 元数据文件段：图片行/说明行/第三说明行文件
		"s/甲_01.png", "s/甲_02.txt", "s/甲_03.log", // 作品集聚合段：png/txt/log 行文件
	)
}

// connLiteralAssertEmptyAgg 断言聚合段零归属（独立作品）。
func connLiteralAssertEmptyAgg(t *testing.T, cs []FileConclusion, rel string) {
	t.Helper()
	c := aggConclusionOf(t, cs, rel)
	if c.AggWorkKey != "" || c.AggTrackRole != "" || c.AggWorkType != "" {
		t.Fatalf("%s 应维持独立作品: key=%q role=%q type=%q", rel, c.AggWorkKey, c.AggTrackRole, c.AggWorkType)
	}
}

// connLiteralAssertNoCompanion 断言元数据文件段零说明（非说明成员、无扇出键集）。
func connLiteralAssertNoCompanion(t *testing.T, cs []FileConclusion, rel string) {
	t.Helper()
	c := aggConclusionOf(t, cs, rel)
	if c.AggCompanion || len(c.FanoutWorkKeys) != 0 {
		t.Fatalf("%s 不应成为说明成员: companion=%v fanout=%v", rel, c.AggCompanion, c.FanoutWorkKeys)
	}
}

// connLiteralAssertEmptySet 断言作品集聚合段零归属（不入集）。
func connLiteralAssertEmptySet(t *testing.T, cs []FileConclusion, rel string) {
	t.Helper()
	c := aggConclusionOf(t, cs, rel)
	if c.SetRuleID != "" || c.SetName != "" || c.SetGroupKey != "" {
		t.Fatalf("%s 不应入集: rule=%q name=%q key=%q", rel, c.SetRuleID, c.SetName, c.SetGroupKey)
	}
}

// TestConnectorLiteralMembership 三段成员判定按连接词字面判命中的结论锚：
// 同一组扩展名互斥的两行在四种写法下的归属——or 两行各归其位；and 整条式子
// 恒假、三段全无归属；(甲 and 乙) or 丙 的「且」段字面判假（只中段内一行的
// 文件不下场）、「或」余臂照常收文件；行级非把整行命中取反（自身行命中的
// 文件被排除）。
func TestConnectorLiteralMembership(t *testing.T) {
	files := connLiteralFiles()

	t.Run("or", func(t *testing.T) {
		cs := connLiteralRun(t, connLitOr, files)
		// 聚合段：任一行命中即成员——两行文件各归其轨、并入同一件作品。
		video := aggConclusionOf(t, cs, "x/a.mp4")
		if video.AggWorkKey != "f:x/a.mp4" || video.AggTrackRole != sdkdto.StoreRoleVideoMain ||
			video.AggWorkType != sdkdto.ResourceTypeVideo {
			t.Fatalf("or 形态的视频行文件应归 videoMain: key=%q role=%q type=%q",
				video.AggWorkKey, video.AggTrackRole, video.AggWorkType)
		}
		sub := aggConclusionOf(t, cs, "x/a.zh.srt")
		if sub.AggWorkKey != "f:x/a.mp4" || sub.AggTrackRole != contract.StoreTypeSubtitle {
			t.Fatalf("or 形态的字幕行文件应归 subtitle: key=%q role=%q", sub.AggWorkKey, sub.AggTrackRole)
		}
		// 元数据文件段：说明行命中的 txt 扇出给同名 png（内容落点）成的作品。
		txt := aggConclusionOf(t, cs, "p/a.txt")
		if !txt.AggCompanion || txt.AggWorkKey != "" ||
			!reflect.DeepEqual(txt.FanoutWorkKeys, []string{"f:p/a.png"}) {
			t.Fatalf("or 形态的说明行文件应为元数据源: key=%q companion=%v fanout=%v",
				txt.AggWorkKey, txt.AggCompanion, txt.FanoutWorkKeys)
		}
		// 作品集聚合段：png/txt 同集名归同一集（跨行汇流取同名捕获）。
		for _, rel := range []string{"s/甲_01.png", "s/甲_02.txt"} {
			c := aggConclusionOf(t, cs, rel)
			if c.SetRuleID != "conn-workset-or" || c.SetName != "甲" || c.SetGroupKey != "甲" {
				t.Fatalf("or 形态的 %s 应入集甲: rule=%q name=%q key=%q", rel, c.SetRuleID, c.SetName, c.SetGroupKey)
			}
		}
		connLiteralAssertEmptySet(t, cs, "s/甲_03.log")
	})

	t.Run("and", func(t *testing.T) {
		cs := connLiteralRun(t, connLitAnd, files)
		// 聚合段：没有文件能同时命中 mp4 行与 srt 行——整条式子恒假，无归属。
		for _, rel := range []string{"x/a.mp4", "x/a.zh.srt"} {
			connLiteralAssertEmptyAgg(t, cs, rel)
		}
		// 元数据文件段：png 只中图片行、txt 只中说明行——门（甲且乙）不过，
		// 无说明成员。
		for _, rel := range []string{"p/a.png", "p/a.txt", "p/n.md"} {
			connLiteralAssertNoCompanion(t, cs, rel)
		}
		// 作品集聚合段：同样无文件进集。
		for _, rel := range []string{"s/甲_01.png", "s/甲_02.txt", "s/甲_03.log"} {
			connLiteralAssertEmptySet(t, cs, rel)
		}
	})

	t.Run("paren", func(t *testing.T) {
		cs := connLiteralRun(t, connLitParen, files)
		// 聚合段：目录行是「或」余臂——门过、行命中面照常按行，两行文件各归
		// 其轨（与纯「或」同结论）；「且」段内的两行不因段内相连而互斥缺席。
		video := aggConclusionOf(t, cs, "x/a.mp4")
		if video.AggWorkKey != "f:x/a.mp4" || video.AggTrackRole != sdkdto.StoreRoleVideoMain {
			t.Fatalf("paren 形态的视频行文件应经「或」余臂归 videoMain: key=%q role=%q",
				video.AggWorkKey, video.AggTrackRole)
		}
		sub := aggConclusionOf(t, cs, "x/a.zh.srt")
		if sub.AggWorkKey != "f:x/a.mp4" || sub.AggTrackRole != contract.StoreTypeSubtitle {
			t.Fatalf("paren 形态的字幕行文件应经「或」余臂归 subtitle: key=%q role=%q",
				sub.AggWorkKey, sub.AggTrackRole)
		}
		// 元数据文件段：txt 只中「且」段内的说明行——段字面判假，不是说明成员；
		// md 行（「或」余臂）命中的文件是内容落点，组内无绑定行成员、无扇出。
		for _, rel := range []string{"p/a.txt", "p/n.md"} {
			connLiteralAssertNoCompanion(t, cs, rel)
		}
		// 作品集聚合段：仅「或」余臂（log 行）命中的文件进集，集名取自该行。
		log := aggConclusionOf(t, cs, "s/甲_03.log")
		if log.SetRuleID != "conn-workset-paren" || log.SetName != "甲" || log.SetGroupKey != "甲" {
			t.Fatalf("paren 形态的 log 行文件应入集甲: rule=%q name=%q key=%q",
				log.SetRuleID, log.SetName, log.SetGroupKey)
		}
		for _, rel := range []string{"s/甲_01.png", "s/甲_02.txt"} {
			connLiteralAssertEmptySet(t, cs, rel)
		}
	})

	t.Run("negate", func(t *testing.T) {
		cs := connLiteralRun(t, connLitNegate, files)
		// 聚合段：行级非把整行命中取反——字幕行文件自身行命中即被排除，仅视频
		// 行文件成员。
		video := aggConclusionOf(t, cs, "x/a.mp4")
		if video.AggWorkKey != "f:x/a.mp4" || video.AggTrackRole != sdkdto.StoreRoleVideoMain {
			t.Fatalf("negate 形态的视频行文件应归 videoMain: key=%q role=%q",
				video.AggWorkKey, video.AggTrackRole)
		}
		connLiteralAssertEmptyAgg(t, cs, "x/a.zh.srt")
		// 元数据文件段：说明行命中被取反——txt 不是说明成员；png 行命中（或臂）
		// 照常是内容落点，组内无绑定行成员、无扇出。
		for _, rel := range []string{"p/a.txt", "p/n.md"} {
			connLiteralAssertNoCompanion(t, cs, rel)
		}
		// 作品集聚合段：png 行命中、txt 行命中被取反——仅 png 进集。
		png := aggConclusionOf(t, cs, "s/甲_01.png")
		if png.SetRuleID != "conn-workset-negate" || png.SetName != "甲" || png.SetGroupKey != "甲" {
			t.Fatalf("negate 形态的 png 行文件应入集甲: rule=%q name=%q key=%q",
				png.SetRuleID, png.SetName, png.SetGroupKey)
		}
		connLiteralAssertEmptySet(t, cs, "s/甲_02.txt")
	})
}

// TestRuleHitConsistentAcrossStages 跨阶段单向一致性锚：凡被三种产出收为成员
// 的文件，其「命中规则」必含该规则——识别段与成员判定读同一条整条式子，成员
// 蕴含整条式子为真。四种连接词形态各跑一遍；反向不成立（整条式子为真但只中
// 非成员行的文件可以「命中规则」而不是成员）由 or 形态的图片行文件实证。
func TestRuleHitConsistentAcrossStages(t *testing.T) {
	files := connLiteralFiles()
	for _, shape := range []connLiteralShape{connLitOr, connLitAnd, connLitParen, connLitNegate} {
		shape := shape
		t.Run(connLiteralShapeName(shape), func(t *testing.T) {
			agg := connLiteralAggRule(shape)
			fan := connLiteralFanoutRule(shape)
			ws := connLiteralWorkSetRule(shape)
			rules := connLiteralProfileRules(t, agg, fan, ws)
			cs := MergedRecognition(files, rules, nil, nil)
			runAggregationOnConclusions(cs, files, files, rules, nil, testAggTypeIndex(), nil)
			for i := range cs {
				c := &cs[i]
				// 聚合成员（归属键非空）⇒「命中规则」含聚合规则。
				if c.AggWorkKey != "" && !containsString(c.MatchedRuleIDs, agg.ID) {
					t.Fatalf("%s 被聚合段收编而「命中规则」缺 %q: %v", c.RelPath, agg.ID, c.MatchedRuleIDs)
				}
				// 说明成员（说明标记或扇出键集）⇒「命中规则」含元数据文件规则。
				if (c.AggCompanion || len(c.FanoutWorkKeys) > 0) && !containsString(c.MatchedRuleIDs, fan.ID) {
					t.Fatalf("%s 被扇出段收为说明而「命中规则」缺 %q: %v", c.RelPath, fan.ID, c.MatchedRuleIDs)
				}
				// 集成员 ⇒ 集归属规则即夹具规则且「命中规则」含之。
				if c.SetRuleID != "" {
					if c.SetRuleID != ws.ID {
						t.Fatalf("%s 的集归属规则 %q 与夹具规则 %q 不符", c.RelPath, c.SetRuleID, ws.ID)
					}
					if !containsString(c.MatchedRuleIDs, ws.ID) {
						t.Fatalf("%s 入集而「命中规则」缺 %q: %v", c.RelPath, ws.ID, c.MatchedRuleIDs)
					}
				}
			}
		})
	}
	// 反向不成立的实证（or 形态）：png 只中内容落点行——「命中规则」含规则，
	// 但它不是任何产出的说明成员（「命中规则」不含成员含义）。
	cs := connLiteralRun(t, connLitOr, files)
	png := aggConclusionOf(t, cs, "p/a.png")
	if !containsString(png.MatchedRuleIDs, "conn-fanout-or") {
		t.Fatalf("夹具前提不符：png 应命中元数据文件规则: %v", png.MatchedRuleIDs)
	}
	if png.AggCompanion || len(png.FanoutWorkKeys) != 0 {
		t.Fatalf("夹具前提不符：png 不应是说明成员: companion=%v fanout=%v",
			png.AggCompanion, png.FanoutWorkKeys)
	}
}

// TestAggregateEmptyConnectorRejected 空连接词非法锚：聚合类规则非首行未写
// 连接词按非法处理——载入被拒，与元数据类规则同一错误（同一行式同一行号，
// 错误文案逐字节一致）；不经载入、直接在内存里构造的同形规则编译不出整条
// 求值门，聚合段整条不参与，文件维持独立作品。
func TestAggregateEmptyConnectorRejected(t *testing.T) {
	build := func(category RuleCategory) *ruleEntryJSON {
		rj := &ruleEntryJSON{
			ID:          "agg-empty-conn",
			Description: "测试：非首行空连接词",
			Source:      RuleSourceManual,
			Enabled:     true,
			Category:    category,
			Conditions: []CondxRow{
				connLiteralFileRow("{作品}", ".mp4"),
				connLiteralFileRow("{作品}.{任意}", ".srt"), // 非首行连接词为空
			},
		}
		if category == RuleCategoryAggregate {
			rj.Identity = []IdentityPart{{Row: 1, Capture: "work"}}
			rj.Aggregate = &AggregateProduction{
				WorkType: sdkdto.ResourceTypeVideo,
				Tracks: []TrackAssign{
					{Row: 1, Role: sdkdto.StoreRoleVideoMain},
					{Row: 2, Role: contract.StoreTypeSubtitle},
				},
			}
		}
		return rj
	}
	_, _, aggErr := ruleFromJSONOnLoad(build(RuleCategoryAggregate))
	if aggErr == nil || !strings.Contains(aggErr.Error(), "行前连接词无效") {
		t.Fatalf("聚合类规则非首行空连接词应载入被拒: %v", aggErr)
	}
	_, _, metaErr := ruleFromJSONOnLoad(build(RuleCategoryMetadata))
	if metaErr == nil || !strings.Contains(metaErr.Error(), "行前连接词无效") {
		t.Fatalf("元数据类规则非首行空连接词应载入被拒: %v", metaErr)
	}
	if aggErr.Error() != metaErr.Error() {
		t.Fatalf("聚合类与元数据类的空连接词错误应逐字节一致:\n%s\n---\n%s", aggErr, metaErr)
	}

	// 内存直构（不经载入校验）：编译不出整条求值门——聚合段整条不参与。
	rule := RuleEntry{
		ID:          "agg-empty-conn",
		Description: "测试：非首行空连接词",
		Source:      RuleSourceManual,
		Enabled:     true,
		Category:    RuleCategoryAggregate,
		Conditions: []CondxRow{
			connLiteralFileRow("{作品}", ".mp4"),
			connLiteralFileRow("{作品}.{任意}", ".srt"), // 非首行连接词为空
		},
		Identity: []IdentityPart{{Row: 1, Capture: "work"}},
		Aggregate: &AggregateProduction{
			WorkType: sdkdto.ResourceTypeVideo,
			Tracks: []TrackAssign{
				{Row: 1, Role: sdkdto.StoreRoleVideoMain},
				{Row: 2, Role: contract.StoreTypeSubtitle},
			},
		},
	}
	files := aggScanFiles("x/a.mp4", "x/a.zh.srt")
	cs := MergedRecognition(files, []RuleEntry{rule}, nil, nil)
	runAggregationOnConclusions(cs, files, files, []RuleEntry{rule}, nil, testAggTypeIndex(), nil)
	for _, rel := range []string{"x/a.mp4", "x/a.zh.srt"} {
		connLiteralAssertEmptyAgg(t, cs, rel)
	}
}
