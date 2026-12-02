// 本地作品身份计算（localImport 作品 ID 计算策略·技术方案1）：本地作品的 ID 不再
// 取文件内容哈希，改由「来源类型+身份字段」的固定编码 SHA-256 摘要生成（lp1-
// 前缀+小写十六进制）。身份输入：
//   - Windows 本地卷：卷 GUID（GetFinalPathNameByHandleW/VOLUME_NAME_GUID 返回的
//     卷标识，GUID 小写）+ 主导文件在卷内的实际路径（保留系统返回写法）——经已
//     打开文件句柄解析，符号链接入口与实际位置同 ID、盘符变化不影响 ID；
//   - 网络共享：显式 UNC 或映射盘（GetDriveTypeW=DRIVE_REMOTE 经
//     WNetGetUniversalNameW 转换）的规范化远程路径，独立网络来源类型；
//   - 其他平台：单独来源类型 + 规范化绝对路径。
//
// 身份计算失败（卷 GUID 查询失败、盘符类型未知、网络路径无法解析）一律报错并
// 携带源路径，由创建链按失败处理——绝不以盘符或文件哈希生成备用 ID。文件内容
// 仍经扫描期哈希用于传输校验（ExpectedSha256），不参与身份。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// workIdentityPrefix 本地作品身份 ID 的固定前缀
const workIdentityPrefix = "lp1-"

// 本地作品身份的来源类型词汇（进摘要的首字段；新取值=新身份域，只增不改）
const (
	// workIdentityOriginVolume Windows 本地卷（卷 GUID + 卷内实际路径）
	workIdentityOriginVolume = "local-volume"
	// workIdentityOriginUNC 网络共享（显式 UNC 或映射盘转换的规范化远程路径）
	workIdentityOriginUNC = "network-unc"
	// workIdentityOriginAbs 非 Windows 平台的规范化绝对路径
	workIdentityOriginAbs = "platform-abs"
)

// workIdentityDigest 身份摘要：来源类型与身份字段按固定 UTF-8 编码、NUL 字节
// 分隔拼接，SHA-256 后输出 lp1- 前缀加小写十六进制摘要。
func workIdentityDigest(origin string, fields ...string) string {
	parts := make([][]byte, 0, len(fields)+1)
	parts = append(parts, []byte(origin))
	for _, f := range fields {
		parts = append(parts, []byte(f))
	}
	sum := sha256.Sum256(bytes.Join(parts, []byte{0}))
	return workIdentityPrefix + hex.EncodeToString(sum[:])
}

// volumeGUIDPathPrefix 卷 GUID 路径的卷段前缀（GetFinalPathNameByHandleW /
// VOLUME_NAME_GUID 的返回形态 \\?\Volume{GUID}\…）
const volumeGUIDPathPrefix = `\\?\Volume{`

// uncDevicePrefix 设备命名空间的 UNC 前缀（\\?\UNC\server\share\…）
const uncDevicePrefix = `\\?\UNC\`

// splitVolumeGUIDPath 拆解卷 GUID 路径：\\?\Volume{GUID}\卷内路径 →（GUID 小写,
// 卷内路径〔保留系统返回写法〕, true）。非该形态（含空 GUID 段）返回 false。
func splitVolumeGUIDPath(path string) (guid, inVolume string, ok bool) {
	if len(path) <= len(volumeGUIDPathPrefix) || !strings.EqualFold(path[:len(volumeGUIDPathPrefix)], volumeGUIDPathPrefix) {
		return "", "", false
	}
	rest := path[len(volumeGUIDPathPrefix):]
	end := strings.IndexByte(rest, '}')
	if end <= 0 {
		return "", "", false
	}
	return strings.ToLower(rest[:end]), rest[end+1:], true
}

// normalizeUNCPath UNC 路径规范化：\\?\UNC\server\share\rest 与
// \\server\share\rest 两种系统返回形态统一为 server\share\rest（保留系统返回
// 写法——显式 UNC 与映射盘转换结果共用本规则）。非 UNC 形态返回 false。
func normalizeUNCPath(path string) (string, bool) {
	if strings.HasPrefix(path, uncDevicePrefix) {
		return path[len(uncDevicePrefix):], true
	}
	if strings.HasPrefix(path, `\\`) && !strings.HasPrefix(path, `\\?\`) {
		return path[2:], true
	}
	return "", false
}

// resolveLocalWorkID 主导文件 → 本地作品身份 ID（lp1-…）：平台实现见
// work_identity_windows.go / work_identity_other.go。失败包装源文件路径向上报告
// （创建链按失败处理——不产生盘符/哈希备用 ID）。
func resolveLocalWorkID(fullPath string) (string, error) {
	id, err := localWorkIdentityOf(fullPath)
	if err != nil {
		return "", fmt.Errorf("无法识别源文件 %s 的作品身份: %w", fullPath, err)
	}
	return id, nil
}

// workIdentityCompareKey 主导文件的实际身份比较键：与本地作品 ID 同源——同一
// 平台身份解析（卷 GUID＋卷内实际路径 / 规范化 UNC / 平台绝对路径）的预摘要
// 形态（来源类型与身份字段按固定 UTF-8 编码、NUL 分隔串接，不散列）。同一实际
// 文件（符号链接入口、盘符别名）解析出同一比较键，供识别层按实际主导文件归组
// 冲突；解析失败返回错误（调用方保留候选的具体源路径，不造备用键）。
func workIdentityCompareKey(fullPath string) (string, error) {
	origin, fields, err := localWorkIdentityFields(fullPath)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(fields)+1)
	parts = append(parts, origin)
	parts = append(parts, fields...)
	return strings.Join(parts, "\x00"), nil
}

// workIdentityIDsOf 创建链一次/件的身份确定面：规则作品只取主导文件（files 首位）
// 一个身份；逐文件作品逐文件身份（每个文件各自成为一件作品，与发射序对位）。
// 任一必需文件身份不可识别即整件失败（错误定位源文件）。
func workIdentityIDsOf(ruleWork bool, files []FileEntry) ([]string, error) {
	n := len(files)
	if ruleWork && n > 1 {
		n = 1
	}
	ids := make([]string, 0, n)
	for _, f := range files[:n] {
		id, err := resolveLocalWorkID(f.FullPath)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// workIDFinalOf 创建链的最终作品 ID：真实域归属=解析出的页级作品 ID（既有语义，
// 与真实站点下载同键）；local 回退=创建时确定的本地身份（lp1-）。
func workIDFinalOf(attr workAttribution, localWorkID string) string {
	if attr.isReal() {
		return attr.PageWorkID
	}
	return localWorkID
}

// workIDOfPayload 任务载荷 → 作品 ID：当前版本载荷（schemaVersion ≥ 当前支持
// 版本）必须携带创建时确定的站点作品 ID，缺失按无效载荷拒绝执行；旧版本载荷按
// 原规则解释（真实域=页级作品 ID、local=文件内容哈希）——旧任务恢复沿用旧 ID
// 与旧资源目录。
func workIDOfPayload(fp *FilePluginData) (string, error) {
	if fp.SchemaVersion >= currentPluginDataVersion {
		if fp.WorkID == "" {
			return "", fmt.Errorf("任务载荷缺少作品 ID（schemaVersion=%d），按无效载荷拒绝：请恢复新版插件重试或重建任务", fp.SchemaVersion)
		}
		return fp.WorkID, nil
	}
	if fp.hasRealAttribution() {
		return fp.SiteWorkId, nil
	}
	return fp.Hash, nil
}
