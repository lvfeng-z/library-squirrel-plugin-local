package main

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestCondxSyntaxSharedFixtures(t *testing.T) {
	raw, err := os.ReadFile("testdata/condx_syntax.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Template, Target, Diagnostic string
		ErrorPosition                int
		Slots                        []string
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range fixtures {
		t.Run(fixture.Template, func(t *testing.T) {
			var slots []condxSlot
			var err error
			switch fixture.Target {
			case "directory":
				_, _, slots, err = parseDirCondxSyntax(fixture.Template)
			default:
				seq := fixture.Target == "sequence"
				_, slots, err = parseCondxSyntax(fixture.Template, deriveOpts{allowKey: seq, requireSeq: seq})
			}
			if fixture.ErrorPosition > 0 {
				var syntaxErr *condxSyntaxError
				if !errors.As(err, &syntaxErr) || syntaxErr.pos != fixture.ErrorPosition || !strings.Contains(syntaxErr.reason, fixture.Diagnostic) {
					t.Fatalf("错误 = %v，期望位置 %d，原因含 %q", err, fixture.ErrorPosition, fixture.Diagnostic)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(slots))
			for _, slot := range slots {
				cardinality := "1"
				switch {
				case slot.repeat && slot.required:
					cardinality = "+"
				case slot.repeat:
					cardinality = "*"
				case !slot.required:
					cardinality = "?"
				}
				got = append(got, slot.name+":"+cardinality)
			}
			if !reflect.DeepEqual(got, fixture.Slots) {
				t.Fatalf("取值位置 = %v，期望 %v", got, fixture.Slots)
			}
		})
	}
}

func TestCondxSyntaxAST(t *testing.T) {
	root, slots, err := parseCondxSyntax(`甲{{[{作者}]|【{作者}】}+;🟢}`, deriveOpts{})
	if err != nil {
		t.Fatal(err)
	}
	quant := root.children[1]
	choice := quant.children[0].children[0]
	if root.kind != condxSequence || root.children[0].text != "甲" || quant.kind != condxQuantifier || quant.pos != 2 || quant.quant != '+' || quant.separator != "🟢" || choice.kind != condxChoice || len(choice.children) != 2 {
		t.Fatalf("语法树形状不符：%+v %+v %+v", root, quant, choice)
	}
	for _, branch := range choice.children {
		if value := branch.children[1]; value.kind != condxValue || value.slot != 0 || value.text != "作者" {
			t.Fatalf("候选组的占位位置不符：%+v", value)
		}
	}
	if len(slots) != 1 || !slots[0].repeat || !slots[0].required {
		t.Fatalf("取值签名不符：%+v", slots)
	}

	roots, gaps, _, err := parseDirCondxSyntax(`甲//乙/{02}{标题}`)
	if err != nil || len(roots) != 3 || len(gaps) != 2 || !gaps[0].Any || gaps[1].N != 2 || roots[2].pos != 10 {
		t.Fatalf("目录模板分段不符：%+v %+v %v", roots, gaps, err)
	}
}

func TestCondxSyntaxDepth(t *testing.T) {
	nested := "A"
	for range 32 {
		nested = "{" + nested + "?}"
	}
	if _, _, err := parseCondxSyntax(nested, deriveOpts{}); err != nil {
		t.Fatal(err)
	}
	_, _, err := parseCondxSyntax("{"+nested+"?}", deriveOpts{})
	var syntaxErr *condxSyntaxError
	if !errors.As(err, &syntaxErr) || syntaxErr.pos != 33 {
		t.Fatalf("第 33 层应在其起始位置报错，得到 %v", err)
	}
}
