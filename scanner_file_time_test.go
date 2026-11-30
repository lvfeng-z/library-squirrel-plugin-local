// 文件清单补读创建时间（CE 阶段1）：枚举为每个文件取一次属性、创建/修改时间
// 随 FileEntry 与 ScanFile 带入；读不到创建时间记 0、不报错。
package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

// nilSysFileInfo 文件属性桩：Sys 返回 nil（模拟不提供平台属性数据的 FileInfo）。
type nilSysFileInfo struct{}

func (nilSysFileInfo) Name() string       { return "stub" }
func (nilSysFileInfo) Size() int64        { return 0 }
func (nilSysFileInfo) Mode() os.FileMode  { return 0 }
func (nilSysFileInfo) ModTime() time.Time { return time.Time{} }
func (nilSysFileInfo) IsDir() bool        { return false }
func (nilSysFileInfo) Sys() any           { return nil }

// writeTimeFile 在测试目录下写文件（自动建父目录），供时间读取断言使用。
func writeTimeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
}

// TestScannerEnumerateFileTimes 枚举为每个文件（含子目录与未变目录复用者）带上
// 修改时间与创建时间：修改时间等于 stat 结果；创建时间 Windows 非 0、非
// Windows 恒 0（兜底实现）。
func TestScannerEnumerateFileTimes(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.jpg")
	b := filepath.Join(root, "sub", "b.txt")
	writeTimeFile(t, a, "a")
	writeTimeFile(t, b, "b")

	first, err := NewScanner(root).Enumerate(nil)
	if err != nil {
		t.Fatalf("枚举失败: %v", err)
	}
	if len(first.AllFiles) != 2 || len(first.Files) != 2 {
		t.Fatalf("首轮应枚举两个文件: all=%d files=%d", len(first.AllFiles), len(first.Files))
	}
	for _, rel := range []string{"a.jpg", "sub/b.txt"} {
		entry, ok := timeEntryOf(first.AllFiles, rel)
		if !ok {
			t.Fatalf("全量清单缺少 %q", rel)
		}
		fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("stat %q 失败: %v", rel, err)
		}
		if entry.ModTime != fi.ModTime().UnixNano() {
			t.Fatalf("%q 的修改时间应为 %d（UnixNano），实际 %d", rel, fi.ModTime().UnixNano(), entry.ModTime)
		}
		if runtime.GOOS == "windows" {
			if entry.CreatedTime <= 0 {
				t.Fatalf("%q 的创建时间在 Windows 上应非 0，实际 %d", rel, entry.CreatedTime)
			}
		} else if entry.CreatedTime != 0 {
			t.Fatalf("%q 的创建时间在非 Windows 上应为 0（兜底），实际 %d", rel, entry.CreatedTime)
		}
	}
	// 未变目录跳过求值时，全量清单里的文件仍带时间（创建时间供作品级时间推导）。
	second, err := NewScanner(root).Enumerate(first.DirMtimes)
	if err != nil {
		t.Fatalf("增量枚举失败: %v", err)
	}
	if len(second.Files) != 0 {
		t.Fatalf("未变目录不应重求值，实际 %d 个文件", len(second.Files))
	}
	for _, entry := range second.AllFiles {
		if entry.ModTime == 0 {
			t.Fatalf("增量轮的全量清单仍应带修改时间: %+v", entry)
		}
	}
}

// timeEntryOf 按相对路径在全量清单里找条目。
func timeEntryOf(entries []FileEntry, rel string) (FileEntry, bool) {
	for _, entry := range entries {
		if entry.RelPath == rel {
			return entry, true
		}
	}
	return FileEntry{}, false
}

// TestFileCreatedTimeNanoNilSys 读不到平台属性数据时创建时间记 0、不报错。
func TestFileCreatedTimeNanoNilSys(t *testing.T) {
	if got := fileCreatedTimeNano(nilSysFileInfo{}); got != 0 {
		t.Fatalf("属性形态不符时创建时间应为 0，实际 %d", got)
	}
	if got := fileCreatedTimeNano(nil); got != 0 {
		t.Fatalf("FileInfo 缺席时创建时间应为 0，实际 %d", got)
	}
}

// TestBuildScanFilesCarriesTimes 扫描条目 → 流水线输入时创建/修改时间原样带入，
// 其余字段口径不变。
func TestBuildScanFilesCarriesTimes(t *testing.T) {
	files := []FileEntry{{
		FullPath:    filepath.Join("库", "作者甲", "画集", "a.jpg"),
		RelPath:     "作者甲/画集/a.jpg",
		CreatedTime: 111,
		ModTime:     222,
	}}
	out := buildScanFiles(files)
	if len(out) != 1 {
		t.Fatalf("应产出一个扫描条目，实际 %d", len(out))
	}
	if out[0].CreatedTime != 111 || out[0].ModTime != 222 {
		t.Fatalf("创建/修改时间应原样带入 ScanFile: %+v", out[0])
	}
	if out[0].FileName != "a.jpg" || !reflect.DeepEqual(out[0].DirNames, []string{"作者甲", "画集"}) || out[0].RelPath != "作者甲/画集/a.jpg" {
		t.Fatalf("既有字段口径不应变化: %+v", out[0])
	}
}
