// 条件行「模板尾部误写扩展名」守卫的载入校验锚（元数据类别行式底盘）。阶段6
// 机械修复：本文件原为旧聚合模型（聚合类别条目/产出字段/作品集聚合条目）的
// 档案校验锚，旧聚合类别已随结构性匹配独立成层退役——旧模型专属断言整批删除；
// 保留仍在生产路径上的部分：行级「模板尾部误写扩展名」守卫（对全部类别的
// 条件行生效，rule_profile.go compileRuleEntry）与其载入跳过+告警出口，以及
// 跨文件共用的条目构造助手 aggTailExtEntry（rules_admin_test.go /
// rule_profile_structure_test.go / rule_refscope*_test.go 引用）。
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// aggTailExtEntry 构造单行条件条目（JSON 中间形态）：target/tpl/attach 定行，
// 元数据类别（条件行挂在规则级 conditions——阶段6 机械修复：原聚合类别与标识/
// 产出声明已随旧模型退役）。rules_admin_test.go 的死形态跳过行与
// rule_profile_structure_test.go 的旧形态共存条目均经此助手构造。
func aggTailExtEntry(id string, target CondxTargetKind, tpl string, attach []CondxAttach, identityCapture string) *ruleEntryJSON {
	_ = identityCapture // 形参保留（调用方签名不变）；标识声明已随旧模型退役
	return &ruleEntryJSON{
		ID:          id,
		Description: "文件轨行模板尾部扩展名测试",
		Source:      RuleSourceManual,
		Enabled:     true,
		Category:    RuleCategoryMetadata,
		Conditions: []CondxRow{{Condition: &Condx{
			Target: target,
			Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
			Attach: attach,
		}}},
	}
}

// TestValidateAggregateTailExtLoadSkip 档案载入呈现：死形态条目跳过（不阻塞
// 合法条目）+ 跳过告警携带规则 ID 与指路文案——既有坏条目出口（ParseProfile
// 逐条跳过+告警、规则管理视图 Warnings 透出）。
func TestValidateAggregateTailExtLoadSkip(t *testing.T) {
	dead := aggTailExtEntry("agg-dead-mp4", CondxTargetFile, "{任意} - {任意}({标题}).mp4", nil, "title")
	good := aggTailExtEntry("agg-split", CondxTargetFile, "{作品}.{任意}",
		[]CondxAttach{{Kind: CondxAttachFileExt, Value: ".srt"}}, "work")
	data, mErr := json.Marshal(&ruleProfileJSON{SchemaVersion: CurrentSchemaVersion, Rules: []ruleEntryJSON{*dead, *good}})
	if mErr != nil {
		t.Fatalf("序列化档案失败: %v", mErr)
	}
	profile, errs := ParseProfile(data)
	if profile == nil || len(profile.Rules) != 1 || profile.Rules[0].ID != "agg-split" {
		t.Fatalf("死形态条目应跳过、合法条目照常载入: %+v", profile)
	}
	if len(errs) != 1 {
		t.Fatalf("应恰一条跳过告警，实际 %d 条: %v", len(errs), errs)
	}
	msg := errs[0].Error()
	if !strings.Contains(msg, `跳过规则 "agg-dead-mp4"`) || !strings.Contains(msg, "模板尾部误写扩展名 .mp4") {
		t.Fatalf("跳过告警应携带规则 ID 与尾部扩展名文案: %s", msg)
	}
}

// —— 元数据类别行式底盘的模板尾内联扩展名守卫（决策8 甲案）——

// metaTailExtEntry 构造元数据类别规则条目（JSON 中间形态）：行式与决策8 剧本
// 形态对齐（行1 资源行+行2 说明行带显式连接词）。
func metaTailExtEntry(id string, row2Tpl string, row2Attach []CondxAttach) *ruleEntryJSON {
	return &ruleEntryJSON{
		ID:          id,
		Description: "元数据行模板尾部扩展名测试",
		Source:      RuleSourceManual,
		Enabled:     true,
		Conditions: []CondxRow{
			{Condition: &Condx{
				Target: CondxTargetSeq,
				Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "{作品标识}_{序号}"},
				Attach: []CondxAttach{{Kind: CondxAttachSeqMemberType, Types: []string{"image"}}},
			}},
			{Connector: "and", Condition: &Condx{
				Target: CondxTargetFile,
				Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: row2Tpl},
				Attach: row2Attach,
			}},
		},
	}
}

// TestValidateMetadataFileTplTailExt 元数据类别守卫形态（决策8 甲案）：内联扩
// 展名（剧本A 原行2 写法 {作品标识}_{序号}.txt）拒收并指路「扩展名是」附加条
// 件；正确拆分形态（模板+fileExt 附加）放行；dir 目标行带点尾合法（名不去扩
// 展名）。阶段6 机械修复：原「聚合类别路径零变化」分支已随聚合类别退役删除。
func TestValidateMetadataFileTplTailExt(t *testing.T) {
	// 内联形态拒：{作品标识}_{序号}.txt（尾字面 .txt 命中白名单）
	_, err := ruleFromJSON(metaTailExtEntry("meta-dead-txt", "{作品标识}_{序号}.txt", nil))
	if err == nil || !strings.Contains(err.Error(), "第 2 行的文件名行模板尾部误写扩展名 .txt") ||
		!strings.Contains(err.Error(), "改用「扩展名是」附加条件承载扩展名") {
		t.Fatalf("内联扩展名应拒并指路扩展名谓词: %v", err)
	}
	// 正确拆分形态放行：模板无尾扩展名 + fileExt 谓词承载（决策8 后剧本行式）
	entry := metaTailExtEntry("meta-split", "{作品标识}_{序号}",
		[]CondxAttach{{Kind: CondxAttachFileExt, Value: ".txt"}})
	if _, err = ruleFromJSON(entry); err != nil {
		t.Fatalf("正确拆分形态不应拒: %v", err)
	}
	// dir 目标行带点尾合法（名不去扩展名）：
	dirEntry := metaTailExtEntry("meta-dir-tail", "{作品标识}.mp4", nil)
	dirEntry.Conditions[1].Condition.Target = CondxTargetDir
	if _, err = ruleFromJSON(dirEntry); err != nil {
		t.Fatalf("dir 目标行带点尾不应误报: %v", err)
	}
}
