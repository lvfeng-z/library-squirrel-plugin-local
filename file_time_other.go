//go:build !windows

// 文件创建时间读取的非 Windows 兜底（插件面向 Windows 发布；本文件仅保跨平台
// 编译，返回 0=读不到创建时间）。
package main

import "os"

// fileCreatedTimeNano 非 Windows 恒返回 0（无创建时间可取；调用方按 0 值处理，
// 不参与上传时间取最小）。
func fileCreatedTimeNano(os.FileInfo) int64 { return 0 }
