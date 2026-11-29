package main

import (
	"path/filepath"
	"strings"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 单文件作品范围表（多文件结构性匹配独立成层方案·决策7/8 数据化）——
//
// 今天的缺省表由两个写死的函数承载（扩展名→类型、类型→主角色）；本表改为
// 按类型的数据：类型、主角色、扩展名集合，取值=立项简档第 6 节。创建时的
// 类型与执行时的主角色都改读此表（classifyResourceType / mainStoreRole）。
// 判据：内置类型里必含角色只有一个、其余角色都可缺的，才有单文件形态；
// unknown 类型没有角色约束、自定义类型不进表（决策8），两者都视为范围外
// ——范围外且未被用户规则纳入的文件不生成任务。

// singleFileWorkScopeRow 单文件作品范围表的一行：资源类型 + 主资源角色 +
// 扩展名集合（小写、含点号）。
type singleFileWorkScopeRow struct {
	resourceType string
	mainRole     string
	extensions   map[string]bool
}

// singleFileWorkScope 单文件作品范围表（行序=类型清单序，查找按行序首个命中）。
// 与今天相比的三处变化（决策8）：
//   - 图片按主程序 image 规约格式清单收：.bmp/.tiff/.tif 不再自动成作品；
//   - 视频保留既有 12 种扩展名（与 thumbnail.go 的 videoExtensions 同源复用）；
//   - .md 归专栏（article）正文——从 unknown 类型改为专栏的单文件作品。
var singleFileWorkScope = []singleFileWorkScopeRow{
	{sdkdto.ResourceTypeImage, sdkdto.StoreRoleImage, map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
	}},
	{sdkdto.ResourceTypeVideo, sdkdto.StoreRoleVideoMain, videoExtensions},
	{sdkdto.ResourceTypeAudio, sdkdto.StoreRoleAudioMain, map[string]bool{
		".mp3": true, ".m4a": true, ".aac": true, ".flac": true, ".wav": true, ".ogg": true,
	}},
	{sdkdto.ResourceTypeDocument, sdkdto.StoreRoleDocument, map[string]bool{
		".pdf": true, ".docx": true, ".doc": true, ".txt": true, ".rtf": true,
	}},
	{sdkdto.ResourceTypeArticle, sdkdto.StoreRoleDocument, map[string]bool{
		".md": true,
	}},
}

// singleFileScopeOfExt 查单文件作品范围表：扩展名（小写、含点号）→ 表行。
// 不在册返回 false——范围外文件不生成任务（unknown 兜底随之消失）。
func singleFileScopeOfExt(ext string) (singleFileWorkScopeRow, bool) {
	if ext == "" {
		return singleFileWorkScopeRow{}, false
	}
	for _, row := range singleFileWorkScope {
		if row.extensions[ext] {
			return row, true
		}
	}
	return singleFileWorkScopeRow{}, false
}

// singleFileScopeOfName 按文件名查单文件作品范围表（扩展名口径与
// classifyResourceType 一致：小写、取自文件名）。
func singleFileScopeOfName(fileName string) (singleFileWorkScopeRow, bool) {
	return singleFileScopeOfExt(strings.ToLower(filepath.Ext(fileName)))
}

// classifyResourceType 按文件扩展名分派单文件作品范围表的资源类型；范围外
// 扩展名返回 unknown（unknown 类型不再产出作品，调用方按范围表判断）。
// 视频行与 thumbnail.go 的 videoExtensions 同源（表内直接复用），类型识别与
// 缩略图分派保持一致。
func classifyResourceType(fullPath string) string {
	if row, ok := singleFileScopeOfExt(strings.ToLower(filepath.Ext(fullPath))); ok {
		return row.resourceType
	}
	return sdkdto.ResourceTypeUnknown
}

// mainStoreRole 返回资源类型对应的主资源 store role（单文件作品范围表读出）。
// 表外类型返回空串——旧「unknown→image」兜底随决策7 退役：范围外文件不再
// 生成任务，不再存成 image 角色。
func mainStoreRole(resourceType string) string {
	for _, row := range singleFileWorkScope {
		if row.resourceType == resourceType {
			return row.mainRole
		}
	}
	return ""
}
