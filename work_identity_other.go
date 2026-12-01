//go:build !windows

// 本地作品身份计算的非 Windows 实现（技术方案1）：单独的来源类型 + 规范化绝对
// 路径。卷 GUID/UNC 语义为 Windows 专属，本平台以路径身份保证同路径同 ID。
package main

import (
	"fmt"
	"path/filepath"
)

// localWorkIdentityOf 非 Windows 平台的本地作品身份：规范化绝对路径（绝对化并
// 清理；保留平台大小写语义）+ 平台来源类型。
func localWorkIdentityOf(fullPath string) (string, error) {
	abs, err := filepath.Abs(fullPath)
	if err != nil {
		return "", fmt.Errorf("解析绝对路径失败: %w", err)
	}
	return workIdentityDigest(workIdentityOriginAbs, abs), nil
}
