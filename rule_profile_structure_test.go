// 作品/作品集/说明规则新结构（多文件结构性匹配独立成层方案·阶段1，第八版·决策
// 17 至决策21 返工；CF 决策26/27——说明规则改 target/source/link 文件间关系形）
// 的档案形态与校验锚：保存读回字节等价、元数据规则不得带结构、必含轨匹配模式
// 完备的类型锚定、参与的轨标识非空与占位词声明面、{所在目录} 保留名、字面项非
// 空且不含花括号（相邻占位项只提示不拦）、说明项两侧模式与文件间关系三类保存
// 拦截、说明项内容去向合法、作品集归集依据三选一与集名占位词声明面、成员行行
// 级限制与新旧字段互斥。
package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 构造助手 ——

// structureFileRow 构造文件目标行：格式模板 + 可选附加条件。
func structureFileRow(tpl string, attaches ...CondxAttach) CondxRow {
	return CondxRow{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
		Attach: attaches,
	}}
}

// structureSeqRow 构造序列目标行（作品集归集依据选「序列群键」的前提；序列行
// 必须含 {序号}）。
func structureSeqRow(tpl string) CondxRow {
	return CondxRow{Condition: &Condx{
		Target: CondxTargetSeq,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
	}}
}

// structureTypeIndex 结构锚测试的类型规约投影：video（videoMain 必含单例 +
// subtitle 可选 + thumbnail 可选单例上界 1）。
func structureTypeIndex() *resourceTypeIndex {
	return newResourceTypeIndex([]*sdkdto.ResourceTypeSpec{
		{ResourceType: "video", Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: "videoMain", Min: 1, Max: 1},
			{StoreType: "subtitle", Min: 0, Max: 0},
			{StoreType: "thumbnail", Min: 0, Max: 1},
		}},
	})
}

// structureWorkEntry 合法作品规则基座（决策17：标识挪到每个资源轨上；决策25：
// 作品规则不带说明文件——说明文件写在说明规则里）：video 类型，videoMain 行声
// 明 {作者}_{作品号}、本轨标识={作者}+字面「_»+{作品号}；thumbnail 留空（不参
// 与）。
func structureWorkEntry(id string) *ruleEntryJSON {
	return &ruleEntryJSON{
		ID:          id,
		Description: "结构规则 " + id,
		Source:      RuleSourceManual,
		Enabled:     true,
		Category:    RuleCategoryWork,
		Structure: &RuleStructure{
			WorkType: "video",
			Tracks: []StructureTrack{
				{
					Role:     "videoMain",
					Rows:     []CondxRow{structureFileRow(`{作者}_{作品号}`)},
					Identity: []StructureIdentityPart{{Capture: "author"}, {Literal: "_"}, {Capture: "workid"}},
				},
				{Role: "thumbnail"},
			},
		},
	}
}

// structureNoteEntry 合法说明规则基座（CF 决策26/27 新形态）：只填 notes——
// 主文件模式={作品} 行、说明文件模式={作品} 行、关系={名} 相等（一对拼接行，
// 两边各取 {作品} 位1）→描述。
func structureNoteEntry(id string) *ruleEntryJSON {
	return &ruleEntryJSON{
		ID:          id,
		Description: "说明规则 " + id,
		Source:      RuleSourceManual,
		Enabled:     true,
		Category:    RuleCategoryNote,
		Structure: &RuleStructure{
			Notes: []StructureNote{{
				Name:   "说明文件",
				Target: &StructureNotePattern{Rows: []CondxRow{structureFileRow(`{作品}`)}},
				Source: &StructureNotePattern{Rows: []CondxRow{structureFileRow(`{作品}`)}},
				Link: &StructureNoteLink{Equal: []StructureNoteLinkPair{{
					Target: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
					Source: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
				}}},
				Content: []MetadataDimension{DimDescription},
			}},
		},
	}
}

// noteLinkPair 关系一对的构造助手（两边各一条拼接行）。
func noteLinkPair(target, source []StructureNoteLinkPart) StructureNoteLinkPair {
	return StructureNoteLinkPair{Target: target, Source: source}
}

// structureWorksetEntry 合法作品集规则基座（决策20：规则级 identity 换成三选
// 一的 grouping）：成员行声明 {集名}{序号}，归集依据=手动拼接 {序号}，集名取
// {集名}。
func structureWorksetEntry(id string) *ruleEntryJSON {
	return &ruleEntryJSON{
		ID:          id,
		Description: "作品集规则 " + id,
		Source:      RuleSourceManual,
		Enabled:     true,
		Category:    RuleCategoryWorkset,
		Structure: &RuleStructure{
			Members:  []StructureMember{{Rows: []CondxRow{structureFileRow(`第{集名}话 {序号}`)}}},
			Grouping: &StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "seq"}}},
			Name:     []StructureIdentityPart{{Capture: "setname"}},
		},
	}
}

// structureEntryOK 断言条目通过严格构造并返回构造产物。
func structureEntryOK(t *testing.T, rj *ruleEntryJSON) *RuleEntry {
	t.Helper()
	rule, err := ruleFromJSON(rj)
	if err != nil {
		t.Fatalf("条目 %q 应通过构造校验，实际拒绝: %v", rj.ID, err)
	}
	return rule
}

// structureEntryReject 断言条目被严格构造拒绝且错误文本含全部片段。
func structureEntryReject(t *testing.T, rj *ruleEntryJSON, substrs ...string) {
	t.Helper()
	_, err := ruleFromJSON(rj)
	if err == nil {
		t.Fatalf("条目 %q 应被构造校验拒绝，实际通过", rj.ID)
	}
	for _, s := range substrs {
		if !strings.Contains(err.Error(), s) {
			t.Fatalf("条目 %q 的拒绝文案应含 %q，实际: %v", rj.ID, s, err)
		}
	}
}

// TestStructureSaveReadBackByteEqual 保存读回字节等价：work / workset / note
// 结构条目与旧聚合条目同档经存储写读往返后 JSON 完全一致（决策25 四类同档）；
// 读回的结构字段（类型/轨/各轨标识/说明项/归集依据/集名）逐位核对；旧字段条
// 目原样保留（无结构位）。
func TestStructureSaveReadBackByteEqual(t *testing.T) {
	work := structureEntryOK(t, structureWorkEntry("st-work"))
	note := structureEntryOK(t, structureNoteEntry("st-note"))
	workset := structureEntryOK(t, structureWorksetEntry("st-workset"))
	legacy := structureEntryOK(t, aggTailExtEntry("st-legacy-agg", CondxTargetFile, "{作品}.{任意}",
		[]CondxAttach{{Kind: CondxAttachFileExt, Value: ".mp4"}}, "work"))
	saved := &RuleProfile{
		SchemaVersion: CurrentSchemaVersion,
		Rules:         []RuleEntry{*work, *note, *workset, *legacy},
	}
	store := newFakeProfileStore()
	if err := SaveProfile(store, saved); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	loaded, errs := LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("载入档案不应报错，实际: %v", errs)
	}
	if got, want := marshalForCompare(t, loaded), marshalForCompare(t, saved); got != want {
		t.Fatalf("结构条目保存读回不一致\n取回: %s\n原始: %s", got, want)
	}
	if len(loaded.Rules) != 4 {
		t.Fatalf("四条规则都应载入，实际 %d 条", len(loaded.Rules))
	}
	// 作品规则读回形态：类型、轨（留空轨=不参与）、各轨标识组成；作品规则不带
	// 说明文件（决策25）。
	ws := loaded.Rules[0].Structure
	if ws == nil || ws.WorkType != "video" || len(ws.Tracks) != 2 || ws.Tracks[0].Role != "videoMain" || len(ws.Tracks[1].Rows) != 0 {
		t.Fatalf("作品规则结构读回不符: %+v", ws)
	}
	ti := ws.Tracks[0].Identity
	if len(ti) != 3 || ti[0].Capture != "author" || ti[1].Literal != "_" || ti[2].Capture != "workid" {
		t.Fatalf("videoMain 轨标识读回不符: %+v", ti)
	}
	if len(ws.Tracks[1].Identity) != 0 {
		t.Fatalf("不参与的轨不应带标识: %+v", ws.Tracks[1])
	}
	if len(ws.Notes) != 0 {
		t.Fatalf("作品规则不应带说明文件（决策25）: %+v", ws.Notes)
	}
	// 说明规则读回形态（CF 决策26/27 新形态）：category=note、结构只填 notes、
	// 说明项=target/source/link＋去向；identity/rows 旧键不再存在。
	ns := loaded.Rules[1].Structure
	n0 := ns.Notes[0]
	if loaded.Rules[1].Category != RuleCategoryNote || ns == nil || len(ns.Notes) != 1 ||
		n0.Content[0] != DimDescription ||
		n0.Target == nil || len(n0.Target.Rows) != 1 ||
		n0.Source == nil || len(n0.Source.Rows) != 1 ||
		n0.Link == nil || len(n0.Link.Equal) != 1 || n0.Link.SameDirectory ||
		len(n0.Link.Equal[0].Target) != 1 || n0.Link.Equal[0].Target[0].Capture != "work" || n0.Link.Equal[0].Target[0].Occur != 1 ||
		len(n0.Link.Equal[0].Source) != 1 || n0.Link.Equal[0].Source[0].Capture != "work" || n0.Link.Equal[0].Source[0].Occur != 1 ||
		ns.WorkType != "" || len(ns.Tracks) != 0 || len(ns.Members) != 0 {
		t.Fatalf("说明规则读回不符（target/source/link 新形态）: %+v", loaded.Rules[1])
	}
	// 作品集规则读回形态：成员行、归集依据（手动拼接 {序号}）、集名组合；作品
	// 形态字段缺席。
	ss := loaded.Rules[2].Structure
	if ss == nil || len(ss.Members) != 1 || len(ss.Members[0].Rows) != 1 ||
		ss.Grouping == nil || ss.Grouping.Mode != "manual" || len(ss.Grouping.Parts) != 1 || ss.Grouping.Parts[0].Capture != "seq" ||
		ss.Name[0].Capture != "setname" || len(ss.Tracks) != 0 || ss.WorkType != "" {
		t.Fatalf("作品集规则结构读回不符: %+v", ss)
	}
	// 旧形态条目（阶段6 机械修复：aggTailExtEntry 已改元数据类别）原样载入：
	// 无结构位、类别 metadata
	if loaded.Rules[3].Structure != nil || loaded.Rules[3].Category != RuleCategoryMetadata {
		t.Fatalf("旧形态条目应原样载入（无结构位、类别 metadata）: %+v", loaded.Rules[3])
	}
	// 落档键序抽查：结构条目携带 category=work 与 structure 键；标识落在轨内、
	// 作品集归集依据落档为 grouping、说明规则落档为 category=note+notes 键，说
	// 明项按 CF 落档键形 target:{rows} / source:{rows} / link:{equal:[…]}（键
	// 序 name→target→source→link→content；sameDirectory=false 省略）。
	data := marshalForCompare(t, loaded)
	if !strings.Contains(data, `"category":"work"`) || !strings.Contains(data, `"structure":{`) {
		t.Fatalf("结构条目落档应携带 category=work 与 structure 键: %s", data)
	}
	if !strings.Contains(data, `"category":"note"`) || !strings.Contains(data, `"notes":[{"name":"说明文件","target":{"rows":`) ||
		!strings.Contains(data, `"source":{"rows":`) {
		t.Fatalf("说明规则应落档 category=note 与 notes 键（键序 name→target→source）: %s", data)
	}
	if !strings.Contains(data, `"link":{"equal":[{"target":[{"capture":"work","occur":1}],"source":[{"capture":"work","occur":1}]}]}`) {
		t.Fatalf("文件间关系应落档为 link.equal 的拼接行对: %s", data)
	}
	if !strings.Contains(data, `"identity":[{"capture":"author"},{"literal":"_"},{"capture":"workid"}]`) {
		t.Fatalf("轨标识应落档在轨内: %s", data)
	}
	if !strings.Contains(data, `"grouping":{"mode":"manual","parts":[{"capture":"seq"}]}`) {
		t.Fatalf("归集依据应落档为 structure.grouping: %s", data)
	}
}

// TestStructureMetadataForbidden 元数据规则不得带结构（校验要点）：metadata
// （含空串缺省类别）与 aggregate 条目携带结构声明一律构造拒绝；档案载入
// 呈现为坏条目跳过 + 告警点名，合法结构条目照常载入。
func TestStructureMetadataForbidden(t *testing.T) {
	st := structureWorkEntry("st-meta").Structure
	// 缺省类别与 metadata：携带结构声明=构造拒绝。
	for _, cat := range []RuleCategory{"", RuleCategoryMetadata} {
		rj := &ruleEntryJSON{
			ID: "st-bad-" + string(cat), Description: "带结构的条目",
			Source: RuleSourceManual, Enabled: true, Category: cat, Structure: st,
		}
		structureEntryReject(t, rj, "不得携带结构声明（structure）")
	}
	// 阶段6 机械修复：aggregate 类别已退役，拒收走退役模型专属文案（先于
	// 结构携带检查）。
	rj := &ruleEntryJSON{
		ID: "st-bad-aggregate", Description: "带结构的条目",
		Source: RuleSourceManual, Enabled: true, Category: RuleCategoryAggregate, Structure: st,
	}
	structureEntryReject(t, rj, "已退役的聚合模型")
	data, mErr := json.Marshal(&ruleProfileJSON{SchemaVersion: CurrentSchemaVersion, Rules: []ruleEntryJSON{
		{ID: "st-bad-meta", Description: "带结构的条目", Source: RuleSourceManual, Enabled: true, Structure: st},
		*structureWorkEntry("st-good"),
	}})
	if mErr != nil {
		t.Fatalf("序列化档案失败: %v", mErr)
	}
	profile, errs := ParseProfile(data)
	if profile == nil || len(profile.Rules) != 1 || profile.Rules[0].ID != "st-good" {
		t.Fatalf("带结构的元数据条目应跳过、结构条目照常载入: %+v", profile)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), `跳过规则 "st-bad-meta"`) || !strings.Contains(errs[0].Error(), "不得携带结构声明") {
		t.Fatalf("跳过告警应携带规则 ID 与拒绝文案: %v", errs)
	}
}

// TestStructureRequiredTracksHavePatterns 必含轨匹配模式完备性与类型在册性
// 的锚定出口（AnchorStructureRules）：规约下界 ≥1 的轨缺匹配模式、引用类型
// 悬空、轨角色越出规约，均整条停用并告警；填齐零告警；索引缺席全部按悬空；
// 作品集规则无类型引用，不参与锚定。
func TestStructureRequiredTracksHavePatterns(t *testing.T) {
	build := func(mutate func(*ruleEntryJSON)) *RuleProfile {
		t.Helper()
		rj := structureWorkEntry("st-anchor")
		if mutate != nil {
			mutate(rj)
		}
		rule := structureEntryOK(t, rj)
		return &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*rule}}
	}
	types := structureTypeIndex()

	profile := build(nil)
	if warns := AnchorStructureRules(profile, types); len(warns) != 0 {
		t.Fatalf("必含轨已填不应告警: %v", warns)
	}
	if !profile.Rules[0].Enabled {
		t.Fatalf("必含轨已填的条目不应被停用")
	}

	profile = build(func(rj *ruleEntryJSON) {
		rj.Structure.Tracks[0].Rows = nil
		rj.Structure.Tracks[0].Identity = nil // 留空轨不参与，标识一并清空（不参与轨带标识=构造拒绝）
	})
	warns := AnchorStructureRules(profile, types)
	if len(warns) != 1 || !strings.Contains(warns[0].Error(), "必含轨") || !strings.Contains(warns[0].Error(), "videoMain") || !strings.Contains(warns[0].Error(), "已停用该条目") {
		t.Fatalf("必含轨缺匹配模式应停用并点名: %v", warns)
	}
	if profile.Rules[0].Enabled {
		t.Fatalf("必含轨缺匹配模式的条目应被停用")
	}

	profile = build(func(rj *ruleEntryJSON) { rj.Structure.WorkType = "audio" })
	warns = AnchorStructureRules(profile, types)
	if len(warns) != 1 || !strings.Contains(warns[0].Error(), "不在资源类型注册表") || profile.Rules[0].Enabled {
		t.Fatalf("悬空类型应停用并告警: %v", warns)
	}

	profile = build(func(rj *ruleEntryJSON) {
		rj.Structure.Tracks = append(rj.Structure.Tracks,
			StructureTrack{Role: "virtual", Rows: []CondxRow{structureFileRow(`{作者}_{作品号}`)},
				Identity: []StructureIdentityPart{{Capture: "author"}}})
	})
	warns = AnchorStructureRules(profile, types)
	if len(warns) != 1 || !strings.Contains(warns[0].Error(), "类型规约之外") || !strings.Contains(warns[0].Error(), "virtual") {
		t.Fatalf("规约之外的轨角色应停用并告警: %v", warns)
	}

	profile = build(nil)
	warns = AnchorStructureRules(profile, nil)
	if len(warns) != 1 || profile.Rules[0].Enabled {
		t.Fatalf("类型索引缺席应按悬空停用: %v", warns)
	}

	wsRule := structureEntryOK(t, structureWorksetEntry("st-ws-anchor"))
	wsProfile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*wsRule}}
	if warns := AnchorStructureRules(wsProfile, nil); len(warns) != 0 || !wsProfile.Rules[0].Enabled {
		t.Fatalf("作品集规则不参与类型锚定: %v", warns)
	}
}

// TestStructureTrackIdentityRequired 参与的轨标识非空与占位词声明面（决策17/
// 决策19，阶段1 退出标准）：参与的每一轨（填了匹配模式）都有标识，留空保存
// 拦截「这一轨没有标识，挂不上任何作品」；标识占位词须在本轨模板里声明过；
// {所在目录} 保留名免声明（说明项标识已随 CF 决策26/27 整体退役，其声明面校
// 验由文件间关系的同款校验承接）；「序列群键」不做成作品标识的成分（决策19
// ——groupKey 保留名随旧形态退役，序列行的模板占位词照常可引用）。
func TestStructureTrackIdentityRequired(t *testing.T) {
	// 正锚：基座（videoMain 行声明 author、workid；说明项标识可空）
	structureEntryOK(t, structureWorkEntry("st-id-ok"))

	// 参与轨标识留空：拦截（自决校验口径）
	rj := structureWorkEntry("st-id-empty")
	rj.Structure.Tracks[0].Identity = nil
	structureEntryReject(t, rj, "没有标识，挂不上任何作品")

	// 标识占位词未在本轨模板声明：拦截
	rj = structureWorkEntry("st-id-undeclared")
	rj.Structure.Tracks[0].Rows = []CondxRow{structureFileRow(`{作品号}`)}
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "author"}}
	structureEntryReject(t, rj, `占位词 "author" 未在匹配模式的声明面内`)

	// {所在目录} 保留名免声明（决策19）：过
	rj = structureWorkEntry("st-id-directory")
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}
	structureEntryOK(t, rj)

	// 不参与的轨声明标识：拒
	rj = structureWorkEntry("st-id-idle")
	rj.Structure.Tracks[1].Identity = []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}}
	structureEntryReject(t, rj, "没有匹配模式（不参与），标识声明无效")

	// 参与轨（thumbnail 填模式）自带标识：过（决策17 逐轨标识）
	rj = structureWorkEntry("st-id-thumb")
	rj.Structure.Tracks[1].Rows = []CondxRow{structureFileRow(`{作品}`)}
	rj.Structure.Tracks[1].Identity = []StructureIdentityPart{{Capture: "work"}}
	structureEntryOK(t, rj)

	// 序列行作轨的匹配模式：标识直接写它模板里的占位词（{公共段}→key）——过；
	// groupKey 保留名不再是标识成分（决策19）——未声明拒
	rj = structureWorkEntry("st-id-seqrow")
	rj.Structure.Tracks[0].Rows = []CondxRow{structureSeqRow(`{公共段}_{序号}`)}
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "key"}}
	structureEntryOK(t, rj)
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "groupKey"}}
	structureEntryReject(t, rj, `占位词 "groupKey" 未在匹配模式的声明面内`)
}

// TestStructureLiteralItems 字面项细则（决策21，阶段1 退出标准）：占位项与字
// 面项顺序自由、不必交替（①）；字面项非空（写出即须有内容）且不含花括号
// （②——花括号是占位词的记号，字面里不能出现，含则拒）；相邻两项都是占位
// 项只提示不拦（③——校验侧不拦，提示归前端）。
func TestStructureLiteralItems(t *testing.T) {
	// 相邻占位项（无分隔）：过——只提示不拦（③）
	rj := structureWorkEntry("st-lit-adjacent")
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "author"}, {Capture: "workid"}}
	structureEntryOK(t, rj)

	// 字面项在前（顺序自由，①）：过
	rj = structureWorkEntry("st-lit-first")
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Literal: "-"}, {Capture: "author"}}
	structureEntryOK(t, rj)

	// 字面项留空：拒
	rj = structureWorkEntry("st-lit-empty")
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "author"}, {Literal: ""}, {Capture: "workid"}}
	structureEntryReject(t, rj, "第 2 项为空", "字面项不得留空")

	// 占位词与字面同项双写：拒
	rj = structureWorkEntry("st-lit-both")
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "author", Literal: "_"}}
	structureEntryReject(t, rj, "第 1 项形态非法", "二选一")

	// 字面含花括号（开/闭各一）：拒（②）
	rj = structureWorkEntry("st-lit-open")
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "author"}, {Literal: "{"}, {Capture: "workid"}}
	structureEntryReject(t, rj, "字面含花括号", "花括号是占位词的记号，字面里不能出现")
	rj = structureWorkEntry("st-lit-close")
	rj.Structure.Tracks[0].Identity = []StructureIdentityPart{{Capture: "author"}, {Literal: "}"}, {Capture: "workid"}}
	structureEntryReject(t, rj, "字面含花括号", "花括号是占位词的记号，字面里不能出现")
}

// TestStructureNoteContentDestinations 说明项的内容去向（CF 决策26/27——说明
// 项不再有标识，去向须为在册含义维度且同一维度至多一项；缺去向与缺两侧模式、
// 缺名称拒；决策25 起说明项整体迁入说明规则）。
func TestStructureNoteContentDestinations(t *testing.T) {
	rj := structureNoteEntry("st-note-dim")
	rj.Structure.Notes[0].Content = []MetadataDimension{"mood"}
	structureEntryReject(t, rj, "内容去向非法", "mood")

	rj = structureNoteEntry("st-note-nodim")
	rj.Structure.Notes[0].Content = nil
	structureEntryReject(t, rj, "缺少内容去向")

	rj = structureNoteEntry("st-note-dup")
	rj.Structure.Notes[0].Content = []MetadataDimension{DimDescription, DimDescription}
	structureEntryReject(t, rj, "内容去向重复")

	rj = structureNoteEntry("st-note-notarget")
	rj.Structure.Notes[0].Target = nil
	structureEntryReject(t, rj, "缺少主文件模式（target.rows）", "旧形态的说明项匹配模式 rows 已随 CF 退役")

	rj = structureNoteEntry("st-note-nosource")
	rj.Structure.Notes[0].Source = nil
	structureEntryReject(t, rj, "缺少说明文件模式（source.rows）")

	rj = structureNoteEntry("st-note-noname")
	rj.Structure.Notes[0].Name = ""
	structureEntryReject(t, rj, "缺少名称")
}

// TestStructureNoteFileRelation 文件间关系的落档与三类保存拦截（CF 决策26/
// 决策5，阶段1 退出标准）：说明规则能保存并读回 target/source/link；关系为空
// （link 缺席或 equal 空 且未勾同一目录）保存拦截；关系引用未声明占位词或位次
// 越界保存拦截（文案与条件行相等值校验同款）；拼接行字面含花括号保存拦截
// （决策21 同款，target/source 两侧都拦）。另锚：同一目录单独成立关系、复合
// 拼接对（场景4 形态：主文件 {集名} 第{序号} 对说明 {集名}{序号}）、旧形态
// （rows/identity 键）说明项不能半载入、预置「单图+说明文本」按新形态重发。
func TestStructureNoteFileRelation(t *testing.T) {
	// 正锚：基座（关系={作品} 位1 对位1）过；「同一目录」单独成立关系也过。
	structureEntryOK(t, structureNoteEntry("st-rel-ok"))
	rj := structureNoteEntry("st-rel-samedir")
	rj.Structure.Notes[0].Link = &StructureNoteLink{SameDirectory: true}
	structureEntryOK(t, rj)

	// 拦截一·关系为空：link 缺席；equal 空且未勾同一目录。
	rj = structureNoteEntry("st-rel-nil")
	rj.Structure.Notes[0].Link = nil
	structureEntryReject(t, rj, "缺少文件间关系（link）", "关系为空会把库里所有说明文件配到所有主文件上")
	rj = structureNoteEntry("st-rel-empty")
	rj.Structure.Notes[0].Link = &StructureNoteLink{}
	structureEntryReject(t, rj, "缺少文件间关系（link）", "至少写一对拼接相等")

	// 拦截二·未声明占位词：target 侧引用主文件模式未声明的 {作者}；source 侧
	// 引用说明文件模式未声明的 {标题}（「对应那一边」各自校验）。
	rj = structureNoteEntry("st-rel-undeclared-target")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair([]StructureNoteLinkPart{{Capture: "author", Occur: 1}}, []StructureNoteLinkPart{{Capture: "work", Occur: 1}})}}
	structureEntryReject(t, rj, "主文件侧拼接行引用的占位词 {author} 不在主文件模式的声明面内")
	rj = structureNoteEntry("st-rel-undeclared-source")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair([]StructureNoteLinkPart{{Capture: "work", Occur: 1}}, []StructureNoteLinkPart{{Capture: "title", Occur: 1}})}}
	structureEntryReject(t, rj, "说明文件侧拼接行引用的占位词 {title} 不在说明文件模式的声明面内")

	// 拦截二·位次越界与负位次：{作品} 在两侧模式各只出现 1 次，位2 越界拦；
	// 位次 -1 拦（位次从 1 起）。
	rj = structureNoteEntry("st-rel-oob")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair([]StructureNoteLinkPart{{Capture: "work", Occur: 2}}, []StructureNoteLinkPart{{Capture: "work", Occur: 1}})}}
	structureEntryReject(t, rj, "占位词 {work} 的位次 2 超出该占位词在主文件模式里的出现次数 1")
	rj = structureNoteEntry("st-rel-neg")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair([]StructureNoteLinkPart{{Capture: "work", Occur: 1}}, []StructureNoteLinkPart{{Capture: "work", Occur: -1}})}}
	structureEntryReject(t, rj, "位次 -1 无效（位次从 1 起）")

	// 拦截三·拼接行字面含花括号：target 侧开括号、source 侧闭括号各拦
	// （决策21 同款文案）。
	rj = structureNoteEntry("st-rel-brace-target")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair([]StructureNoteLinkPart{{Capture: "work", Occur: 1}, {Literal: "{"}},
			[]StructureNoteLinkPart{{Capture: "work", Occur: 1}})}}
	structureEntryReject(t, rj, "主文件侧拼接行第 2 项字面含花括号", "花括号是占位词的记号")
	rj = structureNoteEntry("st-rel-brace-source")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair([]StructureNoteLinkPart{{Capture: "work", Occur: 1}},
			[]StructureNoteLinkPart{{Capture: "work", Occur: 1}, {Literal: "}"}})}}
	structureEntryReject(t, rj, "说明文件侧拼接行第 2 项字面含花括号")

	// 拼接行整条为空：每一对两边各是一条拼接行——空侧拦。
	rj = structureNoteEntry("st-rel-nopair-target")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair(nil, []StructureNoteLinkPart{{Capture: "work", Occur: 1}})}}
	structureEntryReject(t, rj, "缺少主文件侧拼接行（target）")
	rj = structureNoteEntry("st-rel-nopair-source")
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair([]StructureNoteLinkPart{{Capture: "work", Occur: 1}}, nil)}}
	structureEntryReject(t, rj, "缺少说明文件侧拼接行（source）")

	// 复合拼接对（场景4 形态）：主文件模式 {集名} 第{序号}、说明文件模式
	// {集名}第{序号}，一对 target={集名}+「第」+{序号}、source={集名}+{序号}——
	// 两边模式里没有能单独对上的占位词，靠拼接对上；位次缺省（0=位1）也过。
	rj = structureNoteEntry("st-rel-composite")
	rj.Structure.Notes[0].Target = &StructureNotePattern{Rows: []CondxRow{structureFileRow(`{集名} 第{序号}`)}}
	rj.Structure.Notes[0].Source = &StructureNotePattern{Rows: []CondxRow{structureFileRow(`{集名}第{序号}`)}}
	rj.Structure.Notes[0].Link = &StructureNoteLink{Equal: []StructureNoteLinkPair{
		noteLinkPair(
			[]StructureNoteLinkPart{{Capture: "setname"}, {Literal: "第"}, {Capture: "seq"}},
			[]StructureNoteLinkPart{{Capture: "setname", Occur: 1}, {Capture: "seq", Occur: 1}})}}
	structureEntryOK(t, rj)

	// 旧形态说明项（只有 rows/identity 键——决策25 落档形）不能半载入：未知键
	// 丢弃后 target 缺席，载入按缺少主文件模式跳过+告警。
	oldNote := `{"id":"st-rel-old","description":"旧说明规则","source":"manual","enabled":true,` +
		`"category":"note","structure":{"notes":[{"name":"说明文件",` +
		`"rows":[{"condition":{"target":"file","format":{"mode":"template","tpl":"{作品}"}}}],"content":["description"],` +
		`"identity":[{"capture":"work"}]}]}}`
	profile, errs := ParseProfile([]byte(`{"schemaVersion":` + strconv.Itoa(CurrentSchemaVersion) + `,"rules":[` + oldNote + `]}`))
	if profile == nil || len(profile.Rules) != 0 {
		t.Fatalf("旧形态说明项应被跳过不载入: %+v", profile)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), `跳过规则 "st-rel-old"`) || !strings.Contains(errs[0].Error(), "缺少主文件模式") {
		t.Fatalf("旧形态说明项的跳过告警应点名并指路新形态: %v", errs)
	}

	// 预置「单图+说明文本」按新形态重发：主文件模式=图片行（3 扩展）、说明文
	// 件模式=txt 两行（带点行在前）、关系={作品} 位1 对位1、内容去向=描述。
	var pn *StructureNote
	for i := range PresetRules() {
		if PresetRules()[i].ID == presetNoteCompanionTextID {
			pn = &PresetRules()[i].Structure.Notes[0]
		}
	}
	if pn == nil || pn.Name != "说明文本" || pn.Target == nil || len(pn.Target.Rows) != 3 ||
		pn.Source == nil || len(pn.Source.Rows) != 2 ||
		pn.Link == nil || len(pn.Link.Equal) != 1 || pn.Link.SameDirectory ||
		len(pn.Link.Equal[0].Target) != 1 || pn.Link.Equal[0].Target[0].Capture != "work" || pn.Link.Equal[0].Target[0].Occur != 1 ||
		len(pn.Link.Equal[0].Source) != 1 || pn.Link.Equal[0].Source[0].Capture != "work" ||
		len(pn.Content) != 1 || pn.Content[0] != DimDescription {
		t.Fatalf("预置说明规则应按 CF 新形态重发: %+v", pn)
	}
}

// TestStructureNoteRuleShape 说明规则（决策25 第四类）的结构收口：作品规则带
// 说明文件即拒并指路「说明文件写在说明规则里」；说明规则只填 notes（至少一
// 份），带作品类型/资源轨/成员条件即拒；说明规则带提取动作/合成策略即拒（决
// 策25 收窄——说明规则页没有「产出」区与「合成策略」区）；带规则级条件行同拒。
func TestStructureNoteRuleShape(t *testing.T) {
	// 作品规则带说明文件：拒并指路（决策25——带着即拒并指路「说明文件写在
	// 说明规则里」）
	rj := structureWorkEntry("st-work-notes")
	rj.Structure.Notes = []StructureNote{{
		Name:    "说明文件",
		Content: []MetadataDimension{DimDescription},
	}}
	structureEntryReject(t, rj, "携带说明文件（notes）", "说明文件写在说明规则里")

	// 说明规则带作品类型：拒
	rj = structureNoteEntry("st-note-worktype")
	rj.Structure.WorkType = "video"
	structureEntryReject(t, rj, "携带作品/作品集形态字段", "workType")

	// 说明规则带资源轨：拒
	rj = structureNoteEntry("st-note-track")
	rj.Structure.Tracks = []StructureTrack{{Role: "videoMain", Rows: []CondxRow{structureFileRow(`{任意}`)}}}
	structureEntryReject(t, rj, "携带作品/作品集形态字段", "tracks")

	// 说明规则带成员条件：拒
	rj = structureNoteEntry("st-note-member")
	rj.Structure.Members = []StructureMember{{Rows: []CondxRow{structureFileRow(`{任意}`)}}}
	structureEntryReject(t, rj, "携带作品/作品集形态字段", "members")

	// 说明规则带归集依据：拒
	rj = structureNoteEntry("st-note-grouping")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingDirectory}
	structureEntryReject(t, rj, "携带作品/作品集形态字段", "grouping")

	// 说明规则缺说明文件（notes 空）：拒（至少一份）
	rj = structureNoteEntry("st-note-nonotes")
	rj.Structure.Notes = nil
	structureEntryReject(t, rj, "缺少说明文件（structure.notes）", "至少有一份说明文件")

	// 说明规则带提取动作：拒（决策25 收窄⑤）
	rj = structureNoteEntry("st-note-ext")
	rj.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "any",
		Card: &StructureCardRef{TrackRole: "videoMain"}}}
	structureEntryReject(t, rj, "不得携带提取动作", "决策25")

	// 说明规则带合成策略：拒（决策25 收窄⑤）
	rj = structureNoteEntry("st-note-synth")
	rj.Synthesis = SynthesisPolicy{Roles: []RoleBinding{{Source: SourceFilename, RoleName: "来源"}}}
	structureEntryReject(t, rj, "不得携带合成策略", "决策25")

	// 说明规则带规则级条件行：拒（结构规则同款）
	rj = structureNoteEntry("st-note-cond")
	rj.Conditions = []CondxRow{structureFileRow(`{任意}`)}
	structureEntryReject(t, rj, "不得携带规则级条件行或模式")

	// 类别非法取值：拒（四类之外）
	rj = structureNoteEntry("st-badcat")
	rj.Category = "notebook"
	structureEntryReject(t, rj, "类别非法", "metadata / work / workset / note")
}

// TestStructureWorksetGroupingAndName 作品集规则的归集依据与集名（决策20/21，
// 阶段1 退出标准）：归集依据三选一必选——选「序列群键」须成员条件含序列行，
// 选「手动拼接」须非空且占位词都在成员条件里声明过，「所属目录」不受声明面
// 约束；集名可空（留空走兜底），非空时占位词须在成员条件里声明过、纯字面拼
// 不出可变集名；成员条件非空、成员行沿用行级限制（不得带作用域附件）；作品
// 形态字段混入作品集结构拒。
func TestStructureWorksetGroupingAndName(t *testing.T) {
	structureEntryOK(t, structureWorksetEntry("st-ws-ok"))

	// 集名占位词须在成员条件里声明过
	rj := structureWorksetEntry("st-ws-name")
	rj.Structure.Name = []StructureIdentityPart{{Capture: "title"}}
	structureEntryReject(t, rj, `集名占位词 "title" 未在成员条件中声明过`)

	// 集名可空（留空走兜底）：过
	rj = structureWorksetEntry("st-ws-noname")
	rj.Structure.Name = nil
	structureEntryOK(t, rj)

	// 集名纯字面（集名只认占位词，不设手打名字）：拒
	rj = structureWorksetEntry("st-ws-lit")
	rj.Structure.Name = []StructureIdentityPart{{Literal: "_"}}
	structureEntryReject(t, rj, "集名只认占位词")

	// 归集依据缺席：拒（三选一必选）
	rj = structureWorksetEntry("st-ws-nogrouping")
	rj.Structure.Grouping = nil
	structureEntryReject(t, rj, "缺少归集依据（structure.grouping")

	// 归集依据非法选法：拒
	rj = structureWorksetEntry("st-ws-badmode")
	rj.Structure.Grouping = &StructureGrouping{Mode: "byhand"}
	structureEntryReject(t, rj, "归集依据非法", "byhand")

	// 序列群键：成员条件含序列行——过；不含——拒
	rj = structureWorksetEntry("st-ws-seqkey")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingSeqKey}
	rj.Structure.Members = append(rj.Structure.Members,
		StructureMember{Rows: []CondxRow{structureSeqRow(`第{序号}话`)}})
	structureEntryOK(t, rj)
	rj = structureWorksetEntry("st-ws-seqkey-noseq")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingSeqKey}
	structureEntryReject(t, rj, "成员条件里没有序列行")

	// 所属目录：不受「占位词须声明」约束——过
	rj = structureWorksetEntry("st-ws-directory")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingDirectory}
	structureEntryOK(t, rj)

	// 手动拼接：非空必选——缺拼接项拒；占位词未声明拒；已声明过
	rj = structureWorksetEntry("st-ws-manual-empty")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingManual}
	structureEntryReject(t, rj, "缺少拼接项")
	rj = structureWorksetEntry("st-ws-manual-undeclared")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingManual,
		Parts: []StructureIdentityPart{{Capture: "title"}}}
	structureEntryReject(t, rj, `归集依据占位词 "title" 未在成员条件中声明过`)

	// 成员条件缺席/留空：拒
	rj = structureWorksetEntry("st-ws-nomembers")
	rj.Structure.Members = nil
	structureEntryReject(t, rj, "缺少成员条件")

	rj = structureWorksetEntry("st-ws-emptymember")
	rj.Structure.Members[0].Rows = nil
	structureEntryReject(t, rj, "第 1 个成员条件缺少匹配模式")

	// 成员行沿用行级限制（不得带作用域附件）
	rj = structureWorksetEntry("st-ws-refscope")
	rj.Structure.Members[0].Rows = []CondxRow{
		structureFileRow(`{集名}`, CondxAttach{Kind: CondxAttachRefScope, Value: "provider", MinCount: 1}),
	}
	structureEntryReject(t, rj, "作用域附件", "refScope")

	// 作品形态字段混入作品集结构：拒
	rj = structureWorksetEntry("st-ws-workfields")
	rj.Structure.WorkType = "video"
	structureEntryReject(t, rj, "作品形态字段")
}

// TestStructureGroupingScope 成套范围 scope 的落档与校验（决策24·补充批第二批）：
// scope 为 seqKey 选法专属——跨目录成套（crossDir）而序列行模板只有 {序号}
// （判据与行内群键同源：字面段跨成员恒同、可选词位不进键，键段为空即「只有
// {序号}」形态）保存拒绝；非纯 {序号} 过。落档：scope 写出往返字节等价、缺省
// 不写省略该键（读回空串=按同目录内成套解释，旧 seqKey 档无此字段不迁移）。
// 非法取值与其余选法携带 scope 均拒。
func TestStructureGroupingScope(t *testing.T) {
	// 跨目录成套 + 纯 {序号} 序列行：拒
	rj := structureWorksetEntry("st-ws-scope-pure")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingSeqKey, Scope: StructureGroupingScopeCrossDir}
	rj.Structure.Members = []StructureMember{{Rows: []CondxRow{structureSeqRow(`{序号}`)}}}
	rj.Structure.Name = nil
	structureEntryReject(t, rj, "只有 {序号}", "没有可用的键")

	// 字面段不进键：第{序号}话（除 {序号} 外只有字面「第」「话」）同判「只有
	// {序号}」形态——拒
	rj = structureWorksetEntry("st-ws-scope-lit")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingSeqKey, Scope: StructureGroupingScopeCrossDir}
	rj.Structure.Members = []StructureMember{{Rows: []CondxRow{structureSeqRow(`第{序号}话`)}}}
	rj.Structure.Name = nil
	structureEntryReject(t, rj, "没有可用的键")

	// 非纯 {序号}（{集名} 第{序号}话）跨目录：过；scope 写出落档、往返字节等价
	rj = structureWorksetEntry("st-ws-scope-cross")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingSeqKey, Scope: StructureGroupingScopeCrossDir}
	rj.Structure.Members = []StructureMember{{Rows: []CondxRow{structureSeqRow(`{集名} 第{序号}话`)}}}
	rj.Structure.Name = nil
	rule := structureEntryOK(t, rj)
	saved := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*rule}}
	store := newFakeProfileStore()
	if err := SaveProfile(store, saved); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	loaded, errs := LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("载入档案不应报错，实际: %v", errs)
	}
	if got, want := marshalForCompare(t, loaded), marshalForCompare(t, saved); got != want {
		t.Fatalf("scope 条目保存读回不一致\n取回: %s\n原始: %s", got, want)
	}
	if data := marshalForCompare(t, loaded); !strings.Contains(data, `"grouping":{"mode":"seqKey","scope":"crossDir"}`) {
		t.Fatalf("跨目录成套应落档 scope=crossDir: %s", data)
	}
	if loaded.Rules[0].Structure.Grouping.Scope != StructureGroupingScopeCrossDir {
		t.Fatalf("读回的成套范围应为 crossDir: %+v", loaded.Rules[0].Structure.Grouping)
	}

	// 缺省不写 scope：落档省略该键（omitempty）；旧 seqKey 档（JSON 无 scope）
	// 读回 Scope 空串=按缺省「同目录内成套」解释，不迁移
	rj = structureWorksetEntry("st-ws-scope-default")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingSeqKey}
	rj.Structure.Members = []StructureMember{{Rows: []CondxRow{structureSeqRow(`{集名} 第{序号}话`)}}}
	rj.Structure.Name = nil
	rule = structureEntryOK(t, rj)
	saved = &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*rule}}
	store = newFakeProfileStore()
	if err := SaveProfile(store, saved); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	loaded, errs = LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("载入档案不应报错，实际: %v", errs)
	}
	if data := marshalForCompare(t, loaded); !strings.Contains(data, `"grouping":{"mode":"seqKey"}`) || strings.Contains(data, `"scope"`) {
		t.Fatalf("缺省成套范围应省略 scope 键: %s", data)
	}
	if got := loaded.Rules[0].Structure.Grouping.Scope; got != "" {
		t.Fatalf("缺省读回 Scope 应为空串（同目录内成套），实际 %q", got)
	}

	// 非法 scope 取值：拒
	rj = structureWorksetEntry("st-ws-scope-bad")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingSeqKey, Scope: "withinDir"}
	rj.Structure.Members = []StructureMember{{Rows: []CondxRow{structureSeqRow(`{集名} 第{序号}话`)}}}
	rj.Structure.Name = nil
	structureEntryReject(t, rj, "成套范围非法", "withinDir")

	// scope 为 seqKey 选法专属：其余选法携带即拒
	rj = structureWorksetEntry("st-ws-scope-dir")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingDirectory, Scope: StructureGroupingScopeCrossDir}
	structureEntryReject(t, rj, "只在归集依据选「序列群键」时有效")
	rj = structureWorksetEntry("st-ws-scope-manual")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingManual,
		Parts: []StructureIdentityPart{{Capture: "seq"}}, Scope: StructureGroupingScopeCrossDir}
	structureEntryReject(t, rj, "只在归集依据选「序列群键」时有效")
}

// TestStructureCategoryFieldsDisjoint work / workset 条目与旧字段互斥：旧产出
// 键原文（identity / aggregate / metadataFile / workSetAggregation——退役键捕获
// 位，键在场即算携带）与规则级条件行/模式都不得携带；结构声明缺席、作品集形态
// 字段（含第八版新增的 grouping）混入作品结构均拒。（阶段6 机械修复：旧产出字
// 段已从中间结构删除，退役键改经 Legacy 原文捕获位注入。）
func TestStructureCategoryFieldsDisjoint(t *testing.T) {
	rj := structureWorkEntry("st-old-identity")
	rj.LegacyIdentity = json.RawMessage(`[{"row":1,"capture":"work"}]`)
	structureEntryReject(t, rj, "已退役的聚合模型")

	rj = structureWorkEntry("st-old-aggregate")
	rj.LegacyAggregate = json.RawMessage(`{"workType":"video"}`)
	structureEntryReject(t, rj, "已退役的聚合模型")

	rj = structureWorkEntry("st-old-mfile")
	rj.LegacyMetadataFile = json.RawMessage(`{}`)
	structureEntryReject(t, rj, "已退役的聚合模型")

	rj = structureWorkEntry("st-old-wsagg")
	rj.LegacyWorkSetAggregation = json.RawMessage(`{"entries":[{}]}`)
	structureEntryReject(t, rj, "已退役的聚合模型")

	rj = structureWorkEntry("st-cond")
	rj.Conditions = []CondxRow{structureFileRow(`{任意}`)}
	structureEntryReject(t, rj, "不得携带规则级条件行或模式")

	rj = structureWorkEntry("st-pattern")
	rj.Pattern = &patternJSON{Kind: patternKindRegex, Target: "filename", Expr: "a"}
	structureEntryReject(t, rj, "不得携带规则级条件行或模式")

	rj = structureWorkEntry("st-nostruct")
	rj.Structure = nil
	structureEntryReject(t, rj, "缺少结构声明（structure）")

	rj = structureWorkEntry("st-wsfields")
	rj.Structure.Members = []StructureMember{{Rows: []CondxRow{structureFileRow(`{任意}`)}}}
	structureEntryReject(t, rj, "作品集形态字段")

	rj = structureWorkEntry("st-wsgrouping")
	rj.Structure.Grouping = &StructureGrouping{Mode: StructureGroupingDirectory}
	structureEntryReject(t, rj, "作品集形态字段")

	rj = structureWorkEntry("st-wsname")
	rj.Structure.Name = []StructureIdentityPart{{Capture: "setname"}}
	structureEntryReject(t, rj, "作品集形态字段")
}

// TestStructureExtractionCardRefSave 结构条目提取动作的按卡引用校验（决策22·
// 第九版补充批——行号展平口径作废替换；说明文件卡随决策25 退役）：声明面=被
// 引用卡自己的匹配模式（轨卡按角色值/成员条件卡按组序），来源只支持占位词、
// 无 when、row 退役、集名维度拒。合法引用经构造管线（保存/载入/预览三面共用）
// 放行；引用卡缺席、占位词不在所选卡声明面内（含「声明在别的卡」的错卡引用）、
// 跨类别引用、非占位词来源、携带 when/row、集名维度各拒。元数据规则 v4 路径
// 的原句式零变化。
func TestStructureExtractionCardRefSave(t *testing.T) {
	// 正例·作品规则：轨卡引用（videoMain 声明 {作者}/{作品号}）取 {作者}。
	work := structureWorkEntry("st-ext-ok")
	work.Extractions = []ExtractionAction{
		{Dimension: DimAuthor, From: FromCapture, CaptureName: "author",
			Card: &StructureCardRef{TrackRole: "videoMain"}},
	}
	structureEntryOK(t, work)

	// 正例·作品集规则：成员条件卡引用（第 1 组声明 {集名}/{序号}）取 {集名}。
	ws := structureWorksetEntry("st-ext-ws")
	ws.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "setname",
		Card: &StructureCardRef{MemberGroup: 1}}}
	structureEntryOK(t, ws)

	// 反例·占位词不在所选卡声明面内：轨卡声明 {作者}/{作品号}，引用 {标题}
	//（该卡未声明）——卡内错位的引用拒。
	misCard := structureWorkEntry("st-ext-miscard")
	misCard.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "title",
		Card: &StructureCardRef{TrackRole: "videoMain"}}}
	structureEntryReject(t, misCard, "未在该卡匹配模式中声明")

	// 反例·引用的卡不存在：轨角色未在档/未参与（thumbnail 留空轨）；成员条件
	// 组序越界；作品规则引用成员条件卡；作品集规则引用轨卡。
	noTrack := structureWorkEntry("st-ext-notrack")
	noTrack.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "author",
		Card: &StructureCardRef{TrackRole: "thumbnail"}}}
	structureEntryReject(t, noTrack, "引用的卡不存在")
	oob := structureWorksetEntry("st-ext-oob")
	oob.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "setname",
		Card: &StructureCardRef{MemberGroup: 2}}}
	structureEntryReject(t, oob, "引用的卡不存在")
	wsOnWork := structureWorkEntry("st-ext-wsonwork")
	wsOnWork.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "seq",
		Card: &StructureCardRef{MemberGroup: 1}}}
	structureEntryReject(t, wsOnWork, "成员条件属作品集规则")
	trackOnWs := structureWorksetEntry("st-ext-trackonws")
	trackOnWs.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "setname",
		Card: &StructureCardRef{TrackRole: "videoMain"}}}
	structureEntryReject(t, trackOnWs, "轨属作品规则")

	// 反例·来源只支持占位词：常量来源拒；无卡引用拒。
	constSrc := structureWorkEntry("st-ext-const")
	constSrc.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromConstant, Constant: "甲"}}
	structureEntryReject(t, constSrc, "只支持占位词来源")
	noCard := structureWorkEntry("st-ext-nocard")
	noCard.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "author"}}
	structureEntryReject(t, noCard, "缺少按卡引用")

	// 反例·生效条件（when）拒。
	when := structureWorkEntry("st-ext-when")
	when.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "author",
		Card: &StructureCardRef{TrackRole: "videoMain"},
		When: &CondExpr{Kind: ExprEqual,
			Left:  &CondExpr{Kind: ExprCapture, CaptureName: "author"},
			Right: &CondExpr{Kind: ExprString, Str: "甲"}}}}
	structureEntryReject(t, when, "不支持生效条件")

	// 反例·row 行号引用退役（携带即拒）；缺占位词拒；集名维度拒（决策22 第 7
	// 条——提取到集名=拒）。
	rowRef := structureWorkEntry("st-ext-row")
	rowRef.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "author",
		Row: 1, Card: &StructureCardRef{TrackRole: "videoMain"}}}
	structureEntryReject(t, rowRef, "行号引用（row）", "已退役")
	noCap := structureWorkEntry("st-ext-nocap")
	noCap.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture,
		Card: &StructureCardRef{TrackRole: "videoMain"}}}
	structureEntryReject(t, noCap, "缺少占位词")
	setDim := structureWorksetEntry("st-ext-setdim")
	setDim.Extractions = []ExtractionAction{{Dimension: DimCollection, From: FromCapture, CaptureName: "setname",
		Card: &StructureCardRef{MemberGroup: 1}}}
	structureEntryReject(t, setDim, "集名维度已退役")

	// 双卡字段形态拒（两类卡只携其一；说明文件卡随决策25 退役——noteName 键
	// 不再可表达）。
	dual := structureWorkEntry("st-ext-dual")
	dual.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "author",
		Card: &StructureCardRef{TrackRole: "videoMain", MemberGroup: 1}}}
	structureEntryReject(t, dual, "两类卡二选一")

	// 元数据规则旧路径零改动：v4 条件行条目行号引用仍被管线主闸以原句式校验。
	meta := &ruleEntryJSON{
		ID: "st-ext-meta", Description: "元数据规则", Source: RuleSourceManual, Enabled: true,
		Conditions:  []CondxRow{structureFileRow(`{作者}`)},
		Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "ghost"}},
	}
	structureEntryReject(t, meta, "未声明的条件捕获", "第 1 行")

	// 同函数直调：结构条目=卡引用句式；v4 元数据条目=原句式逐字保留。
	built := structureEntryOK(t, structureWorkEntry("st-ext-direct"))
	built.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "ghost",
		Card: &StructureCardRef{TrackRole: "videoMain"}}}
	err := validateCaptureExtractionDeclared(built)
	if err == nil || !strings.Contains(err.Error(), "未在该卡匹配模式中声明") {
		t.Fatalf("结构条目直调应回卡引用句式: %v", err)
	}
	v4Entry := &RuleEntry{ID: "st-ext-direct-v4", Conditions: []CondxRow{structureFileRow(`{作者}`)},
		Extractions: []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "ghost"}}}
	err = validateCaptureExtractionDeclared(v4Entry)
	if err == nil || !strings.Contains(err.Error(), "未在条件行模板占位词中声明") || strings.Contains(err.Error(), "该卡") {
		t.Fatalf("v4 条目直调应回原句式（旧路径零改动）: %v", err)
	}
}

// TestStructureExtractionCardRefRoundTrip 按卡引用的落档往返字节等价（决策22
// 落档键形锚）：card 键携 trackRole/memberGroup（两类只携其一；说明文件卡的
// noteName 键随决策25 退役——作品规则不再有说明文件、说明规则没有提取动作，
// 键消亡）往返不丢；row 键不落档（结构条目提取动作的退役键，携带即载入拒）。
// 键序与内核 json 标签一致（card 在 captureName 之后）。
func TestStructureExtractionCardRefRoundTrip(t *testing.T) {
	entry := structureEntryOK(t, func() *ruleEntryJSON {
		rj := structureWorkEntry("st-ext-rt")
		rj.Extractions = []ExtractionAction{
			{Dimension: DimAuthor, From: FromCapture, CaptureName: "author",
				Card: &StructureCardRef{TrackRole: "videoMain"}, RoleName: "原画"},
		}
		return rj
	}())
	ws := structureEntryOK(t, func() *ruleEntryJSON {
		rj := structureWorksetEntry("st-ext-rt-ws")
		rj.Extractions = []ExtractionAction{{Dimension: DimAuthor, From: FromCapture, CaptureName: "setname",
			Card: &StructureCardRef{MemberGroup: 1}}}
		return rj
	}())
	saved := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{*entry, *ws}}
	store := newFakeProfileStore()
	if err := SaveProfile(store, saved); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	loaded, errs := LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("载入档案不应报错，实际: %v", errs)
	}
	if got, want := marshalForCompare(t, loaded), marshalForCompare(t, saved); got != want {
		t.Fatalf("按卡引用保存读回不一致\n取回: %s\n原始: %s", got, want)
	}
	data := marshalForCompare(t, loaded)
	if !strings.Contains(data, `"card":{"trackRole":"videoMain"}`) ||
		!strings.Contains(data, `"card":{"memberGroup":1}`) {
		t.Fatalf("按卡引用应落档为 card 键: %s", data)
	}
	if strings.Contains(data, `"row":`) || strings.Contains(data, `"noteName":`) {
		t.Fatalf("结构条目提取动作不应落 row/noteName 键（退役键）: %s", data)
	}
}
