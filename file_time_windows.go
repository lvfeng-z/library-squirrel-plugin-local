// 文件创建时间读取（Windows）：作品级站点上传时间＝成员文件创建时间的最小值
// （CE·决策2），扫描相一次取齐。
package main

import (
	"os"
	"syscall"
)

// fileCreatedTimeNano 返回文件创建时间的 UnixNano；属性形态不符或读不到返回 0
// （调用方按 0 值处理，不参与上传时间取最小）。
func fileCreatedTimeNano(fi os.FileInfo) int64 {
	if fi == nil {
		return 0
	}
	data, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data == nil {
		return 0
	}
	return data.CreationTime.Nanoseconds()
}
