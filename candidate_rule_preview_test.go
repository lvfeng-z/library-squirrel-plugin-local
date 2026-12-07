package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

func candidateRuleFixture(files []ScanFile, baseline *structureMatchResult, groupKeys libraryGroupKeyIndex, paths []string) (*RecognitionSnapshot, SnapCandidate) {
	candidate := SnapCandidate{PreviewID: "1/0", Source: candSourceDir, Dir: "相册", Size: len(paths)}
	for _, path := range paths {
		candidate.Members = append(candidate.Members, SnapCandMember{RelPath: path})
	}
	snap := &RecognitionSnapshot{
		GeneratedAtMs: 1, Candidates: []SnapCandidate{candidate},
		Works: snapStructWorksOf(baseline), Worksets: snapStructWorksetsOf(baseline),
		CandidateRuleContext: &candidateRuleContext{GroupKeys: groupKeys},
	}
	for _, file := range files {
		snap.Files = append(snap.Files, SnapFile{FileName: file.FileName, RelPath: file.RelPath})
	}
	return snap, candidate
}

func candidateRuleDraft(mode string, row CondxRow) RuleEntry {
	return smWorksetRule("draft", []StructureMember{{Rows: []CondxRow{row}}},
		&StructureGrouping{Mode: mode}, smWorkIdentity())
}

func TestCandidateRulePreviewAggregatedGroupSize(t *testing.T) {
	const directory = "相册"
	var files []ScanFile
	var entries []FileEntry
	var conclusions []FileConclusion
	for i := 1; i <= 11; i++ {
		name := fmt.Sprintf("成员_%02d.jpg", i)
		path := directory + "/" + name
		files = append(files, smFile(path))
		entries = append(entries, FileEntry{RelPath: path})
		conclusions = append(conclusions, FileConclusion{
			RelPath: path, FileName: name, DirRelKey: directory,
			Group: &GroupAnalysis{Key: "成员", Seq: i, Size: 2},
		})
	}
	groupKeys := libraryGroupKeysOfConclusions(conclusions)
	input := aggregateInput{
		enumRes: &EnumerateResult{AllFiles: entries}, conclusions: conclusions,
		structs: matchStructures(files, files, nil, nil, smTypeIndex(), groupKeys),
	}
	check := func(snap *RecognitionSnapshot) {
		t.Helper()
		if len(snap.Groups) != 1 || snap.Groups[0].Size != 11 {
			t.Fatalf("群卡应包含 11 个成员: %+v", snap.Groups)
		}
		snap.CandidateRuleContext = &candidateRuleContext{GroupKeys: groupKeys}
		i := slices.IndexFunc(snap.Candidates, func(candidate SnapCandidate) bool {
			return candidate.Source == candSourceGroup
		})
		if i < 0 {
			t.Fatal("应生成序列候选卡")
		}
		index := newCandidateRuleIndex(snap)
		candidate, err := index.candidate(candidateRuleID(snap, i))
		if err != nil || candidate.Size != 11 {
			t.Fatalf("应能打开 11 个成员的候选卡: %+v, %v", candidate, err)
		}
		rule := candidateRuleDraft(StructureGroupingDirectory, smFileExtRow("成员_{作品}", ".jpg"))
		preview, err := index.preview(candidate, &rule, nil)
		if err != nil || preview.MemberTotal != 11 || len(preview.Sets) != 1 || preview.Sets[0].MemberCount != 11 {
			t.Fatalf("应试算全部 11 个成员: %+v, %v", preview, err)
		}
	}
	t.Run("本轮汇总", func(t *testing.T) { check(aggregatePanorama(input)) })
	t.Run("增量复用", func(t *testing.T) {
		previous := aggregatePanorama(input)
		previous.Groups[0].Size = 2
		incremental := input
		incremental.conclusions = nil
		incremental.prev = previous
		incremental.prevSkipped = map[string]bool{directory: true}
		check(aggregatePanorama(incremental))
		if previous.Groups[0].Size != 2 {
			t.Fatal("增量汇总不能修改旧快照的成员数")
		}
	})
}

func TestCandidateRulePreviewFullCardAndSequence(t *testing.T) {
	files := []ScanFile{smFile("相册/成员_组外_000.jpg")}
	var paths []string
	groupKeys := make(libraryGroupKeyIndex)
	for i := 1; i <= 201; i++ {
		path := fmt.Sprintf("相册/成员_同名_%03d.jpg", i)
		files = append(files, smFile(path))
		paths = append(paths, path)
		groupKeys[path] = "常规"
	}
	groupKeys[paths[200]] = "最后一个成员"
	groupKeys[files[0].RelPath] = groupKeys[paths[200]]
	snap, candidate := candidateRuleFixture(files, matchStructures(files, files, nil, nil, smTypeIndex(), groupKeys), groupKeys, paths)
	rule := candidateRuleDraft(StructureGroupingSeqKey, smFileExtRow("成员_{作品}_{任意}", ".jpg"))
	got, err := newCandidateRuleIndex(snap).preview(candidate, &rule, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.MemberTotal != 201 || len(got.Rows) != 200 || len(got.Sets) != 2 ||
		got.Sets[0].MemberCount != 200 || got.Sets[1].MemberCount != 1 || got.Sets[1].WorkCount != 1 {
		t.Fatalf("第 201 个成员应参与整卡统计，组外成员不计: %+v", got.Sets)
	}
	formal := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), groupKeys)
	cardKeys := make(map[string]bool, len(paths))
	for _, path := range paths {
		cardKeys[structureSingleFileWorkKey(path)] = true
	}
	for _, set := range formal.Worksets {
		var cardWorkCount int
		for _, key := range set.MemberWorkKeys {
			if cardKeys[key] {
				cardWorkCount++
			}
		}
		i := slices.IndexFunc(got.Sets, func(summary candidateRuleSet) bool { return summary.IdentityValue == set.IdentityValue })
		if i < 0 || got.Sets[i].WorkCount != cardWorkCount {
			t.Fatalf("整库正式归集的卡内投影与试算不同: %+v", set)
		}
	}
	if got.Sets[0].Name != got.Sets[1].Name || got.Sets[0].ID == got.Sets[1].ID {
		t.Fatalf("两个同名集应保留独立标识: %+v", got.Sets)
	}
}

func TestCandidateRulePreviewSharedAttachmentAndTaken(t *testing.T) {
	files := []ScanFile{smFile("相册/a.mp4"), smFile("相册/a.mkv"), smFile("相册/a.srt"), smFile("相册/其他.bin")}
	video := smWorkRule("video", sdkdto.ResourceTypeVideo, []StructureTrack{
		{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{
			smFileExtRow("{作品}", ".mp4"),
			{Connector: "or", Condition: smFileExtRow("{作品}", ".mkv").Condition},
		}, Identity: smWorkIdentity()},
		{Role: "subtitle", Rows: []CondxRow{smFileExtRow("{作品}", ".srt")}, Identity: smWorkIdentity()},
	})
	first := candidateRuleDraft(StructureGroupingDirectory, smFileExtRow("{作品}", ".mp4"))
	first.ID = "first"
	draft := candidateRuleDraft(StructureGroupingDirectory, smFileExtRow("{作品}", ".mkv"))
	snap, candidate := candidateRuleFixture(files, matchStructures(files, files, []RuleEntry{video, first}, nil, smTypeIndex(), nil),
		make(libraryGroupKeyIndex), []string{"相册/a.srt", "相册/a.mkv", "相册/其他.bin"})
	got, err := newCandidateRuleIndex(snap).preview(candidate, &draft, nil)
	if err != nil {
		t.Fatal(err)
	}
	formal := matchStructures(files, files, []RuleEntry{video, first, draft}, nil, smTypeIndex(), nil)
	firstSet := smWorksetOf(t, formal, first.ID, "相册")
	draftSet := smWorksetOf(t, formal, draft.ID, "相册")
	works := got.Rows[0].Works
	if len(works) != 2 || works[0].WorkKey != firstSet.MemberWorkKeys[0] || works[0].Status != "taken" ||
		works[0].RuleID != first.ID || works[1].WorkKey != draftSet.MemberWorkKeys[0] || works[1].Status != "assigned" {
		t.Fatalf("同一附属文件应分别显示其作品的先占及试算去向: %+v", works)
	}
	if len(got.Sets) != 1 || got.Sets[0].WorkCount != 1 || got.Sets[0].MemberCount != 2 ||
		!reflect.DeepEqual(got.Rows[1].Works, works[1:]) || len(got.Rows[2].Works) != 0 {
		t.Fatalf("附件重复关联不得重复计数，未成件应可区分: %+v", got)
	}
}

func TestCandidateRulePreviewMissingContext(t *testing.T) {
	file := smFile("相册/a.jpg")
	snap, candidate := candidateRuleFixture([]ScanFile{file}, nil, nil, []string{file.RelPath})
	if _, err := newCandidateRuleIndex(snap).candidate(candidate.PreviewID); !errors.Is(err, errCandidateRuleIncomplete) {
		t.Fatalf("应报告缺失序列上下文: %v", err)
	}
	snap.CandidateRuleContext.GroupKeys = make(libraryGroupKeyIndex)
	snap.Candidates[0].Size++
	if _, err := newCandidateRuleIndex(snap).candidate(candidate.PreviewID); !errors.Is(err, errCandidateRuleIncomplete) {
		t.Fatalf("应报告候选成员不完整: %v", err)
	}
}

func TestCandidateRulePreviewReadOnlyAndStale(t *testing.T) {
	m, ctx, store, root := newPreviewFixture(t)
	sess, err := m.cachedSession(root)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(sess.Snapshot.Candidates, func(candidate SnapCandidate) bool {
		return candidate.Source == candSourceGroup && candidate.Dir == "序列"
	})
	if i < 0 {
		t.Fatal("识别未生成序列候选卡")
	}
	id := candidateRuleID(sess.Snapshot, i)
	before, err := store.GetAllValues()
	if err != nil {
		t.Fatal(err)
	}
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
		Seq: 101, Action: workbenchActionCandidateRuleSample, Root: root, CandidateID: id,
	}))
	sampleResponse := ctx.lastResponse(t)
	sample := sampleResponse.CandidateRuleSample
	if !sampleResponse.OK || sampleResponse.Seq != 101 || sample == nil || sample.Version == "" {
		t.Fatalf("候选卡片读取应答不完整: %+v", sampleResponse)
	}
	draft := candidateRuleDraft(StructureGroupingDirectory, smFileExtRow("{作品}", ".jpg"))
	rule, err := ruleToJSON(draft)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
		Seq: 102, Action: workbenchActionPreviewCandidateRule, Root: root, CandidateID: id,
		CandidateRuleVersion: sample.Version, Rule: data,
	}))
	previewResponse := ctx.lastResponse(t)
	preview := previewResponse.CandidateRulePreview
	if !previewResponse.OK || previewResponse.Seq != 102 || preview == nil ||
		preview.Version != sample.Version || len(preview.Sets) != 1 || preview.Sets[0].WorkCount != sample.Candidate.Size {
		t.Fatalf("应试算实际识别产生的候选卡: %+v，%s", preview, previewResponse.Error)
	}
	after, err := store.GetAllValues()
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("读取卡片和试算不得写入档案或会话: %v", err)
	}
	if _, err := m.ApplySaveRule(data); err != nil {
		t.Fatal(err)
	}
	if _, err := m.PreviewCandidateRule(root, id, sample.Version, data); !errors.Is(err, errCandidateRuleStale) {
		t.Fatalf("档案变化后应拒绝旧草稿的版本: %v", err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}
	recognized, err := m.cachedSession(root)
	if err != nil {
		t.Fatal(err)
	}
	i = slices.IndexFunc(recognized.Snapshot.Worksets, func(set SnapStructWorkset) bool {
		return set.RuleID == draft.ID && set.IdentityValue == "序列"
	})
	if i < 0 {
		t.Fatal("保存重识别后缺少试算归集")
	}
	formal := recognized.Snapshot.Worksets[i]
	for _, row := range preview.Rows {
		if len(row.Works) != 1 || row.Works[0].Status != "assigned" || !slices.Contains(formal.MemberWorkKeys, row.Works[0].WorkKey) {
			t.Fatalf("卡内成员去向与保存后重识别不同: %+v", row)
		}
	}
	if _, err := m.PreviewCandidateRule(root, id, sample.Version, data); !errors.Is(err, errCandidateRuleStale) {
		t.Fatalf("重新识别后应拒绝旧卡片版本: %v", err)
	}
}

func TestCandidateRulePreviewConsecutiveSaves(t *testing.T) {
	m, _, _, root := newPreviewFixture(t)
	sess, err := m.cachedSession(root)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(sess.Snapshot.Candidates, func(candidate SnapCandidate) bool {
		return candidate.Source == candSourceGroup && candidate.Dir == "序列"
	})
	if i < 0 {
		t.Fatal("识别未生成序列候选卡")
	}
	id := candidateRuleID(sess.Snapshot, i)
	first, err := m.CandidateRuleSample(root, id)
	if err != nil {
		t.Fatal(err)
	}
	narrow := candidateRuleDraft(StructureGroupingDirectory, smFileExtRow("成套_001", ".jpg"))
	broad := candidateRuleDraft(StructureGroupingDirectory, smFileExtRow("成套_{序号}", ".jpg"))
	narrow.Structure.Name = nil
	broad.Structure.Name = nil
	broad.ID = "second-draft"
	saveJSON := func(entry RuleEntry) []byte {
		t.Helper()
		rule, err := ruleToJSON(entry)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(rule)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	narrowJSON := saveJSON(narrow)
	firstPreview, err := m.PreviewCandidateRule(root, id, first.Version, narrowJSON)
	if err != nil || len(firstPreview.Sets) != 1 || firstPreview.Sets[0].WorkCount != 1 {
		t.Fatalf("第一条规则应归入一件作品: %+v, %v", firstPreview, err)
	}
	if _, err := m.ApplySaveRule(narrowJSON); err != nil {
		t.Fatal(err)
	}
	broadJSON := saveJSON(broad)
	if _, err := m.PreviewCandidateRule(root, id, first.Version, broadJSON); !errors.Is(err, errCandidateRuleStale) {
		t.Fatalf("应拒绝第一次保存前的版本: %v", err)
	}
	second, err := m.CandidateRuleSample(root, id)
	if err != nil || second.Version == first.Version {
		t.Fatalf("保存后应能按当前档案重新打开候选: %+v, %v", second, err)
	}
	preview, err := m.PreviewCandidateRule(root, id, second.Version, broadJSON)
	if err != nil || len(preview.Sets) != 1 || preview.Sets[0].WorkCount != 3 {
		t.Fatalf("第二条规则应归入余下三件作品: %+v, %v", preview, err)
	}
	if _, err := m.ApplySaveRule(broadJSON); err != nil {
		t.Fatal(err)
	}
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}
	sess, err = m.cachedSession(root)
	if err != nil {
		t.Fatal(err)
	}
	formalOwners := make(map[string]string)
	for _, set := range sess.Snapshot.Worksets {
		for _, key := range set.MemberWorkKeys {
			formalOwners[key] = set.RuleID
		}
	}
	for _, row := range preview.Rows {
		for _, work := range row.Works {
			switch work.Status {
			case "taken":
				if work.RuleID != narrow.ID || formalOwners[work.WorkKey] != narrow.ID {
					t.Fatalf("前序归属不一致: %+v", work)
				}
			case "assigned":
				if formalOwners[work.WorkKey] != broad.ID {
					t.Fatalf("试算归属不一致: %+v", work)
				}
			default:
				t.Fatalf("意外的试算状态: %+v", work)
			}
		}
	}
}
