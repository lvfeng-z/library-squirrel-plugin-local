package main

import "testing"

func TestGeneratedCondxLiteralBraces(t *testing.T) {
	reopen := func(rule RuleEntry, err error) *RuleEntry {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		data, err := ruleToJSON(rule)
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := ruleFromJSON(data)
		if err != nil {
			t.Fatal(err)
		}
		return loaded
	}

	const fileName = "图{甲}.jpg"
	fileRule, _, err := buildFilenameShapeRule(fileName, fileName, &SessionAssignment{Title: "图{甲}"})
	loaded := reopen(fileRule, err)
	if got := loaded.Conditions[0].Condition.Format.Tpl; got != "{标题}" {
		t.Fatalf("文件名泛化模板=%q", got)
	}
	ctx := &ParseContext{}
	if !loaded.Pattern.Evaluate(&MatchInput{FileName: fileName}, nil, ctx) ||
		len(ctx.Captures) != 1 || ctx.Captures[0].Value != "图{甲}" {
		t.Fatalf("文件名泛化后取值=%+v", ctx.Captures)
	}

	els := []SnapEl{{Text: "图{甲}-", Kind: elKindSep}, {Text: "夜景"}}
	base, offsets := seqElementBase(els)
	tpl, err := condxTplFromEls(base, els, offsets, offsets[1], offsets[2], "集名", nil, newCondxWordPool())
	if err != nil || tpl != `图\{甲\}-{集名}` {
		t.Fatalf("按段生成=(%q, %v)", tpl, err)
	}
	rep := &SnapCandMember{Elements: els, RelPath: "图{甲}/图{甲}-夜景.jpg"}
	anchor := &SetRuleClue{Ref: structClueDirLevel + "1", Kind: structClueDirLevel, Value: "图{甲}"}
	loaded = reopen(buildWorkSetFilenameRule(&workSetContext{}, rep, &SnapFile{FileName: "图{甲}-夜景.jpg"},
		nil, []int{1}, nil, anchor, setRuleAdjustInput{}))
	for _, tc := range []struct {
		dir, file string
		hit       bool
	}{
		{"图{甲}", "图{甲}-夜景.jpg", true},
		{"图甲", "图{甲}-夜景.jpg", false},
		{"图{甲}", "图甲-夜景.jpg", false},
	} {
		ctx := &ParseContext{}
		got := loaded.Pattern.Evaluate(&MatchInput{FileName: tc.file, DirNames: []string{tc.dir}}, nil, ctx)
		if got != tc.hit || got && (len(ctx.Captures) != 1 || ctx.Captures[0].Value != "夜景") {
			t.Fatalf("目录=%q 文件=%q 命中=%v 取值=%+v", tc.dir, tc.file, got, ctx.Captures)
		}
	}

	seqRule, _, err := buildSequenceRule("图{甲}_01.jpg", "图{甲}_01.jpg", "图{甲}", nil)
	loaded = reopen(seqRule, err)
	seq := loaded.Pattern.(*RowSubjectPattern).Inner.(*SeqSubjectPattern)
	siblings := []string{"图{甲}_01.jpg", "图{甲}_02.jpg", "图甲_03.jpg"}
	for i, file := range siblings {
		if hit := loaded.Pattern.Evaluate(&MatchInput{FileName: file, Siblings: siblings}, nil, &ParseContext{}); hit != (i < 2) {
			t.Fatalf("序列文件 %q 成套=%v", file, hit)
		}
	}
	for i, name := range []string{"图{甲}_01", "图{甲}_02"} {
		key, ordinal, ok := seq.seqMemberKey(name)
		if !ok || key != "图{甲}" || ordinal != []string{"01", "02"}[i] {
			t.Fatalf("序列成员 %q 键=%q 序号=%q 命中=%v", name, key, ordinal, ok)
		}
	}
}
