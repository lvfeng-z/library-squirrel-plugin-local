//go:build !windows

// 本地作品身份计算的非 Windows 实现（技术方案1）：单独的来源类型 + 规范化绝对
// 路径。卷 GUID/UNC 语义为 Windows 专属，本平台以路径身份保证同路径同 ID。
package main

import (
	"fmt"
	"path/filepath"
)

// localWorkIdentityFields 非 Windows 平台的身份字段面：规范化绝对路径（绝对化
// 并清理；保留平台大小写语义）+ 平台来源类型。本地作品 ID 与实际身份比较键
// 共用本解析，保证两键同源。
func localWorkIdentityFields(fullPath string) (origin string, fields []string, err error) {
	abs, err := filepath.Abs(fullPath)
	if err != nil {
		return "", nil, fmt.Errorf("解析绝对路径失败: %w", err)
	}
	return workIdentityOriginAbs, []string{abs}, nil
}

// localWorkIdentityOf 非 Windows 平台的本地作品身份（身份字段面的摘要出口）。
func localWorkIdentityOf(fullPath string) (string, error) {
	origin, fields, err := localWorkIdentityFields(fullPath)
	if err != nil {
		return "", err
	}
	return workIdentityDigest(origin, fields...), nil
}
