package main

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

func TestCondxCompositionMatching(t *testing.T) {
	tests := []struct {
		template, text string
		miss           bool
		want           map[string][]string
	}{
		{`{[{标签}]+}`, `[夜景][插画]`, false, map[string][]string{"tag": {"夜景", "插画"}}},
		{`{[{标签}]+}`, `[夜景] [插画]`, true, nil},
		{`{[{标签}]+;_}`, `[夜景]_[插画]`, false, map[string][]string{"tag": {"夜景", "插画"}}},
		{`{[{标签}]+;_}`, `[夜景]_`, true, nil},
		{`[{{标签}+; }]`, `[夜景 插画]`, false, map[string][]string{"tag": {"夜景", "插画"}}},
		{`[{标签}]`, `[夜景 插画]`, false, map[string][]string{"tag": {"夜景 插画"}}},
		{`{[{标签}]*}作品`, `作品`, false, map[string][]string{}},
		{`{[{作者}]|【{作者}】}-{作者}`, `[青木]-白石`, false, map[string][]string{"author": {"青木"}, "author__2": {"白石"}}},
		{`{[{作者}]|【{作者}】}-{作者}`, `【青木】-白石`, false, map[string][]string{"author": {"青木"}, "author__2": {"白石"}}},
		{`[{作者}]{{-|_}?}{标题}`, `[青木]-雨景`, false, map[string][]string{"author": {"青木"}, "title": {"雨景"}}},
		{`[{作者}]{{-|_}?}{标题}`, `[青木]_雨景`, false, map[string][]string{"author": {"青木"}, "title": {"雨景"}}},
		{`[{作者}]{{-|_}?}{标题}`, `[青木]雨景`, false, map[string][]string{"author": {"青木"}, "title": {"雨景"}}},
		{`{--|-}{标题}`, `--雨景`, false, map[string][]string{"title": {"雨景"}}},
		{`{标题}{--|-}{作者}`, `a-b--c`, false, map[string][]string{"title": {"a"}, "author": {"b--c"}}},
		{`{{标签}+;_}_{标题}`, `a_b_c`, false, map[string][]string{"tag": {"a", "b"}, "title": {"c"}}},
		{`{{[{标签}]+}|{【{标签}】+}}-{标签}`, `【甲】【乙】-丙`, false, map[string][]string{"tag": {"甲", "乙"}, "tag__2": {"丙"}}},
		{`{[{作者}]?}X`, `X`, false, map[string][]string{}},
		{`{[{作者}]?}X`, `[甲]X`, false, map[string][]string{"author": {"甲"}}},
		{`{{标签}+; - }`, `夜-景 - 插画`, false, map[string][]string{"tag": {"夜-景", "插画"}}},
		{`{{标签}+;aa}`, `baaaac`, true, nil},
		{`{[{作者}:{标签}]+}`, `[青木:夜景][白石:插画]`, false, map[string][]string{"author": {"青木", "白石"}, "tag": {"夜景", "插画"}}},
		{`{[{作者}{--|-}{标签}]+}`, `[a-b--c][d--e]`, false, map[string][]string{"author": {"a", "d"}, "tag": {"b--c", "e"}}},
		{`{[{标签}]+;]}`, `[a]][b]`, false, map[string][]string{"tag": {"a", "b"}}},
		{`{[{标签}]+;]}`, `[a]b]`, true, nil},
		{`{[{标签}]+;_}`, `[a_b]_[c]`, false, map[string][]string{"tag": {"a_b", "c"}}},
		{`{A\|B?}`, `A|B`, false, map[string][]string{}},
		{`{A\\|B}`, `A\`, false, map[string][]string{}},
		{`\{作者\}`, `{作者}`, false, map[string][]string{}},
		{`{A\|B?}文件`, `文件`, false, map[string][]string{}},
		{`{{标签}+;🟢}`, `甲🟢乙`, false, map[string][]string{"tag": {"甲", "乙"}}},
	}
	for _, tc := range tests {
		t.Run(tc.template+"/"+tc.text, func(t *testing.T) {
			expr, captures, repeats, _, err := deriveCondxTemplate(tc.template, deriveOpts{})
			if err != nil {
				t.Fatal(err)
			}
			ctx := &ParseContext{}
			if match := bindCondxCaptures(regexp.MustCompile(expr), tc.text, captures, repeats, ctx); match == tc.miss {
				t.Fatalf("匹配=%v，正则=%s", match, expr)
			}
			if tc.miss {
				return
			}
			got := map[string][]string{}
			for _, capture := range ctx.Captures {
				if tc.text[capture.Start:capture.End] != capture.Value {
					t.Fatalf("捕获区间不一致: %+v", capture)
				}
				got[capture.Name] = append(got[capture.Name], capture.Value)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("捕获=%v，期望=%v", got, tc.want)
			}
		})
	}
}

func TestCondxCompositionDirectoryAndAttachment(t *testing.T) {
	pattern, err := compileCondx(&Condx{
		Target: CondxTargetDir,
		Format: condxTpl(`{[{作者}]|【{作者}】}/{2}{作者}`),
		Attach: []CondxAttach{{Kind: CondxAttachParentFormat, Tpl: `期{零|一}`}},
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		dirs  []string
		match bool
	}{
		{[]string{"【青木】", "期一", "白石"}, true},
		{[]string{"[青木]", "期零", "白石"}, true},
		{[]string{"[青木]", "期二", "白石"}, false},
	} {
		ctx := &ParseContext{Depth: 2}
		if ok := pattern.Evaluate(&MatchInput{FileName: "雨景.jpg", DirNames: tc.dirs}, nil, ctx); ok != tc.match {
			t.Fatalf("目录 %v 匹配=%v 期望=%v", tc.dirs, ok, tc.match)
		}
		if tc.match {
			for name, want := range map[string]string{"r1.author": "青木", "r1.author__2": "白石"} {
				bindings := ctx.CaptureAll(name)
				if len(bindings) != 1 || bindings[0].Value != want {
					t.Fatalf("目录 %v 的 %s=%v", tc.dirs, name, bindings)
				}
			}
		}
	}
}

func TestCondxBareRepeatSeparatorBoundaries(t *testing.T) {
	for _, sep := range []string{"a", "aa", "ab", "aba", "aab", "baa", "abab"} {
		t.Run(sep, func(t *testing.T) {
			expr, _, repeats, _, err := deriveCondxTemplate("{{标签}+;"+sep+"}", deriveOpts{})
			if err != nil {
				t.Fatal(err)
			}
			re := regexp.MustCompile(expr)
			for size := 0; size <= 7; size++ {
				for mask := 0; mask < 1<<size; mask++ {
					name := make([]byte, size)
					for i := range name {
						name[i] = 'a' + byte(mask>>i&1)
					}
					text := string(name)
					parts := strings.Split(text, sep)
					want := true
					for _, part := range parts {
						if part == "" {
							want = false
						}
					}
					ctx := &ParseContext{}
					if got := bindCondxCaptures(re, text, nil, repeats, ctx); got != want {
						t.Fatalf("%q 匹配=%v，期望=%v", text, got, want)
					}
					if want {
						var values []string
						for _, b := range ctx.Captures {
							values = append(values, b.Value)
						}
						if !reflect.DeepEqual(values, parts) {
							t.Fatalf("%q 的取值=%v，期望=%v", text, values, parts)
						}
					}
				}
			}
		})
	}
}

func TestCondxCompositionSequence(t *testing.T) {
	tests := []struct {
		tpl, key string
		names    []string
		titles   []string
	}{
		{`{公共段}_{序号}{-{标题}?}`, "雨景", []string{"雨景_01", "雨景_02-附图"}, []string{"", "附图"}},
		{`{[{公共段}]|【{公共段}】}_{序号}`, "甲", []string{"[甲]_01", "【甲】_02"}, nil},
		{`{[{公共段}]_{序号}|【{公共段}】_{序号}}`, "甲", []string{"[甲]_01", "【甲】_02"}, nil},
		{`{公共段}_{序号}-{A[{标题}]|B{[{标题}]?}}`, "甲", []string{"甲_01-A[上]", "甲_02-B", "甲_03-B[下]"}, []string{"上", "", "下"}},
	}
	for _, tc := range tests {
		t.Run(tc.tpl, func(t *testing.T) {
			pattern, err := compileSeqCondx(&Condx{Format: condxTpl(tc.tpl)})
			if err != nil {
				t.Fatal(err)
			}
			seq := pattern.(*SeqSubjectPattern)
			for i, name := range tc.names {
				key, ordinal, ok := seq.seqMemberKey(name)
				if !ok || key != tc.key || ordinal != []string{"01", "02", "03"}[i] {
					t.Fatalf("%q 键和序号=%q/%q/%v", name, key, ordinal, ok)
				}
				if tc.titles == nil {
					continue
				}
				ctx := &ParseContext{}
				bindCondxCaptures(seq.re, name, seq.Captures, seq.Repeats, ctx)
				var titles []string
				for _, b := range ctx.Captures {
					if b.Name == "title" {
						titles = append(titles, b.Value)
					}
				}
				want := tc.titles[i]
				if want == "" && len(titles) != 0 || want != "" && !reflect.DeepEqual(titles, []string{want}) {
					t.Fatalf("%q 标题=%v，期望=%q", name, titles, want)
				}
			}
			if tc.titles == nil {
				if key, _, ok := seq.seqMemberKey("【乙】_03"); !ok || key == tc.key {
					t.Fatalf("不同键的成员错误并套: %q, %v", key, ok)
				}
			}
		})
	}
}

func TestWorksetMemberRepeatTagSaveAndRecognition(t *testing.T) {
	m, _ := newTestManager(t, newFakeSessionStore())
	work := smWorkRule("work-video", sdkdto.ResourceTypeVideo,
		[]StructureTrack{{Role: sdkdto.StoreRoleVideoMain, Rows: []CondxRow{smFileExtRow("{作品}", ".mp4")}, Identity: smWorkIdentity()}})
	const id = "manual-目录型-结构化目录名-1796419284455"
	ws := smWorksetRule(id, []StructureMember{{Rows: []CondxRow{
		smDirRow("{({标签})?}{ ?}[{作者}]{ ?}{标题}{ ?}{[{标签}]*; }"),
	}}}, &StructureGrouping{Mode: StructureGroupingDirectory}, nil)
	ws.Extractions = []ExtractionAction{{
		Dimension: DimTag, From: FromCapture, CaptureName: "tag__2",
		Card: &StructureCardRef{MemberGroup: 1},
	}}
	entry, err := ruleToJSON(ws)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.ApplySaveRule(draft); err != nil {
		t.Fatal(err)
	}
	view, err := m.RulesAdminView()
	if err != nil {
		t.Fatal(err)
	}
	for _, reopened := range view.Rules {
		if reopened.ID == id {
			if len(reopened.Extractions) != 1 || reopened.Extractions[0].CaptureName != "tag__2" {
				t.Fatalf("重开后未保留第 2 处标签: %+v", reopened.Extractions)
			}
			saved, err := ruleFromJSON(reopened)
			if err != nil {
				t.Fatal(err)
			}
			const dir = "Artist[あおむし]/[あおむし] 全年齢版 [中国翻訳] [進行中]/"
			files := []ScanFile{smFile(dir + "01.mp4"), smFile(dir + "02.mp4")}
			decisions, _ := RunPipelineWithTypes(files, []RuleEntry{work, *saved}, nil, smTypeIndex())
			for _, file := range files {
				got := smExtractDeclsOf(t, decisions, file.RelPath)
				if len(got) != 2 || got["tag=中国翻訳"] != id || got["tag=進行中"] != id {
					t.Fatalf("%s 提取标签: %v", file.RelPath, got)
				}
			}
			return
		}
	}
	t.Fatal("重开后找不到已保存规则")
}

func TestCondxCompositionPreviewAndSave(t *testing.T) {
	root := t.TempDir()
	m, _ := newTestManager(t, newFakeSessionStore())
	if _, err := m.CreateSession(root); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root+"/[青木]-白石.jpg", "x")
	writeTestFile(t, root+"/【青木】-白石.jpg", "x")
	if err := m.runFullRecognition(root); err != nil {
		t.Fatal(err)
	}
	draft := func(target, tpl, attach, extracts string) []byte {
		encoded, err := json.Marshal(tpl)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(`{"description":"组合模板","source":"manual","enabled":true,"conditions":[{"condition":{"target":"` + target + `","format":{"mode":"template","tpl":` + string(encoded) + `}` + attach + `}}],"extractions":` + extracts + `,"synthesis":{}}`)
	}
	valid := draft("file", `{[{作者}]|【{作者}】}-{作者}`, "", `[{"dimension":"author","from":"capture","captureName":"author","row":1},{"dimension":"title","from":"capture","captureName":"author__2","row":1}]`)
	preview, err := m.PreviewRule(root, valid)
	if err != nil {
		t.Fatal(err)
	}
	if preview.HitCount != 2 {
		t.Fatalf("草稿命中=%d，期望=2", preview.HitCount)
	}
	for _, sample := range preview.Samples {
		if !strings.Contains(sample.Result, "青木") || !strings.Contains(sample.Result, "白石") {
			t.Fatalf("草稿未取回两处作者: %+v", sample)
		}
	}
	if _, err := m.ApplySaveRule(valid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ target, tpl, attach, position, reason string }{
		{"file", `{标签?}`, "", "1", `{{标签}?}`},
		{"file", `[{作者?}]X`, "", "2", `{[{作者}]?}`},
		{"file", `🟢\q`, "", "2", "转义"},
		{"dir", `甲/{2}🟢\q`, "", "7", "转义"},
		{"file", `{标题}`, `,"attach":[{"kind":"parentFormat","tpl":"{标签?}"}]`, "1", `{{标签}?}`},
		{"seq", `{公共段}-{[{序号}]?}-{序号}`, "", "", "序号"},
		{"seq", `{公共段}-{A[{序号}]|B{[{序号}]?}}-{序号}`, "", "", "序号"},
		{"seq", `{{公共段}?}-{作者}-{序号}`, "", "", "公共段"},
	} {
		t.Run(tc.tpl+tc.attach, func(t *testing.T) {
			bad := draft(tc.target, tc.tpl, tc.attach, `[{"dimension":"title","from":"constant","constant":"标题"}]`)
			_, previewErr := m.PreviewRule(root, bad)
			_, saveErr := m.ApplySaveRule(bad)
			for _, err := range []error{previewErr, saveErr} {
				if err == nil || !strings.Contains(err.Error(), tc.reason) || tc.position != "" && !strings.Contains(err.Error(), "第 "+tc.position+" 个") {
					t.Fatalf("错误缺少位置或原因: %v", err)
				}
			}
		})
	}
}
