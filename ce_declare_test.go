// 作品集规则产出站点侧元数据（CE·阶段2 后半·创建链声明）测试：
// A 作品级站点时间声明（决策2/验收2/场景9）：作品声明填已有 SiteUploadTime/
// SiteUpdateTime（毫秒，0=不填）；单文件作品与聚合作品两条子行构造路径都固化
// 载体，执行期创建应答都填值。
// B 集的简介与封面声明（决策1/决策3/验收3/验收7）：所属集的那条集声明填
// SiteWorkSetDescription（非空才填）与 CoverSiteWorkId（仅封面作品，取值与
// resp.Work.SiteWorkId 同口径）；作品集声明不填作者与两个时间字段。
// C 快照分页字节估算补计（集简介可到正文片段上限 64KB，不得低估）。
package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// ceDeclare 以创建时点快照取值构造子行 PluginData 并执行 CreateWorkInfo：
// 走生产同一载体写入（applyWorkSnapshotCarrier）与同一应答构造，断言面=声明。
// hash 形参兼任载荷作品 ID（v8 起新载荷必须携带 workId——测试固定假值形态，
// 生产链=创建时确定的 lp1- 本地身份或页级作品 ID）。
func ceDeclare(t *testing.T, rel, hash string, sw *SnapStructWork, ws *SnapStructWorkset) *sdkdto.WorkResponse {
	t.Helper()
	fp := &FilePluginData{
		SchemaVersion: currentPluginDataVersion,
		FullPath:      "C:/lib/" + rel,
		RelPath:       rel,
		Hash:          hash,
		WorkID:        hash,
	}
	applyWorkSnapshotCarrier(fp, workSnapshotCarrierOf(sw, ws, sw.Key))
	data, err := json.Marshal(fp)
	if err != nil {
		t.Fatalf("序列化测试 PluginData 失败: %v", err)
	}
	pd := string(data)
	resp, err := (&LocalImportWorkFetcher{}).CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &pd})
	if err != nil {
		t.Fatalf("CreateWorkInfo 不应报错: %v", err)
	}
	return resp
}

// ceWorksetOf 按集标识取值取结构匹配产物转出的作品集清单条目（未命中即失败）。
func ceWorksetOf(t *testing.T, res *structureMatchResult, identityValue string) SnapStructWorkset {
	t.Helper()
	for _, ws := range snapStructWorksetsOf(res) {
		if ws.IdentityValue == identityValue {
			return ws
		}
	}
	t.Fatalf("作品集清单缺少标识值 %q: %+v", identityValue, snapStructWorksetsOf(res))
	return SnapStructWorkset{}
}

// ceWorkOf 按作品键取结构匹配产物转出的作品清单条目（未命中即失败）。
func ceWorkOf(t *testing.T, res *structureMatchResult, key string) SnapStructWork {
	t.Helper()
	for _, w := range snapStructWorksOf(res) {
		if w.Key == key {
			return w
		}
	}
	t.Fatalf("作品清单缺少作品键 %q: %+v", key, snapStructWorksOf(res))
	return SnapStructWork{}
}

// TestCECoverDeclarationSingleAndMulti 场景5/场景6（声明面）：封面命中一件→该件
// 的集声明带 CoverSiteWorkId＝该件的站点作品标识（local 回退=创建时确定的作品
// ID〔lp1- 本地身份〕，与 resp.Work.SiteWorkId 同值——测试载荷携假 ID 形态）；
// 命中多件→识别期已按成员序取第一件，只有第一件
// 带封面声明，其余成员不带。识别期求值直接复用（CoverWorkKey/CoverHitCount）。
func TestCECoverDeclarationSingleAndMulti(t *testing.T) {
	makeRule := func(coverRows []CondxRow) RuleEntry {
		rule := smWorksetRule("set-cover", []StructureMember{{Rows: []CondxRow{smFileExtRow(`{作品}`, ".jpg")}}},
			&StructureGrouping{Mode: StructureGroupingDirectory}, nil)
		rule.Structure.Cover = &StructureCover{Rows: coverRows}
		return rule
	}

	t.Run("场景5 命中一件", func(t *testing.T) {
		rules := []RuleEntry{makeRule([]CondxRow{smFileExtRow(`封面`, ".jpg")})}
		files := []ScanFile{smFile("画集/甲.jpg"), smFile("画集/封面.jpg")}
		res := matchStructures(files, files, rules, nil, smTypeIndex(), nil)
		ws := ceWorksetOf(t, res, "画集")
		if ws.CoverWorkKey != "fs:画集/封面.jpg" || ws.CoverHitCount != 1 {
			t.Fatalf("识别期封面应命中一件（复用的求值结论）: %+v", ws)
		}
		cover := ceDeclare(t, "画集/封面.jpg", "hash-封面", ptrWork(ceWorkOf(t, res, "fs:画集/封面.jpg")), &ws)
		if len(cover.WorkSets) != 1 {
			t.Fatalf("封面作品应声明一条集: %+v", cover.WorkSets)
		}
		if cover.WorkSets[0].CoverSiteWorkId == nil || *cover.WorkSets[0].CoverSiteWorkId != "hash-封面" {
			t.Fatalf("封面作品应声明 CoverSiteWorkId=该件站点作品标识: %+v", cover.WorkSets[0])
		}
		// 封面作品的站点作品标识与本作品标识同口径（local 回退=哈希）。
		if cover.Work.SiteWorkId == nil || *cover.Work.SiteWorkId != *cover.WorkSets[0].CoverSiteWorkId {
			t.Fatalf("CoverSiteWorkId 应等于 resp.Work.SiteWorkId（同口径）: work=%v coverset=%v",
				cover.Work.SiteWorkId, cover.WorkSets[0].CoverSiteWorkId)
		}
		// 非封面成员同属该集，但不带封面声明（仍带集简介等集侧元数据）。
		other := ceDeclare(t, "画集/甲.jpg", "hash-甲", ptrWork(ceWorkOf(t, res, "fs:画集/甲.jpg")), &ws)
		if other.WorkSets[0].CoverSiteWorkId != nil {
			t.Fatalf("非封面成员不得带 CoverSiteWorkId: %+v", other.WorkSets[0])
		}
	})

	t.Run("场景6 命中多件取成员序第一件", func(t *testing.T) {
		files := []ScanFile{smFile("画集/b.jpg"), smFile("画集/a.jpg"), smFile("画集/c.jpg")}
		res := matchStructures(files, files, []RuleEntry{makeRule([]CondxRow{smFileExtRow(`{任意}`, ".jpg")})},
			nil, smTypeIndex(), nil)
		ws := ceWorksetOf(t, res, "画集")
		if ws.CoverWorkKey != "fs:画集/b.jpg" || ws.CoverHitCount != 3 {
			t.Fatalf("多件命中应取成员序第一件并记命中 3 件: %+v", ws)
		}
		for _, rel := range []string{"画集/b.jpg", "画集/a.jpg", "画集/c.jpg"} {
			resp := ceDeclare(t, rel, "hash-"+rel, ptrWork(ceWorkOf(t, res, structureSingleFileWorkKey(rel))), &ws)
			got := resp.WorkSets[0].CoverSiteWorkId
			if rel == "画集/b.jpg" {
				if got == nil || *got != "hash-"+rel {
					t.Fatalf("第一件应带 CoverSiteWorkId=%q，实得 %v", "hash-"+rel, got)
				}
				continue
			}
			if got != nil {
				t.Fatalf("非第一件不得带 CoverSiteWorkId: %s → %v", rel, *got)
			}
		}
	})
}

// ptrWork 取作品清单条目地址（测试便捷：ceDeclare 形参为指针）。
func ptrWork(w SnapStructWork) *SnapStructWork { return &w }

// TestCESetDescriptionDeclarationNotePriority 集简介声明：说明文件正文优先于集的
// 元数据提取值（识别期优先级的声明面），非空才填 SiteWorkSetDescription——两条
// 成员作品各自的集声明都带同一简介（宿主按业务键 upsert 同集）。
func TestCESetDescriptionDeclarationNotePriority(t *testing.T) {
	rule := smWorksetRule("set-note", []StructureMember{{Rows: []CondxRow{smFileExtRow(`{集名} 第{序号}话`, ".mp4")}}},
		&StructureGrouping{Mode: StructureGroupingManual, Parts: []StructureIdentityPart{{Capture: "setname"}}}, nil)
	rule.Structure.SetMetadata = []StructureSetMetadata{
		{Dimension: DimDescription, From: FromCapture, Capture: "setname", Occur: 1},
	}
	rule.Structure.SetNotes = []StructureSetNote{
		ceSetNote("集的说明文件", []CondxRow{smFileExtRow(`{集名}`, ".txt")},
			[][]StructureNoteLinkPart{{smCap("setname", 1)}}, false),
	}
	files := []ScanFile{smFile("无题 第1话.mp4"), smFile("无题 第2话.mp4"), smFile("无题.txt")}
	files[2].CompanionText = "说明文件正文"
	res := matchStructures(files, files, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	ws := ceWorksetOf(t, res, "无题")
	if !ws.SetDescriptionFromNote {
		t.Fatalf("识别期简介应来自说明文件正文（复用的求值结论）: %+v", ws)
	}
	for _, rel := range []string{"无题 第1话.mp4", "无题 第2话.mp4"} {
		resp := ceDeclare(t, rel, "hash-"+rel, ptrWork(ceWorkOf(t, res, structureSingleFileWorkKey(rel))), &ws)
		got := resp.WorkSets[0].SiteWorkSetDescription
		if got == nil || *got != "说明文件正文" {
			t.Fatalf("%s 的集声明应带说明文件正文（优先于提取值「无题」），实得 %v", rel, got)
		}
	}
	// 正文缺席时回退提取值，声明取回退值。
	blank := []ScanFile{smFile("无题 第1话.mp4"), smFile("无题 第2话.mp4"), smFile("无题.txt")}
	blank[2].CompanionText = "   "
	res = matchStructures(blank, blank, []RuleEntry{rule}, nil, smTypeIndex(), nil)
	ws = ceWorksetOf(t, res, "无题")
	resp := ceDeclare(t, "无题 第1话.mp4", "hash-b1", ptrWork(ceWorkOf(t, res, "fs:无题 第1话.mp4")), &ws)
	if got := resp.WorkSets[0].SiteWorkSetDescription; got == nil || *got != "无题" {
		t.Fatalf("正文缺席时应声明提取值「无题」，实得 %v", got)
	}
}

// TestCECreateChainCarriesSnapshotSiteMeta 两条子行构造路径都固化站点侧声明载体：
// 单文件作品逐文件扁平路径与聚合作品单子行路径；固化后执行期创建应答填作品时间
// 与集的简介/封面（场景9 作品声明两时间 + 场景5 封面 + 简介）。
func TestCECreateChainCarriesSnapshotSiteMeta(t *testing.T) {
	t.Run("单文件作品路径", func(t *testing.T) {
		root, h, _, sess := emitFixture(t, []string{"画集/甲.jpg", "画集/封面.jpg"})
		sess.Snapshot = &RecognitionSnapshot{
			Works: []SnapStructWork{
				ceSnapWork("f:画集/甲.jpg", "画集/甲.jpg", 111, 222),
				ceSnapWork("f:画集/封面.jpg", "画集/封面.jpg", 0, 0),
			},
			Worksets: []SnapStructWorkset{{RuleID: "ws-cover", IdentityValue: "画集", Name: "画集",
				MemberWorkKeys: []string{"f:画集/甲.jpg", "f:画集/封面.jpg"},
				SetDescription: "画集简介", SetDescriptionFromNote: true,
				CoverWorkKey: "f:画集/封面.jpg", CoverHitCount: 1}},
			Files: []SnapFile{
				{RelPath: "画集/甲.jpg", FileName: "甲.jpg", DirRelKey: "画集", State: snapStateIdentified},
				{RelPath: "画集/封面.jpg", FileName: "封面.jpg", DirRelKey: "画集", State: snapStateIdentified},
			},
		}
		works := []*SelectableWork{
			{WorkID: "f:画集/甲.jpg", DirRelKey: "画集", Files: []string{"画集/甲.jpg"},
				SetKey: attrSetKey("ws-cover", "画集"), Selectable: true},
			{WorkID: "f:画集/封面.jpg", DirRelKey: "画集", Files: []string{"画集/封面.jpg"},
				SetKey: attrSetKey("ws-cover", "画集"), Selectable: true},
		}
		tasks := emittedTasks(collectEmitted(t, h, root, sess, works, "站点侧声明"))
		if len(tasks) != 1 || len(tasks[0].Children) != 2 {
			t.Fatalf("单文件批次应单父两子行: %+v", tasks)
		}
		fps := cePluginDataByTaskName(t, tasks[0].Children)
		member := fps["甲.jpg"]
		if member.SiteUploadTimeMs != 111 || member.SiteUpdateTimeMs != 222 ||
			member.SetDescription != "画集简介" || member.SetCover {
			t.Fatalf("单文件成员子行应固化作品时间与集简介、非封面标记，实得 %+v", member)
		}
		coverFP := fps["封面.jpg"]
		if !coverFP.SetCover || coverFP.SiteUploadTimeMs != 0 || coverFP.SiteUpdateTimeMs != 0 {
			t.Fatalf("封面子行应固化封面标记且无作品时间，实得 %+v", coverFP)
		}

		// 执行期创建应答：作品时间（毫秒）与集的简介/封面声明。
		memberResp := ceCreateFrom(t, &member)
		if memberResp.Work.SiteUploadTime == nil || *memberResp.Work.SiteUploadTime != 111 ||
			memberResp.Work.SiteUpdateTime == nil || *memberResp.Work.SiteUpdateTime != 222 {
			t.Fatalf("作品声明应带两时间（毫秒）: %+v", memberResp.Work)
		}
		if memberResp.WorkSets[0].SiteWorkSetDescription == nil ||
			*memberResp.WorkSets[0].SiteWorkSetDescription != "画集简介" {
			t.Fatalf("成员作品的集声明应带简介: %+v", memberResp.WorkSets)
		}
		if memberResp.WorkSets[0].CoverSiteWorkId != nil {
			t.Fatalf("成员作品不是封面作品，不得带 CoverSiteWorkId: %+v", memberResp.WorkSets[0])
		}
		coverResp := ceCreateFrom(t, &coverFP)
		if coverResp.WorkSets[0].CoverSiteWorkId == nil ||
			*coverResp.WorkSets[0].CoverSiteWorkId != *coverResp.Work.SiteWorkId {
			t.Fatalf("封面作品集声明应带 CoverSiteWorkId=本作品标识: %+v / %v",
				coverResp.WorkSets[0], coverResp.Work.SiteWorkId)
		}
	})

	t.Run("聚合作品路径", func(t *testing.T) {
		videoKey := "f:剧集/ep01.mp4"
		root, h, _, sess, works := aggEmitFixture(t, &RecognitionSnapshot{
			Works: []SnapStructWork{{Key: videoKey, RuleID: "work-video", WorkType: sdkdto.ResourceTypeVideo,
				MainFile: "剧集/ep01.mp4",
				Tracks: []SnapStructTrack{
					{Role: sdkdto.StoreRoleVideoMain, Files: []string{"剧集/ep01.mp4"}},
					{Role: contractStoreTypeSubtitleForCE, Files: []string{"剧集/ep01.srt"}},
				},
				SiteUploadTimeMs: 1000, SiteUpdateTimeMs: 9000}},
			Worksets: []SnapStructWorkset{{RuleID: "ws-video", IdentityValue: "剧集", Name: "剧集",
				MemberWorkKeys: []string{videoKey}, SetDescription: "剧集简介",
				CoverWorkKey: videoKey, CoverHitCount: 1}},
			Files: []SnapFile{
				{RelPath: "剧集/ep01.mp4", FileName: "ep01.mp4", DirRelKey: "剧集", State: snapStateIdentified},
				{RelPath: "剧集/ep01.srt", FileName: "ep01.srt", DirRelKey: "剧集", State: snapStatePlain},
			},
		})
		tasks := emittedTasks(collectEmitted(t, h, root, sess, works, "聚合站点侧声明"))
		if len(tasks) != 1 || len(tasks[0].Children) != 1 {
			t.Fatalf("聚合作品应单子行: %+v", tasks)
		}
		fps := cePluginDataByTaskName(t, tasks[0].Children)
		fp := fps["ep01.mp4"]
		if fp.SiteUploadTimeMs != 1000 || fp.SiteUpdateTimeMs != 9000 ||
			fp.SetDescription != "剧集简介" || !fp.SetCover || fp.SetName != "剧集" {
			t.Fatalf("聚合子行应固化作品时间与集简介/封面归属: %+v", fp)
		}
		resp := ceCreateFrom(t, &fp)
		if resp.Work.SiteUploadTime == nil || *resp.Work.SiteUploadTime != 1000 ||
			resp.Work.SiteUpdateTime == nil || *resp.Work.SiteUpdateTime != 9000 {
			t.Fatalf("聚合作品声明应带两时间: %+v", resp.Work)
		}
		if resp.WorkSets[0].CoverSiteWorkId == nil ||
			*resp.WorkSets[0].CoverSiteWorkId != *resp.Work.SiteWorkId {
			t.Fatalf("多文件封面作品的 CoverSiteWorkId 应=该作品标识: %+v / %v",
				resp.WorkSets[0], resp.Work.SiteWorkId)
		}
	})
}

// contractStoreTypeSubtitleForCE 字幕轨角色（测试内联：与 contract.StoreTypeSubtitle
// 同值，避免本文件新增 import；语义见作品轨类型规约）。
const contractStoreTypeSubtitleForCE = "subtitle"

// ceSnapWork 单文件作品清单条目（图片范围表形态；带站点时间）。
func ceSnapWork(key, rel string, uploadMs, updateMs int64) SnapStructWork {
	w := singleImageWork(key, rel)
	w.SiteUploadTimeMs = uploadMs
	w.SiteUpdateTimeMs = updateMs
	return w
}

// cePluginDataByTaskName 子行 PluginData 按任务名索引（解析失败即失败）。
func cePluginDataByTaskName(t *testing.T, children []*sdkdto.TaskCreateChildResponse) map[string]FilePluginData {
	t.Helper()
	out := make(map[string]FilePluginData, len(children))
	for _, child := range children {
		var fp FilePluginData
		if err := json.Unmarshal([]byte(child.PluginData), &fp); err != nil {
			t.Fatalf("解析子行 PluginData 失败: %v", err)
		}
		out[child.TaskName] = fp
	}
	return out
}

// ceCreateFrom 以子行 PluginData 直驱 CreateWorkInfo（执行期声明面）。
func ceCreateFrom(t *testing.T, fp *FilePluginData) *sdkdto.WorkResponse {
	t.Helper()
	data, err := json.Marshal(fp)
	if err != nil {
		t.Fatalf("序列化子行 PluginData 失败: %v", err)
	}
	pd := string(data)
	resp, err := (&LocalImportWorkFetcher{}).CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &pd})
	if err != nil {
		t.Fatalf("CreateWorkInfo 不应报错: %v", err)
	}
	return resp
}

// TestCEWorkSiteTimesDeclarationZeroOmitted 场景9（声明面）：0=未设=不填（optional
// 语义，不写列）；只填读得到的那一个时间。读不到创建时间的文件不参与、全部读
// 不到则不填的取数语义由识别期求值测试锁定（TestCEWorkSiteTimes），本测只锁
// 声明侧零值不出线。
func TestCEWorkSiteTimesDeclarationZeroOmitted(t *testing.T) {
	cases := []struct {
		name     string
		upload   int64
		update   int64
		wantUp   bool
		wantUpd  bool
		wantUpMs int64
		wantUpdM int64
	}{
		{"两时间都在", 1_730_000_000_000, 1_730_000_009_999, true, true, 1_730_000_000_000, 1_730_000_009_999},
		{"只有更新时间（创建时间全部读不到）", 0, 1_730_000_005_000, false, true, 0, 1_730_000_005_000},
		{"全部读不到", 0, 0, false, false, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := ceDeclare(t, "落单/单图.jpg", "hash-单图",
				&SnapStructWork{SiteUploadTimeMs: tc.upload, SiteUpdateTimeMs: tc.update}, nil)
			gotUp, gotUpd := resp.Work.SiteUploadTime, resp.Work.SiteUpdateTime
			if (gotUp != nil) != tc.wantUp || (gotUpd != nil) != tc.wantUpd {
				t.Fatalf("时间出线形态不符: upload=%v update=%v", gotUp, gotUpd)
			}
			if tc.wantUp && *gotUp != tc.wantUpMs {
				t.Fatalf("上传时间应为毫秒值 %d，实得 %d", tc.wantUpMs, *gotUp)
			}
			if tc.wantUpd && *gotUpd != tc.wantUpdM {
				t.Fatalf("更新时间应为毫秒值 %d，实得 %d", tc.wantUpdM, *gotUpd)
			}
		})
	}
}

// TestCEWorksetDeclarationNoAuthorNoTimes 验收7（决策8）：作品集声明不填作者与两
// 个时间字段（optional 不出线）；同为站点侧元数据的简介/封面照常填。作品自身
// 的两时间仍填——时间对象是作品不是集。
func TestCEWorksetDeclarationNoAuthorNoTimes(t *testing.T) {
	resp := ceDeclare(t, "画集/封面.jpg", "hash-封面",
		&SnapStructWork{Key: "fs:画集/封面.jpg", SiteUploadTimeMs: 111, SiteUpdateTimeMs: 222},
		&SnapStructWorkset{Name: "画集", SetDescription: "画集简介", CoverWorkKey: "fs:画集/封面.jpg", CoverHitCount: 1})
	if len(resp.WorkSets) != 1 {
		t.Fatalf("应声明一条集: %+v", resp.WorkSets)
	}
	ws := resp.WorkSets[0]
	if ws.SiteAuthorId != nil {
		t.Fatalf("作品集声明不得填作者: %+v", ws)
	}
	if ws.SiteUploadTime != nil || ws.SiteUpdateTime != nil {
		t.Fatalf("作品集声明不得填上传/更新时间: %+v", ws)
	}
	if ws.SiteWorkSetDescription == nil || *ws.SiteWorkSetDescription != "画集简介" {
		t.Fatalf("作品集声明应填简介: %+v", ws)
	}
	if ws.CoverSiteWorkId == nil || *ws.CoverSiteWorkId != "hash-封面" {
		t.Fatalf("作品集声明应填封面作品标识: %+v", ws)
	}
	// 作品级两时间照常填（时间对象是作品，不是集）。
	if resp.Work.SiteUploadTime == nil || *resp.Work.SiteUploadTime != 111 ||
		resp.Work.SiteUpdateTime == nil || *resp.Work.SiteUpdateTime != 222 {
		t.Fatalf("作品声明应带两时间: %+v", resp.Work)
	}
}

// TestCEWorksetWireBytesCountsSiteMeta 快照分页字节估算补计（CE 遗留风险）：作品
// 集条目的集简介（可到正文片段上限 64KB）不得低估——增量不小于简介实长；封面
// 作品键/父集值按实长计；作品条目的两个毫秒时间同样计入。
func TestCEWorksetWireBytesCountsSiteMeta(t *testing.T) {
	base := SnapStructWorkset{RuleID: "r", IdentityValue: "画集", Name: "画集"}
	plain := snapStructWorksetWireBytes(base)
	if got := snapStructWorksetWireBytes(SnapStructWorkset{RuleID: "r", IdentityValue: "画集", Name: "画集"}); got != plain {
		t.Fatalf("零值新字段应不增估算: %d ≠ %d", got, plain)
	}

	// 正文片段上限（companionContentMaxBytes=64KB）的简介：估算增量必须 ≥ 实长
	//（不得低估）。
	body := strings.Repeat("a", companionContentMaxBytes)
	withDesc := base
	withDesc.SetDescription = body
	withDesc.SetDescriptionFromNote = true
	if got := snapStructWorksetWireBytes(withDesc) - plain; got < len(body) {
		t.Fatalf("集简介估算增量 %d 小于实长 %d（低估）", got, len(body))
	}

	withCover := base
	withCover.CoverWorkKey = "f:画集/封面.jpg"
	withCover.CoverHitCount = 3
	if got := snapStructWorksetWireBytes(withCover) - plain; got < len(withCover.CoverWorkKey) {
		t.Fatalf("封面字段估算增量 %d 小于封面作品键实长 %d", got, len(withCover.CoverWorkKey))
	}

	withParent := base
	withParent.ParentValue = "作者甲"
	withParent.ParentMissing = true
	if got := snapStructWorksetWireBytes(withParent) - plain; got <= len(withParent.ParentValue) {
		t.Fatalf("父集字段估算增量 %d 应覆盖父集值实长 %d 与标记骨架", got, len(withParent.ParentValue))
	}

	// 作品条目的两时间（毫秒）计入估算。
	w := singleImageWork("f:画集/甲.jpg", "画集/甲.jpg")
	workPlain := snapStructWorkWireBytes(w)
	w.SiteUploadTimeMs, w.SiteUpdateTimeMs = 1_730_000_000_000, 1_730_000_009_999
	if got := snapStructWorkWireBytes(w) - workPlain; got < 26 {
		t.Fatalf("作品两时间估算增量 %d 偏小（应覆盖键名+13 位数字）", got)
	}
}
