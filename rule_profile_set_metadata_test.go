// 作品集规则 CE 四区（setMetadata / setNotes / cover / parent）的档案形态与
// 校验锚：保存读回字节等价、四区缺席零值载入、各区的保存拦截、说明规则结构与
// content 合法值零改动。
package main

import (
	"strings"
	"testing"
)

// worksetWithCEBlocks 在合法作品集规则基座上补齐 CE 四区：集的元数据取成员
// 条件里的 {集名}、说明文件模式声明 {集名} 且对上条件只有说明文件一边、封面
// 条件行、父集标识取成员条件里的 {序号}。
func worksetWithCEBlocks(id string) *ruleEntryJSON {
	rj := structureWorksetEntry(id)
	rj.Structure.SetMetadata = []StructureSetMetadata{{
		Dimension: DimDescription,
		From:      FromCapture,
		Capture:   "setname",
		Occur:     1,
	}}
	rj.Structure.SetNotes = []StructureSetNote{{
		Name:   "集的说明文件",
		Source: &StructureNotePattern{Rows: []CondxRow{structureFileRow(`{集名}`)}},
		Link: &StructureSetNoteLink{Equal: [][]StructureNoteLinkPart{
			{{Capture: "setname", Occur: 1}},
		}},
		Content: []StructureSetNoteContent{StructureSetNoteContentWorksetDescription},
	}}
	rj.Structure.Cover = &StructureCover{Rows: []CondxRow{structureFileRow(`cover.{任意}`)}}
	rj.Structure.Parent = []StructureIdentityPart{{Capture: "seq"}}
	return rj
}

// TestStructureWorksetCERoundTrip CE 四区能保存并读回：经存储写读往返后 JSON
// 完全一致，四区字段逐位核对，落档键形与方案数据模型一致。
func TestStructureWorksetCERoundTrip(t *testing.T) {
	full := structureEntryOK(t, worksetWithCEBlocks("ce-workset"))
	store := newFakeProfileStore()
	if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*full}}); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	loaded, errs := LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("载入档案不应报错，实际: %v", errs)
	}
	if got, want := marshalForCompare(t, loaded), marshalForCompare(t, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*full}}); got != want {
		t.Fatalf("CE 四区保存读回不一致\n取回: %s\n原始: %s", got, want)
	}
	ss := loaded.Rules[0].Structure
	if ss == nil {
		t.Fatal("读回的结构声明缺席")
	}
	if len(ss.SetMetadata) != 1 || ss.SetMetadata[0].Dimension != DimDescription ||
		ss.SetMetadata[0].From != FromCapture || ss.SetMetadata[0].Capture != "setname" || ss.SetMetadata[0].Occur != 1 {
		t.Fatalf("集的元数据读回不符: %+v", ss.SetMetadata)
	}
	if len(ss.SetNotes) != 1 || ss.SetNotes[0].Name != "集的说明文件" {
		t.Fatalf("集的说明文件读回不符: %+v", ss.SetNotes)
	}
	note := ss.SetNotes[0]
	if note.Source == nil || len(note.Source.Rows) != 1 ||
		note.Link == nil || len(note.Link.Equal) != 1 || note.Link.SameDirectory ||
		len(note.Link.Equal[0]) != 1 || note.Link.Equal[0][0].Capture != "setname" || note.Link.Equal[0][0].Occur != 1 ||
		len(note.Content) != 1 || note.Content[0] != StructureSetNoteContentWorksetDescription {
		t.Fatalf("集的说明文件内部形态读回不符: %+v", note)
	}
	if ss.Cover == nil || len(ss.Cover.Rows) != 1 {
		t.Fatalf("封面卡读回不符: %+v", ss.Cover)
	}
	if len(ss.Parent) != 1 || ss.Parent[0].Capture != "seq" {
		t.Fatalf("父集标识读回不符: %+v", ss.Parent)
	}
	data := marshalForCompare(t, loaded)
	for _, want := range []string{
		`"setMetadata":[{"dimension":"description","from":"capture","capture":"setname","occur":1}]`,
		`"setNotes":[{"name":"集的说明文件","source":{"rows":`,
		`"link":{"equal":[[{"capture":"setname","occur":1}]]}`,
		`"content":["worksetDescription"]`,
		`"cover":{"rows":[`,
		`"parent":[{"capture":"seq"}]`,
	} {
		if !strings.Contains(data, want) {
			t.Fatalf("CE 四区落档键形应含 %q，实际: %s", want, data)
		}
	}
}

// TestStructureWorksetCEAbsent CE 四区在旧档案里缺席时零值＝未配：合法基座
// 不落这四键、读回仍为零值，载入照常。
func TestStructureWorksetCEAbsent(t *testing.T) {
	plain := structureEntryOK(t, structureWorksetEntry("ce-absent"))
	data := marshalForCompare(t, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*plain}})
	for _, key := range []string{`"setMetadata"`, `"setNotes"`, `"cover"`, `"parent"`} {
		if strings.Contains(data, key) {
			t.Fatalf("旧档案零值不应落键 %s: %s", key, data)
		}
	}
	store := newFakeProfileStore()
	if err := SaveProfile(store, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*plain}}); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	loaded, errs := LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("载入档案不应报错，实际: %v", errs)
	}
	ss := loaded.Rules[0].Structure
	if ss == nil || len(ss.SetMetadata) != 0 || len(ss.SetNotes) != 0 || ss.Cover != nil || len(ss.Parent) != 0 {
		t.Fatalf("缺席的 CE 四区读回应为零值（未配）: %+v", ss)
	}
}

// TestStructureWorksetSetMetadataValidation 集的元数据校验：维度只允许「简介」、
// 来源只允许占位词、占位词须在成员条件里声明过、位次非负。
func TestStructureWorksetSetMetadataValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*StructureSetMetadata)
		want   []string
	}{
		{"维度非简介", func(sm *StructureSetMetadata) { sm.Dimension = DimCollection }, []string{"集的元数据", "简介", "description"}},
		{"维度作品标题", func(sm *StructureSetMetadata) { sm.Dimension = DimTitle }, []string{"集的元数据", "简介"}},
		{"来源非占位词", func(sm *StructureSetMetadata) { sm.From = FromConstant }, []string{"取值来源", "capture"}},
		{"占位词为空", func(sm *StructureSetMetadata) { sm.Capture = "" }, []string{"缺少占位词"}},
		{"占位词未在成员条件声明", func(sm *StructureSetMetadata) { sm.Capture = "title" }, []string{"未在成员条件中声明过"}},
		{"位次为负", func(sm *StructureSetMetadata) { sm.Occur = -1 }, []string{"位次", "从 1 起"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rj := worksetWithCEBlocks("ce-sm-" + tc.name)
			tc.mutate(&rj.Structure.SetMetadata[0])
			structureEntryReject(t, rj, tc.want...)
		})
	}
	// 合法：占位词声明在任一成员条件里即可（与成员作品的元数据提取同一口径）。
	legit := worksetWithCEBlocks("ce-sm-ok")
	legit.Structure.SetMetadata = append(legit.Structure.SetMetadata, StructureSetMetadata{
		Dimension: DimDescription, From: FromCapture, Capture: "seq", Occur: 1,
	})
	structureEntryOK(t, legit)
}

// TestStructureWorksetSetNotesValidation 集的说明文件校验：名称、说明文件模式
// 必填，对上条件非空（equal 非空或同一目录为真），说明文件侧占位词须在 source
// 模式里声明过、位次不越界，内容去向只有 worksetDescription。
func TestStructureWorksetSetNotesValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*StructureSetNote)
		want   []string
	}{
		{"缺名称", func(n *StructureSetNote) { n.Name = "" }, []string{"缺少名称"}},
		{"缺说明文件模式", func(n *StructureSetNote) { n.Source = nil }, []string{"缺少说明文件模式"}},
		{"说明文件模式空行", func(n *StructureSetNote) { n.Source = &StructureNotePattern{} }, []string{"缺少说明文件模式"}},
		{"缺对上条件", func(n *StructureSetNote) { n.Link = nil }, []string{"缺少对上条件"}},
		{"对上条件空且非同一目录", func(n *StructureSetNote) { n.Link = &StructureSetNoteLink{} }, []string{"缺少对上条件"}},
		{"对上条件占位词未声明", func(n *StructureSetNote) {
			n.Link = &StructureSetNoteLink{Equal: [][]StructureNoteLinkPart{{{Capture: "title", Occur: 1}}}}
		}, []string{"声明面内"}},
		{"对上条件位次越界", func(n *StructureSetNote) {
			n.Link = &StructureSetNoteLink{Equal: [][]StructureNoteLinkPart{{{Capture: "setname", Occur: 2}}}}
		}, []string{"位次 2 超出"}},
		{"缺内容去向", func(n *StructureSetNote) { n.Content = nil }, []string{"缺少内容去向"}},
		{"内容去向非法", func(n *StructureSetNote) { n.Content = []StructureSetNoteContent{"description"} }, []string{"内容去向非法"}},
		{"内容去向重复", func(n *StructureSetNote) {
			n.Content = []StructureSetNoteContent{StructureSetNoteContentWorksetDescription, StructureSetNoteContentWorksetDescription}
		}, []string{"内容去向重复"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rj := worksetWithCEBlocks("ce-sn-" + tc.name)
			tc.mutate(&rj.Structure.SetNotes[0])
			structureEntryReject(t, rj, tc.want...)
		})
	}
	// 合法：只有「同一目录」也对得上。
	legit := worksetWithCEBlocks("ce-sn-ok")
	legit.Structure.SetNotes[0].Link = &StructureSetNoteLink{SameDirectory: true}
	structureEntryOK(t, legit)
}

// TestStructureWorksetCoverAndParentValidation 封面卡与父集标识的保存拦截：出现
// 封面卡时条件行非空且可编译；父集标识逐项形态与占位词声明面复用集名口径。
func TestStructureWorksetCoverAndParentValidation(t *testing.T) {
	emptyCover := worksetWithCEBlocks("ce-cover-empty")
	emptyCover.Structure.Cover = &StructureCover{}
	structureEntryReject(t, emptyCover, "封面卡缺少条件行")

	badCover := worksetWithCEBlocks("ce-cover-bad")
	badCover.Structure.Cover = &StructureCover{Rows: []CondxRow{structureFileRow("")}}
	structureEntryReject(t, badCover, "封面卡条件行非法")

	undeclaredParent := worksetWithCEBlocks("ce-parent-undeclared")
	undeclaredParent.Structure.Parent = []StructureIdentityPart{{Capture: "title"}}
	structureEntryReject(t, undeclaredParent, "父集标识占位词", "未在成员条件中声明过")

	bothParent := worksetWithCEBlocks("ce-parent-both")
	bothParent.Structure.Parent = []StructureIdentityPart{{Capture: "seq", Literal: "-"}}
	structureEntryReject(t, bothParent, "二选一")

	emptyParent := worksetWithCEBlocks("ce-parent-empty")
	emptyParent.Structure.Parent = []StructureIdentityPart{{}}
	structureEntryReject(t, emptyParent, "为空")

	legit := worksetWithCEBlocks("ce-cover-parent-ok")
	secondCoverRow := structureFileRow(`cover.{任意}`)
	secondCoverRow.Connector = "and"
	legit.Structure.Cover = &StructureCover{Rows: []CondxRow{structureFileRow(`{集名}.{任意}`), secondCoverRow}}
	legit.Structure.Parent = []StructureIdentityPart{{Capture: "setname"}, {Literal: "-parent"}}
	structureEntryOK(t, legit)
}

// TestStructureNoteShapeUnchangedByCE 说明规则的结构与 content 合法值零改动：
// notes 条目不落 CE 四键、content 仍只有既有含义维度；worksetDescription 不是
// 说明规则的合法去向；作品集四区不得混入说明规则。
func TestStructureNoteShapeUnchangedByCE(t *testing.T) {
	note := structureEntryOK(t, structureNoteEntry("ce-note"))
	data := marshalForCompare(t, &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*note}})
	for _, key := range []string{`"setMetadata"`, `"setNotes"`, `"cover"`, `"parent"`} {
		if strings.Contains(data, key) {
			t.Fatalf("说明规则结构不应出现 CE 键 %s: %s", key, data)
		}
	}
	if !strings.Contains(data, `"content":["description"]`) || !strings.Contains(data, `"notes":[{"name":"说明文件","target":{"rows":`) {
		t.Fatalf("说明规则结构与 content 落档应保持原形: %s", data)
	}
	badContent := structureNoteEntry("ce-note-bad-content")
	badContent.Structure.Notes[0].Content = []MetadataDimension{MetadataDimension(StructureSetNoteContentWorksetDescription)}
	structureEntryReject(t, badContent, "内容去向非法")
	carriesCover := structureNoteEntry("ce-note-carries-cover")
	carriesCover.Structure.Cover = &StructureCover{Rows: []CondxRow{structureFileRow(`cover.{任意}`)}}
	structureEntryReject(t, carriesCover, "携带作品/作品集形态字段")
}
