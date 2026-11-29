// 库级序列群键反查索引（libraryGroupKeyIndex）的单元测试。阶段6 机械修复：旧
// 「聚合段/产出四取值源」三测已随旧通道退役删除；新模型的库级兜底行为（作品集
// 标识的序列群键保留名行内优先、库级群卡键兜底）由 structure_matching_test.go 的
// TestStructureScenario8WorksetWithSeqGroup 承载（决策25 的
// TestStructureNoteIdentityInlineOnly 已随 CF 决策26/27 的说明项标识退役删除），
// 本文件保留索引本身的纯函数断言。
package main

import (
	"reflect"
	"testing"
)

// 归属按成员路径反查群卡键（规则定群与结构群成员同权，含已识别成员——群归属
// 只在群卡）；无分组归属的成员不入索引；空路径/空键不计；nil 索引查询与写入
// 均安全。
func TestGroupingLibraryGroupKeyIndexFromConclusions(t *testing.T) {
	conclusions := []FileConclusion{
		{RelPath: "d/p_01.jpg", Group: &GroupAnalysis{Key: "p"}},
		{RelPath: "d/p_02.jpg", Group: &GroupAnalysis{Key: "p"}},
		{RelPath: "d/q 01.jpg", Group: &GroupAnalysis{Key: "q"}, GroupRuleID: "rule-seq"},
		{RelPath: "d/lone.jpg"},
		{Group: &GroupAnalysis{Key: "空路径不计"}},
	}
	idx := libraryGroupKeysOfConclusions(conclusions)
	want := libraryGroupKeyIndex{
		"d/p_01.jpg": "p",
		"d/p_02.jpg": "p",
		"d/q 01.jpg": "q",
	}
	if !reflect.DeepEqual(idx, want) {
		t.Fatalf("库级群键索引不符：\ngot:  %+v\nwant: %+v", idx, want)
	}
	for rel, key := range want {
		if v, ok := idx.groupKeyOf(rel); !ok || v != key {
			t.Fatalf("成员 %s 的库级群键应为 %q: %q %v", rel, key, v, ok)
		}
	}
	if v, ok := idx.groupKeyOf("d/lone.jpg"); ok {
		t.Fatalf("无分组归属成员不应入索引: %q", v)
	}
	var nilIdx libraryGroupKeyIndex
	nilIdx.put("d/x.jpg", "键") // nil 索引写入静默忽略
	if v, ok := nilIdx.groupKeyOf("d/x.jpg"); ok {
		t.Fatalf("nil 索引不应反查得到键: %q", v)
	}
	empty := libraryGroupKeyIndex{}
	empty.put("", "键")
	empty.put("d/y.jpg", "")
	if len(empty) != 0 {
		t.Fatalf("空路径/空键不应收录: %+v", empty)
	}
}
