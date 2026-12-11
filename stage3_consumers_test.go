// 作品集聚合声明式收编·阶段3 消费面锚：产出四集归属事实的选择域集键、创建链
// 落集第三源、集序供序形态裁定、疑似作品集页目录卡归集成员与「隐藏已识别」
// 数据位口径。夹具为合成识别快照（消费面输入的稳定形态）与真实识别链路两式：
// 既有序列群/落单/聚合行为在产出四缺席时零漂移，产出四在场时集可整选、集名
// 按名落集、非序列群集不供集内序。
package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
	"github.com/lvfeng-z/library-squirrel-sdk/identity"
)

// —— 消费面1：选择域集键扩展 —— //

// TestDeriveWorkDomainSetAttribution 选择域集键扩展：产出四集归属在场时按
// 「组键+集名」识别一个集——成员（含文件行无群组键的已识别结构群成员）整体
// 入集、整集可整选；集内序有群卡身份取群卡序（快照序不同也按序号）、无群卡
// 身份按快照序稳定排列；集键为归属键（不与既有序列群集重复归集）；所在目录
// 集（组键=目录路径）与根目录集（组键空）同样成集；无集归属的既有序列群集
// 与落单文件行为零漂移。
func TestDeriveWorkDomainSetAttribution(t *testing.T) {
	// 阶段6 机械修复：旧文件行集归属字段已删除，成员与集归属改由作品清单与
	// 作品集清单承载。
	snap := &RecognitionSnapshot{
		Works: []SnapStructWork{
			singleImageWork("f:集/路灯_02.jpg", "集/路灯_02.jpg"),
			singleImageWork("f:集/路灯_01.jpg", "集/路灯_01.jpg"),
			singleImageWork("f:集/路灯_03.jpg", "集/路灯_03.jpg"),
			singleImageWork("f:目录集/d1.jpg", "目录集/d1.jpg"),
			singleImageWork("f:目录集/d2.jpg", "目录集/d2.jpg"),
			singleImageWork("f:r1.jpg", "r1.jpg"),
			singleImageWork("f:r2.jpg", "r2.jpg"),
			singleImageWork("f:旧集/x_01.jpg", "旧集/x_01.jpg"),
			singleImageWork("f:旧集/x_02.jpg", "旧集/x_02.jpg"),
			singleImageWork("f:落单/z.jpg", "落单/z.jpg"),
		},
		Worksets: []SnapStructWorkset{
			{RuleID: "ws-seq", IdentityValue: "路灯", Name: "路灯", MemberWorkKeys: []string{
				"f:集/路灯_01.jpg", "f:集/路灯_02.jpg", "f:集/路灯_03.jpg"}},
			{RuleID: "ws-dir", IdentityValue: "目录集", Name: "目录名集", NameFromFallback: true, MemberWorkKeys: []string{
				"f:目录集/d1.jpg", "f:目录集/d2.jpg"}},
			{RuleID: "ws-dir", IdentityValue: "根集", Name: "根集", MemberWorkKeys: []string{
				"f:r1.jpg", "f:r2.jpg"}},
		},
		Files: []SnapFile{
			// 序列群集：快照序 B、A、C 打乱，群卡序号 A=1/B=2/C=3 决定集内序；
			// A 为规则群成员（文件行群组键），B/C 已识别且文件行无群组键（群归属
			// 只在群卡）。
			{RelPath: "集/路灯_02.jpg", FileName: "路灯_02.jpg", DirRelKey: "集", State: snapStateIdentified},
			{RelPath: "集/路灯_01.jpg", FileName: "路灯_01.jpg", DirRelKey: "集", State: snapStateIdentified,
				GroupKey: "路灯", GroupSeq: 1},
			{RelPath: "集/路灯_03.jpg", FileName: "路灯_03.jpg", DirRelKey: "集", State: snapStateIdentified},
			// 所在目录集：无群卡身份，成员按快照序稳定排列；集名来自目录名捕获。
			{RelPath: "目录集/d1.jpg", FileName: "d1.jpg", DirRelKey: "目录集", State: snapStateIdentified},
			{RelPath: "目录集/d2.jpg", FileName: "d2.jpg", DirRelKey: "目录集", State: snapStateIdentified},
			// 根目录集：集仍成（集名非空即归属在场）。
			{RelPath: "r1.jpg", FileName: "r1.jpg", DirRelKey: "", State: snapStateIdentified},
			{RelPath: "r2.jpg", FileName: "r2.jpg", DirRelKey: "", State: snapStateIdentified},
			// 既有序列群集（无作品集规则）：行为零漂移。
			{RelPath: "旧集/x_01.jpg", FileName: "x_01.jpg", DirRelKey: "旧集", State: snapStateIdentified,
				GroupKey: "旧群", GroupSeq: 1},
			{RelPath: "旧集/x_02.jpg", FileName: "x_02.jpg", DirRelKey: "旧集", State: snapStateIdentified,
				GroupKey: "旧群", GroupSeq: 2},
			// 落单文件：不属任何集。
			{RelPath: "落单/z.jpg", FileName: "z.jpg", DirRelKey: "落单", State: snapStateIdentified},
		},
		Groups: []SnapGroup{
			{DirRelKey: "集", Key: "路灯", Size: 3, RuleID: "sel-sibling-set", Members: []SnapGroupMember{
				{RelPath: "集/路灯_01.jpg", Seq: 1, SeqText: "01"},
				{RelPath: "集/路灯_02.jpg", Seq: 2, SeqText: "02"},
				{RelPath: "集/路灯_03.jpg", Seq: 3, SeqText: "03"},
			}},
		},
	}
	domain := DeriveWorkDomain(snap, nil)

	// 序列群集：键=规则+标识值（作品集清单集键），成员按群卡序 A/B/C。
	seqSetKey := attrSetKey("ws-seq", "路灯")
	seqSet := setViewOf(domain, seqSetKey)
	if seqSet == nil {
		t.Fatalf("产出四序列群集缺席（sets: %+v）", domain.Sets)
	}
	if seqSet.Key != "路灯" || seqSet.DirRelKey != "集" {
		t.Fatalf("产出四集呈现键/目录键不符: %+v", seqSet)
	}
	wantMemberIDs := []string{"f:集/路灯_01.jpg", "f:集/路灯_02.jpg", "f:集/路灯_03.jpg"}
	if strings.Join(seqSet.Members, ",") != strings.Join(wantMemberIDs, ",") {
		t.Fatalf("产出四集成员应按群卡序号排列: got=%v want=%v", seqSet.Members, wantMemberIDs)
	}
	for _, id := range wantMemberIDs {
		work := domain.Work(id)
		if work == nil || work.SetKey != seqSetKey {
			t.Fatalf("成员 %s 应属产出四集 %q（实际 %+v）", id, seqSetKey, work)
		}
	}
	// 归属集优先于既有群组键：不得再以「目录+群组键」重复归集
	if legacy := setViewOf(domain, workSetKey("集", "路灯")); legacy != nil {
		t.Fatalf("产出四集成员不应重复进入既有序列群集: %+v", legacy)
	}

	// 所在目录集：成员无群卡身份，按快照序稳定排列（集键按标识值「目录集」，
	// 呈现键=集名「目录名集」——集键不含集名）；集名来自兜底的标记随集视图
	// 携带（解析视图据此注明「集名取自作品集标识」——selection.go 集视图投影）。
	dirSet := setViewOf(domain, attrSetKey("ws-dir", "目录集"))
	if dirSet == nil || strings.Join(dirSet.Members, ",") != "f:目录集/d1.jpg,f:目录集/d2.jpg" {
		t.Fatalf("所在目录集成员应=快照序两成员: %+v", dirSet)
	}
	if dirSet.Key != "目录名集" {
		t.Fatalf("所在目录集呈现键应为集名: %+v", dirSet)
	}
	if !dirSet.NameFromFallback {
		t.Fatalf("集名来自兜底的标记应随集视图携带: %+v", dirSet)
	}

	// 根目录集：集仍成（集名非空=归属在场）。
	rootSet := setViewOf(domain, attrSetKey("ws-dir", "根集"))
	if rootSet == nil || len(rootSet.Members) != 2 || rootSet.Key != "根集" {
		t.Fatalf("根目录集应按集名成集: %+v", rootSet)
	}

	// 既有序列群集与落单文件零漂移。
	legacy := setViewOf(domain, workSetKey("旧集", "旧群"))
	if legacy == nil || strings.Join(legacy.Members, ",") != "f:旧集/x_01.jpg,f:旧集/x_02.jpg" {
		t.Fatalf("无产出四的既有序列群集行为应零漂移: %+v", legacy)
	}
	if lone := domain.Work("f:落单/z.jpg"); lone == nil || lone.SetKey != "" {
		t.Fatalf("无集归属的落单文件不应属集: %+v", lone)
	}
}

// setViewOf 按集键取集合视图（未命中 nil）。
func setViewOf(domain *WorkDomain, setKey string) *WorkSetView {
	for _, s := range domain.Sets {
		if s.SetKey == setKey {
			return s
		}
	}
	return nil
}

// singleImageWork 阶段6 机械修复助手：构造单文件图片作品清单条目（旧文件行
// 聚合字段的清单承载形态）。
func singleImageWork(key, rel string) SnapStructWork {
	return SnapStructWork{Key: key, WorkType: sdkdto.ResourceTypeImage, MainFile: rel,
		Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleImage, Files: []string{rel}}}}
}

// attrSetKey 作品集清单条目的集键（与生产 structWorksetKey 同形；测试内联以断言
// 集键形态不含集名）。
func attrSetKey(ruleID, identity string) string {
	return "\x00set\x00" + ruleID + "\x00" + identity
}

// —— 消费面2：创建链落集来源收口（决策7 甲） —— //

// TestWorkSetAggCreateChainSetNameSource 创建链落集来源收口：集名的唯一元数据
// 出口=产出四条目集名快照（setName，取条目 NameExtraction 的捕获值）——按名声明
// 作品集（宿主按业务键 upsert 的同名同集通路），成员未在重算结论中复现集维度声
// 明也能落集；归属赋值（确认归集）声明照常落集（它写的是赋值、不是元数据提取）；
// 「提取元数据」collection 维度的提取声明与目录含义链 workSet 项均已退役——规则
// 或载荷里带着也不再产集名；同名同集只声明一次；真实域归属成员同权（按名落作品
// 所属站点域，与既有集声明来源同形）。
func TestWorkSetAggCreateChainSetNameSource(t *testing.T) {
	newFetcher := func(rules ...RuleEntry) *LocalImportWorkFetcher {
		data, err := json.Marshal(RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: rules})
		if err != nil {
			t.Fatalf("构造测试档案失败: %v", err)
		}
		return &LocalImportWorkFetcher{ctx: descWireCtx{
			stubPluginCtx: stubPluginCtx{kv: map[string]string{RuleProfileKVKey: string(data)}},
		}}
	}
	create := func(t *testing.T, h *LocalImportWorkFetcher, pd string) *sdkdto.WorkResponse {
		t.Helper()
		resp, err := h.CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &pd})
		if err != nil {
			t.Fatalf("CreateWorkInfo 不应报错: %v", err)
		}
		return resp
	}

	// ① 提取元数据 collection 维度已退役：旧档遗留的 collection 提取动作（规则
	//    里仍在）+ 载荷含义链 workSet 项 → 均不产集名。
	h := newFetcher(descWireFileRule(t, "legacy-collection", "{标题}",
		ExtractionAction{Dimension: DimCollection, From: FromConstant, Constant: "集甲"}))
	pd := `{"schemaVersion":5,"fullPath":"C:/lib/标题.jpg","relPath":"标题.jpg","hash":"setname1","size":10,` +
		`"metadata":[{"type":"workSet","name":"含义链集"}]}`
	if got := create(t, h, pd).WorkSets; len(got) != 0 {
		t.Fatalf("提取元数据 collection 维度与含义链 workSet 项已退役，不应产集: %+v", got)
	}

	// ② 条目集名快照：唯一元数据出口（无终选集维度声明亦可落集）。
	h = newFetcher()
	pd = `{"schemaVersion":5,"fullPath":"C:/lib/photo.png","relPath":"photo.png","hash":"setname2","size":10,` +
		`"setName":"集乙"}`
	resp := create(t, h, pd)
	if len(resp.WorkSets) != 1 || resp.WorkSets[0].SiteWorkSetId != workSetBizKey("集乙") ||
		resp.WorkSets[0].WorkSetName != "集乙" {
		t.Fatalf("集名快照应按名声明作品集，实得 %+v", resp.WorkSets)
	}

	// ③ 归属赋值（确认归集）：写的是赋值不是元数据提取，照常按名落集。
	pd = `{"schemaVersion":5,"fullPath":"C:/lib/photo.png","relPath":"photo.png","hash":"setname3","size":10,` +
		`"assignment":{"collection":"集丙"}}`
	resp = create(t, h, pd)
	if len(resp.WorkSets) != 1 || resp.WorkSets[0].WorkSetName != "集丙" {
		t.Fatalf("归属赋值（确认归集）应照常按名落集，实得 %+v", resp.WorkSets)
	}

	// ④ 赋值与集名快照同名：按业务键去重只声明一次。
	pd = `{"schemaVersion":5,"fullPath":"C:/lib/photo.png","relPath":"photo.png","hash":"setname4","size":10,` +
		`"setName":"集丙","assignment":{"collection":"集丙"}}`
	resp = create(t, h, pd)
	if len(resp.WorkSets) != 1 || resp.WorkSets[0].WorkSetName != "集丙" {
		t.Fatalf("集名快照与归属赋值同名应只声明一次，实得 %+v", resp.WorkSets)
	}

	// ⑤ 真实域归属：集名快照同权（按名声明落作品所属站点域）。
	pd = `{"schemaVersion":5,"fullPath":"C:/lib/12345678-abcdef_p0.jpg","relPath":"12345678-abcdef_p0.jpg",` +
		`"hash":"setname5","size":10,"siteKey":"pixiv","siteWorkId":"12345678-abcdef_p0","setName":"集丁"}`
	resp = create(t, h, pd)
	if len(resp.WorkSets) != 1 || resp.WorkSets[0].WorkSetName != "集丁" {
		t.Fatalf("真实域成员集名快照应按名声明，实得 %+v", resp.WorkSets)
	}
}

// TestEmitSelectedWorksCarriesSetName 创建子行载荷固化集名快照：工作台创建时
// 识别快照的文件行集名（产出四集归属）随子行 PluginData 固化（任务自包含，
// 执行期重算无集维度声明时据此按名挂集）；聚合子行取主导文件集名。无归属
// 文件不携带（omitempty，既有载荷零漂移）。
func TestEmitSelectedWorksCarriesSetName(t *testing.T) {
	root, h, _, sess := emitFixture(t, []string{"集/路灯_01.jpg", "集/路灯_02.jpg", "落单/z.jpg"})
	// 阶段6 机械修复：旧文件行集归属字段已删除，集名改由作品集清单承载。
	sess.Snapshot = &RecognitionSnapshot{
		Works: []SnapStructWork{
			singleImageWork("f:集/路灯_01.jpg", "集/路灯_01.jpg"),
			singleImageWork("f:集/路灯_02.jpg", "集/路灯_02.jpg"),
			singleImageWork("f:落单/z.jpg", "落单/z.jpg"),
		},
		Worksets: []SnapStructWorkset{{RuleID: "ws-seq", IdentityValue: "路灯", Name: "路灯",
			MemberWorkKeys: []string{"f:集/路灯_01.jpg", "f:集/路灯_02.jpg"}}},
		Files: []SnapFile{
			{RelPath: "集/路灯_01.jpg", FileName: "路灯_01.jpg", DirRelKey: "集", State: snapStateIdentified},
			{RelPath: "集/路灯_02.jpg", FileName: "路灯_02.jpg", DirRelKey: "集", State: snapStateIdentified},
			{RelPath: "落单/z.jpg", FileName: "z.jpg", DirRelKey: "落单", State: snapStateIdentified},
		},
	}
	works := []*SelectableWork{
		{WorkID: "f:集/路灯_01.jpg", DirRelKey: "集", Files: []string{"集/路灯_01.jpg"},
			SetKey: attrSetKey("ws-seq", "路灯"), Selectable: true},
		{WorkID: "f:集/路灯_02.jpg", DirRelKey: "集", Files: []string{"集/路灯_02.jpg"},
			SetKey: attrSetKey("ws-seq", "路灯"), Selectable: true},
		{WorkID: "f:落单/z.jpg", DirRelKey: "落单", Files: []string{"落单/z.jpg"}, Selectable: true},
	}
	items := collectEmitted(t, h, root, sess, works, "集名快照")
	tasks := emittedTasks(items)
	if len(tasks) != 1 {
		t.Fatalf("应单批父行，实得 %d", len(tasks))
	}
	if len(tasks[0].Children) != 3 {
		t.Fatalf("子行数应为 3，实得 %d", len(tasks[0].Children))
	}
	byName := make(map[string]FilePluginData, len(tasks[0].Children))
	for _, child := range tasks[0].Children {
		var fp FilePluginData
		if err := json.Unmarshal([]byte(child.PluginData), &fp); err != nil {
			t.Fatalf("解析子行 PluginData 失败: %v", err)
		}
		if fp.SchemaVersion != currentPluginDataVersion {
			t.Fatalf("子行 PluginData 版本应=当前支持版本 %d，实得 %d", currentPluginDataVersion, fp.SchemaVersion)
		}
		byName[child.TaskName] = fp
	}
	if fp := byName["路灯_01.jpg"]; fp.SetName != "路灯" {
		t.Fatalf("集成员子行应固化集名快照，实得 %+v", fp)
	}
	if fp := byName["路灯_02.jpg"]; fp.SetName != "路灯" {
		t.Fatalf("集成员子行应固化集名快照，实得 %+v", fp)
	}
	if fp := byName["z.jpg"]; fp.SetName != "" {
		t.Fatalf("无集归属文件不应携带集名快照，实得 %+v", fp)
	}
}

// TestBuildAggregatedChildResponseCarriesSetName 聚合作品子行（一件一子行多轨）
// 载荷同样固化主导文件的集名快照——产出四并聚合产出时集归属随子行落集。
func TestBuildAggregatedChildResponseCarriesSetName(t *testing.T) {
	dir := t.TempDir()
	lead := dir + "/video.mp4"
	sub := dir + "/video.srt"
	writeTestFile(t, lead, "v")
	writeTestFile(t, sub, "s")
	child := buildAggregatedChildResponse(
		[]aggTrackMember{
			{entry: FileEntry{FullPath: lead, RelPath: "作品集/video.mp4", Hash: "h1"}, role: "videoMain"},
			{entry: FileEntry{FullPath: sub, RelPath: "作品集/video.srt", Hash: "h2"}, role: "subtitle"},
		},
		workAttribution{SiteKey: identity.Local.Key}, "id-video-lead", nil, nil, "video", nil, nil, workSnapshotCarrier{setName: "聚合集"}, false)
	if child == nil {
		t.Fatal("聚合作品子行构造不应失败")
	}
	var fp FilePluginData
	if err := json.Unmarshal([]byte(child.PluginData), &fp); err != nil {
		t.Fatalf("解析聚合作品子行 PluginData 失败: %v", err)
	}
	if fp.SetName != "聚合集" || len(fp.Tracks) != 2 || fp.SchemaVersion != currentPluginDataVersion {
		t.Fatalf("聚合作品子行应固化集名快照与轨道清单，实得 %+v", fp)
	}
}

// —— 消费面3：集序供序（旧「按条目分组绑定形态裁定供序」两测已随条目模型退役
// 删除——阶段6：作品集清单统一供序，有效残留〔集名快照补位/归属赋值供序/无群
// 卡身份不落记录〕由 workset_order_test.go 的守卫测试承载）—— //

// —— 消费面4：疑似作品集页目录卡与归集成员从分组层来 —— //

// TestWorkSetCandidateActionsDirGroupMembers 目录卡与归集成员从分组层来：识别
// 产出的目录来源候选卡成员=目录分组分节成员（同源逐字段），确认归集按卡成员
// 逐文件写集维度赋值（写法不变=决策2）、动作对账返回成员数=分组层成员数。
func TestWorkSetCandidateActionsDirGroupMembers(t *testing.T) {
	root := t.TempDir()
	m, _ := newRecognitionFixture(t, root, nil)
	// 作品号目录：两个直接子文件无群归属、无规则命中 → 目录分组出卡。
	writeTestFile(t, root+"/100423498/a.txt", "a")
	writeTestFile(t, root+"/100423498/b.txt", "b")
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
	// 分组层分节唯一一条（作品号目录），候选墙目录卡成员与之逐字段同源。
	if len(snap.DirGroups) != 1 {
		t.Fatalf("目录分组分节应恰 1 条，实得 %+v", snap.DirGroups)
	}
	var card *SnapCandidate
	for i := range snap.Candidates {
		if snap.Candidates[i].Source == candSourceDir {
			card = &snap.Candidates[i]
			break
		}
	}
	if card == nil {
		t.Fatalf("候选墙缺少目录来源卡: %+v", snap.Candidates)
	}
	group := snap.DirGroups[0]
	if card.Dir != group.Dir || card.Key != group.Key || card.Size != group.Size ||
		len(card.Members) != len(group.Members) {
		t.Fatalf("目录候选卡应从分组层分节投影: card=%+v group=%+v", *card, group)
	}
	for i := range card.Members {
		if card.Members[i].RelPath != group.Members[i].RelPath {
			t.Fatalf("目录候选卡成员应与分节逐字段同源: card=%+v group=%+v", card.Members, group.Members)
		}
	}
	// 确认归集：按卡成员逐文件写集维度赋值（写法不变），返回受影响成员数。
	confirmedSess, affected, err := m.ConfirmWorkSetCandidate(root, card.target(), "目录作品集", 0)
	if err != nil {
		t.Fatalf("目录候选确认归集失败: %v", err)
	}
	if affected != len(group.Members) {
		t.Fatalf("确认归集受影响成员数 = %d，期望分组层成员数 %d", affected, len(group.Members))
	}
	for _, mem := range group.Members {
		if a := confirmedSess.Assignments[mem.RelPath]; a.Collection != "目录作品集" {
			t.Fatalf("成员 %s 应写入集维度赋值，实际 %+v", mem.RelPath, a)
		}
	}
}

// —— 风险4（增量轮集归属复原）：旧「文件行集归属三字段随记录复用保留」锚已随
// 文件行字段退役删除——阶段6 的新模型对应物见 recognition_test.go 的
// TestStructureIncrementalMergeCarriedWorks（mtime 轮跳过目录的作品整条并入 +
// 作品集对位补成员）。

// —— 消费面5：「隐藏已识别」数据位：旧「panorama files 分节保留文件行集归属
// 字段」锚已随文件行字段退役删除（阶段6：集归属以作品清单/作品集清单为唯一来
// 源，解析视图改读清单）—— //
