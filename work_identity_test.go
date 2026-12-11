// 本地作品身份（lp1-）测试：摘要格式与字段敏感（NUL 分隔、来源类型参与）、
// 卷 GUID/UNC 路径形态拆解、同源文件稳定与同内容异路径互异（验收1/2 的插件
// 断言）、身份失败定位源文件且不产生备用 ID（验收7 的错误路径）、载荷版本规则
// （v8 缺 ID 拒绝、旧载荷走旧 ID、更高版本载荷拒绝——旧版本插件拒绝新版载荷）、
// 同内容两件同批创建各得独立路径型身份且内容哈希保留（验收1 的创建流锚）。
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// TestWorkIdentityDigestFormatAndFields 摘要格式与字段敏感：lp1- 前缀 + 64 位
// 小写十六进制；同输入同 ID；身份字段值/字段序/来源类型任一变化即 ID 变化；
// 字段以 NUL 分隔（含 NUL 的单字段与双字段拆分不互撞）。
func TestWorkIdentityDigestFormatAndFields(t *testing.T) {
	id := workIdentityDigest(workIdentityOriginVolume, "guid-a", `\dir\file.png`)
	if !strings.HasPrefix(id, workIdentityPrefix) {
		t.Fatalf("身份应带 %q 前缀，实得 %q", workIdentityPrefix, id)
	}
	hexPart := strings.TrimPrefix(id, workIdentityPrefix)
	if len(hexPart) != 64 {
		t.Fatalf("摘要应为 64 位十六进制，实得 %d 位: %q", len(hexPart), hexPart)
	}
	for _, r := range hexPart {
		if !(r >= '0' && r <= '9') && !(r >= 'a' && r <= 'f') {
			t.Fatalf("摘要应为小写十六进制，出现 %q: %q", r, hexPart)
		}
	}
	if again := workIdentityDigest(workIdentityOriginVolume, "guid-a", `\dir\file.png`); again != id {
		t.Fatalf("同输入应得同 ID: %q ≠ %q", id, again)
	}
	if v := workIdentityDigest(workIdentityOriginVolume, "guid-a", `\dir\other.png`); v == id {
		t.Fatalf("身份字段变化应得异 ID（同卷不同路径），实得同 %q", id)
	}
	if v := workIdentityDigest(workIdentityOriginVolume, "guid-b", `\dir\file.png`); v == id {
		t.Fatalf("卷 GUID 变化应得异 ID（同路径异卷），实得同 %q", id)
	}
	if v := workIdentityDigest(workIdentityOriginVolume, `\dir\file.png`, "guid-a"); v == id {
		t.Fatalf("字段序变化应得异 ID（NUL 分隔有序串接），实得同 %q", id)
	}
	if v := workIdentityDigest(workIdentityOriginUNC, "srv/share", `\dir\file.png`); v == id {
		t.Fatalf("来源类型变化应得异 ID（独立来源域），实得同 %q", id)
	}
	// NUL 分隔的串接有序且无歧义：无 NUL 的单字段串与两字段拆分不互撞
	if v := workIdentityDigest(workIdentityOriginVolume, `guid-a\dir\file.png`); v == id {
		t.Fatalf("单字段串与双字段拆分应得异 ID（NUL 分隔），实得同 %q", id)
	}
}

// TestWorkIdentityPathParsers 卷 GUID/UNC 路径形态拆解：GUID 段大小写归一为
// 小写、卷内路径保留系统返回写法；非卷 GUID 形态（盘符/UNC/残缺）不误判；
// UNC 两种设备形态统一为 server\share\rest。
func TestWorkIdentityPathParsers(t *testing.T) {
	guid, inVol, ok := splitVolumeGUIDPath(`\\?\Volume{AbCd-1234Ef}\dir\File.png`)
	if !ok {
		t.Fatalf("卷 GUID 形态应可拆解")
	}
	if guid != "abcd-1234ef" {
		t.Fatalf("GUID 应归一为小写，实得 %q", guid)
	}
	if inVol != `\dir\File.png` {
		t.Fatalf("卷内路径应保留系统返回写法，实得 %q", inVol)
	}
	for _, p := range []string{`C:\dir\file.png`, `\\?\UNC\srv\share\f.png`, `\\srv\share\f.png`, `\\?\Volume{noguid`, `\\?\Volume{}`, ""} {
		if _, _, ok := splitVolumeGUIDPath(p); ok {
			t.Fatalf("非卷 GUID 形态不应误判: %q", p)
		}
	}
	unc, ok := normalizeUNCPath(`\\?\UNC\srv\share\f.png`)
	if !ok || unc != `srv\share\f.png` {
		t.Fatalf(`设备命名空间 UNC 应归一为 srv\share\f.png，实得 %q (ok=%v)`, unc, ok)
	}
	unc2, ok := normalizeUNCPath(`\\srv\share\f.png`)
	if !ok || unc2 != unc {
		t.Fatalf("显式 UNC 应与设备形态归一为同一值: %q ≠ %q", unc2, unc)
	}
	for _, p := range []string{`C:\x.png`, `\\?\Volume{g}\x.png`, `\\?\C:\x.png`, ""} {
		if _, ok := normalizeUNCPath(p); ok {
			t.Fatalf("非 UNC 形态不应误判: %q", p)
		}
	}
}

// TestLocalWorkIdentityOfStableAndDistinct 平台身份函数的稳定与互异：同源文件
// 重复解析同 ID（重复扫描/应用重启同 ID——验收2）；同内容不同名、不同目录同名
// 同内容各有自己的 ID（验收1/2）；ID 恒为 lp1- 形态且与内容哈希无关。
func TestLocalWorkIdentityOfStableAndDistinct(t *testing.T) {
	dir := t.TempDir()
	p1 := writeFile(t, filepath.Join(dir, "b01.png"), "same-bytes")
	p2 := writeFile(t, filepath.Join(dir, "b01.pnf"), "same-bytes")
	if err := os.MkdirAll(filepath.Join(dir, "另一卷内"), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	p3 := writeFile(t, filepath.Join(dir, "另一卷内", "b01.png"), "same-bytes")

	id1, err := resolveLocalWorkID(p1)
	if err != nil {
		t.Fatalf("解析身份失败: %v", err)
	}
	if !strings.HasPrefix(id1, workIdentityPrefix) {
		t.Fatalf("本地身份应带 %q 前缀，实得 %q", workIdentityPrefix, id1)
	}
	if again, err := resolveLocalWorkID(p1); err != nil || again != id1 {
		t.Fatalf("同源文件重复解析应同 ID（验收2）：%q vs %q err=%v", id1, again, err)
	}
	id2, err := resolveLocalWorkID(p2)
	if err != nil {
		t.Fatalf("解析身份失败: %v", err)
	}
	if id2 == id1 {
		t.Fatalf("仅文件名末字符不同的文件应各有独立 ID，实得同 %q", id1)
	}
	key1, err := workIdentityCompareKey(p1)
	if err != nil {
		t.Fatalf("解析第一个文件的比较键失败: %v", err)
	}
	key2, err := workIdentityCompareKey(p2)
	if err != nil {
		t.Fatalf("解析第二个文件的比较键失败: %v", err)
	}
	if key1 == key2 {
		t.Fatal("仅文件名末字符不同的文件应各有独立比较键")
	}
	id3, err := resolveLocalWorkID(p3)
	if err != nil {
		t.Fatalf("解析身份失败: %v", err)
	}
	if id3 == id1 || id3 == id2 {
		t.Fatalf("不同目录的同名同内容文件应各有独立 ID（验收2），实得 %q/%q/%q", id1, id2, id3)
	}
}

// TestLocalWorkIdentitySameTargetViaSymlink 两个本地符号链接指向同一实际路径时
// 同 ID（验收7 的 Windows 卷身份锚；非 Windows 平台按绝对路径身份，不做此断言；
// Windows 创建符号链接需管理员或开发者模式，环境不支持时跳过）。
func TestLocalWorkIdentitySameTargetViaSymlink(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("符号链接同 ID 断言为 Windows 卷身份语义")
	}
	dir := t.TempDir()
	target := writeFile(t, filepath.Join(dir, "实际.png"), "target-bytes")
	link := filepath.Join(dir, "链接.png")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("环境不支持创建符号链接: %v", err)
	}
	idTarget, err := resolveLocalWorkID(target)
	if err != nil {
		t.Fatalf("解析实际文件身份失败: %v", err)
	}
	idLink, err := resolveLocalWorkID(link)
	if err != nil {
		t.Fatalf("解析链接身份失败: %v", err)
	}
	if idTarget != idLink {
		t.Fatalf("指向同一实际路径的符号链接应同 ID（验收7）: %q ≠ %q", idTarget, idLink)
	}
}

// TestLocalWorkIdentityFailureReportsSourcePath 身份不可识别的错误路径：不产生
// 备用 ID（无 lp1- 值），错误定位到源文件（验收7 的「模拟查询错误需定位源文件」
// 插件面——真实卷 GUID/网络权限错误的注入归阶段2 实测）。
func TestLocalWorkIdentityFailureReportsSourcePath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "缺席.png")
	id, err := resolveLocalWorkID(missing)
	if err == nil {
		t.Fatalf("源文件不可识别应报错，实得 ID %q", id)
	}
	if id != "" {
		t.Fatalf("失败路径不得产生备用 ID，实得 %q", id)
	}
	if !strings.Contains(err.Error(), missing) {
		t.Fatalf("错误应定位到源文件 %q，实得 %v", missing, err)
	}
}

// TestPluginDataVersionGateRejectsNewerPayload 载荷版本门：当前版本与旧数据放行、
// 高于当前支持版本拒绝（旧版本插件拒绝新版载荷——降级防护的既有契约锚定）。
func TestPluginDataVersionGateRejectsNewerPayload(t *testing.T) {
	if err := checkPluginDataVersion(currentPluginDataVersion); err != nil {
		t.Fatalf("当前版本载荷应放行: %v", err)
	}
	if err := checkPluginDataVersion(0); err != nil {
		t.Fatalf("旧数据（版本 0）应放行: %v", err)
	}
	if err := checkPluginDataVersion(currentPluginDataVersion + 1); err == nil {
		t.Fatalf("高于当前支持版本的载荷应拒绝（旧版本插件拒绝新版载荷）")
	}
}

// TestCreateWorkInfoPayloadWorkIDVersionRules 载荷 → 作品 ID 的版本规则（作品
// 应答面）：v8 起执行期从载荷读取创建时确定的 ID（缺失=无效载荷拒绝执行）；旧
// 版本载荷按旧规则解释——真实域=页级作品 ID、local=文件内容哈希（旧任务恢复
// 沿用旧 ID）。
func TestCreateWorkInfoPayloadWorkIDVersionRules(t *testing.T) {
	h := &LocalImportWorkFetcher{}

	// v8 local：应答取载荷作品 ID（与内容哈希解耦）
	v8 := `{"schemaVersion":8,"fullPath":"C:/lib/photo.png","relPath":"photo.png","hash":"abc123","size":10,"workId":"lp1-aa64"}`
	resp, err := h.CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &v8})
	if err != nil {
		t.Fatalf("v8 载荷 CreateWorkInfo 不应报错: %v", err)
	}
	if resp.Work.SiteWorkId == nil || *resp.Work.SiteWorkId != "lp1-aa64" {
		t.Fatalf("v8 载荷应答应取载荷作品 ID lp1-aa64，实得 %+v", resp.Work.SiteWorkId)
	}

	// v8 真实域：载荷 ID=创建时固化的页级作品 ID，应答同值
	v8Site := `{"schemaVersion":8,"fullPath":"C:/lib/12345678_p0.jpg","relPath":"12345678_p0.jpg","hash":"abc123","size":10,` +
		`"siteKey":"pixiv","siteWorkId":"12345678_p0","workId":"12345678_p0"}`
	resp, err = h.CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &v8Site})
	if err != nil {
		t.Fatalf("v8 真实域载荷 CreateWorkInfo 不应报错: %v", err)
	}
	if resp.Work.SiteWorkId == nil || *resp.Work.SiteWorkId != "12345678_p0" {
		t.Fatalf("v8 真实域载荷应答应取页级作品 ID，实得 %+v", resp.Work.SiteWorkId)
	}

	// v8 载荷缺作品 ID：按无效载荷拒绝（新载荷缺 ID 被拒绝）
	v8Missing := `{"schemaVersion":8,"fullPath":"C:/lib/photo.png","relPath":"photo.png","hash":"abc123","size":10}`
	if _, err := h.CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &v8Missing}); err == nil {
		t.Fatalf("v8 载荷缺作品 ID 应拒绝执行")
	} else if !strings.Contains(err.Error(), "缺少作品 ID") {
		t.Fatalf("拒绝文案应说明缺少作品 ID，实得 %v", err)
	}

	// 旧版本载荷（0/5/7，无 workId）：local 按旧规则=内容哈希（旧任务走旧 ID）
	for _, v := range []int{0, 5, 7} {
		pd := `{"schemaVersion":` + itoa(v) + `,"fullPath":"C:/lib/photo.png","relPath":"photo.png","hash":"legacyhash","size":10}`
		resp, err := h.CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &pd})
		if err != nil {
			t.Fatalf("旧载荷 schemaVersion=%d 不应报错: %v", v, err)
		}
		if resp.Work.SiteWorkId == nil || *resp.Work.SiteWorkId != "legacyhash" {
			t.Fatalf("旧载荷 schemaVersion=%d 作品身份应维持内容哈希（旧 ID），实得 %+v", v, resp.Work.SiteWorkId)
		}
	}

	// 旧版本载荷真实域：页级作品 ID（既有归属语义）
	v7Site := `{"schemaVersion":7,"fullPath":"C:/lib/12345678_p0.jpg","relPath":"12345678_p0.jpg","hash":"abc123","size":10,` +
		`"siteKey":"pixiv","siteWorkId":"12345678_p0"}`
	resp, err = h.CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &v7Site})
	if err != nil {
		t.Fatalf("旧载荷真实域不应报错: %v", err)
	}
	if resp.Work.SiteWorkId == nil || *resp.Work.SiteWorkId != "12345678_p0" {
		t.Fatalf("旧载荷真实域作品身份应=页级 ID，实得 %+v", resp.Work.SiteWorkId)
	}
}

// TestLocalWorkIdentityCreateSameContentWorks 验收1 的创建流插件断言：
// 同内容两件（样本形态 b01.png/c01.png）同批创建成功、各有独立路径型作品 ID、
// 轨道内容哈希仍相同（内容校验面保留）、载荷固化的 workId 与子行应答同源同值；
// 同夹具换新拉取器再跑一轮（重复扫描/重启形态）ID 逐位不变（验收2）。
func TestLocalWorkIdentityCreateSameContentWorks(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root+"/画集/b01.png", "same-bytes")
	writeTestFile(t, root+"/画集/c01.png", "same-bytes")
	works := []*SelectableWork{
		{WorkID: "f:画集/b01.png", DirRelKey: "画集", Files: []string{"画集/b01.png"}},
		{WorkID: "f:画集/c01.png", DirRelKey: "画集", Files: []string{"画集/c01.png"}},
	}
	sess := &WorkbenchSession{Snapshot: &RecognitionSnapshot{}}
	newFetcher := func() *LocalImportWorkFetcher {
		m := NewSessionManagerWithStore(nil, nil, newFakeSessionStore())
		return &LocalImportWorkFetcher{sessions: m, ctx: stubPluginCtx{kv: make(map[string]string)}}
	}

	childrenOf := func(h *LocalImportWorkFetcher) []*sdkdto.TaskCreateChildResponse {
		t.Helper()
		resps := emittedTasks(collectEmitted(t, h, root, sess, works, "同内容批次"))
		if len(resps) != 1 || len(resps[0].Children) != 2 {
			t.Fatalf("同内容两件应同批创建为单父两子行，实得 %+v", resps)
		}
		return resps[0].Children
	}

	children := childrenOf(newFetcher())
	ids := make([]string, 0, 2)
	for _, child := range children {
		var fp FilePluginData
		if err := json.Unmarshal([]byte(child.PluginData), &fp); err != nil {
			t.Fatalf("解析子行 PluginData 失败: %v", err)
		}
		if !strings.HasPrefix(child.SiteWorkId, workIdentityPrefix) {
			t.Fatalf("子行身份应为 lp1- 路径型 ID，实得 %q", child.SiteWorkId)
		}
		if fp.WorkID != child.SiteWorkId {
			t.Fatalf("载荷 workId 应与子行应答同源同值: %q ≠ %q", fp.WorkID, child.SiteWorkId)
		}
		if fp.Hash == "" {
			t.Fatalf("内容哈希应保留为校验面（%s）", child.TaskName)
		}
		ids = append(ids, child.SiteWorkId)
	}
	if ids[0] == ids[1] {
		t.Fatalf("同内容两件应各有独立作品 ID（验收1），实得同 %q", ids[0])
	}
	if children[0].SiteKey != "" || children[1].SiteKey != "" {
		t.Fatalf("local 回退子行归属键应留空，实得 %q/%q", children[0].SiteKey, children[1].SiteKey)
	}

	// 重复扫描/重启同 ID：新拉取器对同夹具再产一轮，身份逐位一致（验收2）
	children2 := childrenOf(newFetcher())
	for i, child := range children2 {
		if child.SiteWorkId != ids[i] {
			t.Fatalf("重复创建应沿用同一路径型 ID（验收2）: %s %q ≠ %q", child.TaskName, child.SiteWorkId, ids[i])
		}
	}
}
