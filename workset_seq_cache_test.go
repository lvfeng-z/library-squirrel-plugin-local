// 作品集序列成员计数缓存的等价与进度锚（全量识别作品集序列匹配加速方案·阶段2）：
//   - TestWorksetSeqCountsCacheEquivalence 缓存与逐项扫描两路求值等价锚：命中、
//     捕获、序号与组大小深度相等（含重复文件与成员类型过滤形态）；
//   - TestWorksetSeqCountsBuildOncePerRule 构表探针锚：每（条件，目录）在单条
//     规则生存期内至多构表一次，跨规则各构各表（缓存不跨规则残留）；
//   - TestRecognitionWorksetMatchProgress 识别进度相运行期锚：匹配相事件位于
//     求值相之后、冲突相之前，分母稳定、done 单调不减、阶段结束前不显示完成，
//     匹配相结束后进入冲突相（界面文案锚由 frontend/check-frames.mjs 机检）。
package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// seqCacheTestPattern 编译成员条件行并取行内序列主体模式（与作品集成员条件的
// 编译形态同构——序列行嵌在行包装内）。
func seqCacheTestPattern(t *testing.T, row CondxRow) *SeqSubjectPattern {
	t.Helper()
	pattern, err := CompileRuleConditions([]CondxRow{row})
	if err != nil {
		t.Fatalf("成员条件编译失败: %v", err)
	}
	seqs := collectSeqPatterns(pattern, nil)
	if len(seqs) != 1 {
		t.Fatalf("成员条件应恰含一个序列主体模式，实际 %d", len(seqs))
	}
	return seqs[0]
}

// seqCacheEvalBoth 同一输入跑无缓存（原逐项扫描）与挂缓存两条求值路径，断言
// 命中、捕获、群产物（键/前缀/序号/组大小）深度相等，返回两路命中结果。
func seqCacheEvalBoth(t *testing.T, sp *SeqSubjectPattern, name string, dirNames, siblings []string) (hitNoCache, hitCache bool) {
	t.Helper()
	relPath := name
	for _, d := range dirNames {
		relPath = d + "/" + relPath
	}
	inA := &MatchInput{FileName: name, DirNames: dirNames, RelPath: relPath, Siblings: siblings}
	ctxA := &ParseContext{DirNames: dirNames, Depth: len(dirNames)}
	hitNoCache = sp.Evaluate(inA, nil, ctxA)

	cache := newWorksetSeqCountsCache()
	sp.worksetCounts = cache
	defer func() { sp.worksetCounts = nil }()
	inB := &MatchInput{FileName: name, DirNames: dirNames, RelPath: relPath, Siblings: siblings}
	ctxB := &ParseContext{DirNames: dirNames, Depth: len(dirNames)}
	hitCache = sp.Evaluate(inB, nil, ctxB)

	if hitNoCache != hitCache {
		t.Fatalf("两路命中不一致: 无缓存=%t 缓存=%t（self=%s）", hitNoCache, hitCache, name)
	}
	if !reflect.DeepEqual(ctxA.Captures, ctxB.Captures) {
		t.Fatalf("两路捕获不一致: 无缓存=%+v 缓存=%+v", ctxA.Captures, ctxB.Captures)
	}
	if !reflect.DeepEqual(ctxA.Group, ctxB.Group) {
		t.Fatalf("两路群产物不一致: 无缓存=%+v 缓存=%+v", ctxA.Group, ctxB.Group)
	}
	return hitNoCache, hitCache
}

// TestWorksetSeqCountsCacheEquivalence 缓存与逐项扫描两路求值等价：命中、捕获、
// 序号及组大小一致——覆盖命中（含清单重复文件照口径计数）、落单不中、成员类型
// 过滤三种形态。
func TestWorksetSeqCountsCacheEquivalence(t *testing.T) {
	seqs := map[string][]string{
		"画集": {"画集_01.jpg", "画集_02.jpg", "画集_03.jpg", "画集_01.jpg"}, // 重复名照清单口径逐次计入
		"杂图": {"杂图_01.jpg"},
	}
	siblings := append(append([]string{}, seqs["画集"]...), seqs["杂图"]...)
	dirNames := []string{"图库甲"}

	sp := seqCacheTestPattern(t, structureSeqRow(`{标题}_{序号}`))
	hit, _ := seqCacheEvalBoth(t, sp, "画集_02.jpg", dirNames, siblings)
	if !hit {
		t.Fatal("同键成员达下限应命中")
	}
	if sp.worksetCounts != nil {
		t.Fatal("等价对照结束后借持缓存应已摘除")
	}

	// 群产物：键=标题捕获、序号=数值前缀、组大小=清单内同键合格成员数（重复计入口径）
	in := &MatchInput{FileName: "画集_02.jpg", DirNames: dirNames, RelPath: "图库甲/画集_02.jpg", Siblings: siblings}
	ctx := &ParseContext{DirNames: dirNames, Depth: len(dirNames)}
	if !sp.Evaluate(in, nil, ctx) {
		t.Fatal("无缓存对照求值应命中")
	}
	if ctx.Group == nil || ctx.Group.Key != "画集" || ctx.Group.Seq != 2 || ctx.Group.Size != 4 {
		t.Fatalf("群产物不符（组大小应含重复文件 4）: %+v", ctx.Group)
	}

	// 落单不中：杂图键下仅 1 件，低于下限两路一致不中且不产群产物
	hit, _ = seqCacheEvalBoth(t, sp, "杂图_01.jpg", dirNames, siblings)
	if hit {
		t.Fatal("落单文件不应命中")
	}

	// 成员类型过滤：仅 video 合格——jpg 自身先被成员过滤挡下，mp4 计数只数 mp4 兄弟
	typed := seqCacheTestPattern(t, CondxRow{Condition: &Condx{
		Target: CondxTargetSeq, Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: `{标题}_{序号}`},
		Attach: []CondxAttach{{Kind: CondxAttachSeqMemberType, Types: []string{"video"}}},
	}})
	mixedSiblings := []string{"剧场_01.mp4", "剧场_02.mp4", "画集_01.jpg", "画集_02.jpg"}
	hit, _ = seqCacheEvalBoth(t, typed, "剧场_01.mp4", dirNames, mixedSiblings)
	if !hit {
		t.Fatal("类型合格成员达下限应命中")
	}
	if _, ok := seqCacheEvalBoth(t, typed, "画集_01.jpg", dirNames, mixedSiblings); ok {
		t.Fatal("成员类型不合格的自身文件不应命中")
	}
}

// TestWorksetSeqCountsBuildOncePerRule 构表探针锚：每（条件，目录）至多构表一次
// ——同目录被多条作品集规则检查时各条件各构各表（跨规则不共享不残留）。夹具：
// 图库甲含画集/图集两套各 3 件（两规则都触到该目录），图库乙只有画集 2 件（规则
// 甲触到；其成员被规则甲全数归属后规则乙在图库乙无候选可查，不得构表）。
func TestWorksetSeqCountsBuildOncePerRule(t *testing.T) {
	files := []ScanFile{
		smFile("图库甲/画集_01.jpg"), smFile("图库甲/画集_02.jpg"), smFile("图库甲/画集_03.jpg"),
		smFile("图库甲/图集_01.jpg"), smFile("图库甲/图集_02.jpg"), smFile("图库甲/图集_03.jpg"),
		smFile("图库乙/画集_01.jpg"), smFile("图库乙/画集_02.jpg"),
	}
	ruleA := smWorksetRule("ws-cache-a", []StructureMember{{Rows: []CondxRow{structureSeqRow(`画集_{序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingSeqKey}, nil)
	ruleB := smWorksetRule("ws-cache-b", []StructureMember{{Rows: []CondxRow{structureSeqRow(`图集_{序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingSeqKey}, nil)

	type tableKey struct {
		cond   *SeqSubjectPattern
		dirKey string
	}
	var order []tableKey
	worksetSeqCountsBuildProbe = func(cond *SeqSubjectPattern, dirKey string) {
		order = append(order, tableKey{cond: cond, dirKey: dirKey})
	}
	defer func() { worksetSeqCountsBuildProbe = nil }()

	res := matchStructures(files, files, []RuleEntry{ruleA, ruleB}, nil, smTypeIndex(), nil)

	seen := make(map[tableKey]int, len(order))
	for _, key := range order {
		seen[key]++
	}
	if len(order) != 3 || len(seen) != 3 {
		t.Fatalf("构表次数应为 3（规则甲×{图库甲,图库乙} + 规则乙×图库甲），实际 %d 次/%d 对: %+v", len(order), len(seen), seen)
	}
	for key, count := range seen {
		if count != 1 {
			t.Fatalf("（条件，目录）%+v 构表 %d 次，违反至多一次", key, count)
		}
	}
	condDirs := map[*SeqSubjectPattern][]string{}
	for _, key := range order {
		condDirs[key.cond] = append(condDirs[key.cond], key.dirKey)
	}
	if len(condDirs) != 2 {
		t.Fatalf("两条规则应各持有各自的序列主体模式实例，实际 %d 个", len(condDirs))
	}

	// 等价结果面：缓存路径产出的集构成与成员与逐项扫描口径一致（键=目录+序列各
	// 段，每套全员入集；同序列键跨目录的 IdentityValue 同串，按成员件集区分）。
	if len(res.Worksets) != 3 {
		t.Fatalf("作品集应为 3 个，实际 %d（%+v）", len(res.Worksets), res.Worksets)
	}
	memberKeysOf := func(ruleID string) map[string][]string {
		sets := map[string][]string{}
		for i := range res.Worksets {
			ws := &res.Worksets[i]
			if ws.RuleID != ruleID {
				continue
			}
			key := ws.IdentityValue + "@" + ws.MemberWorkKeys[0]
			sets[key] = ws.MemberWorkKeys
		}
		return sets
	}
	setsA := memberKeysOf("ws-cache-a")
	if len(setsA) != 2 {
		t.Fatalf("规则甲应成 2 集（图库甲/图库乙各一——纯序列字面模板无命名键，集按目录锚归集），实际 %+v", setsA)
	}
	if !reflect.DeepEqual(setsA["图库甲@fs:图库甲/画集_01.jpg"], []string{
		"fs:图库甲/画集_01.jpg", "fs:图库甲/画集_02.jpg", "fs:图库甲/画集_03.jpg"}) {
		t.Fatalf("规则甲图库甲集成员不符: %v", setsA["图库甲@fs:图库甲/画集_01.jpg"])
	}
	if !reflect.DeepEqual(setsA["图库乙@fs:图库乙/画集_01.jpg"], []string{
		"fs:图库乙/画集_01.jpg", "fs:图库乙/画集_02.jpg"}) {
		t.Fatalf("规则甲图库乙集成员不符: %v", setsA["图库乙@fs:图库乙/画集_01.jpg"])
	}
	setsB := memberKeysOf("ws-cache-b")
	if len(setsB) != 1 || !reflect.DeepEqual(setsB["图库甲@fs:图库甲/图集_01.jpg"], []string{
		"fs:图库甲/图集_01.jpg", "fs:图库甲/图集_02.jpg", "fs:图库甲/图集_03.jpg"}) {
		t.Fatalf("规则乙应恰成图库甲一集（图库乙无候选）: %+v", setsB)
	}
}

// TestRecognitionWorksetMatchProgress 识别进度相运行期锚：匹配相（phase=match，
// 界面文案「匹配作品与作品集」——字面由 frontend/check-frames.mjs 对构建产物机
// 检）事件位于求值相之后、冲突相之前；首拍 done=0、分母跨拍稳定、done 单调不减、
// 阶段结束前不显示完成（终拍=实际检查完的分母）；匹配相结束后进入冲突相。
func TestRecognitionWorksetMatchProgress(t *testing.T) {
	root := t.TempDir()
	m, ctx := newRecognitionFixture(t, root, nil)
	ctx.resourceTypes = []*sdkdto.ResourceTypeSpec{videoTypeSpec(), baselineImageTypeSpec()}
	rule := smWorksetRule("ws-progress", []StructureMember{{Rows: []CondxRow{structureSeqRow(`画集_{序号}`)}}},
		&StructureGrouping{Mode: StructureGroupingSeqKey}, nil)
	// 档案只留本规则 + 冲突夹具作品规则：冲突面保证冲突相有事件可断言（作品集
	// 规则不产规则作品——无规则作品时冲突相不发布事件）。
	if err := SaveProfile(m.store, &RuleProfile{SchemaVersion: CurrentSchemaVersion,
		Rules: []RuleEntry{rule, smAliasConflictRule()}}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"图库甲/画集_01.jpg", "图库甲/画集_02.jpg", "图库甲/画集_03.jpg", "图库甲/散图.jpg",
		"图库乙/画集_01.jpg", "图库乙/画集_02.jpg",
	} {
		writeTestFile(t, filepath.Join(root, rel), "p")
	}
	writeTestFile(t, filepath.Join(root, "video", "clip.mp4"), "v")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}

	type beat struct {
		done, total int
	}
	idx, lastEvalIdx := 0, -1
	firstMatchIdx, lastMatchIdx, firstConflictIdx := -1, -1, -1
	var matchBeats []beat
	for _, published := range ctx.publishedSnapshot() {
		if published.topic != workbenchTopicEvent {
			continue
		}
		var evt workbenchFrontendEvent
		if err := json.Unmarshal([]byte(published.data), &evt); err != nil {
			t.Fatal(err)
		}
		if evt.Kind != workbenchEventRecognitionProgress {
			continue
		}
		switch evt.Phase {
		case recogPhaseEvaluate:
			lastEvalIdx = idx
		case recogPhaseMatch:
			if firstMatchIdx < 0 {
				firstMatchIdx = idx
			}
			lastMatchIdx = idx
			matchBeats = append(matchBeats, beat{done: evt.Done, total: evt.Total})
		case recogPhaseConflict:
			if firstConflictIdx < 0 {
				firstConflictIdx = idx
			}
		}
		idx++
	}

	if len(matchBeats) == 0 {
		t.Fatal("匹配相应发布进度事件")
	}
	if lastEvalIdx < 0 || firstConflictIdx < 0 {
		t.Fatalf("事件链缺少求值相或冲突相: 求值尾=%d 冲突首=%d", lastEvalIdx, firstConflictIdx)
	}
	if lastEvalIdx > firstMatchIdx {
		t.Fatalf("匹配相应晚于求值相: 匹配首 %d < 求值尾 %d", firstMatchIdx, lastEvalIdx)
	}
	if lastMatchIdx > firstConflictIdx {
		t.Fatalf("匹配相结束后才应进入冲突相: 匹配尾 %d > 冲突首 %d", lastMatchIdx, firstConflictIdx)
	}
	// 相切换拍（0/0——分母未定时先切相位）与计数拍分流：计数拍首拍 done=0、
	// 分母跨拍稳定、done 单调不减、阶段结束前不显示完成、终拍如实到检查完成数。
	if matchBeats[0].total != 0 || matchBeats[0].done != 0 {
		t.Fatalf("匹配相应以 0/0 切换拍开局，实际 %+v", matchBeats[0])
	}
	countBeats := matchBeats[1:]
	if len(countBeats) == 0 {
		t.Fatal("匹配相缺少计数拍")
	}
	// 作品清单=5 件图集成员 + 1 件散图 + 1 件规则作品视频；单条作品集规则检查
	// 全部 7 件（在先规则归属的候选为 0）——分母恒 7、终拍如实到 7。
	const wantTotal = 7
	if countBeats[0].done != 0 || countBeats[0].total != wantTotal {
		t.Fatalf("计数拍首拍应为 0/%d，实际 %+v", wantTotal, countBeats[0])
	}
	for i, b := range countBeats {
		if b.total != wantTotal {
			t.Fatalf("匹配相分母应稳定为 %d，第 %d 拍 total=%d", wantTotal, i, b.total)
		}
		if i > 0 && b.done < countBeats[i-1].done {
			t.Fatalf("匹配相 done 应单调不减: 第 %d 拍 %d < 前拍 %d", i, b.done, countBeats[i-1].done)
		}
		if i < len(countBeats)-1 && b.done >= b.total {
			t.Fatalf("匹配相第 %d 拍已显示完成（%d/%d）而阶段未结束——提前完成", i, b.done, b.total)
		}
	}
	final := countBeats[len(countBeats)-1]
	if final.done != wantTotal {
		t.Fatalf("匹配相终拍应如实到检查完成数 %d，实际 %d", wantTotal, final.done)
	}
}
