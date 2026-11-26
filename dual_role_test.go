// 双身份与说明成员落点的单元测试：跨规则双身份（聚合收编的成员照常被认领
// 为内容源——归属与轨道结论不变、内容同时给键集作品与导入作品、导入键已在
// 键集内不重复加）、选择域第二遍（说明成员按成员关系落点并入说明作品、自身
// 归属作品键跳过、两处计数各算一次）、创建哈希面（说明成员剔除对两类通用、
// 双身份成员在其归属作品里照常导入）、聚合段产出的说明成员与纯说明文件行为
// 不变（只在归属/键集作品里是说明、不导入、内容按键集流动）、同规则双身份
// 在兄弟作品里的呈现。
package main

import (
	"reflect"
	"testing"

	contract "github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// dualRoleContentDecl 构造内容来源声明（描述维度）。
func dualRoleContentDecl(value string) SnapDecl {
	return SnapDecl{Dimension: string(DimDescription), Value: value, Source: string(SourceContent)}
}

// TestDualRoleCrossRuleDualIdentityContentFlow 跨规则双身份的内容流向锚：
// 带轨道角色的成员（图文作品正文轨）被映射规则认领为内容源（键集=被说明作
// 品键、不含导入键）——内容声明流向键集内作品与它所属的作品（都给：投影
// 口径键集作品各收一份、载荷口径导入作品照收）；导入键已在键集内的同规则
// 双身份成员（字幕轨兼绑定）不加键——两口径各作品恰一份（不重复追加）。
func TestDualRoleCrossRuleDualIdentityContentFlow(t *testing.T) {
	articleKey := "f:图文/x.txt"
	snap := &RecognitionSnapshot{Files: []SnapFile{
		{RelPath: "图文/x.txt", FileName: "x.txt", DirRelKey: "图文", State: snapStateIdentified,
			Final:        []SnapDecl{dualRoleContentDecl("手记正文整段")},
			AggWorkKey:   articleKey,
			AggTrackRole: sdkdto.StoreRoleDocument, AggWorkType: sdkdto.ResourceTypeArticle,
			FanoutWorkKeys: []string{"f:画/001.png"}},
	}}
	// 都给：投影口径收键集内被说明作品；导入作品=自身主导位（归属键对位自
	// 身路径）不双收。
	proj := workContentDeclsByWork(snap)
	if len(proj["f:画/001.png"]) != 1 || proj["f:画/001.png"][0].Value != "手记正文整段" {
		t.Fatalf("投影口径应收被说明作品的说明内容: %+v", proj)
	}
	if len(proj[articleKey]) != 0 {
		t.Fatalf("投影口径下导入作品是自身主导位不应双收: %+v", proj)
	}
	payload := workPayloadContentDeclsByWork(snap)
	if len(payload["f:画/001.png"]) != 1 || len(payload[articleKey]) != 1 ||
		payload[articleKey][0].Value != "手记正文整段" {
		t.Fatalf("载荷口径应键集与导入作品各收一份（都给）: %+v", payload)
	}
	if payload["f:画/001.png"][0].OriginName != "x.txt" {
		t.Fatalf("内容声明应携来源成员文件名: %+v", payload["f:画/001.png"])
	}

	// 导入键已在键集内：同规则双身份（字幕轨兼绑定，键集含导入键）不加键
	// ——两口径下各作品恰一份。
	videoKey := "f:视频/a.mp4"
	snap.Files = append(snap.Files, SnapFile{
		RelPath: "视频/a.zh.srt", FileName: "a.zh.srt", DirRelKey: "视频", State: snapStateIdentified,
		Final:        []SnapDecl{dualRoleContentDecl("字幕组备注整段")},
		AggWorkKey:   videoKey,
		AggTrackRole: contract.StoreTypeSubtitle, AggWorkType: sdkdto.ResourceTypeVideo,
		FanoutWorkKeys: []string{videoKey, "f:视频/b.mp4"},
	})
	proj = workContentDeclsByWork(snap)
	if len(proj[videoKey]) != 1 || len(proj["f:视频/b.mp4"]) != 1 {
		t.Fatalf("键集含导入键时两口径各作品恰一份（不重复加）: %+v", proj)
	}
	payload = workPayloadContentDeclsByWork(snap)
	if len(payload[videoKey]) != 1 || len(payload["f:视频/b.mp4"]) != 1 {
		t.Fatalf("载荷口径下键集含导入键不应重复收: %+v", payload)
	}
}

// TestDualRoleSecondPassNoDuplicateAndCounts 选择域第二遍锚：说明成员按成员
// 关系落点并入说明作品——双身份成员在归属作品成员表恰一次（自身归属键跳
// 过、不重复追加）、在被说明作品里带说明计数；纯说明文件不独立成件、逐件
// 目标作品各计说明×1；键集指向已不在快照的作品键静默跳过。
func TestDualRoleSecondPassNoDuplicateAndCounts(t *testing.T) {
	articleKey := "f:图文/x.txt"
	videoKey := "f:视频/a.mp4"
	snap := &RecognitionSnapshot{Files: []SnapFile{
		{RelPath: "图文/x.txt", FileName: "x.txt", DirRelKey: "图文", State: snapStateIdentified,
			AggWorkKey: articleKey, AggTrackRole: sdkdto.StoreRoleDocument, AggWorkType: sdkdto.ResourceTypeArticle,
			FanoutWorkKeys: []string{"f:画/001.png", "f:幽灵/ghost.jpg"}},
		{RelPath: "图文/x.jpg", FileName: "x.jpg", DirRelKey: "图文", State: snapStatePlain,
			AggWorkKey: articleKey, AggTrackRole: contract.StoreTypeImage, AggWorkType: sdkdto.ResourceTypeArticle},
		{RelPath: "画/001.png", FileName: "001.png", DirRelKey: "画", State: snapStatePlain},
		{RelPath: "视频/a.mp4", FileName: "a.mp4", DirRelKey: "视频", State: snapStateIdentified,
			AggWorkKey: videoKey, AggTrackRole: sdkdto.StoreRoleVideoMain, AggWorkType: sdkdto.ResourceTypeVideo},
		{RelPath: "视频/a.zh.srt", FileName: "a.zh.srt", DirRelKey: "视频", State: snapStatePlain,
			AggWorkKey: videoKey, AggTrackRole: contract.StoreTypeSubtitle, AggWorkType: sdkdto.ResourceTypeVideo,
			FanoutWorkKeys: []string{videoKey, "f:视频/b.mp4"}},
		{RelPath: "视频/b.mp4", FileName: "b.mp4", DirRelKey: "视频", State: snapStateIdentified,
			AggWorkKey: "f:视频/b.mp4", AggTrackRole: sdkdto.StoreRoleVideoMain, AggWorkType: sdkdto.ResourceTypeVideo},
	}}
	domain := DeriveWorkDomain(snap, nil)

	// 归属作品成员表：双身份成员恰一次（无重复追加）、零说明计数。
	article := domain.Work(articleKey)
	if article == nil || !reflect.DeepEqual(article.Files, []string{"图文/x.txt", "图文/x.jpg"}) ||
		article.CompanionCount != 0 {
		t.Fatalf("归属作品成员表应双轨各一次且零说明计数: %+v", article)
	}
	video := domain.Work(videoKey)
	if video == nil || !reflect.DeepEqual(video.Files, []string{"视频/a.mp4", "视频/a.zh.srt"}) ||
		video.CompanionCount != 0 {
		t.Fatalf("导入作品成员表应双轨各一次且零说明计数: %+v", video)
	}
	// 被说明作品：说明成员在末位一次、说明计数 1；幽灵键静默跳过（无此作品、
	// 不产件）。
	png := domain.Work("f:画/001.png")
	if png == nil || !reflect.DeepEqual(png.Files, []string{"画/001.png", "图文/x.txt"}) ||
		png.CompanionCount != 1 {
		t.Fatalf("被说明作品应含说明成员一次且计数 1: %+v", png)
	}
	brother := domain.Work("f:视频/b.mp4")
	if brother == nil || !reflect.DeepEqual(brother.Files, []string{"视频/b.mp4", "视频/a.zh.srt"}) ||
		brother.CompanionCount != 1 {
		t.Fatalf("同规则双身份的兄弟作品应含说明成员一次且计数 1: %+v", brother)
	}
	if domain.Work("f:幽灵/ghost.jpg") != nil {
		t.Fatalf("幽灵键不应产生作品: %+v", domain.Works)
	}
}

// TestDualRoleCreateFaceKeepsImportWorkMember 创建哈希面锚：双身份成员在其
// 归属作品的哈希面照常保留（轨道清单与集序素材含它），在被说明作品的哈希
// 面剔除（文件本体只随归属作品导入）；并用形态说明成员在归属作品哈希面剔除
// 的既有行为不变。
func TestDualRoleCreateFaceKeepsImportWorkMember(t *testing.T) {
	articleKey := "f:图文/x.txt"
	videoKey := "f:视频/a.mp4"
	snap := &RecognitionSnapshot{Files: []SnapFile{
		{RelPath: "图文/x.txt", FileName: "x.txt", DirRelKey: "图文", State: snapStateIdentified,
			AggWorkKey: articleKey, AggTrackRole: sdkdto.StoreRoleDocument, AggWorkType: sdkdto.ResourceTypeArticle,
			FanoutWorkKeys: []string{"f:画/001.png"}},
		{RelPath: "图文/x.jpg", FileName: "x.jpg", DirRelKey: "图文", State: snapStatePlain,
			AggWorkKey: articleKey, AggTrackRole: contract.StoreTypeImage, AggWorkType: sdkdto.ResourceTypeArticle},
		{RelPath: "画/001.png", FileName: "001.png", DirRelKey: "画", State: snapStatePlain},
		{RelPath: "视频/a.mp4", FileName: "a.mp4", DirRelKey: "视频", State: snapStateIdentified,
			AggWorkKey: videoKey, AggTrackRole: sdkdto.StoreRoleVideoMain, AggWorkType: sdkdto.ResourceTypeVideo},
		{RelPath: "视频/a.nfo", FileName: "a.nfo", DirRelKey: "视频", State: snapStatePlain,
			Final:        []SnapDecl{dualRoleContentDecl("本片简介整段")},
			AggWorkKey:   videoKey, AggWorkType: sdkdto.ResourceTypeVideo, AggCompanion: true,
			FanoutWorkKeys: []string{videoKey}},
	}}
	fileByPath := make(map[string]*SnapFile, len(snap.Files))
	for i := range snap.Files {
		fileByPath[snap.Files[i].RelPath] = &snap.Files[i]
	}
	works := DeriveWorkDomain(snap, nil).Works
	byID := make(map[string]*SelectableWork, len(works))
	for _, w := range works {
		byID[w.WorkID] = w
	}
	articleFace := workHashFaceOf(fileByPath, byID[articleKey])
	if !reflect.DeepEqual(articleFace.Files, []string{"图文/x.txt", "图文/x.jpg"}) {
		t.Fatalf("归属作品哈希面应保留双身份成员: %+v", articleFace.Files)
	}
	pngFace := workHashFaceOf(fileByPath, byID["f:画/001.png"])
	if !reflect.DeepEqual(pngFace.Files, []string{"画/001.png"}) {
		t.Fatalf("被说明作品哈希面应剔除说明成员: %+v", pngFace.Files)
	}
	videoFace := workHashFaceOf(fileByPath, byID[videoKey])
	if !reflect.DeepEqual(videoFace.Files, []string{"视频/a.mp4"}) {
		t.Fatalf("并用说明成员在归属作品哈希面的剔除应不变: %+v", videoFace.Files)
	}
}

// TestDualRoleAggregateSegmentCompanionUnchanged 聚合段产出的说明成员行为
// 不变锚：并用形态说明成员（无轨、带说明标记）只在归属作品里是说明（兄弟
// 作品不因内容流动把它列进成员表）、创建哈希面剔除的判定随落点函数走、
// 内容按键集流向兄弟作品（内容面与成员面分离）。
func TestDualRoleAggregateSegmentCompanionUnchanged(t *testing.T) {
	videoKey := "f:视频/a.mp4"
	snap := &RecognitionSnapshot{Files: []SnapFile{
		{RelPath: "视频/a.mp4", FileName: "a.mp4", DirRelKey: "视频", State: snapStateIdentified,
			AggWorkKey: videoKey, AggTrackRole: sdkdto.StoreRoleVideoMain, AggWorkType: sdkdto.ResourceTypeVideo},
		{RelPath: "视频/a.nfo", FileName: "a.nfo", DirRelKey: "视频", State: snapStatePlain,
			Final:        []SnapDecl{dualRoleContentDecl("本片简介整段")},
			AggWorkKey:   videoKey, AggCompanion: true,
			FanoutWorkKeys: []string{videoKey, "f:图/b.png"}},
		{RelPath: "图/b.png", FileName: "b.png", DirRelKey: "图", State: snapStatePlain},
	}}
	domain := DeriveWorkDomain(snap, nil)
	if len(domain.Works) != 2 {
		t.Fatalf("应共 2 件作品（说明成员不独立成件、不另列兄弟作品）: %+v", domain.Works)
	}
	video := domain.Work(videoKey)
	if video == nil || !reflect.DeepEqual(video.Files, []string{"视频/a.mp4", "视频/a.nfo"}) ||
		video.CompanionCount != 1 {
		t.Fatalf("归属作品成员表应含说明成员且计数 1: %+v", video)
	}
	brother := domain.Work("f:图/b.png")
	if brother == nil || !reflect.DeepEqual(brother.Files, []string{"图/b.png"}) ||
		brother.CompanionCount != 0 {
		t.Fatalf("兄弟作品成员表不应列出聚合段说明成员: %+v", brother)
	}
	// 内容面：键集内每件作品各收一份（归属作品+兄弟作品）。
	proj := workContentDeclsByWork(snap)
	if len(proj[videoKey]) != 1 || len(proj["f:图/b.png"]) != 1 {
		t.Fatalf("说明成员内容应按键集流向两件作品: %+v", proj)
	}
}

// TestDualRolePureCompanionUnchanged 纯说明文件行为不变锚：扇出面元数据源
// （无归属、说明标记为真）不独立成件、在键集内每件作品里是说明（各计一次）、
// 不在创建哈希面、内容流向键集全部作品、目标作品结论不受扰。
func TestDualRolePureCompanionUnchanged(t *testing.T) {
	snap := &RecognitionSnapshot{Files: []SnapFile{
		{RelPath: "图/a.png", FileName: "a.png", DirRelKey: "图", State: snapStatePlain},
		{RelPath: "图/b.png", FileName: "b.png", DirRelKey: "图", State: snapStatePlain},
		{RelPath: "说明/注.txt", FileName: "注.txt", DirRelKey: "说明", State: snapStatePlain,
			Final:        []SnapDecl{dualRoleContentDecl("注解整段")},
			AggCompanion: true,
			FanoutWorkKeys: []string{"f:图/a.png", "f:图/b.png"}},
	}}
	domain := DeriveWorkDomain(snap, nil)
	if len(domain.Works) != 2 {
		t.Fatalf("纯说明文件不应独立成件（应共 2 件目标作品）: %+v", domain.Works)
	}
	for _, key := range []string{"f:图/a.png", "f:图/b.png"} {
		work := domain.Work(key)
		if work == nil || !reflect.DeepEqual(work.Files, []string{key[len("f:"):], "说明/注.txt"}) ||
			work.CompanionCount != 1 {
			t.Fatalf("目标作品 %s 应含说明成员一次且计数 1: %+v", key, work)
		}
	}
	proj := workContentDeclsByWork(snap)
	if len(proj["f:图/a.png"]) != 1 || len(proj["f:图/b.png"]) != 1 {
		t.Fatalf("纯说明文件内容应流向键集全部作品: %+v", proj)
	}
}

// TestDualRoleSameRuleDualSiblingPlacement 同规则双身份的兄弟作品呈现锚：
// 并用形态下字幕轨兼内容绑定的成员在兄弟视频作品的成员表里是说明（带计数）、
// 归属作品成员表不重复、兄弟作品创建哈希面剔除（文件本体不随兄弟作品导入）、
// 内容声明在兄弟作品照常承载。
func TestDualRoleSameRuleDualSiblingPlacement(t *testing.T) {
	videoKey := "f:视频/a.mp4"
	brotherKey := "f:视频/b.mp4"
	snap := &RecognitionSnapshot{Files: []SnapFile{
		{RelPath: "视频/a.mp4", FileName: "a.mp4", DirRelKey: "视频", State: snapStateIdentified,
			AggWorkKey: videoKey, AggTrackRole: sdkdto.StoreRoleVideoMain, AggWorkType: sdkdto.ResourceTypeVideo},
		{RelPath: "视频/a.zh.srt", FileName: "a.zh.srt", DirRelKey: "视频", State: snapStateIdentified,
			Final:        []SnapDecl{dualRoleContentDecl("字幕组备注整段")},
			AggWorkKey:   videoKey, AggTrackRole: contract.StoreTypeSubtitle, AggWorkType: sdkdto.ResourceTypeVideo,
			FanoutWorkKeys: []string{videoKey, brotherKey}},
		{RelPath: "视频/b.mp4", FileName: "b.mp4", DirRelKey: "视频", State: snapStateIdentified,
			AggWorkKey: brotherKey, AggTrackRole: sdkdto.StoreRoleVideoMain, AggWorkType: sdkdto.ResourceTypeVideo},
	}}
	fileByPath := make(map[string]*SnapFile, len(snap.Files))
	for i := range snap.Files {
		fileByPath[snap.Files[i].RelPath] = &snap.Files[i]
	}
	works := DeriveWorkDomain(snap, nil).Works
	byID := make(map[string]*SelectableWork, len(works))
	for _, w := range works {
		byID[w.WorkID] = w
	}
	video := byID[videoKey]
	if video == nil || !reflect.DeepEqual(video.Files, []string{"视频/a.mp4", "视频/a.zh.srt"}) ||
		video.CompanionCount != 0 {
		t.Fatalf("归属作品成员表应双轨各一次且零说明计数: %+v", video)
	}
	brother := byID[brotherKey]
	if brother == nil || !reflect.DeepEqual(brother.Files, []string{"视频/b.mp4", "视频/a.zh.srt"}) ||
		brother.CompanionCount != 1 {
		t.Fatalf("兄弟作品成员表应含说明成员一次且计数 1: %+v", brother)
	}
	brotherFace := workHashFaceOf(fileByPath, brother)
	if !reflect.DeepEqual(brotherFace.Files, []string{"视频/b.mp4"}) {
		t.Fatalf("兄弟作品哈希面应剔除双身份成员（不随兄弟作品导入）: %+v", brotherFace.Files)
	}
	videoFace := workHashFaceOf(fileByPath, video)
	if !reflect.DeepEqual(videoFace.Files, []string{"视频/a.mp4", "视频/a.zh.srt"}) {
		t.Fatalf("归属作品哈希面应保留双身份成员: %+v", videoFace.Files)
	}
	proj := workContentDeclsByWork(snap)
	if len(proj[brotherKey]) != 1 || proj[brotherKey][0].OriginName != "a.zh.srt" {
		t.Fatalf("兄弟作品应承载字幕轨的内容声明: %+v", proj)
	}
}
