// 保存与预览入口的「且」段扩展名相容检查回归测试：同一「且」段内扩展名不同的
// 两行在两个入口同拒（文案逐字、不落盘）；归一值仅大小写之异、「或」连接、目录
// 行、行级非包裹的行与括号子组、被行级非包裹的括号子组均放行；同一写法在载入
// 形态不拦（照常入档）。
package main

import (
	"encoding/json"
	"testing"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// satConnectorRow 复制条件行并置行前连接词（夹具行连接词书写助手）。
func satConnectorRow(connector string, row CondxRow) CondxRow {
	row.Connector = connector
	return row
}

// presetAggFileRow 构造文件名条件行夹具：格式模板 + 扩展名谓词（模板对去
// 扩展名的文件名正文求值，扩展名由 ext 终结谓词承载——词汇分工）。
func presetAggFileRow(tpl, ext string) CondxRow {
	row := CondxRow{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
	}}
	if ext != "" {
		row.Condition.Attach = []CondxAttach{{Kind: CondxAttachFileExt, Value: ext}}
	}
	return row
}

// noticeProfileRaw 序列化档案原文（供 KV 桩直填的 JSON 文本形态）。
func noticeProfileRaw(t *testing.T, rules ...ruleEntryJSON) string {
	t.Helper()
	data, err := json.Marshal(&ruleProfileJSON{
		SchemaVersion: CurrentSchemaVersion,
		Rules:         rules,
	})
	if err != nil {
		t.Fatalf("序列化档案失败: %v", err)
	}
	return string(data)
}

// satAggRule 构造带行式条件的规则条目（JSON 中间形态）：行直接给定。阶段6 机械
// 修复：原聚合类别与标识/分轨声明已随旧聚合模型退役，相容检查对规则级条件行生
// 效、与类别无关——夹具改元数据类别（保存/预览入口的同一检查路径）。
func satAggRule(id string, identityRow int, rows []CondxRow) ruleEntryJSON {
	_ = identityRow // 形参保留（调用方签名不变）；标识声明已随旧模型退役
	return ruleEntryJSON{
		ID:          id,
		Description: "测试规则 " + id,
		Source:      RuleSourceManual,
		Enabled:     true,
		Category:    RuleCategoryMetadata,
		Conditions:  rows,
	}
}

// satAdminManager 带资源类型投影桩的管理面测试管理器：video 类型在册，聚合
// 条目保存锚定零告警。
func satAdminManager(t *testing.T, store *fakeSessionStore) *SessionManager {
	t.Helper()
	_, base := newTestManager(t, store)
	ctx := &adminAggTypesCtx{workbenchTestCtx: base, types: []*sdkdto.ResourceTypeSpec{
		{ResourceType: sdkdto.ResourceTypeVideo, Roles: []*sdkdto.StoreRoleSpec{
			{StoreType: contract.StoreTypeVideoMain, Min: 1, Max: 1}, {StoreType: contract.StoreTypeSubtitle},
		}},
	}}
	return NewSessionManagerWithStore(ctx, nil, store)
}

// satAssertSaved 保存放行断言：无错误且条目在档。
func satAssertSaved(t *testing.T, mgr *SessionManager, draft []byte, id string) {
	t.Helper()
	view, err := mgr.ApplySaveRule(draft)
	if err != nil {
		t.Fatalf("放行形态保存失败: %v", err)
	}
	found := false
	for _, r := range view.Rules {
		if r.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("放行形态应入档: %+v", view.Rules)
	}
}

// TestCondxConnectorSatisfiableRejectsAndDifferentExts 两行以「且」连接而扩展
// 名不同：保存入口拒收（文案逐字、不落盘），预览入口同拒且文案一致。
func TestCondxConnectorSatisfiableRejectsAndDifferentExts(t *testing.T) {
	store := newFakeSessionStore()
	mgr := satAdminManager(t, store)
	draft := mustApplySaveRuleJSON(t, satAggRule("sat-and-conflict", 1,
		[]CondxRow{presetAggFileRow("{作品}", ".mp4"),
			satConnectorRow("and", presetAggFileRow("{作品}", ".srt"))}))

	_, err := mgr.ApplySaveRule(draft)
	if err == nil {
		t.Fatalf("且连接的两行扩展名不同应被保存入口拒绝")
	}
	want := `规则 "sat-and-conflict"（测试规则 sat-and-conflict）的第 1 行与第 2 行以「且（都命中）」连接，但扩展名不同（.mp4 / .srt）：没有文件能同时命中这两行，请把第 2 行的连接词改为「或（任一命中）」。`
	if err.Error() != want {
		t.Fatalf("保存拒收文案应逐字一致:\n got: %s\nwant: %s", err.Error(), want)
	}
	if profile := loadAdminProfile(t, store); len(profile.Rules) != 0 {
		t.Fatalf("被拒条目不应落盘: %+v", profile.Rules)
	}

	if _, err := previewDraftEntry(draft); err == nil || err.Error() != want {
		t.Fatalf("预览入口应同拒且文案逐字一致: %v", err)
	}
}

// TestCondxConnectorSatisfiableAcceptsCaseOnlyExtDiff 扩展名仅大小写之异：归一
// 值（小写带点）相同，放行。
func TestCondxConnectorSatisfiableAcceptsCaseOnlyExtDiff(t *testing.T) {
	store := newFakeSessionStore()
	mgr := satAdminManager(t, store)
	satAssertSaved(t, mgr, mustApplySaveRuleJSON(t, satAggRule("sat-case-only", 1,
		[]CondxRow{presetAggFileRow("{作品}", ".JPG"),
			satConnectorRow("and", presetAggFileRow("{作品}", "jpg"))})), "sat-case-only")
}

// TestCondxConnectorSatisfiableAcceptsOrConnector 行间「或」：任一行命中即成员，
// 扩展名互斥不构成冲突，放行。
func TestCondxConnectorSatisfiableAcceptsOrConnector(t *testing.T) {
	store := newFakeSessionStore()
	mgr := satAdminManager(t, store)
	satAssertSaved(t, mgr, mustApplySaveRuleJSON(t, satAggRule("sat-or-rows", 1,
		[]CondxRow{presetAggFileRow("{作品}", ".mp4"),
			satConnectorRow("or", presetAggFileRow("{作品}", ".srt"))})), "sat-or-rows")
}

// TestCondxConnectorSatisfiableAcceptsDirRowWithFileRow 目录行与文件行以「且」
// 连接：目录行不是文件名行、不携带扩展名约束，不进入比较，放行。
func TestCondxConnectorSatisfiableAcceptsDirRowWithFileRow(t *testing.T) {
	store := newFakeSessionStore()
	mgr := satAdminManager(t, store)
	satAssertSaved(t, mgr, mustApplySaveRuleJSON(t, satAggRule("sat-dir-file", 2,
		[]CondxRow{scopeDirRow("Area", nil),
			satConnectorRow("and", presetAggFileRow("{作品}", ".mp4"))})), "sat-dir-file")
}

// TestCondxConnectorSatisfiableRejectsConflictInsideGroup 括号子组内的「且」段
// 两行扩展名不同：递归进入子组、行号沿先序展平（子组首行接续外层计数），拒收
// 文案点名子组内两行。
func TestCondxConnectorSatisfiableRejectsConflictInsideGroup(t *testing.T) {
	store := newFakeSessionStore()
	mgr := satAdminManager(t, store)
	draft := mustApplySaveRuleJSON(t, satAggRule("sat-group-conflict", 1,
		[]CondxRow{presetAggFileRow("{作品}", ".jpg"),
			{Connector: "and", Group: []CondxRow{presetAggFileRow("{作品}", ".srt"),
				satConnectorRow("and", presetAggFileRow("{作品}", ".mkv"))}}}))

	_, err := mgr.ApplySaveRule(draft)
	if err == nil {
		t.Fatalf("括号子组内的且段扩展名不同应被拒收")
	}
	want := `规则 "sat-group-conflict"（测试规则 sat-group-conflict）的第 2 行与第 3 行以「且（都命中）」连接，但扩展名不同（.srt / .mkv）：没有文件能同时命中这两行，请把第 3 行的连接词改为「或（任一命中）」。`
	if err.Error() != want {
		t.Fatalf("子组内拒收文案应逐字一致:\n got: %s\nwant: %s", err.Error(), want)
	}
	if profile := loadAdminProfile(t, store); len(profile.Rules) != 0 {
		t.Fatalf("被拒条目不应落盘: %+v", profile.Rules)
	}
}

// TestCondxConnectorSatisfiableAcceptsNegatedGroup 被行级非包裹的括号子组：整组
// 不进入判定，组内同样两行不触发拒收。
func TestCondxConnectorSatisfiableAcceptsNegatedGroup(t *testing.T) {
	store := newFakeSessionStore()
	mgr := satAdminManager(t, store)
	satAssertSaved(t, mgr, mustApplySaveRuleJSON(t, satAggRule("sat-negated-group", 1,
		[]CondxRow{presetAggFileRow("{作品}", ".jpg"),
			{Connector: "and", Negated: true, Group: []CondxRow{presetAggFileRow("{作品}", ".srt"),
				satConnectorRow("and", presetAggFileRow("{作品}", ".mkv"))}}})), "sat-negated-group")
}

// TestCondxConnectorSatisfiableSkipsNegatedRow 行级非包裹的行不参与比较：夹在
// 两个同扩展名行之间的行级非行（扩展名不同）不构成冲突，放行。
func TestCondxConnectorSatisfiableSkipsNegatedRow(t *testing.T) {
	store := newFakeSessionStore()
	mgr := satAdminManager(t, store)
	negated := presetAggFileRow("{作品}", ".srt")
	negated.Negated = true
	satAssertSaved(t, mgr, mustApplySaveRuleJSON(t, satAggRule("sat-negated-row", 1,
		[]CondxRow{presetAggFileRow("{作品}", ".jpg"),
			satConnectorRow("and", negated),
			satConnectorRow("and", presetAggFileRow("{作品}", ".jpg"))})), "sat-negated-row")
}

// TestCondxConnectorSatisfiableLoadNotBlocked 同一「且段扩展名不同」写法在载入
// 形态不拦：条目照常构造入档，不跳过、无告警。
func TestCondxConnectorSatisfiableLoadNotBlocked(t *testing.T) {
	store := newFakeProfileStore()
	store.values[RuleProfileKVKey] = noticeProfileRaw(t,
		satAggRule("load-and-conflict", 1,
			[]CondxRow{presetAggFileRow("{作品}", ".mp4"),
				satConnectorRow("and", presetAggFileRow("{作品}", ".srt"))}))

	profile, skips, errs := LoadProfileWithSkips(store)
	if len(skips) != 0 || len(errs) != 0 {
		t.Fatalf("同一写法在载入形态不应被拦（不跳过、无告警）: skips=%v errs=%v", skips, errs)
	}
	if profile == nil || len(profile.Rules) != 1 || profile.Rules[0].ID != "load-and-conflict" {
		t.Fatalf("且段扩展名不同的条目应照常载入: %+v", profile)
	}
}
