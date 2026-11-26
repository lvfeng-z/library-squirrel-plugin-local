// 行间「且」点名提醒的回归测试：档案级已提醒记录（connectorLiteralNoticed）
// 的载入点名与写档存续——无记录且命中则点名（停用规则同样计入）、预置来源不
// 点名、仅有产出外壳不点名、带记录不再点名，记录经保存回写（跳过条目回写与
// 按原文删除两处顶层重序列化）与首次预置入档均不丢失；点名告警文案逐字断言。
package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// noticeAndRows 构造行间字面「且」的两行文件轨行夹具：预置款行（模板+扩展名
// 谓词），第二行行前连接词置 and。
func noticeAndRows() []CondxRow {
	second := presetAggFileRow("{作品}", ".srt")
	second.Connector = "and"
	return []CondxRow{presetAggFileRow("{作品}", ".mp4"), second}
}

// noticeAggRuleJSON 构造一条两行文件行、第二行连接词 and 的聚合规则（JSON 中间
// 形态）：聚合产出与标识声明齐备，会实际参与聚合成员判定。
func noticeAggRuleJSON(id string, source RuleSource, enabled bool) ruleEntryJSON {
	return ruleEntryJSON{
		ID:          id,
		Description: "测试规则 " + id,
		Source:      source,
		Enabled:     enabled,
		Category:    RuleCategoryAggregate,
		Identity:    []IdentityPart{{Row: 1, Capture: "work"}},
		Aggregate: &AggregateProduction{
			WorkType:     sdkdto.ResourceTypeVideo,
			Tracks:       []TrackAssign{{Row: 1, Role: contract.StoreTypeVideoMain}},
			CompanionUse: CompanionUseTrack,
		},
		Conditions: noticeAndRows(),
	}
}

// noticeProfileRaw 序列化档案原文，可选拟带已提醒记录（false=无该键，旧档形态）。
func noticeProfileRaw(t *testing.T, noticed bool, rules ...ruleEntryJSON) string {
	t.Helper()
	data, err := json.Marshal(&ruleProfileJSON{
		SchemaVersion:           CurrentSchemaVersion,
		ConnectorLiteralNoticed: noticed,
		Rules:                   rules,
	})
	if err != nil {
		t.Fatalf("序列化档案失败: %v", err)
	}
	return string(data)
}

// noticeErrCount 统计告警列表中行间「且」点名提醒的条数。
func noticeErrCount(errs []error) int {
	n := 0
	for _, err := range errs {
		if strings.Contains(err.Error(), "条件行之间是「且（都命中）」") {
			n++
		}
	}
	return n
}

// noticeRecordOnRaw 断言档案原文携带已提醒记录。
func noticeRecordOnRaw(t *testing.T, raw string) {
	t.Helper()
	if !strings.Contains(raw, `"connectorLiteralNoticed":true`) {
		t.Fatalf("档案原文应携带已提醒记录: %s", raw)
	}
}

// TestLegacyConnectorNoticeWarnsAndNamesRule 无记录档案载入点名行间「且」的自写
// 聚合规则：恰一条告警、文案逐字，档案对象随即置已提醒记录。
func TestLegacyConnectorNoticeWarnsAndNamesRule(t *testing.T) {
	store := newFakeProfileStore()
	store.values[RuleProfileKVKey] = noticeProfileRaw(t, false,
		noticeAggRuleJSON("legacy-and-agg", RuleSourceManual, true))

	profile, errs := LoadProfile(store)
	if len(errs) != 1 {
		t.Fatalf("应恰一条载入告警（点名提醒），实际 %d 条: %v", len(errs), errs)
	}
	want := `规则 "legacy-and-agg"（测试规则 legacy-and-agg）：条件行之间是「且（都命中）」。以前这个「且」对聚合成作品、元数据文件、作品集聚合不起作用（各行按「或」算），现在按字面生效——文件要同时命中各行才算命中。如非本意，请把连接词改为「或（任一命中）」。`
	if got := errs[0].Error(); got != want {
		t.Fatalf("点名告警文案应逐字一致:\n got: %s\nwant: %s", got, want)
	}
	if profile == nil || !profile.ConnectorLiteralNoticed {
		t.Fatalf("载入后档案对象应置已提醒记录: %+v", profile)
	}
}

// TestLegacyConnectorNoticeCoversDisabledRule 停用的命中规则同样点名：提醒面向
// 档案写法，与启用开关无关。
func TestLegacyConnectorNoticeCoversDisabledRule(t *testing.T) {
	store := newFakeProfileStore()
	store.values[RuleProfileKVKey] = noticeProfileRaw(t, false,
		noticeAggRuleJSON("legacy-disabled", RuleSourceManual, false))

	_, errs := LoadProfile(store)
	if got := noticeErrCount(errs); got != 1 {
		t.Fatalf("停用的命中规则应被点名一次，实际 %d 条: %v", got, errs)
	}
}

// TestLegacyConnectorNoticeSkipsPresetSource 预置来源的命中形态不点名（已提醒
// 记录的检查照常完成）。
func TestLegacyConnectorNoticeSkipsPresetSource(t *testing.T) {
	store := newFakeProfileStore()
	store.values[RuleProfileKVKey] = noticeProfileRaw(t, false,
		noticeAggRuleJSON("legacy-preset", RuleSourcePreset, true))

	profile, errs := LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("预置来源不应点名，实际: %v", errs)
	}
	if profile == nil || !profile.ConnectorLiteralNoticed {
		t.Fatalf("检查后档案对象应置已提醒记录: %+v", profile)
	}
}

// TestLegacyConnectorNoticeSkipsBareProductionShell 仅有产出外壳的规则不构成聚
// 合成员判定参与面，不点名：「元数据文件」产出无内容绑定、「作品集聚合」条目
// 缺分组绑定或缺集名来源均不计；产出齐备的规则点名。
func TestLegacyConnectorNoticeSkipsBareProductionShell(t *testing.T) {
	metaShell := RuleEntry{
		ID: "shell-meta", Source: RuleSourceManual, Enabled: true,
		Category:     RuleCategoryMetadata,
		Conditions:   noticeAndRows(),
		MetadataFile: &MetadataFileProduction{ContentBindings: nil},
	}
	boundMeta := metaShell
	boundMeta.ID = "bound-meta"
	boundMeta.MetadataFile = &MetadataFileProduction{
		ContentBindings: []ContentBinding{{Row: 1, Dimension: DimDescription}},
	}
	wsShellNoGrouping := RuleEntry{
		ID: "shell-ws-grouping", Source: RuleSourceManual, Enabled: true,
		Category:   RuleCategoryMetadata,
		Conditions: noticeAndRows(),
		WorkSetAggregation: []WorkSetAggregationProduction{
			{NameExtraction: &NameExtraction{Row: 1, Capture: "work"}},
		},
	}
	wsShellNoName := RuleEntry{
		ID: "shell-ws-name", Source: RuleSourceManual, Enabled: true,
		Category:   RuleCategoryMetadata,
		Conditions: noticeAndRows(),
		WorkSetAggregation: []WorkSetAggregationProduction{
			{Grouping: &GroupingBinding{Mode: GroupingModeDirectory, Row: 1}},
		},
	}
	wsComplete := RuleEntry{
		ID: "complete-ws", Source: RuleSourceManual, Enabled: true,
		Category:   RuleCategoryMetadata,
		Conditions: noticeAndRows(),
		WorkSetAggregation: []WorkSetAggregationProduction{{
			Grouping:       &GroupingBinding{Mode: GroupingModeDirectory, Row: 1},
			NameExtraction: &NameExtraction{Row: 1, Capture: "work"},
		}},
	}

	if legacyConnectorNoticeNeeded(&metaShell) {
		t.Fatalf("无内容绑定的元数据产出外壳不应点名")
	}
	if legacyConnectorNoticeNeeded(&wsShellNoGrouping) || legacyConnectorNoticeNeeded(&wsShellNoName) {
		t.Fatalf("缺分组绑定或缺集名来源的作品集聚合外壳不应点名")
	}
	if !legacyConnectorNoticeNeeded(&boundMeta) || !legacyConnectorNoticeNeeded(&wsComplete) {
		t.Fatalf("内容绑定非空或条目完整的产出应点名")
	}
}

// TestLegacyConnectorNoticeSilentWhenRecordPresent 档案带已提醒记录时载入不点名。
func TestLegacyConnectorNoticeSilentWhenRecordPresent(t *testing.T) {
	store := newFakeProfileStore()
	store.values[RuleProfileKVKey] = noticeProfileRaw(t, true,
		noticeAggRuleJSON("legacy-and-agg", RuleSourceManual, true))

	profile, errs := LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("带记录的档案不应点名，实际: %v", errs)
	}
	if profile == nil || !profile.ConnectorLiteralNoticed {
		t.Fatalf("带记录档案载入后应保持已提醒记录: %+v", profile)
	}
}

// TestLegacyConnectorNoticeRecordSurvivesSaveRoundTrip 点名后保存记录落盘，再
// 载入不再点名。
func TestLegacyConnectorNoticeRecordSurvivesSaveRoundTrip(t *testing.T) {
	store := newFakeProfileStore()
	store.values[RuleProfileKVKey] = noticeProfileRaw(t, false,
		noticeAggRuleJSON("legacy-and-agg", RuleSourceManual, true))

	profile, errs := LoadProfile(store)
	if len(errs) != 1 {
		t.Fatalf("首次载入应点名一次，实际 %d 条: %v", len(errs), errs)
	}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	noticeRecordOnRaw(t, store.values[RuleProfileKVKey])

	profile, errs = LoadProfile(store)
	if len(errs) != 0 {
		t.Fatalf("落盘记录后再次载入不应点名，实际: %v", errs)
	}
	if profile == nil || !profile.ConnectorLiteralNoticed {
		t.Fatalf("再次载入应读到已提醒记录: %+v", profile)
	}
}

// TestLegacyConnectorNoticeFreshProfileCarriesRecord 新建档案（首次预置入档同一
// 出口）一律带已提醒记录，行间全「或」的预置种子载入零告警。
func TestLegacyConnectorNoticeFreshProfileCarriesRecord(t *testing.T) {
	store := newFakeProfileStore()
	if _, err := EnsurePresetSeeded(store); err != nil {
		t.Fatalf("首次预置入档失败: %v", err)
	}
	noticeRecordOnRaw(t, store.values[RuleProfileKVKey])
	if _, errs := LoadProfile(store); len(errs) != 0 {
		t.Fatalf("新建档案载入不应有任何告警，实际: %v", errs)
	}
}

// TestLegacyConnectorNoticeRecordSurvivesSkipRawMerge 带跳过条目的档案经载入→
// 保存（跳过条目原文回写、顶层重序列化）后记录仍在：再载入跳过照旧、不再点名。
func TestLegacyConnectorNoticeRecordSurvivesSkipRawMerge(t *testing.T) {
	store := newFakeProfileStore()
	broken := ruleEntryJSON{ID: "notice-broken", Description: "坏条目",
		Source: RuleSourceManual, Enabled: true, Conditions: []CondxRow{}}
	store.values[RuleProfileKVKey] = noticeProfileRaw(t, false,
		noticeAggRuleJSON("legacy-and-agg", RuleSourceManual, true), broken)

	profile, skips, errs := LoadProfileWithSkips(store)
	if len(skips) != 1 || skips[0].ID != "notice-broken" {
		t.Fatalf("坏条目应被跳过: %+v", skips)
	}
	if noticeErrCount(errs) != 1 {
		t.Fatalf("命中规则应点名一次，实际: %v", errs)
	}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	noticeRecordOnRaw(t, store.values[RuleProfileKVKey])
	if !strings.Contains(store.values[RuleProfileKVKey], `"notice-broken"`) {
		t.Fatalf("跳过条目原文应保真存续: %s", store.values[RuleProfileKVKey])
	}

	_, skips, errs = LoadProfileWithSkips(store)
	if len(skips) != 1 || skips[0].ID != "notice-broken" {
		t.Fatalf("再载入应仍跳过坏条目: %+v", skips)
	}
	if noticeErrCount(errs) != 0 {
		t.Fatalf("再载入不应再点名，实际: %v", errs)
	}
}

// TestLegacyConnectorNoticeRecordSurvivesEntryDelete 按原文删除任一规则（顶层
// 重序列化）后已落盘的记录仍在：再载入不再点名。
func TestLegacyConnectorNoticeRecordSurvivesEntryDelete(t *testing.T) {
	store := newFakeProfileStore()
	other := scopeRuleJSON("notice-plain", []CondxRow{scopeDirRow("Other", nil)}, nil)
	store.values[RuleProfileKVKey] = noticeProfileRaw(t, false,
		noticeAggRuleJSON("legacy-and-agg", RuleSourceManual, true), other)

	profile, errs := LoadProfile(store)
	if noticeErrCount(errs) != 1 {
		t.Fatalf("命中规则应点名一次，实际: %v", errs)
	}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("保存档案失败: %v", err)
	}
	if err := deleteRuleEntryFromStore(store, "notice-plain"); err != nil {
		t.Fatalf("删除规则失败: %v", err)
	}
	raw := store.values[RuleProfileKVKey]
	noticeRecordOnRaw(t, raw)
	if strings.Contains(raw, `"notice-plain"`) {
		t.Fatalf("被删条目应已离档: %s", raw)
	}
	if _, errs := LoadProfile(store); noticeErrCount(errs) != 0 {
		t.Fatalf("删除后载入不应点名，实际: %v", errs)
	}
}
