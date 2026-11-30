// 父集关系记录与作答端的单元测试：场景7（父集值对得上本批另一个集的标识值——
// 作答父集业务键=该集名的业务键、父集名=该集名）、场景8（父集值对不上任何集——
// 仍作答父集值本身，父集由主程序按该值新建占位行）、无父集值的集不落记录、记录
// 缺席作答空、存储不可用零动作不 panic、siteId 不参与寻址（不同 siteId 作答一致）、
// 更高版本记录不覆写。
package main

import (
	"encoding/json"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// relationSnapshot 构造作品集清单快照（清单序即条目序）。
func relationSnapshot(sets ...SnapStructWorkset) *RecognitionSnapshot {
	return &RecognitionSnapshot{Worksets: sets}
}

// mustQueryRelations 作答便捷封装：失败即终止用例。
func mustQueryRelations(t *testing.T, h *LocalImportWorkFetcher, siteId int64, setKey string) []*sdkdto.WorkSetRelationEntry {
	t.Helper()
	entries, err := h.QueryWorkSetRelations(siteId, setKey)
	if err != nil {
		t.Fatalf("查询父集关系作答失败（键 %q）: %v", setKey, err)
	}
	return entries
}

// TestWorkSetRelationMatchedParentAnswersParentSetName 场景7：父集值等于本批另一个
// 集的标识取值——子集记录一条父集条目，父集业务键=父集集名的业务键（不是标识值
// 的业务键），父集名=父集集名；作答端按子集业务键取回同一条目（原站序恒 0）。
func TestWorkSetRelationMatchedParentAnswersParentSetName(t *testing.T) {
	ctx := stubPluginCtx{kv: make(map[string]string)}
	h := &LocalImportWorkFetcher{ctx: ctx}
	snap := relationSnapshot(
		// 父集：标识取值「作者甲」，集名「作者甲作品集」——两者不同，用于区分
		// 「父集名取集名」与「父集名取标识值」两口径
		SnapStructWorkset{RuleID: "ws-parent", IdentityValue: "作者甲", Name: "作者甲作品集"},
		// 子集：父集标识取值命中上一条的标识取值
		SnapStructWorkset{RuleID: "ws-child", IdentityValue: "系列一", Name: "系列一", ParentValue: "作者甲"},
	)
	h.recordWorkSetRelations(snap)

	entries := mustQueryRelations(t, h, 1, workSetBizKey("系列一"))
	if len(entries) != 1 {
		t.Fatalf("场景7 作答应恰 1 条父集条目，实得 %d 条: %v", len(entries), entries)
	}
	entry := entries[0]
	if entry.ParentSiteWorkSetId != workSetBizKey("作者甲作品集") {
		t.Fatalf("父集业务键应取父集集名的业务键 %q，实得 %q", workSetBizKey("作者甲作品集"), entry.ParentSiteWorkSetId)
	}
	if entry.ParentWorkSetName != "作者甲作品集" {
		t.Fatalf("父集名应取父集集名「作者甲作品集」，实得 %q", entry.ParentWorkSetName)
	}
	if entry.SortOrder != 0 {
		t.Fatalf("原站序本地无来源应恒 0，实得 %d", entry.SortOrder)
	}

	// 记录载荷：键=独立前缀 + 子集名（不与集序记录的 workSet:{名} 键域相交）
	raw, ok := ctx.kv[worksetRelationRecordKey("系列一")]
	if !ok {
		t.Fatalf("父集关系记录应落键 %q，实际键集合: %v", worksetRelationRecordKey("系列一"), ctx.kv)
	}
	if _, collided := ctx.kv[workSetBizKey("系列一")]; collided {
		t.Fatalf("父集关系记录不得占用集序记录的键域 %q", workSetBizKey("系列一"))
	}
	var rec worksetRelationRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		t.Fatalf("父集关系记录应可解析: %v", err)
	}
	if rec.SchemaVersion != worksetRelationSchemaVersion || len(rec.Parents) != 1 {
		t.Fatalf("记录应为版本 %d 单父集条目，实际 %+v", worksetRelationSchemaVersion, rec)
	}
	if rec.Parents[0].ParentSiteWorkSetId != workSetBizKey("作者甲作品集") || rec.Parents[0].SortOrder != 0 {
		t.Fatalf("记录载荷应与作答同值，实际 %+v", rec.Parents[0])
	}
	// 父集自身在本批无父集值：不落记录、不作答
	if got := mustQueryRelations(t, h, 1, workSetBizKey("作者甲作品集")); len(got) != 0 {
		t.Fatalf("无父集值的集不应有作答，实得 %v", got)
	}
}

// TestWorkSetRelationMissingParentAnswersParentValue 场景8：父集值对不上本批任何集
// 的标识取值——条目仍作答、父集名=父集值本身、父集业务键=父集值的业务键。该父集
// 会由主程序按该值新建一条只有标识与名字的行（占位父集），父子关系照常成立。
func TestWorkSetRelationMissingParentAnswersParentValue(t *testing.T) {
	ctx := stubPluginCtx{kv: make(map[string]string)}
	h := &LocalImportWorkFetcher{ctx: ctx}
	snap := relationSnapshot(
		SnapStructWorkset{RuleID: "ws-child", IdentityValue: "系列二", Name: "系列二", ParentValue: "手建父集", ParentMissing: true},
		SnapStructWorkset{RuleID: "ws-other", IdentityValue: "别集", Name: "别集"},
	)
	h.recordWorkSetRelations(snap)

	entries := mustQueryRelations(t, h, 1, workSetBizKey("系列二"))
	if len(entries) != 1 {
		t.Fatalf("场景8 父集值对不上任何集时仍应作答 1 条父集条目，实得 %d 条: %v", len(entries), entries)
	}
	entry := entries[0]
	if entry.ParentWorkSetName != "手建父集" {
		t.Fatalf("父集名应取父集值本身「手建父集」，实得 %q", entry.ParentWorkSetName)
	}
	if entry.ParentSiteWorkSetId != workSetBizKey("手建父集") {
		t.Fatalf("父集业务键应取父集值的业务键 %q，实得 %q", workSetBizKey("手建父集"), entry.ParentSiteWorkSetId)
	}
	if entry.SortOrder != 0 {
		t.Fatalf("原站序本地无来源应恒 0，实得 %d", entry.SortOrder)
	}
}

// TestWorkSetRelationNoParentValueNotRecorded 无父集值的集不落记录：快照里只有带
// 父集值的子集成记录，扁平集零记录、作答空；记录键集合只剩子集那一条。
func TestWorkSetRelationNoParentValueNotRecorded(t *testing.T) {
	ctx := stubPluginCtx{kv: make(map[string]string)}
	h := &LocalImportWorkFetcher{ctx: ctx}
	snap := relationSnapshot(
		SnapStructWorkset{RuleID: "ws-flat", IdentityValue: "扁平", Name: "扁平集"},
		SnapStructWorkset{RuleID: "ws-parent", IdentityValue: "父值", Name: "父集"},
		SnapStructWorkset{RuleID: "ws-child", IdentityValue: "子值", Name: "子集", ParentValue: "父值"},
	)
	h.recordWorkSetRelations(snap)

	if _, ok := ctx.kv[worksetRelationRecordKey("扁平集")]; ok {
		t.Fatalf("无父集值的集不应落记录，实际键集合: %v", ctx.kv)
	}
	if got := mustQueryRelations(t, h, 0, workSetBizKey("扁平集")); len(got) != 0 {
		t.Fatalf("无父集值的集应作答空，实得 %v", got)
	}
	if len(ctx.kv) != 1 {
		t.Fatalf("本批应恰落一条记录（子集），实际键集合: %v", ctx.kv)
	}
	if _, ok := ctx.kv[worksetRelationRecordKey("子集")]; !ok {
		t.Fatalf("子集记录应落键 %q，实际键集合: %v", worksetRelationRecordKey("子集"), ctx.kv)
	}
}

// TestWorkSetRelationAbsentRecordEmptyAnswer 记录缺席空作答：未知子集业务键、空
// 业务键与无父集条目的记录均返回空切片零错误——宿主侧保持该集无父。
func TestWorkSetRelationAbsentRecordEmptyAnswer(t *testing.T) {
	h := &LocalImportWorkFetcher{ctx: stubPluginCtx{kv: make(map[string]string)}}
	for _, setKey := range []string{workSetBizKey("无记录"), ""} {
		entries, err := h.QueryWorkSetRelations(1, setKey)
		if err != nil {
			t.Fatalf("记录缺席应零错误（键 %q）: %v", setKey, err)
		}
		if entries == nil || len(entries) != 0 {
			t.Fatalf("记录缺席应返回空切片（键 %q），实得 %v", setKey, entries)
		}
	}
}

// TestWorkSetRelationStorageUnavailableZeroAction 存储不可用零动作不 panic：上下文
// 缺席（无法持久化）与 KV 未初始化两种形态下写入入口静默返回、作答空切片零错误。
func TestWorkSetRelationStorageUnavailableZeroAction(t *testing.T) {
	snap := relationSnapshot(
		SnapStructWorkset{RuleID: "ws-child", IdentityValue: "系列", Name: "系列", ParentValue: "父"},
	)
	// 上下文缺席：无法持久化
	h := &LocalImportWorkFetcher{}
	h.recordWorkSetRelations(snap)
	if got := mustQueryRelations(t, h, 0, workSetBizKey("系列")); len(got) != 0 {
		t.Fatalf("上下文缺席应作答空，实得 %v", got)
	}
	// KV 未初始化（桩的 SetValue 为空操作）：写入不 panic，作答仍为空
	h2 := &LocalImportWorkFetcher{ctx: stubPluginCtx{}}
	h2.recordWorkSetRelations(snap)
	if got := mustQueryRelations(t, h2, 0, workSetBizKey("系列")); len(got) != 0 {
		t.Fatalf("KV 未初始化应作答空，实得 %v", got)
	}
}

// TestWorkSetRelationQueryIgnoresSiteId siteId 不参与寻址：同一份记录在任一 siteId
// 下作答一致（记录按子集名全局一份，与集序记录同口径）。
func TestWorkSetRelationQueryIgnoresSiteId(t *testing.T) {
	ctx := stubPluginCtx{kv: make(map[string]string)}
	h := &LocalImportWorkFetcher{ctx: ctx}
	h.recordWorkSetRelations(relationSnapshot(
		SnapStructWorkset{RuleID: "ws-parent", IdentityValue: "父值", Name: "父集"},
		SnapStructWorkset{RuleID: "ws-child", IdentityValue: "子值", Name: "子集", ParentValue: "父值"},
	))

	first := mustQueryRelations(t, h, 0, workSetBizKey("子集"))
	for _, siteId := range []int64{7, 123456} {
		entries := mustQueryRelations(t, h, siteId, workSetBizKey("子集"))
		if len(entries) != len(first) || len(entries) != 1 {
			t.Fatalf("siteId 不应影响作答条数（siteId=%d），实得 %v", siteId, entries)
		}
		if entries[0].ParentSiteWorkSetId != first[0].ParentSiteWorkSetId || entries[0].ParentWorkSetName != first[0].ParentWorkSetName {
			t.Fatalf("siteId 不应影响作答内容（siteId=%d），实得 %+v / 期望 %+v", siteId, entries[0], first[0])
		}
	}
}

// TestWorkSetRelationHigherVersionRecordNotOverwritten 更高版本记录不覆写：载荷
// schemaVersion 高于当前支持的记录按缺席作答，写入入口跳过该键（保留更高版本
// 插件写入的原值）。
func TestWorkSetRelationHigherVersionRecordNotOverwritten(t *testing.T) {
	future := `{"schemaVersion":99,"parents":[{"parentSiteWorkSetId":"future:父","parentWorkSetName":"未来父"}]}`
	ctx := stubPluginCtx{kv: map[string]string{worksetRelationRecordKey("子集"): future}}
	h := &LocalImportWorkFetcher{ctx: ctx}
	h.recordWorkSetRelations(relationSnapshot(
		SnapStructWorkset{RuleID: "ws-parent", IdentityValue: "父值", Name: "父集"},
		SnapStructWorkset{RuleID: "ws-child", IdentityValue: "子值", Name: "子集", ParentValue: "父值"},
	))

	if ctx.kv[worksetRelationRecordKey("子集")] != future {
		t.Fatalf("更高版本的记录不得被覆写，实际载荷: %s", ctx.kv[worksetRelationRecordKey("子集")])
	}
	if got := mustQueryRelations(t, h, 0, workSetBizKey("子集")); len(got) != 0 {
		t.Fatalf("更高版本记录不识别应作答空，实得 %v", got)
	}
}
