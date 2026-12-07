// 规则档案模型：含义维度 / 来源 / 提取 / 合成的类型定义，档案的多态 JSON 序列化
// 与载入校验，以及旧剥壳字段的载入迁移；纯模型，无 IO 与日志。
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// MetadataDimension 为元数据的含义维度：同一份声明值在不同维度下语义不同。
type MetadataDimension string

const (
	// DimAuthor 表示作者维度。
	DimAuthor MetadataDimension = "author"
	// DimTag 表示标签维度。
	DimTag MetadataDimension = "tag"
	// DimTitle 表示标题维度。
	DimTitle MetadataDimension = "title"
	// DimCollection 表示作品集维度。
	DimCollection MetadataDimension = "collection"
	// DimDescription 表示作品描述维度（site_work_description；取值词 {描述}，
	// 创建期接线取首个声明）。
	DimDescription MetadataDimension = "description"
)

// SourceKind 为元数据值的来源载体类别。
type SourceKind string

const (
	// SourceDir 表示目录策展：值来自目录名。
	SourceDir SourceKind = "dir"
	// SourceFilename 表示文件名解析：值来自文件名的正则捕获。
	SourceFilename SourceKind = "filename"
	// SourceConstant 表示常量声明：值为规则内声明的固定文本。
	SourceConstant SourceKind = "constant"
	// SourceGroup 表示群组分析：值来自兄弟群组的公共前缀。
	SourceGroup SourceKind = "group"
	// SourcePredicate 表示谓词命中：值来自库内集合命中的名字。
	SourcePredicate SourceKind = "predicate"
	// SourceAssignment 表示会话赋值：值来自用户在解析会话内对该文件的手工指定
	//（特异性知识，合成后按维度覆盖档案求值结论，不参与合成择一）。
	SourceAssignment SourceKind = "assignment"
	// SourceAdjudication 表示裁决声明：值来自用户对声明冲突的裁决结果
	//（经裁决生成的规则以常量动作产出，信任级高于全部规则推导来源，见
	// pipeline.go 的 sourceTrust）。
	SourceAdjudication SourceKind = "adjudication"
	// SourceContent 表示伴随说明内容：值来自识别轮按内容绑定命中集采集注入
	// 的说明文件内容片段整段。内容来源只经聚合规则的内容绑定面成立（元数据
	// 规则的提取动作携带内容取值时载入即拒）；声明在场判定（when 谓词）不
	// 消费该来源——条件引用按未知来源拒绝（knownSourceKinds 不收录）。
	SourceContent SourceKind = "content"
)

// ExtractionFrom 为提取动作的取值来源。
type ExtractionFrom string

const (
	// FromCapture 表示从解析上下文的命名捕获组取值。
	FromCapture ExtractionFrom = "capture"
	// FromGroupPrefix 表示从群组分析产物取公共前缀。
	FromGroupPrefix ExtractionFrom = "groupPrefix"
	// FromParentDir 表示取直接父目录名。
	FromParentDir ExtractionFrom = "parentDir"
	// FromAncestorDir 表示取最深一条目录层命中。
	FromAncestorDir ExtractionFrom = "ancestorDir"
	// FromPredicate 表示取最后一条谓词命中。
	FromPredicate ExtractionFrom = "predicate"
	// FromConstant 表示取动作内声明的常量。
	FromConstant ExtractionFrom = "constant"
	// FromAdjudication 表示取动作内声明的裁决结果常量（冲突裁决生成规则的专用
	// 取值来源，产出声明携带裁决来源，合成时压过全部规则推导来源）。
	FromAdjudication ExtractionFrom = "adjudication"
	// FromScan 表示贪婪识别（库内确认）：扫描候选分段（整段/括号内容/分隔符
	// 切分）与库内对应集合精确等值比对，命中者产出声明——查不到不提取
	//（确认非线索口径）；多值与歧义语义见 rule_scan.go（图形帧收敛档 2026-10-23）。
	FromScan ExtractionFrom = "scan"
	// FromRefCapture 表示从供给方规则的捕获值取值（作用域附件消费规则专用）：
	// 供给方由本规则目录行的 refScope 附件声明、动作以 RefRule 指明——取值经
	// 限定键「供给方ID.rN.组名」注入，供给方捕获私有作用域不变。
	FromRefCapture ExtractionFrom = "refCapture"
	// FromContent 表示取伴随说明文件的内容片段整段（识别轮按聚合规则内容绑定
	// 的命中集采集注入的数据字段）。内容取值只经聚合规则的内容绑定面成立：
	// 元数据规则的提取动作携带该来源时载入即拒（内容绑定是聚合规则的窄产出），
	// 绑定行的整段取值不走提取动作分支（见 pipeline.go 的内容声明产出）。
	FromContent ExtractionFrom = "content"
)

// SynthStrategy 为同一含义维度多来源候选值的合成策略。
type SynthStrategy string

const (
	// StrategyUnion 表示并集：全部候选值都保留。
	StrategyUnion SynthStrategy = "union"
	// StrategyHighTrust 表示高可信源择一：仅从高可信来源中取一个值。
	StrategyHighTrust SynthStrategy = "highTrust"
)

// RuleSource 为规则的产出途径。
type RuleSource string

const (
	// RuleSourceBuiltin 表示内置规则。
	RuleSourceBuiltin RuleSource = "builtin"
	// RuleSourceManual 表示人工手写规则。
	RuleSourceManual RuleSource = "manual"
	// RuleSourceQna 表示问答向导生成的规则；手动解析的泛化生成沿用此来源
	//（「问答=规则生成器」语义：与用户交互产出规则的一切实入口同源标注）。
	RuleSourceQna RuleSource = "qna"
	// RuleSourceAdjudication 表示冲突裁决来源（历史词汇：裁决流已改写会话赋值、
	// 不再产出规则；来源值保留供存量 v4 档条目载入解析）。
	RuleSourceAdjudication RuleSource = "adjudication"
	// RuleSourcePreset 表示预置种子规则：首次档案初始化写入的出厂条目，此后与
	// 用户条目同权（可见、可启停、可编辑、可复制），「恢复预置」入口兜底误删。
	RuleSourcePreset RuleSource = "preset"
)

// RuleCategory 为规则的两级综合类别：同一条件行机制（四种源）上的产出分野。
type RuleCategory string

const (
	// RuleCategoryMetadata 表示元数据规则：条件行+提取动作+合成策略（三类规则
	// 之一）。缺省值——旧档与既有条目不带类别字段即属此类。
	RuleCategoryMetadata RuleCategory = "metadata"
	// RuleCategoryAggregate 旧聚合规则类别（已退役——多文件结构性匹配独立成层
	// 方案·决策7）：档案不再接受该类别，条目载入跳过+原因
	//（aggRulesRetiredReason）、保存拒绝。常量保留供载入/保存拦截与求值入口的
	// 类别防御过滤（metadataRules/isGroupingRule）判等。
	RuleCategoryAggregate RuleCategory = "aggregate"
	// RuleCategoryWork 表示作品规则：多件文件按结构声明（structure）组成一件
	// 作品——类型先行的轨逐轨匹配+说明文件+作品标识（取值相同即同一件作品）。
	RuleCategoryWork RuleCategory = "work"
	// RuleCategoryWorkset 表示作品集规则：成员作品按成员条件认领、按作品集
	// 标识归集、集名取占位词组合（structure 声明）。
	RuleCategoryWorkset RuleCategory = "workset"
	// RuleCategoryNote 表示说明规则（多文件结构性匹配独立成层方案·决策25，
	// 第四类；CF 决策26/27——说明文件规则改为文件间关系）：说明文件只在这一
	// 类里写（structure.notes 唯一落档位）——每项=主文件模式＋说明文件模式＋
	// 文件间关系，产出是主文件上的声明（值=配对说明文件的正文），不涉及作品、
	// 在成件之前求值（配对求值面随 CF 阶段2 落位）；不产出作品，也没有提取动
	// 作与合成策略（决策25 收窄）。
	RuleCategoryNote RuleCategory = "note"
)

// MetadataDeclaration 为提取产物：一条带来源载体与出处的元数据声明。
type MetadataDeclaration struct {
	// Dimension 为含义维度。
	Dimension MetadataDimension `json:"dimension"`
	// Value 为声明值。
	Value string `json:"value"`
	// Source 为值的来源载体。
	Source SourceKind `json:"source"`
	// RoleName 为声明级角色绑定，可为空。
	RoleName string `json:"roleName"`
	// RuleID 为产出该声明的规则 ID。
	RuleID string `json:"ruleId"`
	// AlsoRuleIDs 为与本声明同值并入的其他规则 ID（按并入先后保序；
	// 并入只补记出处，本声明的维度、值、来源与角色不受影响）。
	AlsoRuleIDs []string `json:"alsoRuleIds,omitempty"`
	// Truncated 标记声明值取自超采集上限被截断的伴随说明内容片段（来源=内容
	// 的声明专属）：内容不完整的事实随声明携带，供来源呈现标注。
	Truncated bool `json:"truncated,omitempty"`
	// OriginName 为供值说明文件名（CF 决策26/27·阶段3 授权的最小加法字段——快照
	// v5 不升版、旧快照空值兼容）：说明规则配对求值产出的内容声明专属，值=配对
	// 说明文件的文件名——主文件详情「（来源：说明文件 ×）」标注「描述来自哪份说
	// 明文件」的数据位；其余通路零值不落键。
	OriginName string `json:"originName,omitempty"`
}

// DeclPredicate 声明谓词：某来源载体在某含义维度上的声明是否在场
// （条件表达式树的布尔叶节点，也是 v2 谓词组合形态的最小操作数）。
type DeclPredicate struct {
	// Source 为待判定的声明来源载体。
	Source SourceKind `json:"source"`
	// Dimension 为待判定的含义维度。
	Dimension MetadataDimension `json:"dimension"`
}

// SynthCondition 声明在场/缺席谓词组合（档案 v2 的条件承载）：Present 内谓词
// 须全部在场、Absent 内谓词须全部缺席——即谓词的 And 组合（最简充分形式通常
// 为单谓词单列表），两列表皆空为恒真。v3 起条件统一为通用表达式树（CondExpr），
// 本类型降为旧档案 JSON 的兼容读中间表示与等价性参照：载入时经
// legacyConditionExpr 映射为等价表达式树，直读求值（Holds）保留供等价性锚定。
type SynthCondition struct {
	// Present 为须在场的声明谓词列表。
	Present []DeclPredicate `json:"present,omitempty"`
	// Absent 为须缺席的声明谓词列表。
	Absent []DeclPredicate `json:"absent,omitempty"`
}

// ExprKind 为条件表达式节点的判别类别。
type ExprKind string

const (
	// ExprPredicate 声明在场谓词操作数：某来源在某含义维度上的声明是否在场。
	ExprPredicate ExprKind = "predicate"
	// ExprCapture 命名捕获组操作数：取该捕获组名最后一次命中的捕获文本。
	ExprCapture ExprKind = "capture"
	// ExprDepth 目录深度操作数：条目所在目录的深度（DirNames 长度，根直下为 0）。
	ExprDepth ExprKind = "depth"
	// ExprGroupSize 群组产物操作数：所属群组的成员总数；非群组成员时取值不可用。
	ExprGroupSize ExprKind = "groupSize"
	// ExprGroupSeq 群组产物操作数：本条目在群组内的序号（从 1 起）；非群组成员时取值不可用。
	ExprGroupSeq ExprKind = "groupSeq"
	// ExprString 字符串字面量操作数。
	ExprString ExprKind = "string"
	// ExprNumber 数值字面量操作数。
	ExprNumber ExprKind = "number"
	// ExprEqual 相等比较：两侧操作数同型（字符串或数值）且取值相等。
	ExprEqual ExprKind = "equal"
	// ExprNotEqual 不等比较：相等比较的否定。
	ExprNotEqual ExprKind = "notEqual"
	// ExprRange 数值区间比较：操作数落在 [min, max] 闭区间内，单边界的另一侧无界。
	ExprRange ExprKind = "range"
	// ExprAnd 逻辑与：全部子表达式为真。
	ExprAnd ExprKind = "and"
	// ExprOr 逻辑或：任一子表达式为真。
	ExprOr ExprKind = "or"
	// ExprNot 逻辑非：内层表达式取反。
	ExprNot ExprKind = "not"
)

// CondExpr 通用条件表达式树节点（合成策略条件绑定的语义层，档案 v3 起承载）：
// 按 Kind 判别共用一个节点结构——操作数（声明谓词 / 命名捕获组 / 目录深度 /
// 群组产物字段 / 字面量）与运算符（比较 equal / notEqual / range，逻辑 and /
// or / not）。求值输入 = 解析上下文 + 求值时点已产出的声明集（见 pipeline.go
// 的 Holds）；构造期静态校验（引用存在性 / 类型匹配）见 validateExpr。v2 的
// 谓词组合（SynthCondition）是本树的节点子集，载入时映射为等价表达式树。
type CondExpr struct {
	// Kind 为节点判别类别。
	Kind ExprKind `json:"kind"`
	// Source / Dimension 为 predicate 的声明来源载体与含义维度。
	Source    SourceKind        `json:"source,omitempty"`
	Dimension MetadataDimension `json:"dimension,omitempty"`
	// CaptureName 为 capture 引用的命名捕获组名（构造期静态校验存在于
	// 规则模式声明的捕获组名列表内）。
	CaptureName string `json:"captureName,omitempty"`
	// Str 为 string 字面量的值。
	Str string `json:"str,omitempty"`
	// Num 为 number 字面量的值。
	Num float64 `json:"num,omitempty"`
	// Left / Right 为 equal / notEqual 的两侧操作数。
	Left  *CondExpr `json:"left,omitempty"`
	Right *CondExpr `json:"right,omitempty"`
	// Operand 为 range 的被比较操作数。
	Operand *CondExpr `json:"operand,omitempty"`
	// Min / Max 为 range 的闭区间界，nil 表示该侧无界。
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
	// Inner 为 not 的内层表达式。
	Inner *CondExpr `json:"inner,omitempty"`
	// Subs 为 and / or 的子表达式列表。
	Subs []*CondExpr `json:"subs,omitempty"`
}

// predicateExpr 声明谓词 → 在场谓词叶节点。
func predicateExpr(pred DeclPredicate) *CondExpr {
	return &CondExpr{Kind: ExprPredicate, Source: pred.Source, Dimension: pred.Dimension}
}

// legacyConditionExpr v2 谓词组合 → 等价表达式树：Present 各谓词原样合取、
// Absent 各谓词取反后合取（p₁∧…∧¬a₁∧…）；单谓词归一为裸节点（最简形式），
// 两列表皆空的恒真形态归一为无条件（nil）。
func legacyConditionExpr(c SynthCondition) *CondExpr {
	subs := make([]*CondExpr, 0, len(c.Present)+len(c.Absent))
	for _, pred := range c.Present {
		subs = append(subs, predicateExpr(pred))
	}
	for _, pred := range c.Absent {
		subs = append(subs, &CondExpr{Kind: ExprNot, Inner: predicateExpr(pred)})
	}
	if len(subs) == 0 {
		return nil
	}
	if len(subs) == 1 {
		return subs[0]
	}
	return &CondExpr{Kind: ExprAnd, Subs: subs}
}

// ExtractionAction 为一条提取动作：规则命中后从解析上下文取值并声明到某含义维度。
type ExtractionAction struct {
	// Dimension 为声明到的含义维度。
	Dimension MetadataDimension `json:"dimension"`
	// From 为取值来源。
	From ExtractionFrom `json:"from"`
	// RefRule 为 From 为 refCapture 时的供给方规则 ID：须为本规则条件行
	// refScope 附件引用的供给方（作用域附件消费规则专用；供给方捕获以限定键
	// 「供给方ID.rN.组名」注入）。空串在非 refCapture 动作上无意义，载入时
	// 对 refCapture 动作要求非空且属本规则供给方集。
	RefRule string `json:"refRule,omitempty"`
	// CaptureName 为 From 为 capture 时的捕获组名；v4 条件规则（Row>0）中为
	// 占位词的英文组名，实际绑定名为行号前缀形态 rN.组名（见 Row 字段）；结构
	// 规则（work / workset）中为所引用卡匹配模式里声明过的占位词（裸组名，
	// 取值时按命中行的行号前缀绑定取值——见 Card 字段）。
	CaptureName string `json:"captureName"`
	// Row 为 v4 条件行引用（1 起先序展平行号）：From 为 capture 时取该行的
	// 前缀绑定；库名单小标（形变归一）命中时优先取 rN.组名#canon 规范名绑定
	//（T1 的作者产出即库内规范名），无小标回落原始绑定。0 = 旧式裸组名
	//（机器构造的内部规则未迁移前的过渡形态）。仅元数据规则的行号寻址形态——
	// 结构规则的提取动作按卡引用（Card），携带 Row 即构造校验拒绝（决策22：
	// 行号引用对结构规则退役）。
	Row int `json:"row,omitempty"`
	// Card 为结构规则（work / workset）提取动作的按卡引用（决策22·第九版）：
	// 资源轨卡用角色值、说明文件卡用名称、作品集成员条件卡用组序（1 起落档
	// 序）；三类二选一，携带两类及以上为构造校验拒绝。元数据规则不携带本字段
	//（行号寻址照旧——Row）。
	Card *StructureCardRef `json:"card,omitempty"`
	// Constant 为 From 为 constant / adjudication 时的常量值。
	Constant string `json:"constant"`
	// ScanScope 为 From 为 scan 时的扫描范围："path"=文件名去扩展名+各级目录名
	//（默认，空串同值）；"uncovered"=同左，但排除与本规则捕获区间（同分段内）
	// 重叠的候选（仅上半未覆盖片段）。
	ScanScope string `json:"scanScope,omitempty"`
	// RoleName 为声明级角色绑定，可为空；原样透传到产出声明。
	RoleName string `json:"roleName"`
	// legacyStripPrefix / legacyStripSuffix 为旧档案剥壳前后缀（stripPrefix /
	// stripSuffix 键）的载入暂存（迁移检测位）：反序列化镜像读入非空旧键时
	// 填充，供档案载入路径的迁移器检测与处置（等价改写为字面括号模板或
	// 丢弃+描述注记）；不参与求值与序列化，处置后清零。
	legacyStripPrefix string
	legacyStripSuffix string
	// When 为可选生效条件（通用条件表达式树）：条件不满足时该动作不产出声明
	//（规则照常命中计数）。v2 谓词组合形态的 JSON 在载入时映射为等价表达式树
	//（parseConditionJSON），内存中恒为表达式树单一形态。
	When *CondExpr `json:"when,omitempty"`
}

// Apply 在解析上下文 ctx 上执行提取动作，产出归属规则 ruleID 的声明；
// 来源缺失（捕获组不存在 / 非群组成员 / 无目录层 / 无谓词命中）或 ctx 为 nil
// 或 From 取值未知时返回零值与 false，不产出声明。
func (a ExtractionAction) Apply(ruleID string, ctx *ParseContext) (MetadataDeclaration, bool) {
	if ctx == nil {
		return MetadataDeclaration{}, false
	}
	var value string
	var source SourceKind
	switch a.From {
	case FromCapture:
		// 按名取全部绑定（重复段同名多条=扇出面），Apply 单返回签名维持末值
		// 语义（既有调用面零扰动）；逐条产声明由 ApplyDeclarations 承载。
		values := a.captureValues(ctx)
		if len(values) == 0 {
			return MetadataDeclaration{}, false
		}
		value, source = values[len(values)-1], SourceFilename
	case FromRefCapture:
		// 供给方捕获（作用域附件消费规则专用）：取值序对齐 FromCapture——先
		// 库名单小标的规范名限定键（供给方ID.rN.组名#canon）后原始限定键；
		// Row 缺省（0/负）按第 1 行兜底（validateExtractions 对 refCapture
		// 不做行存在性核——供给方声明在该管线时点不可得，求值侧兜底与
		// FromCapture 分支同型）。限定键未注入/未绑定＝来源缺失，零产出不
		// 报错（保守取向）；值来自供给方规则对文件名/目录名的解析捕获，
		// 产出声明来源与 FromCapture 同款 SourceFilename，归属消费规则自身 ID。
		row := a.Row
		if row <= 0 {
			row = 1
		}
		captured, ok := ctx.refCaptureValue(a.RefRule, rowCaptureName(row, a.CaptureName)+"#canon")
		if !ok {
			captured, ok = ctx.refCaptureValue(a.RefRule, rowCaptureName(row, a.CaptureName))
		}
		if !ok && a.Row <= 0 {
			// 裸绑定终备：Row 缺省形态兼容无行号前缀上下文的成员（pattern
			// 形态成员规则绑定裸组名），对齐 FromCapture 分支的裸名终备。
			captured, ok = ctx.refCaptureValue(a.RefRule, a.CaptureName)
		}
		if !ok {
			return MetadataDeclaration{}, false
		}
		value, source = captured, SourceFilename
	case FromGroupPrefix:
		if ctx.Group == nil {
			return MetadataDeclaration{}, false
		}
		value, source = ctx.Group.Prefix, SourceGroup
	case FromParentDir:
		if len(ctx.DirNames) == 0 {
			return MetadataDeclaration{}, false
		}
		value, source = ctx.DirNames[len(ctx.DirNames)-1], SourceDir
	case FromAncestorDir:
		hit, ok := ctx.LastDirHit()
		if !ok {
			return MetadataDeclaration{}, false
		}
		value, source = hit.Name, SourceDir
	case FromPredicate:
		if len(ctx.PredHits) == 0 {
			return MetadataDeclaration{}, false
		}
		value, source = ctx.PredHits[len(ctx.PredHits)-1].Name, SourcePredicate
	case FromConstant:
		value, source = a.Constant, SourceConstant
	case FromAdjudication:
		value, source = a.Constant, SourceAdjudication
	default:
		return MetadataDeclaration{}, false
	}
	return MetadataDeclaration{
		Dimension: a.Dimension,
		Value:     value,
		Source:    source,
		RoleName:  a.RoleName,
		RuleID:    ruleID,
	}, true
}

// captureValues 解析 FromCapture 的候选取值面（#canon 回退序维持）：行号兜底
// 口径与既有 Apply 分支一致——Row>0 用该行前缀、Row 缺省（0/负）按第 1 行
// 兜底、裸名终备兼容历史无前缀上下文。库名单小标的规范名绑定（#canon，形变
// 归一命中时产出）优先且单值；无 #canon 时按名取全部原始绑定（重复段同名
// 多条=扇出面，按绑定序）。零绑定=来源缺失。
func (a ExtractionAction) captureValues(ctx *ParseContext) []string {
	row := a.Row
	if row <= 0 {
		row = 1
	}
	if v, ok := ctx.Capture(rowCaptureName(row, a.CaptureName) + "#canon"); ok {
		return []string{v}
	}
	var values []string
	for _, binding := range ctx.CaptureAll(rowCaptureName(row, a.CaptureName)) {
		values = append(values, binding.Value)
	}
	if len(values) == 0 && a.Row <= 0 {
		for _, binding := range ctx.CaptureAll(a.CaptureName) {
			values = append(values, binding.Value)
		}
	}
	return values
}

// ApplyDeclarations 执行提取动作并返回全部产出声明（Apply 的多值扇出面）：
// FromCapture 来源按 captureValues 逐条产声明——普通词词法保证一名一绑定、
// 恒单声明零扰动；重复段同名 N 绑定 → N 条声明（值序=绑定序）。#canon 命中
// 时单值单声明（规范名不扇出）。其余来源语义与 Apply 完全一致（单声明），
// 来源缺失/ctx 为 nil 返回 nil 零报错。既有单返回调用面继续用 Apply（维持
// 末值语义），扇出消费面（提取段逐动作产多声明）用本方法。
func (a ExtractionAction) ApplyDeclarations(ruleID string, ctx *ParseContext) []MetadataDeclaration {
	if ctx == nil {
		return nil
	}
	if a.From != FromCapture {
		if decl, ok := a.Apply(ruleID, ctx); ok {
			return []MetadataDeclaration{decl}
		}
		return nil
	}
	values := a.captureValues(ctx)
	if len(values) == 0 {
		return nil
	}
	out := make([]MetadataDeclaration, 0, len(values))
	for _, v := range values {
		out = append(out, MetadataDeclaration{
			Dimension: a.Dimension,
			Value:     v,
			Source:    SourceFilename,
			RoleName:  a.RoleName,
			RuleID:    ruleID,
		})
	}
	return out
}

// DimPolicy 为单个含义维度的合成策略。
type DimPolicy struct {
	// Dimension 为策略作用的含义维度。
	Dimension MetadataDimension `json:"dimension"`
	// Strategy 为该维度的候选值合成策略。
	Strategy SynthStrategy `json:"strategy"`
}

// RoleBinding 为源到角色的无条件硬绑定：凡来自该来源的声明一律附加该角色。
type RoleBinding struct {
	// Source 为绑定作用的来源载体。
	Source SourceKind `json:"source"`
	// RoleName 为附加的角色名。
	RoleName string `json:"roleName"`
}

// SynthesisPolicy 为合成策略模型：按含义维度的策略 + 源到角色的无条件硬绑定。
type SynthesisPolicy struct {
	// DimPolicies 为各含义维度的合成策略。
	DimPolicies []DimPolicy `json:"dimPolicies"`
	// Roles 为源到角色的无条件硬绑定列表。
	Roles []RoleBinding `json:"roles"`
}

// —— 作品/作品集规则的结构声明（多文件结构性匹配独立成层方案·第八版）——
//
// structure 键为 work / workset 类别的成员与产出唯一落档位（阶段3 起档案面
// 完成切换，阶段5 旧聚合模型类型与 RuleEntry 旧字段已全部移除：档案面不落这
// 些键、不校验与归一，携带任一退役键的条目载入跳过+原因
//（aggRulesRetiredReason））。校验语义按方案「技术要点·六、校验要点」与
// 决策17 至决策21：元数据规则不得带结构；作品规则的作品类型在册、规约下界
// ≥1 的每一轨都有匹配模式（类型面归 AnchorStructureRules 锚定出口）、参与的
// 每一轨都有标识（占位词须在本轨模板里声明过，{所在目录} 保留名免声明——
// 决策17/决策19）、字面项非空且不含花括号（决策21）；说明项的主文件/说明文
// 件两侧模式非空、内容去向合法、文件间关系非空且各对拼接行的占位词须在本边
// 模式里声明过、位次不越界（CF 决策26/27——说明项标识整体退役）；作品集规
// 则的成员条件非空、归集依据三选一必选（决策20：选「序列群键」须成员条件含
// 序列行；选「手动拼接」须非空且占位词都在成员条件里声明过）、集名组合里的
// 占位词须在成员条件里声明过（可空——留空走兜底）；成员的行沿用行级限制
// （不得带作用域附件）。

// StructureIdentityPart 结构标识组合的一个部分（资源轨标识 / 归集依据拼接项 /
// 集名的组成项；说明规则文件间关系的拼接行项复用本形态逐项校验——CF 决策5）：
// 占位词与字面项二选一、各自非空，项序自由
// （决策21①——不必交替）。
type StructureIdentityPart struct {
	// Capture 为占位词对应的捕获组名（词表英文组名，如 作者→author、序号→seq）；
	// 保留名 structureIdentityDirectoryCapture（{所在目录}）取命中文件的直接
	// 父目录、无须在本轨模板里声明（决策19）。
	Capture string `json:"capture,omitempty"`
	// Literal 为字面项：按原文拼进标识值（如 "_"）；写出即须非空且不含花括号
	// （决策21②——花括号是占位词的记号，字面里不能出现）。
	Literal string `json:"literal,omitempty"`
}

// structureIdentityDirectoryCapture 为标识占位项的保留名（{所在目录}）：取
// 命中文件的直接父目录（决策19——「一个目录一件作品、文件名里没有可用段落」
// 的结构由此可写），占位项写本名即免于「占位词须在本轨模板里声明过」的校验。
const structureIdentityDirectoryCapture = "directory"

// StructureGrouping 归集依据（作品集规则 structure.grouping，决策20 三选一）：
// 前两种选法不受「占位词须在成员条件里声明过」约束——取值出自成员作品的主
// 文件，不经占位词。
type StructureGrouping struct {
	// Mode 为选法（三选一取值见下方常量）：seqKey=序列群键（成员条件含序列行
	// 时取这一套的群键）；directory=所属目录（成员作品主文件的直接父目录——
	// 允许「一个目录一个集」）；manual=手动拼接（Parts 的占位词须在成员条件里
	// 声明过，可拼接可加字面）。
	Mode string `json:"mode"`
	// Parts 为手动拼接的项（manual 选法必填；其余选法不落档）。
	Parts []StructureIdentityPart `json:"parts,omitempty"`
	// Scope 为成套范围（决策24，seqKey 选法专属落档）：缺省不写=同目录内成套
	// （键=成员主文件所在目录的目录键加序列各段——同一目录里多套序列按各段
	// 分成几个集）；crossDir=跨目录成套（键=序列各段、不含目录——不同目录里
	// 文件名构成同一序列的文件并成一个集）。跨目录成套而序列行模板只有
	// {序号} 时没有可用的键，保存拦截。旧 seqKey 规则无此字段，读入按缺省
	// 解释（项目未上线，不迁移）；其余选法写出 scope 拒。
	Scope string `json:"scope,omitempty"`
}

// 归集依据的三种选法取值（StructureGrouping.Mode）。
const (
	// StructureGroupingSeqKey 序列群键：取成员作品主文件那一条序列行求值得到
	// 的群键（成套范围见 StructureGrouping.Scope）。
	StructureGroupingSeqKey = "seqKey"
	// StructureGroupingDirectory 所属目录：取成员作品主文件的直接父目录（从
	// 库根算起的完整路径）。
	StructureGroupingDirectory = "directory"
	// StructureGroupingManual 手动拼接：按 Parts 逐项取值（占位词取成员条件
	// 命中行里的捕获、字面原样）。
	StructureGroupingManual = "manual"
)

// StructureGroupingScopeCrossDir 跨目录成套（StructureGrouping.Scope，决策24）：
// 键=序列各段、不含目录。缺省不写（空串）=同目录内成套。
const StructureGroupingScopeCrossDir = "crossDir"

// StructureTrack 作品规则的资源轨声明：轨角色 + 匹配模式行 + 本轨的标识。轨
// 的出现约束与数量不落档，每次求值时取自类型规约。
type StructureTrack struct {
	// Role 为结构角色（类型规约的轨角色值）：必含轨（规约 Min≥1）必须填匹配
	// 模式；角色在册性与必含轨完备性按类型规约锚定（AnchorStructureRules）。
	Role string `json:"role"`
	// Rows 为该轨的匹配模式行（条件行，写法不变）；留空即该轨不参与（可选轨
	// 可缺省）。
	Rows []CondxRow `json:"rows,omitempty"`
	// Identity 为本轨的标识（决策17：每个资源轨有自己的标识，取本轨模板里的
	// 占位词拼接、可含字面项与{所在目录}；各轨拼出的值相等即同一件作品——
	// 主文件轨的值决定是哪件作品）。参与的轨（填了匹配模式）标识非空，留空
	// 保存拦截（「这一轨没有标识，挂不上任何作品」）；标识不预填。
	Identity []StructureIdentityPart `json:"identity,omitempty"`
}

// StructureNotePattern 说明规则单边的匹配模式组（CF 决策26：说明规则=主文件
// 模式＋说明文件模式＋文件间关系——target=主文件〔说明内容要落到的文件〕、
// source=说明文件〔正文来源〕；落档形 structure.notes[].target / .source 各为
// {rows: […]}，条件行写法与资源轨的匹配模式相同、轨内整条求值）。
type StructureNotePattern struct {
	// Rows 为该边的匹配模式行（条件行，写法不变）。
	Rows []CondxRow `json:"rows,omitempty"`
}

// StructureNoteLinkPart 文件间关系拼接行的一个部分（CF 决策5：每一对关系两边
// 各是一条拼接行）：占位项（Capture＋位次 Occur，指本边模式里的哪个占位词）与
// 字面项（Literal）二选一。占位项位次沿用条件行相等值校验的 occur 口径（从 1
// 起，位1 可缺省写 0）；字面项写出即非空且不含花括号（决策21② 同款）。
type StructureNoteLinkPart struct {
	// Capture 为占位词对应的捕获组名（词表英文组名）；须在本边模式里声明过，
	// 位次超出该占位词在本边模式里的出现次数即保存拦截。
	Capture string `json:"capture,omitempty"`
	// Occur 为位次（同一模板里同一占位词出现多次时区分第几处，从 1 起；只出
	// 现一次的占位词位次填 1，缺省 0=位1）。出现次数按本边模式全部行合计的声
	// 明面口径定界（求值取命中行内的绑定，见阶段2）。
	Occur int `json:"occur,omitempty"`
	// Literal 为字面项：按原文拼进本侧取值（如 "第"）。
	Literal string `json:"literal,omitempty"`
}

// StructureNoteLinkPair 文件间关系的一对：两边各按拼接行逐项取值、按字面拼接
// 后两串须相等。
type StructureNoteLinkPair struct {
	// Target 为主文件侧拼接行（占位项取主文件模式命中行里该占位词该位次的捕获）。
	Target []StructureNoteLinkPart `json:"target,omitempty"`
	// Source 为说明文件侧拼接行（占位项取说明文件模式命中行里该占位词该位次的捕获）。
	Source []StructureNoteLinkPart `json:"source,omitempty"`
}

// StructureNoteLink 文件间关系的落档形（structure.notes[].link）：equal 为若
// 干对「拼接行 = 拼接行」，全部成立（各对之间「且」）；sameDirectory 为真时
// 另要求两个文件的直接父目录相同。
type StructureNoteLink struct {
	// Equal 为拼接相等的各对。
	Equal []StructureNoteLinkPair `json:"equal,omitempty"`
	// SameDirectory 为「同一目录」：配对两文件的直接父目录相同。
	SameDirectory bool `json:"sameDirectory,omitempty"`
}

// StructureNote 说明规则条目（CF 决策26/27——说明文件规则改为文件间关系，取
// 代决策25 的「说明项标识挂已成立作品」）：说明规则 structure.notes 的条目形
// 态=主文件模式＋说明文件模式＋文件间关系；产出是主文件上的声明，值＝配对说
// 明文件的正文，不涉及作品、在成件之前求值（配对求值面随 CF 阶段2 落位）。
// 说明项的 identity 字段随 CF 整体退役（决策25 的标识语义不再存在）。
type StructureNote struct {
	// Name 为说明项名（编辑面与解析视图呈现用）。
	Name string `json:"name"`
	// Target 为主文件模式：说明内容要落到哪个文件上（必填，缺少即保存拦截）。
	Target *StructureNotePattern `json:"target,omitempty"`
	// Source 为说明文件模式：正文从哪个文件读（必填，缺少即保存拦截）。
	Source *StructureNotePattern `json:"source,omitempty"`
	// Link 为文件间关系（必填——equal 非空或 sameDirectory 为真，否则保存拦
	// 截：没有关系的两条模式会把库里所有说明文件配到所有主文件上）。
	Link *StructureNoteLink `json:"link,omitempty"`
	// Content 为内容去向（含义维度列表；同一维度至多一项）。
	Content []MetadataDimension `json:"content,omitempty"`
}

// StructureSetMetadata 作品集规则「集的元数据」提取项（CE 阶段1，形态借自提取
// 动作的占位词来源）：声明落到集上；本批 dimension 只允许「简介」、from 只允许
// 占位词（capture），占位词须在成员条件里声明过（与作品集成员作品的元数据提取
// 同一声明面口径）。
type StructureSetMetadata struct {
	// Dimension 为声明到的含义维度（本批只允许 description＝集的站点简介）。
	Dimension MetadataDimension `json:"dimension"`
	// From 为取值来源（本批只允许 capture＝占位词）。
	From ExtractionFrom `json:"from"`
	// Capture 为占位词对应的捕获组名（须在成员条件里声明过）。
	Capture string `json:"capture,omitempty"`
	// Occur 为位次（同一占位词在成员条件里出现多次时区分第几处，从 1 起；
	// 缺省 0=位1）。
	Occur int `json:"occur,omitempty"`
}

// StructureSetNoteContent 作品集说明文件的内容去向（CE 阶段1）：本批只开一项。
type StructureSetNoteContent string

// StructureSetNoteContentWorksetDescription 表示说明文件正文整段落为集的站点
// 简介（作品集规则的说明文件专属；说明规则的 content 合法值不增本值）。
const StructureSetNoteContentWorksetDescription StructureSetNoteContent = "worksetDescription"

// StructureSetNoteLink 作品集说明文件的对上条件（CE 阶段1）：equal 的每一对
// 只有说明文件一边（一条拼接行），另一边恒为「本集的值」（归集依据取值）；各对
// 之间「且」。sameDirectory 为真时另要求说明文件与集内第一个成员的直接父目录
// 相同。
type StructureSetNoteLink struct {
	// Equal 为说明文件侧的拼接行列表（每项是一条拼接行；占位项取说明文件
	// 模式命中行里的捕获，字面项原样拼接）。
	Equal [][]StructureNoteLinkPart `json:"equal,omitempty"`
	// SameDirectory 为「同一目录」：说明文件与集内第一个成员的直接父目录相同。
	SameDirectory bool `json:"sameDirectory,omitempty"`
}

// StructureSetNote 作品集规则「集的说明文件」条目（CE 阶段1，形态借自说明规则
// 的说明项但只有 source 一边）：source=说明文件模式、link=对上条件（只有说明
// 文件一边，另一边恒为本集的值）、content=内容去向（本批只有作品集简介）。
type StructureSetNote struct {
	// Name 为说明文件项名（编辑面与解析视图呈现用）。
	Name string `json:"name"`
	// Source 为说明文件模式：正文从哪个文件读（必填）。
	Source *StructureNotePattern `json:"source,omitempty"`
	// Link 为对上条件：说明文件与集的值的关系（必填——equal 非空或
	// sameDirectory 为真）。
	Link *StructureSetNoteLink `json:"link,omitempty"`
	// Content 为内容去向（本批合法值只有 worksetDescription）。
	Content []StructureSetNoteContent `json:"content,omitempty"`
}

// StructureCover 作品集规则的封面卡（CE 阶段1）：一组条件行，对集内每件成员
// 作品的主文件求值，命中者按成员序取第一件作封面。
type StructureCover struct {
	// Rows 为封面的匹配模式行（条件行写法不变；出现 cover 时须非空）。
	Rows []CondxRow `json:"rows,omitempty"`
}

// StructureMember 作品集规则的成员条件组：以成员作品的主文件求条件。
type StructureMember struct {
	// Rows 为该成员组的匹配模式行（条件行，写法不变；沿用行级限制——不得带
	// 作用域附件）。
	Rows []CondxRow `json:"rows,omitempty"`
}

// StructureCardRef 结构规则提取动作的按卡引用（决策22·第九版——提取动作的
// `row` 行号引用对结构规则退役，改为引用一张卡）：两类卡二选一——资源轨卡按
// 轨角色值、作品集成员条件卡按组序（1 起落档序）。JSON 键形取与落档字段同名
// 的最自洽键（trackRole / memberGroup，包在提取动作的 card 键内）；被引用的卡
// 须存在，且动作占位词在该卡匹配模式里声明过（校验见 validateStructureExtractions）。
// 说明文件卡（noteName）随决策25 退役：作品规则不再有说明文件（说明文件写在
// 说明规则里），说明规则又没有提取动作（决策25 收窄）——说明卡引用两面无处
// 落地，键随之消亡（携带该键的旧条目本就属被拒形态，载入按卡不存在拒绝）。
type StructureCardRef struct {
	// TrackRole 为资源轨卡引用：轨角色值（与 StructureTrack.Role 同域；须为
	// 该规则参与轨——填了匹配模式的轨）。
	TrackRole string `json:"trackRole,omitempty"`
	// MemberGroup 为作品集成员条件卡引用：组序（1 起，structure.members 落档
	// 序）。
	MemberGroup int `json:"memberGroup,omitempty"`
}

// RuleStructure 规则的结构声明（work / workset / note 类别专属落档位）：
// 作品规则填 WorkType / Tracks，作品集规则填 Members / Grouping / Name 与 CE
// 四区（SetMetadata / SetNotes / Cover / Parent），说明规则只填 Notes（决策
// 25）——对方的形态字段在场即构造校验拒绝。规则级标识已退役（第八版·决策17
// 至决策20）：作品规则的标识挂在每个资源轨上，作品集规则的归集依据为
// structure.grouping；说明规则改写主文件模式＋说明文件模式＋文件间关系（CF
// 决策26/27），说明项标识随 CF 整体退役。
type RuleStructure struct {
	// WorkType 为作品类型（资源类型值；work 形态必填，在册性按类型规约锚定）。
	WorkType string `json:"workType,omitempty"`
	// Tracks 为资源轨声明（work 形态；每轨自带标识）。
	Tracks []StructureTrack `json:"tracks,omitempty"`
	// Notes 为说明文件声明（note 形态专属——决策25：说明文件只写在说明规则
	// 里，作品规则携带即拒并指路；每项=主文件模式＋说明文件模式＋文件间关系，
	// CF 决策26/27）。
	Notes []StructureNote `json:"notes,omitempty"`
	// Members 为成员条件组（workset 形态）。
	Members []StructureMember `json:"members,omitempty"`
	// Grouping 为归集依据（workset 形态，三选一必选——决策20）。
	Grouping *StructureGrouping `json:"grouping,omitempty"`
	// Name 为集名组合（workset 形态，可空——留空走兜底）：占位词只认成员条件
	// 里声明过的；取不到或组内不一致时用本组的归集依据取值兜底。
	Name []StructureIdentityPart `json:"name,omitempty"`
	// SetMetadata 为集的元数据提取项（workset 形态，CE 阶段1）：形态同元数据
	// 规则的提取动作、声明落到集上；本批维度只有「简介」、来源只有占位词，占位
	// 词须在成员条件里声明过。
	SetMetadata []StructureSetMetadata `json:"setMetadata,omitempty"`
	// SetNotes 为集的说明文件项（workset 形态，CE 阶段1）：说明文件模式＋对上
	// 条件＋内容去向；对上条件只有说明文件一边、另一边恒为本集的值。
	SetNotes []StructureSetNote `json:"setNotes,omitempty"`
	// Cover 为封面卡（workset 形态，CE 阶段1）：条件行匹配集内成员作品的主
	// 文件，命中多件取成员序第一件。
	Cover *StructureCover `json:"cover,omitempty"`
	// Parent 为父集标识拼接行（workset 形态，CE 阶段1）：形态同集名，占位词
	// 须在成员条件里声明过。
	Parent []StructureIdentityPart `json:"parent,omitempty"`
}

// validateRuleStructure 结构声明的形态与内容校验（work / workset / note 各自的
// 字段面，严格形态与载入形态共用；类型在册性与必含轨完备性须类型索引，归
// AnchorStructureRules 锚定出口）。
func validateRuleStructure(rj *ruleEntryJSON) error {
	if rj.Structure == nil {
		return fmt.Errorf("规则 %q 为%s，缺少结构声明（structure）", rj.ID, ruleCategoryLabel(rj.Category))
	}
	switch rj.Category {
	case RuleCategoryWork:
		return validateWorkStructure(rj.ID, rj.Structure)
	case RuleCategoryNote:
		return validateNoteStructure(rj.ID, rj.Structure)
	}
	return validateWorksetStructure(rj.ID, rj.Structure)
}

// ruleCategoryLabel 类别的呈现名（校验文案用；空串=元数据缺省类别）。
func ruleCategoryLabel(c RuleCategory) string {
	switch c {
	case RuleCategoryWork:
		return "作品规则"
	case RuleCategoryWorkset:
		return "作品集规则"
	case RuleCategoryNote:
		return "说明规则"
	}
	return "元数据规则"
}

// validateStructureIdentityParts 结构标识组合的逐项形态校验：占位词与字面项
// 二选一、字面项非空且不含花括号（决策21②——「花括号是占位词的记号，字面
// 里不能出现」）；占位项与字面项顺序自由（决策21①，不另立约束）；相邻两项
// 都是占位项时只提示不拦——提示归前端，校验侧不拦（决策21③）。
func validateStructureIdentityParts(ruleID, label string, parts []StructureIdentityPart) error {
	for i := range parts {
		p := &parts[i]
		switch {
		case p.Capture != "" && p.Literal != "":
			return fmt.Errorf("规则 %q 的%s第 %d 项形态非法：占位词（capture）与字面项（literal）二选一", ruleID, label, i+1)
		case p.Capture == "" && p.Literal == "":
			return fmt.Errorf("规则 %q 的%s第 %d 项为空：占位词与字面项至少写一项，字面项不得留空", ruleID, label, i+1)
		case p.Literal != "" && strings.ContainsAny(p.Literal, "{}"):
			return fmt.Errorf("规则 %q 的%s第 %d 项字面含花括号：花括号是占位词的记号，字面里不能出现", ruleID, label, i+1)
		}
	}
	return nil
}

// validateStructureIdentityCaptures 标识占位词的声明面校验：占位词须在承载
// 模板（轨/说明项自己的匹配模式）里声明过，保存拦截；{所在目录} 保留名免
// 声明（决策19——取命中文件的直接父目录）。label 为「〈承载者〉的标识」形态
// 的呈现片段。
func validateStructureIdentityCaptures(ruleID, label string, parts []StructureIdentityPart, captures map[string]bool) error {
	for _, p := range parts {
		if p.Capture != "" && p.Capture != structureIdentityDirectoryCapture && !captures[p.Capture] {
			return fmt.Errorf("规则 %q 的%s占位词 %q 未在匹配模式的声明面内（占位词须在本轨模板里声明过；{所在目录} 可直接写）", ruleID, label, p.Capture)
		}
	}
	return nil
}

// structureRowCaptures 收集条件行列表声明面内的裸捕获组名（不含行号前缀与
// 库名单规范名后缀）：结构声明的标识项按轨内名字引用，与提取
// 引用的行号前缀口径（declaredConditionCaptures）不同源不同名。
func structureRowCaptures(rows []CondxRow, includeRepeat bool) map[string]bool {
	out := map[string]bool{}
	for _, leaf := range condxLeafRowsOf(rows) {
		caps, repeats, err := condxCapturesOf(leaf.row.Condition)
		if err != nil {
			continue // 模板非法由行编译校验另行拦截
		}
		for _, en := range caps {
			out[en] = true
		}
		if includeRepeat {
			for _, repeat := range repeats {
				out[repeat.En] = true
			}
		}
	}
	return out
}

// structureRowCaptureCounts 条件行列表声明面内各占位词的出现次数（位次化组名
// 剥 __N 后缀按词根计）：说明规则文件间关系拼接行占位项的位次校验按本边模式
// 里的出现次数定界（CF 决策5——位次超出出现次数保存拦截）。模板非法的行不计
// （由行编译校验另行拦截）。
func structureRowCaptureCounts(rows []CondxRow) map[string]int {
	out := map[string]int{}
	for _, leaf := range condxLeafRowsOf(rows) {
		caps, _, err := condxCapturesOf(leaf.row.Condition)
		if err != nil {
			continue // 模板非法由行编译校验另行拦截
		}
		for _, en := range caps {
			out[condxRepeatEnOfCapture(en)]++
		}
	}
	return out
}

// structureCardRows 结构规则的按卡引用 → 该卡承载的匹配模式行（决策22 取值
// 声明面与提取求值共用）：资源轨卡=参与轨（填了匹配模式）的行表、成员条件卡
// =第 memberGroup 组的行表。卡缺席（角色不在档、组序越界、引用类别错位）返
// 回 nil 与 false——构造校验拒绝的形态，求值面按零产出防御。
func structureCardRows(s *RuleStructure, ref *StructureCardRef) ([]CondxRow, bool) {
	if s == nil || ref == nil {
		return nil, false
	}
	switch {
	case ref.TrackRole != "" && ref.MemberGroup == 0:
		for i := range s.Tracks {
			if s.Tracks[i].Role == ref.TrackRole && len(s.Tracks[i].Rows) > 0 {
				return s.Tracks[i].Rows, true
			}
		}
	case ref.MemberGroup > 0 && ref.TrackRole == "":
		if ref.MemberGroup <= len(s.Members) && len(s.Members[ref.MemberGroup-1].Rows) > 0 {
			return s.Members[ref.MemberGroup-1].Rows, true
		}
	}
	return nil, false
}

// validateStructureExtractions 结构规则提取动作的按卡引用校验（决策22·第九版
// 返工说明③①——行号展平口径作废替换，不是保留叠加）：来源只支持占位词一种
// （其余来源依赖逐文件求值段上下文或作用域，本批不接，风险8——编辑面同口径
// 不列出）；生效条件（when）同理不支持；集名维度维持退役（提取到集名=拒，
// 技术要点十第 7 条）；`row` 行号引用退役（携带即拒）；引用面=「被引用的卡
// 存在（work：参与轨；workset：成员条件组序在档），且占位词在该卡的匹配模式
// 里声明过（裸组名口径，structureRowCaptures）」。三面共用（构造/保存/预览
// 入口经 validateCaptureExtractionDeclared 分派）。说明规则没有提取动作（决
// 策25 收窄——本函数经 prepareRuleEntryJSON 之外的入口到达时，说明规则条目
// 已被带提取动作即拒拦下，到不了这里）。
func validateStructureExtractions(rule *RuleEntry) error {
	s := rule.Structure
	work := rule.Category == RuleCategoryWork
	workset := rule.Category == RuleCategoryWorkset
	for i := range rule.Extractions {
		action := &rule.Extractions[i]
		label := fmt.Sprintf("规则 %q 的第 %d 条提取动作", rule.ID, i+1)
		if action.When != nil {
			return fmt.Errorf("%s携带生效条件（when）：结构规则的提取动作不支持生效条件（决策22 第 5 条）", label)
		}
		if action.From != FromCapture {
			return fmt.Errorf("%s的取值来源 %q 非法：结构规则只支持占位词来源（capture，取自命中行的捕获；其余来源本批不接，须另写一条元数据规则）", label, string(action.From))
		}
		if action.Dimension == DimCollection {
			return fmt.Errorf("%s声明到集名维度：集名维度已退役，结构规则不能把值提取到集名（决策22 第 7 条）", label)
		}
		if action.Row != 0 {
			return fmt.Errorf("%s携带行号引用（row）：行号引用对结构规则已退役，改为按卡引用（card：资源轨卡 trackRole / 作品集成员条件卡 memberGroup）", label)
		}
		if action.Card == nil {
			return fmt.Errorf("%s缺少按卡引用（card）：须引用一张卡（资源轨卡 trackRole / 作品集成员条件卡 memberGroup）", label)
		}
		cardSet := 0
		if action.Card.TrackRole != "" {
			cardSet++
		}
		if action.Card.MemberGroup > 0 {
			cardSet++
		}
		if cardSet != 1 {
			return fmt.Errorf("%s的按卡引用形态非法：两类卡二选一（trackRole / memberGroup 只携其一）", label)
		}
		if work && action.Card.MemberGroup > 0 {
			return fmt.Errorf("%s引用成员条件卡（memberGroup）：成员条件属作品集规则，作品规则的卡为资源轨卡（trackRole）", label)
		}
		if workset && action.Card.TrackRole != "" {
			return fmt.Errorf("%s引用资源轨卡（trackRole）：轨属作品规则，作品集规则的卡为成员条件卡（memberGroup 组序）", label)
		}
		rows, ok := structureCardRows(s, action.Card)
		if !ok {
			return fmt.Errorf("%s引用的卡不存在：按引用核对该规则的%s（角色值须在档且参与——填了匹配模式；组序在 1..N 内）", label, structureCardKindLabel(action.Card))
		}
		if action.CaptureName == "" {
			return fmt.Errorf("%s缺少占位词（captureName）：值取自所引用卡命中行里同名占位词的捕获", label)
		}
		if !structureRowCaptures(rows, true)[action.CaptureName] {
			return fmt.Errorf("%s引用的%s里占位词 %q 未在该卡匹配模式中声明（占位词须在被引用卡的模板里声明过）",
				label, structureCardKindLabel(action.Card), action.CaptureName)
		}
	}
	return nil
}

// structureCardKindLabel 按卡引用的类别呈现片段（错误文案用）。
func structureCardKindLabel(ref *StructureCardRef) string {
	if ref.TrackRole != "" {
		return fmt.Sprintf("资源轨卡（trackRole=%q）", ref.TrackRole)
	}
	return fmt.Sprintf("成员条件卡（memberGroup=%d）", ref.MemberGroup)
}

// structureRowsHaveSeqTarget 报告条件行列表是否含序列目标行（作品集归集依据
// 选「序列群键」的前提，与分组绑定「保留名只选自序列目标行」同口径）。
func structureRowsHaveSeqTarget(rows []CondxRow) bool {
	for _, leaf := range condxLeafRowsOf(rows) {
		if leaf.row.Condition.Target == CondxTargetSeq {
			return true
		}
	}
	return false
}

// structureSeqRowKeyless 报告一条序列行模板除 {序号} 外的必选键段是否为空
// （决策24① 保存闸判据——与行内群键同源：键段=必选非序号捕获，{序号} 位次
// 变体（seq__N）与可选词位捕获不进键，字面段跨成员恒同也不进键；键段为空即
// 「模板只有 {序号}」的形态，行内群键恒为空串、跨目录成套没有可用的键）。
// 模板非法按无键保守判 true（行编译校验另行拦截）。
func structureSeqRowKeyless(c *Condx) bool {
	_, captures, _, optCaptures, err := deriveCondxTemplate(c.Format.Tpl, deriveOpts{allowKey: true, requireSeq: true})
	if err != nil {
		return true
	}
	optSet := make(map[string]bool, len(optCaptures))
	for _, name := range optCaptures {
		optSet[name] = true
	}
	for _, name := range captures {
		if condxRepeatEnOfCapture(name) == "seq" || optSet[name] {
			continue
		}
		return false
	}
	return true
}

// validateWorkStructure 作品规则的结构校验（第八版·决策17/21，第十一版·决策25
// 收口）：类型非空、不带说明文件（决策25——带着即拒并指路「说明文件写在说明
// 规则里」）、轨角色唯一、参与的每一轨（填了匹配模式）都有标识且标识占位词须
// 在本轨模板里声明过（{所在目录} 保留名免声明）、字面项非空且不含花括号；「占
// 位词须已声明」的缺口保存拦截。标识留空=挂不上任何作品（求值面按挂不上处置）。
func validateWorkStructure(ruleID string, s *RuleStructure) error {
	if s.WorkType == "" {
		return fmt.Errorf("规则 %q 的结构声明缺少作品类型（structure.workType）", ruleID)
	}
	if len(s.Notes) > 0 {
		return fmt.Errorf("规则 %q 的结构声明携带说明文件（notes）：说明文件写在说明规则里（决策25——作品规则不再有说明文件，说明项整体迁入第四类「说明规则」）", ruleID)
	}
	if len(s.Members) > 0 || s.Grouping != nil || len(s.Name) > 0 ||
		len(s.SetMetadata) > 0 || len(s.SetNotes) > 0 || s.Cover != nil || len(s.Parent) > 0 {
		return fmt.Errorf("规则 %q 的结构声明携带作品集形态字段（members / grouping / name / setMetadata / setNotes / cover / parent）：作品规则只填 workType / tracks", ruleID)
	}
	seenRoles := make(map[string]bool, len(s.Tracks))
	for i := range s.Tracks {
		track := &s.Tracks[i]
		if track.Role == "" {
			return fmt.Errorf("规则 %q 的资源轨缺少角色（role）", ruleID)
		}
		if seenRoles[track.Role] {
			return fmt.Errorf("规则 %q 的资源轨角色重复: %q（该类型的轨逐轨一张卡，每角色至多一轨）", ruleID, track.Role)
		}
		seenRoles[track.Role] = true
		if len(track.Rows) == 0 {
			if len(track.Identity) > 0 {
				return fmt.Errorf("规则 %q 的轨 %q 没有匹配模式（不参与），标识声明无效", ruleID, track.Role)
			}
			continue
		}
		if _, err := CompileRuleConditions(track.Rows); err != nil {
			return fmt.Errorf("规则 %q 的轨 %q 匹配模式非法: %w", ruleID, track.Role, err)
		}
		// 参与的轨标识非空（自决校验口径：留空=挂不上，保存拦截并提示）。
		if len(track.Identity) == 0 {
			return fmt.Errorf("规则 %q 的轨 %q 没有标识，挂不上任何作品（标识取本轨模板里的占位词拼接，可含字面项与{所在目录}）", ruleID, track.Role)
		}
		label := fmt.Sprintf("轨 %q 的标识", track.Role)
		if err := validateStructureIdentityParts(ruleID, label, track.Identity); err != nil {
			return err
		}
		if err := validateStructureIdentityCaptures(ruleID, label, track.Identity, structureRowCaptures(track.Rows, false)); err != nil {
			return err
		}
	}
	return nil
}

// validateNoteStructure 说明规则的结构校验（CF 决策26/27——说明规则=主文件模
// 式＋说明文件模式＋文件间关系，取代决策25 的说明项标识挂靠；说明项标识整体
// 退役）：只填 notes 且至少一份，带作品类型、资源轨或成员条件（work/workset
// 形态字段）即拒；说明项的校验——名称、主文件/说明文件两侧模式非空且合法、
// 文件间关系非空且各对拼接行合法（validateNoteLink）、内容去向合法（同一维度
// 至多一项）。
func validateNoteStructure(ruleID string, s *RuleStructure) error {
	if s.WorkType != "" || len(s.Tracks) > 0 || len(s.Members) > 0 || s.Grouping != nil || len(s.Name) > 0 ||
		len(s.SetMetadata) > 0 || len(s.SetNotes) > 0 || s.Cover != nil || len(s.Parent) > 0 {
		return fmt.Errorf("规则 %q 的结构声明携带作品/作品集形态字段（workType / tracks / members / grouping / name / setMetadata / setNotes / cover / parent）：说明规则只填 notes（说明文件写在说明规则里，不认作品、不认成员）", ruleID)
	}
	if len(s.Notes) == 0 {
		return fmt.Errorf("规则 %q 的结构声明缺少说明文件（structure.notes）：说明规则至少有一份说明文件", ruleID)
	}
	for i := range s.Notes {
		note := &s.Notes[i]
		if note.Name == "" {
			return fmt.Errorf("规则 %q 的说明项缺少名称（name）", ruleID)
		}
		if note.Target == nil || len(note.Target.Rows) == 0 {
			return fmt.Errorf("规则 %q 的说明项 %q 缺少主文件模式（target.rows）：主文件=说明内容要落到的文件（旧形态的说明项匹配模式 rows 已随 CF 退役，按主文件模式 target 与说明文件模式 source 重写）", ruleID, note.Name)
		}
		if _, err := CompileRuleConditions(note.Target.Rows); err != nil {
			return fmt.Errorf("规则 %q 的说明项 %q 主文件模式非法: %w", ruleID, note.Name, err)
		}
		if note.Source == nil || len(note.Source.Rows) == 0 {
			return fmt.Errorf("规则 %q 的说明项 %q 缺少说明文件模式（source.rows）：说明文件=正文来源（旧形态的说明项匹配模式 rows 已随 CF 退役，按主文件模式 target 与说明文件模式 source 重写）", ruleID, note.Name)
		}
		if _, err := CompileRuleConditions(note.Source.Rows); err != nil {
			return fmt.Errorf("规则 %q 的说明项 %q 说明文件模式非法: %w", ruleID, note.Name, err)
		}
		if err := validateNoteLink(ruleID, note.Name, note.Link, note.Target.Rows, note.Source.Rows); err != nil {
			return err
		}
		if len(note.Content) == 0 {
			return fmt.Errorf("规则 %q 的说明项 %q 缺少内容去向（content）", ruleID, note.Name)
		}
		seenDims := make(map[MetadataDimension]bool, len(note.Content))
		for _, dim := range note.Content {
			if !knownBindingDimensions[dim] {
				return fmt.Errorf("规则 %q 的说明项 %q 内容去向非法: %q（作者/标签/标题/作品集/描述）", ruleID, note.Name, string(dim))
			}
			if seenDims[dim] {
				return fmt.Errorf("规则 %q 的说明项 %q 内容去向重复: %q（同一维度至多一项）", ruleID, note.Name, string(dim))
			}
			seenDims[dim] = true
		}
	}
	return nil
}

// validateNoteLink 文件间关系的校验（CF 决策5）：关系非空（equal 非空或
// sameDirectory 为真，否则保存拦截——没有关系的两条模式会把库里所有说明文件
// 配到所有主文件上）；每一对两边各是一条拼接行，逐项形态走
// validateStructureIdentityParts（二选一/非空/字面不含花括号——决策21 同款），
// 占位项须在本边模式里声明过且位次不越界（文案与条件行相等值校验同款）。
func validateNoteLink(ruleID, noteName string, link *StructureNoteLink, targetRows, sourceRows []CondxRow) error {
	if link == nil || (len(link.Equal) == 0 && !link.SameDirectory) {
		return fmt.Errorf("规则 %q 的说明项 %q 缺少文件间关系（link）：关系为空会把库里所有说明文件配到所有主文件上——至少写一对拼接相等（equal），或勾「同一目录」（sameDirectory）", ruleID, noteName)
	}
	targetCaps := structureRowCaptureCounts(targetRows)
	sourceCaps := structureRowCaptureCounts(sourceRows)
	for i := range link.Equal {
		pair := &link.Equal[i]
		label := fmt.Sprintf("说明项 %q 的关系第 %d 对", noteName, i+1)
		if err := validateNoteLinkSide(ruleID, label, "主文件", "target", pair.Target, targetCaps); err != nil {
			return err
		}
		if err := validateNoteLinkSide(ruleID, label, "说明文件", "source", pair.Source, sourceCaps); err != nil {
			return err
		}
	}
	return nil
}

// validateNoteLinkSide 关系一对的单边拼接行校验：非空；逐项形态（二选一/非空/
// 字面不含花括号——决策21 同款，经 validateStructureIdentityParts 复用校验）；
// 占位项声明面（须在本边模式里声明过）与位次（不越界、负位次拒）。
func validateNoteLinkSide(ruleID, label, side, key string, parts []StructureNoteLinkPart, caps map[string]int) error {
	if len(parts) == 0 {
		return fmt.Errorf("规则 %q 的%s缺少%s侧拼接行（%s）：每一对两边各是一条拼接行，项为占位项或字面项", ruleID, label, side, key)
	}
	form := make([]StructureIdentityPart, len(parts))
	for j := range parts {
		form[j] = StructureIdentityPart{Capture: parts[j].Capture, Literal: parts[j].Literal}
	}
	if err := validateStructureIdentityParts(ruleID, fmt.Sprintf("%s%s侧拼接行", label, side), form); err != nil {
		return err
	}
	for j := range parts {
		p := &parts[j]
		if p.Capture == "" {
			continue // 字面项无声明面
		}
		if p.Occur < 0 {
			return fmt.Errorf("规则 %q 的%s%s侧拼接行第 %d 项占位词 {%s} 的位次 %d 无效（位次从 1 起）", ruleID, label, side, j+1, p.Capture, p.Occur)
		}
		n := caps[p.Capture]
		if n == 0 {
			return fmt.Errorf("规则 %q 的%s%s侧拼接行引用的占位词 {%s} 不在%s模式的声明面内（占位词须在本边模式里声明过）", ruleID, label, side, p.Capture, side)
		}
		if p.Occur > n {
			return fmt.Errorf("规则 %q 的%s%s侧拼接行引用的占位词 {%s} 的位次 %d 超出该占位词在%s模式里的出现次数 %d", ruleID, label, side, p.Capture, p.Occur, side, n)
		}
	}
	return nil
}

// validateWorksetStructure 作品集规则的结构校验（第八版·决策20/21；CE 阶段1
// 增四区）：成员条件非空、成员行沿用行级限制（不得带作用域附件）、归集依据三
// 选一必选（选「序列群键」须成员条件含序列行；选「手动拼接」须非空且占位词都
// 在成员条件里声明过；「所属目录」不受声明面约束）、集名组合可空（留空走兜
// 底），非空时占位词须在成员条件里声明过（集名只认成员条件里的占位词）；集的
// 元数据/说明文件/封面/父集标识四区按各自形态与声明面校验。
func validateWorksetStructure(ruleID string, s *RuleStructure) error {
	if s.WorkType != "" || len(s.Tracks) > 0 || len(s.Notes) > 0 {
		return fmt.Errorf("规则 %q 的结构声明携带作品形态字段（workType / tracks / notes）：作品集规则只填 members / grouping / name 与 setMetadata / setNotes / cover / parent", ruleID)
	}
	if len(s.Members) == 0 {
		return fmt.Errorf("规则 %q 的结构声明缺少成员条件（structure.members）", ruleID)
	}
	declared := map[string]bool{}
	haveSeq := false
	for i := range s.Members {
		member := &s.Members[i]
		if len(member.Rows) == 0 {
			return fmt.Errorf("规则 %q 的第 %d 个成员条件缺少匹配模式", ruleID, i+1)
		}
		if err := validateStructureMemberRows(ruleID, i, member.Rows); err != nil {
			return err
		}
		if _, err := CompileRuleConditions(member.Rows); err != nil {
			return fmt.Errorf("规则 %q 的第 %d 个成员条件匹配模式非法: %w", ruleID, i+1, err)
		}
		for name := range structureRowCaptures(member.Rows, false) {
			declared[name] = true
		}
		if structureRowsHaveSeqTarget(member.Rows) {
			haveSeq = true
		}
	}
	// 归集依据三选一必选（决策20）。
	if s.Grouping == nil {
		return fmt.Errorf("规则 %q 的结构声明缺少归集依据（structure.grouping：seqKey=序列群键 / directory=所属目录 / manual=手动拼接 三选一）", ruleID)
	}
	// 成套范围 scope 为序列群键选法专属（决策24），其余选法写出即拒。
	if s.Grouping.Scope != "" && s.Grouping.Mode != StructureGroupingSeqKey {
		return fmt.Errorf("规则 %q 的成套范围（scope）只在归集依据选「序列群键」时有效，选法 %q 不得携带", ruleID, s.Grouping.Mode)
	}
	switch s.Grouping.Mode {
	case StructureGroupingSeqKey:
		if !haveSeq {
			return fmt.Errorf("规则 %q 的归集依据选了序列群键（seqKey），成员条件里没有序列行（须含序列行才能取这一套的群键）", ruleID)
		}
		switch s.Grouping.Scope {
		case "":
			// 缺省＝同目录内成套（旧 seqKey 规则无 scope 字段，读入按缺省解释）。
		case StructureGroupingScopeCrossDir:
			// 跨目录成套而序列行模板只有 {序号}（除 {序号} 外无必选键段，判
			// 据与行内群键同源——structureSeqRowKeyless）时键恒空，保存拦截
			// （决策24·技术要点六）。
			for i := range s.Members {
				for _, leaf := range condxLeafRowsOf(s.Members[i].Rows) {
					if leaf.row.Condition.Target == CondxTargetSeq && structureSeqRowKeyless(leaf.row.Condition) {
						return fmt.Errorf("规则 %q 的第 %d 个成员条件的第 %d 行序列行模板只有 {序号}（除 {序号} 外无必选取值词），选「跨目录成套」没有可用的键：请在序列行模板里保留 {序号} 以外的必选取值词，或改选缺省的「同目录内成套」", ruleID, i+1, leaf.no)
					}
				}
			}
		default:
			return fmt.Errorf("规则 %q 的成套范围非法: %q（不写=同目录内成套 / crossDir=跨目录成套）", ruleID, s.Grouping.Scope)
		}
	case StructureGroupingDirectory:
		// 所属目录：取成员作品主文件的直接父目录，不受「占位词须声明」约束。
	case StructureGroupingManual:
		if len(s.Grouping.Parts) == 0 {
			return fmt.Errorf("规则 %q 的归集依据选了手动拼接（manual），缺少拼接项（parts）", ruleID)
		}
		if err := validateStructureIdentityParts(ruleID, "归集依据", s.Grouping.Parts); err != nil {
			return err
		}
		for _, p := range s.Grouping.Parts {
			if p.Capture != "" && !declared[p.Capture] {
				return fmt.Errorf("规则 %q 的归集依据占位词 %q 未在成员条件中声明过（候选项只列成员条件里出现过的占位词）", ruleID, p.Capture)
			}
		}
	default:
		return fmt.Errorf("规则 %q 的归集依据非法: %q（seqKey=序列群键 / directory=所属目录 / manual=手动拼接 三选一）", ruleID, s.Grouping.Mode)
	}
	// 集名可空（留空走兜底）；非空时逐项校验形态与声明面，且至少含一个占位
	// 词项（集名只认占位词，不设手打名字）。
	if len(s.Name) > 0 {
		if err := validateStructureIdentityParts(ruleID, "集名", s.Name); err != nil {
			return err
		}
		hasCapture := false
		for _, item := range s.Name {
			if item.Capture != "" {
				hasCapture = true
			}
			if item.Capture != "" && !declared[item.Capture] {
				return fmt.Errorf("规则 %q 的集名占位词 %q 未在成员条件中声明过（集名只认成员条件里的占位词；想用目录名，就在成员条件里加一行目录名并留占位词）", ruleID, item.Capture)
			}
		}
		if !hasCapture {
			return fmt.Errorf("规则 %q 的集名组合至少含一个占位词项（集名只认占位词，不设手打名字；想留空走兜底就删掉集名组合）", ruleID)
		}
	}
	// CE 阶段1 四区：集的元数据 / 集的说明文件 / 封面 / 父集标识。四项缺席
	// 即零值＝未配，旧档案照常载入。
	if err := validateWorksetSetMetadata(ruleID, s.SetMetadata, declared); err != nil {
		return err
	}
	if err := validateWorksetSetNotes(ruleID, s.SetNotes); err != nil {
		return err
	}
	if s.Cover != nil {
		if len(s.Cover.Rows) == 0 {
			return fmt.Errorf("规则 %q 的封面卡缺少条件行（cover.rows）：出现封面卡片时条件行不得为空", ruleID)
		}
		if _, err := CompileRuleConditions(s.Cover.Rows); err != nil {
			return fmt.Errorf("规则 %q 的封面卡条件行非法: %w", ruleID, err)
		}
	}
	if len(s.Parent) > 0 {
		if err := validateStructureIdentityParts(ruleID, "父集标识", s.Parent); err != nil {
			return err
		}
		for _, item := range s.Parent {
			if item.Capture != "" && !declared[item.Capture] {
				return fmt.Errorf("规则 %q 的父集标识占位词 %q 未在成员条件中声明过（父集标识只认成员条件里的占位词）", ruleID, item.Capture)
			}
		}
	}
	return nil
}

// validateWorksetSetMetadata 集的元数据提取项的校验（CE 阶段1）：维度只允许
// 「简介」、来源只允许占位词、占位词须在成员条件里声明过（与作品集成员作品的
// 元数据提取同一声明面口径——declared 即成员条件声明的合集）、位次非负。
func validateWorksetSetMetadata(ruleID string, items []StructureSetMetadata, declared map[string]bool) error {
	for i := range items {
		item := &items[i]
		label := fmt.Sprintf("规则 %q 的第 %d 条集的元数据", ruleID, i+1)
		if item.Dimension != DimDescription {
			return fmt.Errorf("%s维度 %q 非法：本批只开放「简介」（description）", label, string(item.Dimension))
		}
		if item.From != FromCapture {
			return fmt.Errorf("%s的取值来源 %q 非法：本批只支持占位词来源（capture，取自成员条件命中行）", label, string(item.From))
		}
		if item.Capture == "" {
			return fmt.Errorf("%s缺少占位词（capture）：值取自成员条件命中行里同名占位词的捕获", label)
		}
		if item.Occur < 0 {
			return fmt.Errorf("%s占位词 {%s} 的位次 %d 无效（位次从 1 起）", label, item.Capture, item.Occur)
		}
		if !declared[item.Capture] {
			return fmt.Errorf("%s占位词 %q 未在成员条件中声明过（占位词须在成员条件里声明过——与成员作品的元数据提取同一口径）", label, item.Capture)
		}
	}
	return nil
}

// validateWorksetSetNotes 集的说明文件项的校验（CE 阶段1）：名称、说明文件模式
// 非空且合法、对上条件非空（equal 非空或 sameDirectory 为真）且每对拼接行合
// 法（占位词须在 source 模式里声明过、位次不越界——复用说明规则文件间关系的
// 单边校验 validateNoteLinkSide）、内容去向合法（本批只有 worksetDescription）。
func validateWorksetSetNotes(ruleID string, notes []StructureSetNote) error {
	for i := range notes {
		note := &notes[i]
		label := fmt.Sprintf("规则 %q 的第 %d 份集的说明文件", ruleID, i+1)
		if note.Name == "" {
			return fmt.Errorf("%s缺少名称（name）", label)
		}
		if note.Source == nil || len(note.Source.Rows) == 0 {
			return fmt.Errorf("%s %q 缺少说明文件模式（source.rows）：说明文件=正文来源", label, note.Name)
		}
		if _, err := CompileRuleConditions(note.Source.Rows); err != nil {
			return fmt.Errorf("%s %q 的说明文件模式非法: %w", label, note.Name, err)
		}
		if note.Link == nil || (len(note.Link.Equal) == 0 && !note.Link.SameDirectory) {
			return fmt.Errorf("%s %q 缺少对上条件（link）：至少写一对拼接相等（equal），或勾「同一目录」（sameDirectory）", label, note.Name)
		}
		sourceCaps := structureRowCaptureCounts(note.Source.Rows)
		for j := range note.Link.Equal {
			pairLabel := fmt.Sprintf("集的说明文件 %q 的对上条件第 %d 对", note.Name, j+1)
			if err := validateNoteLinkSide(ruleID, pairLabel, "说明文件", "source", note.Link.Equal[j], sourceCaps); err != nil {
				return err
			}
		}
		if len(note.Content) == 0 {
			return fmt.Errorf("%s %q 缺少内容去向（content）", label, note.Name)
		}
		seen := make(map[StructureSetNoteContent]bool, len(note.Content))
		for _, content := range note.Content {
			if content != StructureSetNoteContentWorksetDescription {
				return fmt.Errorf("%s %q 内容去向非法: %q（本批只有 worksetDescription＝作品集简介）", label, note.Name, string(content))
			}
			if seen[content] {
				return fmt.Errorf("%s %q 内容去向重复: %q（同一去向至多一项）", label, note.Name, string(content))
			}
			seen[content] = true
		}
	}
	return nil
}

// validateStructureMemberRows 成员行的行级限制：不得带作用域附件（refScope
// ——成员条件面向成员作品的主文件，无跨规则引用语义）。
func validateStructureMemberRows(ruleID string, index int, rows []CondxRow) error {
	for _, leaf := range condxLeafRowsOf(rows) {
		for _, a := range leaf.row.Condition.Attach {
			if a.Kind == CondxAttachRefScope {
				return fmt.Errorf("规则 %q 的第 %d 个成员条件的第 %d 行携带作用域附件（refScope）：成员行不得带作用域附件", ruleID, index+1, leaf.no)
			}
		}
	}
	return nil
}

// AnchorStructureRules 结构规则（work 类别）的类型锚定：引用的作品类型不在
// 资源类型注册表投影即停用并告警（沿聚合规则的悬空先例）；类型规约里下界
// ≥1 的每一轨（必含轨）都必须有匹配模式、轨角色须在规约之内，缺口整条停用
// 并告警（识别求值随之跳过）。作品集规则无类型引用，不参与锚定。类型索引
// 缺席（查询失败/上下文不可用）时全部作品规则按悬空处理。纯函数，改动只落
// 内存态档案对象、不回写存储——每次载入按当轮投影重新锚定；识别轮与规则
// 管理页的调用接线随调用位置切换阶段一并接入。
func AnchorStructureRules(profile *RuleProfile, types *resourceTypeIndex) []error {
	if profile == nil {
		return nil
	}
	var warns []error
	for i := range profile.Rules {
		rule := &profile.Rules[i]
		if rule.Category != RuleCategoryWork || rule.Structure == nil || !rule.Enabled {
			continue
		}
		s := rule.Structure
		label := rule.Description
		if label == "" {
			label = rule.ID
		}
		if !types.has(s.WorkType) {
			rule.Enabled = false
			warns = append(warns, fmt.Errorf(
				"作品规则『%s』引用的作品类型 %q 不在资源类型注册表（可能已随插件停用或卸载注销），已停用该条目",
				label, s.WorkType))
			continue
		}
		var unknown []string
		for _, track := range s.Tracks {
			if !structureRoleInSpec(types, s.WorkType, track.Role) {
				unknown = append(unknown, track.Role)
			}
		}
		if len(unknown) > 0 {
			rule.Enabled = false
			warns = append(warns, fmt.Errorf(
				"作品规则『%s』声明了类型规约之外的轨角色 %s，已停用该条目",
				label, strings.Join(unknown, "、")))
			continue
		}
		var missing []string
		for _, role := range structureRequiredRoles(types, s.WorkType) {
			filled := false
			for _, track := range s.Tracks {
				if track.Role == role && len(track.Rows) > 0 {
					filled = true
					break
				}
			}
			if !filled {
				missing = append(missing, role)
			}
		}
		if len(missing) > 0 {
			rule.Enabled = false
			warns = append(warns, fmt.Errorf(
				"作品规则『%s』的必含轨 %s 没有匹配模式（必含的轨必须填），已停用该条目",
				label, strings.Join(missing, "、")))
		}
	}
	return warns
}

// structureRequiredRoles 取类型规约里下界 ≥1 的轨角色（必含轨清单，按规约序）。
func structureRequiredRoles(types *resourceTypeIndex, workType string) []string {
	if types == nil {
		return nil
	}
	spec, ok := types.byType[workType]
	if !ok {
		return nil
	}
	var roles []string
	for _, r := range spec.Roles {
		if r != nil && r.StoreType != "" && r.Min >= 1 {
			roles = append(roles, r.StoreType)
		}
	}
	return roles
}

// structureRoleInSpec 报告轨角色是否在该类型规约之内（任意数量约束都算在册）。
func structureRoleInSpec(types *resourceTypeIndex, workType, role string) bool {
	if types == nil {
		return false
	}
	spec, ok := types.byType[workType]
	if !ok {
		return false
	}
	for _, r := range spec.Roles {
		if r != nil && r.StoreType == role {
			return true
		}
	}
	return false
}

// workStructureAnchorGapError 作品规则保存入档面的类型锚定缺口校验（阶段12 缺
// 陷修复的后端兜底——UI 已拦、API 直调面此前裸奔；缺口归 AnchorStructureRules
// 锚定出口，锚定只停用不拦入档，保存面补上拒绝）：轨角色须在类型规约之内、
// 规约下界 ≥1 的每一轨（必含轨）都必须填匹配模式，判定复用求值/管理视图锚定
// 同一函数（structureRoleInSpec / structureRequiredRoles），文案与锚定告警同
// 句式（去掉「已停用该条目」尾巴——保存面拒绝时条目未入档，无停用可言）。
// 悬空类型（引用类型不在注册表）不在此拦——悬空=运行期状态，保存照常（管理
// 视图/求值面锚定停用+告警的既有先例，TestWorkRulesAdminAnchoringAndPreset
// 锚定）；类型索引缺席（宿主上下文不可用/查询失败）时无从比对，同样放行——
// 锚定留给载入与求值面。纯函数。
func workStructureAnchorGapError(entry *RuleEntry, types *resourceTypeIndex) error {
	s := entry.Structure
	if s == nil {
		return nil
	}
	if !types.has(s.WorkType) {
		return nil // 悬空类型=运行期状态（不拦入档，先例同上）
	}
	label := entry.Description
	if label == "" {
		label = entry.ID
	}
	var unknown []string
	for _, track := range s.Tracks {
		if !structureRoleInSpec(types, s.WorkType, track.Role) {
			unknown = append(unknown, track.Role)
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("作品规则『%s』声明了类型规约之外的轨角色 %s（该类型的轨逐轨一张卡，轨角色取自类型规约）", label, strings.Join(unknown, "、"))
	}
	var missing []string
	for _, role := range structureRequiredRoles(types, s.WorkType) {
		filled := false
		for _, track := range s.Tracks {
			if track.Role == role && len(track.Rows) > 0 {
				filled = true
				break
			}
		}
		if !filled {
			missing = append(missing, role)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("作品规则『%s』的必含轨 %s 没有匹配模式（必含的轨必须填）", label, strings.Join(missing, "、"))
	}
	return nil
}

// RuleEntry 为一条完整规则：模式 + 提取动作 + 合成策略。
type RuleEntry struct {
	// ID 为规则唯一标识。
	ID string `json:"id"`
	// Description 为规则的人类可读描述。
	Description string `json:"description"`
	// Source 为规则的产出途径。
	Source RuleSource `json:"source"`
	// Enabled 为启用开关；禁用的规则不参与匹配。
	Enabled bool `json:"enabled"`
	// Category 为规则类别（metadata | work | workset | note）：空串即 metadata
	// （缺省类别，序列化省略）。聚合类别已退役（决策7）——条目载入跳过+原因
	// （aggRulesRetiredReason）、保存拒绝。作品/作品集/说明规则的成员与产出走
	// Structure 结构声明（决策25：说明规则为第四类）。
	Category RuleCategory `json:"category,omitempty"`
	// Structure 为规则的结构声明（work / workset / note 类别专属落档位）：作
	// 品/作品集/说明的成员、标识与集名直接声明结构；元数据规则不得携带（构造
	// 校验拒绝）。轨的出现约束与数量不落档，求值时取自类型规约。
	Structure *RuleStructure `json:"structure,omitempty"`
	// Conditions 为 v4 条件行列表（目标三分+格式+附加+小标）：v4 档案的
	// 持久化语法。机器规则生产方（问答/泛化）与档案装载同一来源；
	// Pattern 为其编译缓存。过渡期（生产方迁移完成为止）直接设置 Pattern
	// 的内部构造仍可求值，但不可落档。
	Conditions []CondxRow `json:"-"`
	// Pattern 为命中判定的模式树；Conditions 存在时为其编译缓存。
	Pattern Pattern `json:"pattern"`
	// Extractions 为命中后依序执行的提取动作。
	Extractions []ExtractionAction `json:"extractions"`
	// Synthesis 为该规则产出声明的合成策略。
	Synthesis SynthesisPolicy `json:"synthesis"`
}

// CurrentSchemaVersion 为规则档案当前的结构版本。
// v6：规则档案切换到结构模型（多文件结构性匹配独立成层方案·阶段3）——work /
// workset 类别以结构声明（structure）为成员与产出唯一落档位；旧聚合模型退役
// （决策7）：聚合类别与旧产出字段（identity / aggregate / metadataFile /
// workSetAggregation）的条目读入跳过+原因（aggRulesRetiredReason）、保存拒绝，
// 出厂预置按新形态重发。决策25（补充批第三批）不升版本：说明规则为第四类别、
// notes 键迁入该类别，旧 v6 条目（作品规则带 notes）属被拒形态——载入按校验
// 拒绝跳过+原因，走决策7 既有 skip 链，用户删除后「恢复预置」得新形态预置。
// v5：目录条件行的多段模板与作用域附件（refScope）词汇（读入保留——升级用户
// 自身存量档案的读入迁移：读入照常、保存归一 v6；其内携带退役键的条目按
// 决策7 跳过，refs 旧词汇防御探测沿用）。
// v4 及更早停用：结构版本双读集（v5/v6）外的档案整体拒载（零迁移——旧机器
// 规则对用户无保留价值，重置后由新一代生产方重新生成）。
const CurrentSchemaVersion = 6

// RuleProfile 为规则档案：一批规则的容器。
type RuleProfile struct {
	// SchemaVersion 为档案结构版本，载入时校验（v5/v6 双读，其余整体拒载）。
	SchemaVersion int `json:"schemaVersion"`
	// Rules 为档案内的规则列表。
	Rules []RuleEntry `json:"rules"`
	// preservedSkipRaw 为载入跳过条目的原文字节（逐条 json.RawMessage）——写档
	// 保真通道（写档往返不物理丢弃跳过条目）：跳过条目不回填 Rules（不复活、
	// 不参与求值），凭此字段随档案内存对象存续，SaveProfile 时原样回写档案，
	// 后续载入照常跳过+告警，直到用户显式删除（原文层手术）或以同 ID 重写该
	// 条目（写档侧顶替退场）。仅载入路径填充；MarshalJSON 不含（序列化形态
	// 由 SaveProfile 的合并步骤决定）。
	preservedSkipRaw []json.RawMessage
}

// 模式 JSON 的 kind 判别值。
const (
	patternKindRegex     = "regex"
	patternKindLocation  = "location"
	patternKindSibling   = "sibling"
	patternKindPredicate = "predicate"
	patternKindAnd       = "and"
	patternKindOr        = "or"
	patternKindNot       = "not"
)

// patternJSON 为 Pattern 的多态 JSON 中间表示：kind 判别字段 + 各具体模式
// 字段的并集；嵌套子模式（ancestor / patterns / inner）递归同构，任意深度可用。
type patternJSON struct {
	// Kind 为判别字段：regex / location / sibling / predicate / and / or / not。
	Kind string `json:"kind"`
	// Target 为 regex 的匹配目标（filename / dirname / relpath）。
	Target string `json:"target,omitempty"`
	// Expr 为 regex 的正则表达式原文。
	Expr string `json:"expr,omitempty"`
	// Captures 为 regex 的命名捕获组名列表。
	Captures []string `json:"captures,omitempty"`
	// MinDepth 为 location 的最小目录深度（含）。
	MinDepth int `json:"minDepth,omitempty"`
	// MaxDepth 为 location 的最大目录深度（含），小于 0 表示不限上界。
	MaxDepth int `json:"maxDepth,omitempty"`
	// Ancestor 为 location 作用于单层目录名的子模式。
	Ancestor *patternJSON `json:"ancestor,omitempty"`
	// KeyExpr 为 sibling 的分组键正则，空串表示键取去扩展名的文件名。
	KeyExpr string `json:"keyExpr,omitempty"`
	// SeqExpr 为 sibling 的序号提取正则。
	SeqExpr string `json:"seqExpr,omitempty"`
	// MinGroupSize 为 sibling 的成群最少成员数。
	MinGroupSize int `json:"minGroupSize,omitempty"`
	// Outcome 为 sibling 命中群组后的归属类别。
	Outcome string `json:"outcome,omitempty"`
	// PredKind 为 predicate 的谓词类别（author / tag / workSet）；判别字段已占用 kind，故另名序列化。
	PredKind string `json:"predKind,omitempty"`
	// From 为 predicate 的取值来源：空串表示文件名去扩展名，否则为捕获组名。
	From string `json:"from,omitempty"`
	// Patterns 为 and / or 的子模式列表。
	Patterns []*patternJSON `json:"patterns,omitempty"`
	// Inner 为 not 的内层模式。
	Inner *patternJSON `json:"inner,omitempty"`
}

// ruleEntryJSON 为 RuleEntry 的序列化中间结构：v4 起条目以 conditions（条件行
// 列表）为唯一语法（pattern 缺席）；pattern（模式树多态中间表示）为 v3 及
// 更早条目的旧形态，档案版本翻转为仅认 v4+ 后载入侧即拒绝。work / workset
// 条目以 structure 为成员与产出唯一落档位（v6 起）。
type ruleEntryJSON struct {
	ID          string       `json:"id"`
	Description string       `json:"description"`
	Source      RuleSource   `json:"source"`
	Enabled     bool         `json:"enabled"`
	Category    RuleCategory `json:"category,omitempty"`
	// Structure 为结构声明的落档位（work / workset 类别专属；键序紧跟类别，
	// 与条目的新形态读序一致）。其余类别不得携带（构造校验拒绝）。
	Structure   *RuleStructure     `json:"structure,omitempty"`
	Conditions  []CondxRow         `json:"conditions,omitempty"`
	Pattern     *patternJSON       `json:"pattern,omitempty"`
	Extractions []ExtractionAction `json:"extractions"`
	Synthesis   SynthesisPolicy    `json:"synthesis"`
	// —— 退役字段捕获位（决策7）——旧档条目携带的聚合模型键原文（只读探针
	// ——键在场即算携带，null/空值同算：现行写入方 omitempty 不产出这些键）。
	// 读到即整条拒收（aggRulesRetiredReason）：载入跳过+原因、保存拦截，交给
	// 用户重写；保存方向恒缺席（构造合法条目不写这些键）。
	LegacyIdentity           json.RawMessage `json:"identity,omitempty"`
	LegacyAggregate          json.RawMessage `json:"aggregate,omitempty"`
	LegacyMetadataFile       json.RawMessage `json:"metadataFile,omitempty"`
	LegacyWorkSetAggregation json.RawMessage `json:"workSetAggregation,omitempty"`
}

// ruleProfileJSON 为 RuleProfile 的序列化中间结构。
type ruleProfileJSON struct {
	SchemaVersion int             `json:"schemaVersion"`
	Rules         []ruleEntryJSON `json:"rules"`
}

// patternToJSON 把模式树递归转为多态中间表示；nil 模式转为 nil。
func patternToJSON(p Pattern) (*patternJSON, error) {
	switch t := p.(type) {
	case nil:
		return nil, nil
	case *RegexPattern:
		return &patternJSON{Kind: patternKindRegex, Target: string(t.Target), Expr: t.Expr, Captures: t.Captures}, nil
	case *LocationPattern:
		ancestor, err := patternToJSON(t.Ancestor)
		if err != nil {
			return nil, err
		}
		return &patternJSON{Kind: patternKindLocation, MinDepth: t.MinDepth, MaxDepth: t.MaxDepth, Ancestor: ancestor}, nil
	case *SiblingPattern:
		return &patternJSON{
			Kind:         patternKindSibling,
			KeyExpr:      t.KeyExpr,
			SeqExpr:      t.SeqExpr,
			MinGroupSize: t.MinGroupSize,
			Outcome:      string(t.Outcome),
		}, nil
	case *PredicatePattern:
		return &patternJSON{Kind: patternKindPredicate, PredKind: string(t.Kind), From: t.From}, nil
	case And:
		return branchToJSON(patternKindAnd, t)
	case *And:
		return branchToJSON(patternKindAnd, *t)
	case Or:
		return branchToJSON(patternKindOr, t)
	case *Or:
		return branchToJSON(patternKindOr, *t)
	case Not:
		return notToJSON(t.Inner)
	case *Not:
		return notToJSON(t.Inner)
	default:
		return nil, fmt.Errorf("不支持序列化的模式类型: %T", p)
	}
}

// branchToJSON 把 and / or 的子模式列表转为中间表示。
func branchToJSON(kind string, subs []Pattern) (*patternJSON, error) {
	out := &patternJSON{Kind: kind, Patterns: make([]*patternJSON, 0, len(subs))}
	for _, sub := range subs {
		pj, err := patternToJSON(sub)
		if err != nil {
			return nil, err
		}
		out.Patterns = append(out.Patterns, pj)
	}
	return out, nil
}

// notToJSON 把 not 的内层模式转为中间表示。
func notToJSON(inner Pattern) (*patternJSON, error) {
	pj, err := patternToJSON(inner)
	if err != nil {
		return nil, err
	}
	return &patternJSON{Kind: patternKindNot, Inner: pj}, nil
}

// patternFromJSON 把多态中间表示递归构造回模式树：正则编译、深度约束等构造
// 校验在各构造函数内完成，失败返回中文错误。
func patternFromJSON(pj *patternJSON) (Pattern, error) {
	if pj == nil {
		return nil, nil
	}
	switch pj.Kind {
	case patternKindRegex:
		return NewRegexPattern(pj.Target, pj.Expr, pj.Captures)
	case patternKindLocation:
		ancestor, err := patternFromJSON(pj.Ancestor)
		if err != nil {
			return nil, err
		}
		return NewLocationPattern(pj.MinDepth, pj.MaxDepth, ancestor)
	case patternKindSibling:
		return NewSiblingPattern(pj.KeyExpr, pj.SeqExpr, pj.MinGroupSize, GroupOutcome(pj.Outcome))
	case patternKindPredicate:
		kind := PredicateKind(pj.PredKind)
		switch kind {
		case PredicateAuthor, PredicateTag, PredicateWorkSet:
		default:
			return nil, fmt.Errorf("未知的谓词类别: %q", pj.PredKind)
		}
		return &PredicatePattern{Kind: kind, From: pj.From}, nil
	case patternKindAnd:
		subs, err := patternsFromJSON(pj.Patterns)
		if err != nil {
			return nil, err
		}
		return And(subs), nil
	case patternKindOr:
		subs, err := patternsFromJSON(pj.Patterns)
		if err != nil {
			return nil, err
		}
		return Or(subs), nil
	case patternKindNot:
		inner, err := patternFromJSON(pj.Inner)
		if err != nil {
			return nil, err
		}
		return Not{Inner: inner}, nil
	default:
		return nil, fmt.Errorf("未知的模式判别 kind: %q", pj.Kind)
	}
}

// patternsFromJSON 逐个构造 and / or 的子模式；子项为 null 视为非法。
func patternsFromJSON(pjs []*patternJSON) ([]Pattern, error) {
	subs := make([]Pattern, 0, len(pjs))
	for _, pj := range pjs {
		if pj == nil {
			return nil, fmt.Errorf("子模式不能为空")
		}
		sub, err := patternFromJSON(pj)
		if err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, nil
}

// conditionJSON 为条件字段的反序列化中间结构：kind 在场为 v3 表达式树节点；
// kind 缺省且带 present / absent 列表为 v2 谓词组合形态（载入即映射为等价
// 表达式树）。字段集与 CondExpr 的序列化标签一一对应。
type conditionJSON struct {
	// Kind 为 v3 表达式的判别类别（v2 形态缺省为空）。
	Kind ExprKind `json:"kind,omitempty"`
	// —— v3 表达式节点字段（与 CondExpr 同名同义）——
	Source      SourceKind        `json:"source,omitempty"`
	Dimension   MetadataDimension `json:"dimension,omitempty"`
	CaptureName string            `json:"captureName,omitempty"`
	Str         string            `json:"str,omitempty"`
	Num         float64           `json:"num,omitempty"`
	Left        *conditionJSON    `json:"left,omitempty"`
	Right       *conditionJSON    `json:"right,omitempty"`
	Operand     *conditionJSON    `json:"operand,omitempty"`
	Min         *float64          `json:"min,omitempty"`
	Max         *float64          `json:"max,omitempty"`
	Inner       *conditionJSON    `json:"inner,omitempty"`
	Subs        []*conditionJSON  `json:"subs,omitempty"`
	// —— v2 谓词组合字段（兼容读）——
	Present []DeclPredicate `json:"present,omitempty"`
	Absent  []DeclPredicate `json:"absent,omitempty"`
}

// parseConditionJSON 解析提取动作的 when 字段：kind 在场为 v3 表达式树；kind
// 缺省为 v2 谓词组合形态，映射为等价表达式树（两列表皆空的恒真形态归一为
// 无条件）；null / 缺省字段为无条件（nil）。
func parseConditionJSON(raw []byte) (*CondExpr, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var in conditionJSON
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("条件反序列化失败: %w", err)
	}
	if in.Kind == "" {
		if len(in.Present) == 0 && len(in.Absent) == 0 {
			return nil, nil
		}
		return legacyConditionExpr(SynthCondition{Present: in.Present, Absent: in.Absent}), nil
	}
	return condExprFromJSON(&in)
}

// condExprFromJSON 把条件中间结构递归构造回表达式树；子节点为 null 视为非法
// （判别类别与引用的静态校验在 validateExpr 完成，此处只做结构装配）。
func condExprFromJSON(in *conditionJSON) (*CondExpr, error) {
	if in == nil {
		return nil, fmt.Errorf("条件子表达式不能为空")
	}
	out := &CondExpr{
		Kind:        in.Kind,
		Source:      in.Source,
		Dimension:   in.Dimension,
		CaptureName: in.CaptureName,
		Str:         in.Str,
		Num:         in.Num,
		Min:         in.Min,
		Max:         in.Max,
	}
	child := func(field string, sub *conditionJSON) (*CondExpr, error) {
		if sub == nil {
			return nil, fmt.Errorf("表达式 %q 缺少 %s 子表达式", in.Kind, field)
		}
		return condExprFromJSON(sub)
	}
	var err error
	if in.Left != nil {
		if out.Left, err = child("left", in.Left); err != nil {
			return nil, err
		}
	}
	if in.Right != nil {
		if out.Right, err = child("right", in.Right); err != nil {
			return nil, err
		}
	}
	if in.Operand != nil {
		if out.Operand, err = child("operand", in.Operand); err != nil {
			return nil, err
		}
	}
	if in.Inner != nil {
		if out.Inner, err = child("inner", in.Inner); err != nil {
			return nil, err
		}
	}
	for _, sub := range in.Subs {
		node, err := child("subs", sub)
		if err != nil {
			return nil, err
		}
		out.Subs = append(out.Subs, node)
	}
	return out, nil
}

// UnmarshalJSON 从 JSON 载入提取动作：条件字段经 parseConditionJSON 兼容
// v3 表达式树与 v2 谓词组合两形态（内存中恒为表达式树），其余字段直读；
// 已废止的旧剥壳键（stripPrefix / stripSuffix）仍读入载入暂存（迁移检测位，
// 供档案载入路径的迁移器处置），不进求值面；序列化方向直接按结构体标签
// 展开，无自定义 MarshalJSON（旧键随之不再落档）。
func (a *ExtractionAction) UnmarshalJSON(data []byte) error {
	type extractionJSON struct {
		Dimension   MetadataDimension `json:"dimension"`
		From        ExtractionFrom    `json:"from"`
		RefRule     string            `json:"refRule"`
		CaptureName string            `json:"captureName"`
		Row         int               `json:"row,omitempty"`
		Card        *StructureCardRef `json:"card,omitempty"`
		Constant    string            `json:"constant"`
		ScanScope   string            `json:"scanScope"`
		RoleName    string            `json:"roleName"`
		StripPrefix string            `json:"stripPrefix"`
		StripSuffix string            `json:"stripSuffix"`
		When        json.RawMessage   `json:"when,omitempty"`
	}
	var in extractionJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return fmt.Errorf("提取动作反序列化失败: %w", err)
	}
	cond, err := parseConditionJSON(in.When)
	if err != nil {
		return err
	}
	*a = ExtractionAction{
		Dimension:   in.Dimension,
		From:        in.From,
		RefRule:     in.RefRule,
		CaptureName: in.CaptureName,
		Row:         in.Row,
		Card:        in.Card,
		Constant:    in.Constant,
		ScanScope:   in.ScanScope,
		RoleName:    in.RoleName,
		When:        cond,
	}
	a.legacyStripPrefix = in.StripPrefix
	a.legacyStripSuffix = in.StripSuffix
	return nil
}

// ruleToJSON 把规则转为序列化中间结构：v4 条目（Conditions 在场）只落
// conditions——模式树是编译缓存不落档；两者皆缺（直接设置 Pattern 的内部
// 构造，如未迁移的调整面条目）不可落档，返回中文错误。
func ruleToJSON(rule RuleEntry) (*ruleEntryJSON, error) {
	if rule.Conditions != nil {
		return &ruleEntryJSON{
			ID:          rule.ID,
			Description: rule.Description,
			Source:      rule.Source,
			Enabled:     rule.Enabled,
			Category:    rule.Category,
			Structure:   rule.Structure,
			Conditions:  rule.Conditions,
			Extractions: rule.Extractions,
			Synthesis:   rule.Synthesis,
		}, nil
	}
	pj, err := patternToJSON(rule.Pattern)
	if err != nil {
		return nil, fmt.Errorf("规则 %q 的模式序列化失败: %w", rule.ID, err)
	}
	return &ruleEntryJSON{
		ID:          rule.ID,
		Description: rule.Description,
		Source:      rule.Source,
		Enabled:     rule.Enabled,
		Category:    rule.Category,
		Structure:   rule.Structure,
		Pattern:     pj,
		Extractions: rule.Extractions,
		Synthesis:   rule.Synthesis,
	}, nil
}

// ruleFromJSON 把规则中间结构构造回 RuleEntry（严格形态：规则编辑保存、命中
// 预览、直接反序列化与档案载入的唯一构造入口）：conditions 形态（v4）编译为
// 模式树缓存并对提取动作做行引用存在性校验；pattern 形态（旧）走模式树载入；
// work / workset 结构条目走结构校验。两形态皆缺或构造校验失败返回中文错误。
// 声明准备（退役模型拒收、类别校验、结构校验）见 prepareRuleEntryJSON——旧
// 聚合模型的载入期归一已随其退役删除（决策7：带退役键的条目载入跳过+原因，
// 不再归一收编）。
func ruleFromJSON(rj *ruleEntryJSON) (*RuleEntry, error) {
	if err := prepareRuleEntryJSON(rj); err != nil {
		return nil, err
	}
	return compileRuleEntry(rj)
}

// prepareRuleEntryJSON 规则构造的声明准备：退役模型拒收（聚合类别或旧产出键
// 任一在场即整条拒绝——aggRulesRetiredReason，决策7）、类别校验（空串归一
// metadata）、结构条目（work / workset）的结构校验与规则级条件行/模式禁带、
// 其余类别不得携带结构。通过后 rj 即合法的规则中间结构，交 compileRuleEntry
// 编译。
func prepareRuleEntryJSON(rj *ruleEntryJSON) error {
	// 决策7 退役模型拒收（先于类别合法性——聚合类别命中专属原因文案）：
	// 条目携带聚合类别或任一旧产出键（identity / aggregate / metadataFile /
	// workSetAggregation）即不再可表达，载入跳过+原因、保存拦截。
	if rj.Category == RuleCategoryAggregate || retiredLegacyFieldsCarried(rj) {
		return errors.New(aggRulesRetiredReason)
	}
	if rj.Category != "" && rj.Category != RuleCategoryMetadata &&
		rj.Category != RuleCategoryWork && rj.Category != RuleCategoryWorkset && rj.Category != RuleCategoryNote {
		return fmt.Errorf("规则 %q 的类别非法: %q（metadata / work / workset / note）", rj.ID, string(rj.Category))
	}
	// 结构规则（work / workset / note）：成员与产出走结构声明——规则级条件行/
	// 模式不得携带（成员行写在结构声明的轨/说明项/成员内）；结构形态与内容校
	// 验见 validateRuleStructure。说明规则的收口（决策25⑤）：带提取动作或合成
	// 策略即拒——说明规则页没有「产出」区与「合成策略」区，说明文件只把正文
	// 整段送进内容去向，不从文件名提取、也没有多来源需要合成。
	if rj.Category == RuleCategoryWork || rj.Category == RuleCategoryWorkset || rj.Category == RuleCategoryNote {
		if rj.Conditions != nil || rj.Pattern != nil {
			return fmt.Errorf("规则 %q 为%s，不得携带规则级条件行或模式（成员行写在结构声明的轨/说明项/成员内）", rj.ID, ruleCategoryLabel(rj.Category))
		}
		if rj.Category == RuleCategoryNote {
			if len(rj.Extractions) > 0 {
				return fmt.Errorf("规则 %q 为说明规则，不得携带提取动作（extractions）：说明规则页没有「产出」区——说明文件不从文件名提取元数据，只把正文整段送进内容去向（决策25 收窄；要提取，写在作品规则或元数据规则的产出区）", rj.ID)
			}
			if len(rj.Synthesis.DimPolicies) > 0 || len(rj.Synthesis.Roles) > 0 {
				return fmt.Errorf("规则 %q 为说明规则，不得携带合成策略（synthesis）：正文整段进一个维度，没有多来源需要合成（决策25 收窄）", rj.ID)
			}
		}
		return validateRuleStructure(rj)
	}
	if rj.Structure != nil {
		return fmt.Errorf("规则 %q 为%s，不得携带结构声明（structure）", rj.ID, ruleCategoryLabel(rj.Category))
	}
	return nil
}

// compileRuleEntry 把通过声明准备的规则中间结构编译为 RuleEntry：conditions
// 形态（v4）编译为模式树缓存并对提取动作做行引用存在性校验；pattern 形态
// （旧）走模式树载入；结构形态（work / workset / note）对提取动作做按卡引用
// 校验（validateStructureExtractions——决策22·第九版：行号展平口径作废替换；
// 说明规则恒无提取动作，决策25 收窄在 prepare 已拒）。
// 各形态编译校验失败返回中文错误。
func compileRuleEntry(rj *ruleEntryJSON) (*RuleEntry, error) {
	// 结构规则（work / workset / note）不携带规则级条件行/模式树（prepare 已拒）：
	// 成员行落在结构声明内，Conditions/Pattern 双空。提取动作经按卡引用校验
	//（阶段12 缺陷修复的保存死路根因面在第九版由卡引用口径重做——被引用的卡
	// 存在且占位词在该卡匹配模式里声明过；来源只支持占位词、无 when、row 退
	// 役、集名维度拒；说明文件卡随决策25 退役），经本构造管线保存/载入/预览
	// 三面同拒。
	if rj.Category == RuleCategoryWork || rj.Category == RuleCategoryWorkset || rj.Category == RuleCategoryNote {
		entry := &RuleEntry{
			ID:          rj.ID,
			Description: rj.Description,
			Source:      rj.Source,
			Enabled:     rj.Enabled,
			Category:    rj.Category,
			Structure:   rj.Structure,
			Extractions: rj.Extractions,
			Synthesis:   rj.Synthesis,
		}
		if err := validateCaptureExtractionDeclared(entry); err != nil {
			return nil, err
		}
		return entry, nil
	}
	// 组合规则（refs 非空）的空条件表落档形态已随 refs 退役消亡：空条件表
	// 一律拒绝（无条件行的普通规则=恒命中，违背 v4 语义）。
	if rj.Conditions != nil {
		if rj.Pattern != nil {
			return nil, fmt.Errorf("规则 %q 同时携带 conditions 与 pattern（非法形态）", rj.ID)
		}
		if len(rj.Conditions) == 0 {
			return nil, fmt.Errorf("规则 %q 的条件行非法: 条件行列表不能为空", rj.ID)
		}
		// 元数据类别行式底盘的模板尾内联扩展名守卫（决策8 甲案）：文件名行
		// 模板对去扩展名的文件名求值，尾字面白名单扩展名恒不命中——静默
		// 死行，拒收+指路改走「扩展名是」附加条件。
		for i := range rj.Conditions {
			row := &rj.Conditions[i]
			if row.Condition == nil || row.Condition.Target != CondxTargetFile || row.Condition.Format.Mode == CondxFormatContains {
				continue
			}
			if ext, hit := condxTplTailKnownExt(row.Condition.Format.Tpl); hit {
				return nil, fmt.Errorf("规则 %q 第 %d 行的文件名行模板尾部误写扩展名 %s：模板只匹配去扩展名的文件名，该形态恒不命中，请删除模板尾部的 %s，改用「扩展名是」附加条件承载扩展名", rj.ID, i+1, ext, ext)
			}
		}
		pat, err := CompileRuleConditions(rj.Conditions)
		if err != nil {
			return nil, fmt.Errorf("规则 %q 的条件行非法: %w", rj.ID, err)
		}
		// 限定键/refCapture 的成员资格口径：本规则供给方集（refScope 行扫描）
		// ——validateExpr 的限定名放行与 refCapture 的 refRule∈供给方集校验
		// 共用；跨规则校验在第二遍（validateRefScopeWiring）。
		providers := refScopeProvidersOfRows(rj.Conditions)
		if err := validateExtractionsCore(rj.ID, providers, pat, rj.Extractions,
			declaredConditionCaptures(rj.Conditions), declaredConditionRepeatCaptures(rj.Conditions), true); err != nil {
			return nil, err
		}
		return &RuleEntry{
			ID:          rj.ID,
			Description: rj.Description,
			Source:      rj.Source,
			Enabled:     rj.Enabled,
			Category:    rj.Category,
			Structure:   rj.Structure,
			Conditions:  rj.Conditions,
			Pattern:     pat,
			Extractions: rj.Extractions,
			Synthesis:   rj.Synthesis,
		}, nil
	}
	if rj.Pattern == nil {
		return nil, fmt.Errorf("规则 %q 缺少条件行（conditions）", rj.ID)
	}
	pat, err := patternFromJSON(rj.Pattern)
	if err != nil {
		return nil, fmt.Errorf("规则 %q 的模式非法: %w", rj.ID, err)
	}
	if err := validateExtractions(rj.ID, nil, pat, rj.Extractions, declaredPatternCaptures(pat), false); err != nil {
		return nil, err
	}
	return &RuleEntry{
		ID:          rj.ID,
		Description: rj.Description,
		Source:      rj.Source,
		Enabled:     rj.Enabled,
		Category:    rj.Category,
		Structure:   rj.Structure,
		Pattern:     pat,
		Extractions: rj.Extractions,
		Synthesis:   rj.Synthesis,
	}, nil
}

// knownFileExtsForTplTail 为文件轨行「模板尾部误写扩展名」的识别白名单（小写
// 带点形）：文件主体模板对去扩展名的文件名求值（FileSubjectPattern 的词汇
// 分工——扩展名由 fileExt 终结谓词承载），尾字面以本表扩展名收尾即恒不命中
// 形态，载入拒收并指引用户改走谓词。白名单外的点段（如 .part1）是文件名正文
// 内的合法点段，不拦。
var knownFileExtsForTplTail = map[string]bool{
	".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".wmv": true,
	".m4v": true, ".webm": true, ".flv": true, ".ts": true, ".m2ts": true,
	".srt": true, ".ass": true, ".ssa": true, ".sub": true, ".vtt": true,
	".txt": true, ".md": true, ".xml": true, ".nfo": true, ".rtf": true,
	".odt": true, ".pdf": true, ".doc": true, ".docx": true, ".epub": true,
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
	".bmp": true, ".avif": true, ".heic": true, ".tiff": true,
	".mp3": true, ".flac": true, ".wav": true, ".m4a": true, ".ogg": true,
	".aac": true, ".mka": true, ".opus": true,
	".zip": true, ".rar": true, ".7z": true, ".tar": true, ".gz": true,
	".bz2": true, ".cbz": true, ".cbr": true,
}

// condxTplTailKnownExt 报告模板尾字面段是否以白名单扩展名收尾：尾字面段取
// 词法切分的末段（最后一个占位词之后的字面文本；无占位词即整条模板），其自
// 最后一个点起的小写后缀命中白名单时返回该扩展名（带点形）。模板以占位词
// 收尾（无尾字面）或点段不在白名单时第二个返回值为 false。
func condxTplTailKnownExt(tpl string) (string, bool) {
	root, _, err := parseCondxSyntax(tpl, deriveOpts{allowKey: true})
	if err != nil || len(root.children) == 0 {
		return "", false
	}
	last := root.children[len(root.children)-1]
	if last.kind != condxLiteral {
		return "", false
	}
	tail := last.text
	dot := strings.LastIndexByte(tail, '.')
	if dot < 0 || dot == len(tail)-1 {
		return "", false
	}
	ext := strings.ToLower(tail[dot:])
	return ext, knownFileExtsForTplTail[ext]
}

// knownBindingDimensions 为说明项内容去向可声明的含义维度合法取值集（五个维度
// 枚举全值——说明内容整段可声明到任一维度；与 when 谓词的维度口径互不相干）。
var knownBindingDimensions = map[MetadataDimension]bool{
	DimAuthor: true, DimTag: true, DimTitle: true, DimCollection: true,
	DimDescription: true,
}

// knownSourceKinds / knownDimensions 为提取动作构造期校验用的合法取值集。
var knownSourceKinds = map[SourceKind]bool{
	SourceDir: true, SourceFilename: true, SourceConstant: true, SourceGroup: true,
	SourcePredicate: true, SourceAssignment: true, SourceAdjudication: true,
}

var knownDimensions = map[MetadataDimension]bool{
	DimAuthor: true, DimTag: true, DimTitle: true, DimCollection: true,
}

// validateExtractions 逐条校验提取动作的承载字段（构造期静态校验，与条件
// 编译同管线）：裁决取值缺常量、捕获引用不存在（v4 行引用指向未声明行/组名
// ——Row 缺省按第 1 行兜底，与 validateCaptureExtractionDeclared 同口径；
// 前端编辑面第 1 行省略 row 字段为合法形态）、供给方捕获（refCapture）的
// refRule 缺失/不在本规则供给方集内或缺少 captureName、条件表达式引用不存在
// （谓词来源/维度、捕获组名不在声明集合内；限定键形操作数「供给方ID.rN.组名」
// 按本规则供给方集放行，见 validateExpr）或类型不匹配时返回含规则 ID 与动作序号
// 的中文错误。providers 为本条规则的作用域供给方 ID 集（refScope 行扫描，按
// 出现序去重；无附件规则为空），declaredCaptures 为该规则形态（条件行或模式
// 树）声明的捕获组名集合（v4 为行号前缀形态，rowPrefixed=true）。
func validateExtractions(ruleID string, providers []string, pattern Pattern, actions []ExtractionAction, declaredCaptures map[string]bool, rowPrefixed bool) error {
	return validateExtractionsCore(ruleID, providers, pattern, actions, declaredCaptures, nil, rowPrefixed)
}

// validateExtractionsCore 同 validateExtractions，另收 repeatCaptures（本条规则
// 自身条件行的重复段词捕获名集合，来源 declaredConditionRepeatCaptures）：提取
// 动作引用重复段词照常放行（提取口径含重复段词），但生效条件（when）引用时按
// 三面引用禁区的统一文案拒绝——条件口径=提取口径剔除重复段词。nil 视作无重复
// 段词（v3 模式树等形态）。
func validateExtractionsCore(ruleID string, providers []string, pattern Pattern, actions []ExtractionAction, declaredCaptures, repeatCaptures map[string]bool, rowPrefixed bool) error {
	// 条件可引用口径：提取口径剔除重复段词（when 的声明存在性校验用）。
	conditionCaptures := declaredCaptures
	if len(repeatCaptures) > 0 {
		conditionCaptures = make(map[string]bool, len(declaredCaptures))
		for name := range declaredCaptures {
			if !repeatCaptures[name] {
				conditionCaptures[name] = true
			}
		}
	}

	for i := range actions {
		action := &actions[i]
		if action.From == FromContent {
			// 内容来源只经「元数据文件」产出的内容绑定面成立：元数据规则的
			// 提取动作携带内容取值即拒绝（不留静默零产出形态）。
			return fmt.Errorf("规则 %q 的第 %d 条提取动作为内容取值：元数据规则不得声明内容来源（内容来源只经「元数据文件」产出的内容绑定面成立）",
				ruleID, i+1)
		}
		if action.From == FromRefCapture {
			// 供给方捕获（作用域附件消费规则专用）：refRule 必填且须属本条
			// 供给方集；captureName 必填（对齐 FromCapture 的必填口径）。
			if action.RefRule == "" {
				return fmt.Errorf("规则 %q 的第 %d 条提取动作为供给方捕获（refCapture）但缺少被引规则 ID（refRule）",
					ruleID, i+1)
			}
			if !containsString(providers, action.RefRule) {
				return fmt.Errorf("规则 %q 的第 %d 条提取动作引用的规则 %q 不在本规则的作用域供给方集内（refScope 附件未引用它）",
					ruleID, i+1, action.RefRule)
			}
			if action.CaptureName == "" {
				return fmt.Errorf("规则 %q 的第 %d 条提取动作为供给方捕获（refCapture）但缺少捕获组名（captureName）",
					ruleID, i+1)
			}
		}
		if action.From == FromCapture && action.CaptureName != "" {
			if rowPrefixed {
				// v4 条件行形态：Row 缺省（0/负）按第 1 行兜底——第 1 行
				// 引用省略 row 是前端编辑面的合法产物。
				row := action.Row
				if row <= 0 {
					row = 1
				}
				if !declaredCaptures[rowCaptureName(row, action.CaptureName)] &&
					!declaredCaptures[rowCaptureName(row, action.CaptureName)+"#canon"] {
					return fmt.Errorf("规则 %q 的第 %d 条提取动作引用了未声明的条件捕获（第 %d 行 %q）",
						ruleID, i+1, row, action.CaptureName)
				}
			} else if !declaredCaptures[action.CaptureName] {
				return fmt.Errorf("规则 %q 的第 %d 条提取动作引用了模式未声明的捕获组名 %q",
					ruleID, i+1, action.CaptureName)
			}
		}
		if action.From == FromAdjudication && action.Constant == "" {
			return fmt.Errorf("规则 %q 的第 %d 条提取动作为裁决取值但缺少常量（constant）", ruleID, i+1)
		}
		if action.From == FromScan {
			switch action.Dimension {
			case DimAuthor, DimTag, DimCollection:
			default:
				return fmt.Errorf("规则 %q 的第 %d 条提取动作为贪婪识别但维度 %q 无库内集合（仅作者/标签/作品集可扫描）", ruleID, i+1, action.Dimension)
			}
			switch action.ScanScope {
			case "", ScanScopePath, ScanScopeUncovered:
			default:
				return fmt.Errorf("规则 %q 的第 %d 条提取动作的贪婪识别范围非法: %q（path / uncovered）", ruleID, i+1, action.ScanScope)
			}
			if action.When != nil {
				return fmt.Errorf("规则 %q 的第 %d 条贪婪识别动作暂不支持生效条件（when）", ruleID, i+1)
			}
			if action.CaptureName != "" || action.Constant != "" {
				return fmt.Errorf("规则 %q 的第 %d 条贪婪识别动作不应携带捕获组名或常量", ruleID, i+1)
			}
		}
		if action.When == nil {
			continue
		}
		if _, err := validateExpr(ruleID, action.When, conditionCaptures, repeatCaptures, providers); err != nil {
			return fmt.Errorf("规则 %q 的第 %d 条提取动作条件非法: %w", ruleID, i+1, err)
		}
	}
	return nil
}

// exprValueType 为条件表达式操作数的静态取值类型（错误信息用人话标签）。
type exprValueType string

const (
	exprTypeBool   exprValueType = "布尔"
	exprTypeString exprValueType = "字符串"
	exprTypeNumber exprValueType = "数值"
)

// validateExpr 构造期静态校验条件表达式树并推断其静态类型：判别类别未知、
// 操作数引用不存在（谓词的来源/维度、捕获组名不在规则模式声明的捕获组名
// 集合内）、运算符对操作数类型不匹配（如对字符串字面量做数值区间比较、
// 逻辑组合接非布尔子式、相等比较两侧类型不一致）时返回中文错误。
// declaredCaptures 为条件可引用口径的捕获组名集合（提取口径剔除重复段词）；
// repeatCaptures 为重复段词捕获名标记集（其值多值产出、暂不能用于生效条件）；
// providers 为本条规则的作用域供给方 ID 集（refScope 行扫描）——限定键形
// 捕获操作数「供给方ID.rN.组名」（显式限定形，可带 #canon 后缀）按其放行
// 为字符串操作数（求值侧 conditionOperandValue 从注入区取值，两侧共用
// parseRefCaptureName 解析、口径一致），被引供给方不在集内即拒绝。行/组在
// 被引供给方声明中的存在性不做核验——供给方声明在本管线时点不可得（逐规则
// 构造先于跨规则汇集），求值侧未绑定即取值不可用、含该操作数的比较为假
// （保守取向，与 refCapture 提取动作的形核口径一致）；供给方侧的重复段词
// 引用由跨规则校验（validateRefScopeWiring）在第二遍拒绝。
func validateExpr(ruleID string, e *CondExpr, declaredCaptures, repeatCaptures map[string]bool, providers []string) (exprValueType, error) {
	if e == nil {
		return "", fmt.Errorf("规则 %q 的条件表达式不能为空", ruleID)
	}
	switch e.Kind {
	case ExprPredicate:
		if !knownSourceKinds[e.Source] {
			return "", fmt.Errorf("规则 %q 的条件谓词引用了未知的声明来源 %q", ruleID, e.Source)
		}
		if !knownDimensions[e.Dimension] {
			return "", fmt.Errorf("规则 %q 的条件谓词引用了未知的含义维度 %q", ruleID, e.Dimension)
		}
		return exprTypeBool, nil
	case ExprCapture:
		if e.CaptureName == "" {
			return "", fmt.Errorf("规则 %q 的条件表达式引用捕获组但缺少捕获组名（captureName）", ruleID)
		}
		if repeatCaptures[e.CaptureName] {
			// 重复段占位词多值产出（单元值序列），生效条件只认单值坐标：
			// 三面引用禁区之一（统一文案，见 condxRepeatRefError）。
			return "", fmt.Errorf("规则 %q 的条件表达式: %w", ruleID,
				condxRepeatRefError(condxRepeatEnOfCapture(e.CaptureName)))
		}
		if memberID, _, ok := parseRefCaptureName(e.CaptureName); ok {
			// 限定键形操作数（消费规则 when 引用供给方捕获，显式形）：供给方
			// 在本条供给方集内即放行为字符串操作数；无附件规则（供给方集空）
			// 恒拒绝——限定名不是自有捕获的旁路（发现6：限定键为引用供给方
			// 捕获值的唯一通道）。
			if !containsString(providers, memberID) {
				return "", fmt.Errorf("规则 %q 的条件表达式引用的供给方规则 %q 不在本规则的作用域供给方集内（限定名操作数「供给方ID.rN.组名」只能引用 refScope 附件所引供给方的捕获）", ruleID, memberID)
			}
			return exprTypeString, nil
		}
		if !declaredCaptures[e.CaptureName] {
			return "", fmt.Errorf("规则 %q 的条件表达式引用了规则模式未声明的捕获组名 %q", ruleID, e.CaptureName)
		}
		return exprTypeString, nil
	case ExprDepth, ExprGroupSize, ExprGroupSeq:
		return exprTypeNumber, nil
	case ExprString:
		return exprTypeString, nil
	case ExprNumber:
		return exprTypeNumber, nil
	case ExprEqual, ExprNotEqual:
		if e.Left == nil || e.Right == nil {
			return "", fmt.Errorf("规则 %q 的比较表达式（%s）缺少左侧（left）或右侧（right）操作数", ruleID, e.Kind)
		}
		leftType, err := validateExpr(ruleID, e.Left, declaredCaptures, repeatCaptures, providers)
		if err != nil {
			return "", err
		}
		rightType, err := validateExpr(ruleID, e.Right, declaredCaptures, repeatCaptures, providers)
		if err != nil {
			return "", err
		}
		if leftType != rightType {
			return "", fmt.Errorf("规则 %q 的比较表达式两侧类型不一致（%s 与 %s）", ruleID, leftType, rightType)
		}
		if leftType == exprTypeBool {
			return "", fmt.Errorf("规则 %q 的比较表达式不能比较布尔谓词（布尔量用逻辑与/或/非组合）", ruleID)
		}
		return exprTypeBool, nil
	case ExprRange:
		if e.Operand == nil {
			return "", fmt.Errorf("规则 %q 的数值区间比较缺少操作数（operand）", ruleID)
		}
		operandType, err := validateExpr(ruleID, e.Operand, declaredCaptures, repeatCaptures, providers)
		if err != nil {
			return "", err
		}
		if operandType != exprTypeNumber {
			return "", fmt.Errorf("规则 %q 的数值区间比较要求数值操作数，实际为%s操作数", ruleID, operandType)
		}
		if e.Min == nil && e.Max == nil {
			return "", fmt.Errorf("规则 %q 的数值区间比较缺少区间界（min / max 至少其一）", ruleID)
		}
		if e.Min != nil && e.Max != nil && *e.Min > *e.Max {
			return "", fmt.Errorf("规则 %q 的数值区间下界 %g 大于上界 %g", ruleID, *e.Min, *e.Max)
		}
		return exprTypeBool, nil
	case ExprAnd, ExprOr:
		if len(e.Subs) == 0 {
			return "", fmt.Errorf("规则 %q 的逻辑组合（%s）至少需要一个子表达式（subs）", ruleID, e.Kind)
		}
		for _, sub := range e.Subs {
			subType, err := validateExpr(ruleID, sub, declaredCaptures, repeatCaptures, providers)
			if err != nil {
				return "", err
			}
			if subType != exprTypeBool {
				return "", fmt.Errorf("规则 %q 的逻辑组合（%s）的子表达式须为布尔，实际为%s", ruleID, e.Kind, subType)
			}
		}
		return exprTypeBool, nil
	case ExprNot:
		if e.Inner == nil {
			return "", fmt.Errorf("规则 %q 的逻辑非表达式缺少内层表达式（inner）", ruleID)
		}
		innerType, err := validateExpr(ruleID, e.Inner, declaredCaptures, repeatCaptures, providers)
		if err != nil {
			return "", err
		}
		if innerType != exprTypeBool {
			return "", fmt.Errorf("规则 %q 的逻辑非的内层表达式须为布尔，实际为%s", ruleID, innerType)
		}
		return exprTypeBool, nil
	default:
		return "", fmt.Errorf("规则 %q 的条件表达式引用了未知的判别类别 %q", ruleID, e.Kind)
	}
}

// declaredPatternCaptures 收集模式树内会绑定进解析上下文的命名捕获组名：
// filename / relpath 目标的正则命中即绑定；LocationPattern 的 Ancestor 命中时
// 其命名捕获组同样绑入主上下文（ ancestor 捕获仅补缺，见 Evaluate），故一并
// 收集——条件与提取动作可引用。dirname 目标的正则只记目录层命中不绑定捕获组，
// 其捕获组声明不参与收集——条件引用这些组名会在构造期被存在性校验拒绝。
func declaredPatternCaptures(p Pattern) map[string]bool {
	out := map[string]bool{}
	collectPatternCaptures(p, out)
	return out
}

// collectPatternCaptures 递归收集会绑定进主解析上下文的捕获组名。
func collectPatternCaptures(p Pattern, out map[string]bool) {
	switch t := p.(type) {
	case nil:
	case *RegexPattern:
		if t.Target == TargetFileName || t.Target == TargetRelPath {
			for _, name := range t.Captures {
				out[name] = true
			}
		}
	case *LocationPattern:
		collectPatternCaptures(t.Ancestor, out)
	case And:
		for _, sub := range t {
			collectPatternCaptures(sub, out)
		}
	case *And:
		for _, sub := range *t {
			collectPatternCaptures(sub, out)
		}
	case Or:
		for _, sub := range t {
			collectPatternCaptures(sub, out)
		}
	case *Or:
		for _, sub := range *t {
			collectPatternCaptures(sub, out)
		}
	case Not:
		collectPatternCaptures(t.Inner, out)
	case *Not:
		collectPatternCaptures(t.Inner, out)
	}
}

// MarshalJSON 把档案序列化为带 kind 判别字段的多态 JSON。
func (p RuleProfile) MarshalJSON() ([]byte, error) {
	out := ruleProfileJSON{
		SchemaVersion: p.SchemaVersion, Rules: make([]ruleEntryJSON, 0, len(p.Rules)),
	}
	for _, rule := range p.Rules {
		rj, err := ruleToJSON(rule)
		if err != nil {
			return nil, err
		}
		out.Rules = append(out.Rules, *rj)
	}
	return json.Marshal(out)
}

// UnmarshalJSON 从带 kind 判别字段的多态 JSON 反序列化档案：逐条规则构造并
// 校验（正则编译、深度约束），任一规则非法即整体失败并返回中文错误。
func (p *RuleProfile) UnmarshalJSON(data []byte) error {
	var in ruleProfileJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return fmt.Errorf("规则档案反序列化失败: %w", err)
	}
	profile := RuleProfile{
		SchemaVersion: in.SchemaVersion, Rules: make([]RuleEntry, 0, len(in.Rules)),
	}
	for i := range in.Rules {
		rule, err := ruleFromJSON(&in.Rules[i])
		if err != nil {
			return err
		}
		profile.Rules = append(profile.Rules, *rule)
	}
	*p = profile
	return nil
}

// skippedRuleEntry 载入时被跳过的档案条目（结构化形态）：规则管理面错误态行
// 的数据源——跳过条目对用户可见、可按 ID 删除（跳过条目无编辑出口的死锁收口），
// 跳过原因就地呈现。
type skippedRuleEntry struct {
	// ID 为条目原文的规则 ID（管理面删除寻址）。
	ID string
	// Description 为条目原文的描述。
	Description string
	// Reason 为跳过原因：不含「跳过规则」外层包装的原始校验错误文本。
	Reason string
	// Message 为完整告警文本：与既有告警渠道（ParseProfile 返回的 errs）逐字
	// 同源，供需要文本形态的调用方复用。
	Message string
}

// ParseProfile 从 JSON 数据载入规则档案：反序列化 + 逐条构造校验。
// 结构版本不在双读集（v5/v6）内的档案**整体拒载**——v4 及更早旧档已停用（机器
// 规则一律由新一代生产方直出，旧机器规则对用户无保留价值）；拒载档
// 案经 LoadProfile 自动重置（原文备份+空档覆写+知会警告），用户无需手动
// 处置。结构版本高于当前版本（未来版本）按尽力解析载入——记一条版本告警
// 错误（调用方落日志）、未知字段忽略、无法构造的规则逐条跳过，不中断整
// 体。v5 遗留档案照常读入（升级用户自身的读入迁移），其内 refs 非空条目
// （组合规则旧词汇）跳过+告警；携带已退役聚合模型的条目（聚合类别或旧产出键
// identity / aggregate / metadataFile / workSetAggregation——v5 档案的常规
// 形态，决策7）整条跳过并列出原因（aggRulesRetiredReason）：用户删除该行后
// 重写，出厂预置删除后点「恢复预置」即得新形态。个别规则构造校验失败（条件
// 行编译、正则、深度约束、提取引用不存在、refCapture 的 refRule 缺失或不在
// 本规则供给方集内等）只产生含规则 ID 与描述的中文错误并跳过该规则，不阻塞
// 其余规则载入；作用域附件的跨规则校验（自引用/悬空/环/聚合互斥/重复段接线/
// 供给方合格性）同挂该出口——逐规则构造完成后对全部已构造规则统一校验，违规
// 条目同样跳过并返回带规则 ID 的错误。无错误时错误列表为空。
func ParseProfile(data []byte) (*RuleProfile, []error) {
	profile, skips, errs := parseProfile(data)
	for _, s := range skips {
		errs = append(errs, errors.New(s.Message))
	}
	return profile, errs
}

// parseProfile 载入主体（ParseProfile 的结构化变体）：被跳过的条目（逐条构造
// 失败与作用域附件跨引用违规两处出口）以 skippedRuleEntry 结构化返回，errs
// 不含其告警文本——呈现形态由调用方决定：ParseProfile 回填文本告警保持既有
// 口径（日志等文本消费面不变），规则管理视图以错误态行呈现（不双报）。
func parseProfile(data []byte) (*RuleProfile, []*skippedRuleEntry, []error) {
	var in ruleProfileJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, nil, []error{fmt.Errorf("规则档案反序列化失败: %w", err)}
	}
	var errs []error
	switch {
	case in.SchemaVersion > CurrentSchemaVersion:
		errs = append(errs, fmt.Errorf(
			"规则档案结构版本为 %d，高于当前支持的版本 %d，按尽力解析载入：未知字段将被忽略、无法解析的规则将被跳过，重写后落盘为版本 %d",
			in.SchemaVersion, CurrentSchemaVersion, CurrentSchemaVersion))
	case in.SchemaVersion != CurrentSchemaVersion && in.SchemaVersion != legacyReadSchemaVersion:
		// v4 及更早旧档整体停用：零迁移拒载（含可兼容升格的历史版本——机器
		// 规则对用户无保留价值，重置后由新一代生产方重新生成）。
		return nil, nil, []error{fmt.Errorf(
			"规则档案结构版本为 %d（当前 %d），旧档案已停用",
			in.SchemaVersion, CurrentSchemaVersion)}
	}
	profile := &RuleProfile{
		SchemaVersion: CurrentSchemaVersion, Rules: make([]RuleEntry, 0, len(in.Rules)),
	}
	// 存量剥壳字段迁移（反序列化后、规则构造校验前逐条过）：可等价改写者
	// 行模板改写为字面括号形态，其余丢弃并留描述注记——改写产物随正常
	// 管线编译校验。
	migrateLegacyStripRules(in.Rules)
	// v4 存量 refs 条目防御（组合规则词汇已退役）：refs 非空条目跳过+告警
	// ——条目形态（空条件行+成员门）在新语法中不可表达，载入侧按值跳过。
	legacyRefs := legacyProfileRefsByIndex(data, in.SchemaVersion, len(in.Rules))
	// 第一遍：逐规则构造（模式/条件行编译 + 提取动作校验，含 refCapture 的
	// refRule∈供给方集、captureName 必填）。失败条目结构化跳过（原文条目携带
	// ID/描述，管理面错误态行与删除出口的数据源）。
	var skips []*skippedRuleEntry
	// skipIdx 与 skips 平行：各跳过条目在原文 rules 数组中的下标（写档保真的
	// 原文定位）。
	var skipIdx []int
	constructed := make([]RuleEntry, 0, len(in.Rules))
	// constructedIdx 与 constructed 平行：已构造规则在原文 rules 数组中的下标
	//（第二遍跨引用校验的跳过条目凭此回指原文）。
	constructedIdx := make([]int, 0, len(in.Rules))
	for i := range in.Rules {
		rj := &in.Rules[i]
		if legacyRefs != nil && legacyRefs[i] {
			skips = append(skips, &skippedRuleEntry{
				ID:          rj.ID,
				Description: rj.Description,
				Reason:      refsRetiredReason,
				Message:     fmt.Sprintf("跳过规则 %q（%s）: %s", rj.ID, rj.Description, refsRetiredReason),
			})
			skipIdx = append(skipIdx, i)
			continue
		}
		// 载入形态构造：构造校验失败的条目（含退役模型条目——决策7 拒收）
		// 结构化跳过，原因就地呈现（管理面错误态行与删除出口的数据源）。
		rule, err := ruleFromJSON(rj)
		if err != nil {
			skips = append(skips, &skippedRuleEntry{
				ID:          rj.ID,
				Description: rj.Description,
				Reason:      err.Error(),
				Message:     fmt.Sprintf("跳过规则 %q（%s）: %v", rj.ID, rj.Description, err),
			})
			skipIdx = append(skipIdx, i)
			continue
		}
		constructed = append(constructed, *rule)
		constructedIdx = append(constructedIdx, i)
	}
	// 第二遍：跨规则引用校验——作用域附件 refScope 五则（自引用/悬空/环/
	// 聚合互斥/重复段接线 + 供给方纯目录合格性）。以第一遍已构造规则集为
	//「本档案规则集」——被逐条构造拒收的规则不在场，指向它的引用即按悬空
	// 处理。违规条目同走坏条目出口（结构化跳过，告警点名消费规则——描述
	// 优先，缺失退回 ID）。
	byID := make(map[string]int, len(constructed))
	for i := range constructed {
		if _, seen := byID[constructed[i].ID]; !seen {
			byID[constructed[i].ID] = i
		}
	}
	// 供给方图环检测（校验③环化）：节点=已构造规则、边=规则 → 其规则来源
	// 供给方（滤除库根 sentinel——非规则 ID 不成依赖边；悬空引用不在 byID、
	// 不成边）。一次建图一次 DFS 判定，逐消费条目在 validateRefScopeWiring
	// 的③分支消费各自参与的环路路径。
	cyclePaths := refScopeCyclePaths(constructed, byID)
	for i := range constructed {
		rule := &constructed[i]
		if err := validateRefScopeWiring(rule, byID, constructed, cyclePaths); err != nil {
			label := rule.Description
			if label == "" {
				label = rule.ID
			}
			skips = append(skips, &skippedRuleEntry{
				ID:          rule.ID,
				Description: rule.Description,
				Reason:      err.Error(),
				Message:     fmt.Sprintf("规则『%s』%v", label, err),
			})
			skipIdx = append(skipIdx, constructedIdx[i])
			continue
		}
		profile.Rules = append(profile.Rules, *rule)
	}
	// 写档保真：跳过条目的原文字节随档案对象存续（SaveProfile 回写档案、后续
	// 载入照常跳过+告警——写档往返不再物理丢弃）。原文对不上（防御：data 已
	// 成功反序列化，正常不可达）时无原文可保真，跳过条目维持既告警口径。
	if len(skips) > 0 {
		if raws := rawProfileRuleEntries(data, len(in.Rules)); raws != nil {
			for _, i := range skipIdx {
				if i >= 0 && i < len(raws) {
					profile.preservedSkipRaw = append(profile.preservedSkipRaw, raws[i])
				}
			}
		}
	}
	return profile, skips, errs
}

// condxAndSegmentExtConflictFormat 为「且」段内两行扩展名不同的报错文案：点名
// 规则 ID 与描述、两行行号（先序展平，1 起）与双方归一扩展名，指路把后行连接
// 词改为「或（任一命中）」。
const condxAndSegmentExtConflictFormat = "规则 %q（%s）的第 %d 行与第 %d 行以「且（都命中）」连接，但扩展名不同（%s / %s）：没有文件能同时命中这两行，请把第 %d 行的连接词改为「或（任一命中）」。"

// condxAndSegmentExtConflictError 检查条件行树内没有「且」段内扩展名不同的恒
// 不命中形态：同一层、同一个「且」段内（以 or 行分段）存在两个未被行级非包裹
// 的文件名行，各自带且只带一个「扩展名是」附加条件且归一值（小写带点）不同
// 时，没有文件能同时命中两行，返回点名两行的错误。括号子组内按同样规则递归；
// 被行级非包裹的括号子组整体不进入。该检查接在保存与预览两个入口的构造成功
// 之后（连接词、括号形态等既有构造错误先报），载入不经此路。
func condxAndSegmentExtConflictError(ruleID, description string, rows []CondxRow) error {
	return condxAndSegmentExtConflictAt(ruleID, description, rows, 0)
}

// condxAndSegmentExtConflictAt 在先序行号偏移 base 上递归检查一层行列表：行号
// 沿先序展平推进（与 condxLeafRowsOf 同口径），以 or 行分段收集段内可比较的
// 文件名行，段内相邻两行归一扩展名不同即报错（逐相邻对相同则整段相同，相邻
// 比对即可覆盖段内全部冲突）。
func condxAndSegmentExtConflictAt(ruleID, description string, rows []CondxRow, base int) error {
	type extRow struct {
		no  int
		ext string
	}
	var seg []extRow
	flush := func() error {
		for k := 1; k < len(seg); k++ {
			if seg[k].ext == seg[k-1].ext {
				continue
			}
			return fmt.Errorf(condxAndSegmentExtConflictFormat, ruleID, description,
				seg[k-1].no, seg[k].no, seg[k-1].ext, seg[k].ext, seg[k].no)
		}
		return nil
	}
	no := base
	for i := range rows {
		row := &rows[i]
		if i > 0 && row.Connector == "or" {
			if err := flush(); err != nil {
				return err
			}
			seg = seg[:0]
		}
		if row.Condition != nil {
			if !row.Negated {
				if ext, ok := condxSoleFileExtAttach(row.Condition); ok {
					seg = append(seg, extRow{no: no + 1, ext: ext})
				}
			}
			no++
			continue
		}
		if !row.Negated {
			if err := condxAndSegmentExtConflictAt(ruleID, description, row.Group, no); err != nil {
				return err
			}
		}
		no += countCondxRows(row.Group)
	}
	return flush()
}

// condxSoleFileExtAttach 返回条件恰带一个「扩展名是」附加条件时的归一扩展名
// （小写带点）：不带时无扩展名约束、带多条时扩展名承载不唯一，两类均不参与
// 「且」段比较（第二返回值为 false）。
func condxSoleFileExtAttach(c *Condx) (string, bool) {
	ext := ""
	count := 0
	for i := range c.Attach {
		if c.Attach[i].Kind != CondxAttachFileExt {
			continue
		}
		count++
		ext = c.Attach[i].Value
	}
	if count != 1 {
		return "", false
	}
	ext = strings.ToLower(ext)
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return ext, true
}

// legacyReadSchemaVersion 为遗留读入版（升级用户自身存量档案的读入迁移，非旧
// 插件兼容）：该版本档案读入照常、保存归一为当前版本。v5（目录多段模板与
// refScope 词汇那一代）随结构模型切换（v6，阶段3）由 v4 改挂到 5——v4 及
// 更早停读（整体拒载）。
const legacyReadSchemaVersion = 5

// aggRulesRetiredReason 旧聚合模型条目（聚合类别，或携带旧产出键 identity /
// aggregate / metadataFile / workSetAggregation 任一）的跳过/拒绝原因文案
// （多文件结构性匹配独立成层方案·决策7：旧档跳过并列出原因，用户删除后重写；
// 出厂预置删除该行后点「恢复预置」即得新形态）。载入经 skippedRuleEntry.Reason
// 就地呈现，保存经构造管线原样返回。
const aggRulesRetiredReason = "条目携带已退役的聚合模型（聚合规则类别，或旧产出键 identity / aggregate / metadataFile / workSetAggregation）：聚合规则已由作品规则/作品集规则取代，成员与产出改用结构声明（structure）表达——请删除该条目后按新形态重写；出厂预置删除该行后点「恢复预置」即得新形态"

// retiredLegacyFieldsCarried 报告条目是否携带任一旧产出键（退役字段捕获位非
// 空——键在场即算，null/空值同算：现行写入方 omitempty 不产出这些键，在场
// 即旧形态或手写旧词汇）。
func retiredLegacyFieldsCarried(rj *ruleEntryJSON) bool {
	return len(rj.LegacyIdentity) > 0 || len(rj.LegacyAggregate) > 0 ||
		len(rj.LegacyMetadataFile) > 0 || len(rj.LegacyWorkSetAggregation) > 0
}

// refsRetiredReason 存量 refs 条目（组合规则）的跳过原因文案（v5 时代退役的
// 旧词汇，防御探测沿用——现行档案不含该键）。
const refsRetiredReason = "条目携带已退役的规则引用（refs）——组合规则类别已消亡，引用复用请改用目录行作用域附件（refScope）重建规则"

// legacyProfileRefsByIndex 探测档案原文内各条目是否携带非空 refs（组合规则
// 旧词汇，反序列化中间结构已无该字段）：仅对遗留读入版档案（legacyRead
// SchemaVersion）执行一次性探测——当前版本档案由新二进制写出，不含该键；
// 其余版本返回 nil（零探测）。返回值按下标与 rules 数组对齐（true=该条携带
// 非空 refs）。
func legacyProfileRefsByIndex(data []byte, schemaVersion, ruleCount int) []bool {
	if schemaVersion != legacyReadSchemaVersion || ruleCount == 0 {
		return nil
	}
	var probe struct {
		Rules []struct {
			LegacyRefs []string `json:"refs"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(data, &probe); err != nil || len(probe.Rules) != ruleCount {
		return nil
	}
	out := make([]bool, ruleCount)
	for i := range probe.Rules {
		out[i] = len(probe.Rules[i].LegacyRefs) > 0
	}
	return out
}

// migrateLegacyStripRules 存量档案剥壳字段（stripPrefix / stripSuffix，反序列
// 化暂存于动作的 legacyStrip*）的载入迁移，逐规则过：可等价改写者（From 为
// capture、动作引用的条件行模板为裸单占位词 {词}、剥壳前后缀恰为同对括号
// 的开/闭字面）行模板改写为「开括号{词}闭括号{任意}」——剥壳语义由模板字面
// 括号与括号感知捕获类承载，产出从跨界捕获收敛为首组内名；其余带剥壳组合
// 不可等价改写，剥壳丢弃（求值不再剥壳，产出退回原始捕获值）。两类处置都
// 在规则描述追加迁移注记（查重防重复）。先于规则构造校验执行，改写产物按
// 正常管线编译。
func migrateLegacyStripRules(rules []ruleEntryJSON) {
	for i := range rules {
		migrateLegacyStripRule(&rules[i])
	}
}

// migrateLegacyStripRule 迁移单条规则的剥壳动作；无剥壳暂存的规则零变化。
func migrateLegacyStripRule(rj *ruleEntryJSON) {
	rewritten, dropped := false, false
	for i := range rj.Extractions {
		action := &rj.Extractions[i]
		if action.legacyStripPrefix == "" && action.legacyStripSuffix == "" {
			continue
		}
		if rewriteStripCaptureAction(rj, action) {
			rewritten = true
		} else {
			dropped = true
		}
		action.legacyStripPrefix, action.legacyStripSuffix = "", ""
	}
	if rewritten {
		rj.Description = appendMigrationNote(rj.Description, "剥壳已迁移为字面括号模板")
	}
	if dropped {
		rj.Description = appendMigrationNote(rj.Description, "剥壳配置已移除，请改用字面括号模板")
	}
}

// rewriteStripCaptureAction 尝试把动作的剥壳配置等价改写进其引用的条件行
// 模板：动作取值来源为 capture、引用行（Row 缺省按第 1 行兜底）格式为模板
// 且恰为裸单占位词 {词}（词与动作捕获组名对应）、剥壳前后缀恰为同对括号的
// 开/闭字面时，模板改写为「开括号{词}闭括号{任意}」并返回 true；任一条件
// 不满足（不可等价改写）返回 false，模板不动。
func rewriteStripCaptureAction(rj *ruleEntryJSON, action *ExtractionAction) bool {
	if action.From != FromCapture {
		return false
	}
	open := []rune(action.legacyStripPrefix)
	closing := []rune(action.legacyStripSuffix)
	if len(open) != 1 || len(closing) != 1 || condxOpenBrackets[open[0]] != closing[0] {
		return false
	}
	row := action.Row
	if row <= 0 {
		row = 1
	}
	cond := condxRowAt(rj.Conditions, row)
	if cond == nil || cond.Format.Mode == CondxFormatContains {
		return false
	}
	word, ok := barePlaceholderOf(cond.Format.Tpl)
	if !ok {
		return false
	}
	// 吞位词与序列键词不作引用位：不可能构成合法的裸引用行，按不可等价
	// 改写处置。
	if word == "任意" || word == "键" || word == "公共段" {
		return false
	}
	if condxVocab[word] != action.CaptureName {
		return false
	}
	cond.Format.Tpl = string(open[0]) + "{" + word + "}" + string(closing[0]) + "{任意}"
	return true
}

// barePlaceholderOf 判定模板是否为裸单占位词形态（恰一个占位词、无任何字面
// 段，如 "{标签}"）；是则返回占位词的词表原文，否则返回 false。
func barePlaceholderOf(tpl string) (string, bool) {
	root, _, err := parseCondxSyntax(tpl, deriveOpts{allowKey: true})
	if err != nil || len(root.children) != 1 || root.children[0].kind != condxValue {
		return "", false
	}
	return root.children[0].text, true
}

// condxRowAt 返回条件行列表先序展平的第 n 个（1 起）条件行的行内条件；行号
// 计数与编译及捕获收集同口径（Condition 行计 1、Group 子组按 countCondxRows
// 计入）；越界返回 nil。
func condxRowAt(rows []CondxRow, n int) *Condx {
	prefix := 0
	for i := range rows {
		row := &rows[i]
		if row.Condition != nil {
			if prefix+1 == n {
				return row.Condition
			}
			prefix++
		}
		if len(row.Group) > 0 {
			if c := condxRowAt(row.Group, n-prefix); c != nil {
				return c
			}
			prefix += countCondxRows(row.Group)
		}
	}
	return nil
}

// appendMigrationNote 把迁移注记追加到规则描述（描述已含同文注记时不重复
// 追加）。
func appendMigrationNote(desc, note string) string {
	if strings.Contains(desc, note) {
		return desc
	}
	if desc == "" {
		return note
	}
	return desc + "\n" + note
}

// profileDataHasLegacyStrip 判断档案原文是否携带旧剥壳键（stripPrefix /
// stripSuffix）：文本子串级宽松检测——误报（键名作为字符串值出现）只导致
// 多写一次迁移备份（内容仍为原文，无损）；供载入路径在迁移改写前完成一次
// 性备份编排。
func profileDataHasLegacyStrip(data []byte) bool {
	return bytes.Contains(data, []byte(`"stripPrefix"`)) || bytes.Contains(data, []byte(`"stripSuffix"`))
}

// validateRefRepeatWiring 校验作用域接线引用供给方的捕获不落在重复段词上
// （三面引用禁区的作用域接线面）：refCapture 提取动作（Row 缺省按第 1 行兜底，
// 与 validateExtractions 同口径）与 when 表达式内限定名操作数「供给方ID.rN.组名」
// 两路都查；供给方无条件行重复段词时零工作。取值面（refCaptureValue 从注入区取
// 单值）不动——契约要求构造期即拒，不留运行期空值。
func validateRefRepeatWiring(rule *RuleEntry, member *RuleEntry, ref string) error {
	repeatNames := declaredConditionRepeatCaptures(member.Conditions)
	if len(repeatNames) == 0 {
		return nil
	}
	for i := range rule.Extractions {
		action := &rule.Extractions[i]
		if err := validateExprRefRepeat(action.When, ref, repeatNames); err != nil {
			return fmt.Errorf("第 %d 条提取动作的生效条件: %w", i+1, err)
		}
		if action.From != FromRefCapture || action.RefRule != ref || action.CaptureName == "" {
			continue
		}
		row := action.Row
		if row <= 0 {
			row = 1
		}
		name := rowCaptureName(row, action.CaptureName)
		if !repeatNames[name] {
			continue
		}
		return fmt.Errorf("第 %d 条提取动作引用的供给方规则 %q 的捕获 %q: %w",
			i+1, ref, name, condxRepeatRefError(condxRepeatEnOfCapture(name)))
	}
	return nil
}

// validateExprRefRepeat 递归检查条件表达式树中「供给方ID.rN.组名」限定名操作数
// 是否落在被引供给方的重复段词上（作用域接线的 when 通道）。非限定名操作数不走本
// 校验（自有捕获的重复段词引用由 validateExpr 的 repeatCaptures 分支拒绝）。
func validateExprRefRepeat(e *CondExpr, ref string, repeatNames map[string]bool) error {
	if e == nil {
		return nil
	}
	if e.Kind == ExprCapture {
		if memberID, bindingName, ok := parseRefCaptureName(e.CaptureName); ok && memberID == ref {
			if repeatNames[bindingName] {
				return fmt.Errorf("引用的供给方规则 %q 的捕获 %q: %w",
					ref, bindingName, condxRepeatRefError(condxRepeatEnOfCapture(bindingName)))
			}
		}
	}
	for _, sub := range e.Subs {
		if err := validateExprRefRepeat(sub, ref, repeatNames); err != nil {
			return err
		}
	}
	for _, sub := range []*CondExpr{e.Left, e.Right, e.Operand, e.Inner} {
		if err := validateExprRefRepeat(sub, ref, repeatNames); err != nil {
			return err
		}
	}
	return nil
}

// validateRefScopeWiring 校验作用域附件（refScope）的跨规则接线（构造期跨
// 规则静态校验）：①自引用（供给方=本条 ID）
// ②悬空（供给方不在本档案已构造规则集内）③环（全档案「规则→规则来源
// 供给方」图有环且本条在环上——供给方自身可携带作用域附件〔两链/三链合法〕，
// 环路路径由 cyclePaths 点名；自引用=深度 1 的环，由①先行拒绝、文案不动）
// ④聚合互斥（供给方非聚合——聚合类别已退役，构造校验先行拒收；存量求值
// 通道保留同一拒收面）⑤重复段接线（消费
// 规则的 refCapture 提取与 when 限定名不落供给方重复段词——
// validateRefRepeatWiring）。另校验供给方合格
// 性：纯目录规则（裁决③——全部条件行〔含括号子组递归〕目标=目录；行级非的
// 目录行仍算目录行，其否定语义在求值面自然处理、命中层集只记实际命中层；
// 定群〔全序列行〕与模式树旧形态天然不满足——自决2：判定只看行的目标类
// 别，不猜布尔语义）。任一违规返回中文错误，调用方跳过该条并告警。byID 为
// 已构造规则 ID 到 all 下标的索引（重复 ID 取先出现者）；cyclePaths 为
// refScopeCyclePaths 的输出（成环节点 ID → 以其起讫的环路路径）。无 refScope
// 附件的规则零工作。库根 sentinel（RefScopeLibraryRoot）对①-⑤与供给方合格性
// 全部放行——非供给方规则、无捕获与层集求值形态可判（层集门段常量注入，
// 亦不成图边——取边滤除）。
func validateRefScopeWiring(rule *RuleEntry, byID map[string]int, all []RuleEntry, cyclePaths map[string]string) error {
	providers := refScopeProvidersOf(rule)
	for _, ref := range providers {
		if ref == RefScopeLibraryRoot {
			// 库根 sentinel：非供给方规则，无悬空/自引用/环/纯目录合格性
			// 可判（层集门段常量注入、不成图边），无重复段接线面（无捕获）
			// ——放行。
			continue
		}
		if ref == rule.ID {
			return fmt.Errorf("作用域附件引用了自身（供给方=本条 ID %q）", ref)
		}
		idx, ok := byID[ref]
		if !ok {
			return fmt.Errorf("作用域附件引用的供给方规则 %s 不存在，已跳过", ref)
		}
		member := &all[idx]
		if member.Category == RuleCategoryAggregate {
			return fmt.Errorf("作用域附件引用的供给方 %q 自身为聚合规则（聚合规则不作供给方）", ref)
		}
		if path, cyclic := cyclePaths[rule.ID]; cyclic {
			return fmt.Errorf("作用域附件引用的供给方链成环（%s）", path)
		}
		if !condxRowsAllDir(member.Conditions) {
			return fmt.Errorf("作用域附件引用的供给方 %q 不是纯目录规则（供给方的全部条件行须为目录目标）", ref)
		}
		if err := validateRefRepeatWiring(rule, member, ref); err != nil {
			return err
		}
	}
	return nil
}

// condxRowsAllDir 判定条件行列表（含括号子组递归）是否全部为目录目标行且
// 至少一行（纯目录规则判据，裁决③/自决2）。空表（v3 模式树旧形态）不满足
// ——无法按行目标核验，不作供给方。
func condxRowsAllDir(rows []CondxRow) bool {
	any := false
	for i := range rows {
		row := &rows[i]
		if row.Condition != nil {
			any = true
			if row.Condition.Target != CondxTargetDir {
				return false
			}
		}
		if len(row.Group) > 0 {
			any = true
			if !condxRowsAllDir(row.Group) {
				return false
			}
		}
	}
	return any
}

// refScopeProviderRuleIDs 收集规则的供给方规则 ID 集，滤除库根 sentinel
// （RefScopeLibraryRoot——非规则 ID、不构成依赖边）：供给方图的取边唯一
// 口径，构造期环检测（refScopeCyclePaths）与门段拓扑排序（阶段2）共用。
// 去重与出现序口径随 refScopeProvidersOf。
func refScopeProviderRuleIDs(rule *RuleEntry) []string {
	providers := refScopeProvidersOf(rule)
	ids := make([]string, 0, len(providers))
	for _, id := range providers {
		if id != RefScopeLibraryRoot {
			ids = append(ids, id)
		}
	}
	return ids
}

// refScopeCyclePaths 全档案「规则→规则来源供给方」图的环检测（DFS 三色标记）：
// 节点=rules（已构造规则，按传入序），边=规则 → 其供给方规则下标
// （refScopeProviderRuleIDs 取边滤除库根 sentinel；悬空引用不在 byID、不成
// 边）。返回成环节点 ID → 以该节点起讫的环路路径文本（「A → B → … → A」；
// 同一节点落在多个环上时取 DFS 首个命中）。环上每个成员各得一条以自身起讫
// 的路径——第二遍逐消费条目按此点名其参与的环路（校验③）。自引用=深度 1
// 的环亦被检出，但由校验①先行拒绝（文案不动）。按构造序与附件出现序遍历，
// 同档案结论确定。纯函数。
func refScopeCyclePaths(rules []RuleEntry, byID map[string]int) map[string]string {
	edges := make([][]int, len(rules))
	for i := range rules {
		for _, id := range refScopeProviderRuleIDs(&rules[i]) {
			if j, ok := byID[id]; ok {
				edges[i] = append(edges[i], j)
			}
		}
	}
	const (
		colorWhite = iota // 未访问
		colorGray         // 在当前 DFS 路径上
		colorBlack        // 已完结（其可达子图的环已全部记录）
	)
	color := make([]uint8, len(rules))
	cycles := map[string]string{}
	var path []int                    // 当前 DFS 路径（节点下标）
	onPath := make([]int, len(rules)) // 节点在 path 中的下标（仅 colorGray 时有效）
	var visit func(i int)
	visit = func(i int) {
		color[i] = colorGray
		path = append(path, i)
		onPath[i] = len(path) - 1
		for _, j := range edges[i] {
			switch color[j] {
			case colorWhite:
				visit(j)
			case colorGray:
				// 回边 j：path[onPath[j]:] + j 构成起讫同节点的环路。
				cyc := make([]int, 0, len(path)-onPath[j]+1)
				cyc = append(cyc, path[onPath[j]:]...)
				cyc = append(cyc, j)
				refScopeRecordCyclePath(rules, cyc, cycles)
			}
		}
		path = path[:len(path)-1]
		color[i] = colorBlack
	}
	for i := range rules {
		if color[i] == colorWhite {
			visit(i)
		}
	}
	return cycles
}

// refScopeRecordCyclePath 为环上每个成员各记一条以自身起讫的环路路径
// （cyc=环路下标序列，末位与首位同节点=起讫闭合；已有记录的成员不动——
// 同一节点多环取首个命中）。
func refScopeRecordCyclePath(rules []RuleEntry, cyc []int, cycles map[string]string) {
	members := len(cyc) - 1
	ids := make([]string, members)
	for p, idx := range cyc[:members] {
		ids[p] = rules[idx].ID
	}
	parts := make([]string, 0, members+1)
	for p := 0; p < members; p++ {
		if _, seen := cycles[ids[p]]; seen {
			continue
		}
		parts = append(parts[:0], ids[p:]...)
		parts = append(parts, ids[:p]...)
		parts = append(parts, ids[p])
		cycles[ids[p]] = strings.Join(parts, " → ")
	}
}

// containsString 判断字符串切片是否含有目标值。
func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// —— 结构规则锚定与预置种子 ——

// presetFileRow 构造预置种子的文件匹配行：格式模板 + 扩展名谓词（模板对去
// 扩展名的文件名正文求值，扩展名由 fileExt 终结谓词承载——词汇分工；
// rule_condition_subject.go 的口径：文件目标按去扩展名基名匹配）。
func presetFileRow(tpl, ext string) CondxRow {
	row := CondxRow{Condition: &Condx{
		Target: CondxTargetFile,
		Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: tpl},
	}}
	if ext != "" {
		row.Condition.Attach = []CondxAttach{{Kind: CondxAttachFileExt, Value: ext}}
	}
	return row
}

// presetFileRows 按扩展名清单批量构造预置种子的文件匹配行（非首行连接词显式
// 落 or——任一行命中即该轨/说明项命中；各行扩展名互斥，没有文件能同时命中两行）。
func presetFileRows(tpl string, exts []string) []CondxRow {
	rows := make([]CondxRow, 0, len(exts))
	for _, ext := range exts {
		row := presetFileRow(tpl, ext)
		if len(rows) > 0 {
			row.Connector = "or"
		}
		rows = append(rows, row)
	}
	return rows
}

// presetCompanionRows 匹配主名以及点分语言标签。规则先尝试去掉约定的语言标签，
// 其他点分段保留在主名中。
func presetCompanionRows(exts []string) []CondxRow {
	languages := []string{"zh-CN", "zh-TW", "zh-Hans", "zh-Hant", "en-US", "en-GB", "pt-BR",
		"zh", "zho", "chi", "en", "eng", "ja", "jpn", "ko", "kor", "fr", "fra",
		"de", "deu", "es", "spa", "ru", "rus", "pt", "por", "it", "ita"}
	var rows []CondxRow
	for _, language := range languages {
		rows = append(rows, presetFileRows("{作品}."+language, exts)...)
	}
	rows = append(rows, presetFileRows("{作品}", exts)...)
	for i := 1; i < len(rows); i++ {
		rows[i].Connector = "or"
	}
	return rows
}

// 预置种子规则的稳定 ID（恢复预置按 ID 判缺席；值沿用旧形态预置的 ID——用户
// 删除旧形态跳过行后点「恢复预置」，新形态按同 ID 补回）。决策25 把「单图+说
// 明文本」拆成两条，新条目取自洽新 ID（work 面不再带说明文件，旧 ID
// preset-agg-image-companion-text 的条目属被拒形态——存量档案载入走决策7
// skip 链，删除后「恢复预置」按新 ID 补回拆分后的两条）。
const (
	presetAggVideoSubtitleID    = "preset-agg-video-subtitle"
	presetAggVideoDesc          = "同目录同主名的视频、音轨和字幕（预置）"
	presetNoteCompanionTextID   = "preset-note-companion-text"
	presetNoteCompanionTextDesc = "说明文本配同名单图：正文落为图片的描述（预置）"
)

// presetSequenceSet 以文件序列和目录约定限定作品集成员。
func presetSequenceSet(id, description, template, dirTemplate, resourceType string, minLength int) RuleEntry {
	return RuleEntry{
		ID: id, Description: description, Source: RuleSourcePreset, Enabled: true,
		Category: RuleCategoryWorkset,
		Structure: &RuleStructure{
			Members: []StructureMember{{Rows: []CondxRow{
				{Condition: &Condx{
					Target: CondxTargetSeq,
					Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: template},
					Attach: []CondxAttach{
						{Kind: CondxAttachSeqMinLength, MinCount: minLength},
						{Kind: CondxAttachSeqMemberType, Types: []string{resourceType}},
					},
				}},
				{Connector: "and", Condition: &Condx{
					Target: CondxTargetDir,
					Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: dirTemplate},
				}},
			}}},
			Grouping: &StructureGrouping{Mode: StructureGroupingSeqKey},
		},
	}
}

// PresetRules 提供首次建档和恢复缺项时使用的规则。
func PresetRules() []RuleEntry {
	videoExts := []string{".mp4", ".mkv", ".avi", ".mov", ".wmv", ".m4v", ".webm", ".flv"}
	subtitleExts := []string{".srt", ".ass", ".ssa", ".vtt"}
	imageExts := []string{".jpg", ".png", ".webp"}
	videoRows := presetFileRows("{作品}", videoExts)
	subtitleRows := presetCompanionRows(subtitleExts)
	audioRows := presetCompanionRows([]string{".m4a", ".mp3", ".aac"})
	imageRows := presetFileRows("{作品}", imageExts)
	// 说明文件模式先匹配带点后缀的名称，再匹配完整主名。两批行拼接后非
	// 首行统一显式落 or（缺陷修复 2026-11-27：append 的第二批首行不落连接词
	// 即非法形态，预置种子载入即跳过——presetFileRows 只对自己批次内的非首行
	// 落 or）。
	noteRows := append(presetFileRows("{作品}.{任意}", []string{".txt"}),
		presetFileRows("{作品}", []string{".txt"})...)
	for i := 1; i < len(noteRows); i++ {
		noteRows[i].Connector = "or"
	}
	videoIdentity := []StructureIdentityPart{{Capture: structureIdentityDirectoryCapture}, {Literal: "/"}, {Capture: "work"}}
	seasonSequence := RuleEntry{
		ID: "preset-sequence-season-episodes", Description: "季度目录内的剧集序号（预置）",
		Source: RuleSourcePreset, Enabled: true,
		Conditions: []CondxRow{{Condition: &Condx{
			Target: CondxTargetSeq,
			Format: CondxFormat{Mode: CondxFormatTemplate, Tpl: "{公共段} - S{作品号}E{序号}"},
			Attach: []CondxAttach{
				{Kind: CondxAttachSeqMemberType, Types: []string{sdkdto.ResourceTypeVideo}},
				{Kind: CondxAttachParentFormat, Tpl: "Season {序号}"},
			},
		}}},
	}
	pattern, err := CompileRuleConditions(seasonSequence.Conditions)
	if err != nil {
		panic(fmt.Sprintf("编译剧集序列预置: %v", err))
	}
	seasonSequence.Pattern = pattern
	return []RuleEntry{
		{
			ID:          presetAggVideoSubtitleID,
			Description: presetAggVideoDesc,
			Source:      RuleSourcePreset,
			Enabled:     true,
			Category:    RuleCategoryWork,
			Structure: &RuleStructure{
				WorkType: sdkdto.ResourceTypeVideo,
				Tracks: []StructureTrack{
					{Role: contract.StoreTypeVideoMain, Rows: videoRows, Identity: videoIdentity},
					{Role: contract.StoreTypeAudioTrack, Rows: audioRows, Identity: videoIdentity},
					{Role: contract.StoreTypeSubtitle, Rows: subtitleRows, Identity: videoIdentity},
				},
			},
		},
		{
			ID:          presetNoteCompanionTextID,
			Description: presetNoteCompanionTextDesc,
			Source:      RuleSourcePreset,
			Enabled:     true,
			Category:    RuleCategoryNote,
			Structure: &RuleStructure{
				Notes: []StructureNote{
					{
						Name:   "说明文本",
						Target: &StructureNotePattern{Rows: imageRows},
						Source: &StructureNotePattern{Rows: noteRows},
						Link: &StructureNoteLink{SameDirectory: true, Equal: []StructureNoteLinkPair{{
							Target: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
							Source: []StructureNoteLinkPart{{Capture: "work", Occur: 1}},
						}}},
						Content: []MetadataDimension{DimDescription},
					},
				},
			},
		},
		presetSequenceSet("preset-set-numbered-album", "画册目录内的编号图页（预置）", "{序号}", "画册{任意}", sdkdto.ResourceTypeImage, 2),
		seasonSequence,
		presetSequenceSet("preset-set-season-episodes", "季度目录内的剧集（预置）", "{公共段} - S{作品号}E{序号}", "Season {序号}", sdkdto.ResourceTypeVideo, 1),
		presetSequenceSet("preset-set-pixiv-post", "pixiv 投稿的多页插画（预置）", "{公共段}_p{序号}", "pixiv/{任意}", sdkdto.ResourceTypeImage, 2),
		presetSequenceSet("preset-set-gallery-dl-twitter-post", "gallery-dl 下载的 X 同帖图片（预置）", "{公共段}_{序号}", "twitter/{任意}", sdkdto.ResourceTypeImage, 2),
		presetSequenceSet("preset-set-gallery-dl-fanbox-post", "gallery-dl 下载的 FANBOX 同帖图片（预置）", "{公共段}_{序号}", "fanbox/{任意}", sdkdto.ResourceTypeImage, 2),
		// 规则档案模型：含义维度 / 来源 / 提取 / 合成的类型定义，档案的多态 JSON 序列化
		// 与载入校验，以及旧剥壳字段的载入迁移；纯模型，无 IO 与日志。
	}
}

// EnsurePresetSeeded 首次档案初始化的种子入档：档案键缺席（从未写过档案）时
// 写入含全部预置种子的档案并返回 true；已有档案（含用户清空后的空档案——
// 键在场）不动、返回 false。写入走 SaveProfile 常规路径（首次写入不产生
// 备份）。激活期调用（档案初始化点）。
func EnsurePresetSeeded(store ProfileStore) (bool, error) {
	if store == nil {
		return false, fmt.Errorf("规则档案存储不可用，无法初始化预置种子")
	}
	stored, err := store.GetValue(RuleProfileKVKey)
	if err != nil {
		return false, fmt.Errorf("读取规则档案（预置种子初始化）失败: %w", err)
	}
	if stored != nil && stored.Value != "" {
		return false, nil
	}
	profile := emptyProfile()
	profile.Rules = append(profile.Rules, PresetRules()...)
	if err := SaveProfile(store, profile); err != nil {
		return false, fmt.Errorf("写入预置种子规则失败: %w", err)
	}
	return true, nil
}

// RestorePresetRules 恢复预置：把档案中缺席的预置种子条目按 ID 补回（误删
// 兜底），返回补回条数。在场条目——含用户改写过的——一律不动（恢复动作只
// 补缺席，不覆写用户改造；改坏的条目先删除再恢复即回出厂形态）。档案键
// 缺席时等同首次初始化（全量入档）。载入逐条告警不在本出口重复上报——它们
// 由后续每次常规载入再现。
func RestorePresetRules(store ProfileStore) (int, error) {
	if store == nil {
		return 0, fmt.Errorf("规则档案存储不可用，无法恢复预置")
	}
	profile, _ := LoadProfile(store)
	if profile == nil {
		return 0, fmt.Errorf("规则档案不可载入，无法恢复预置")
	}
	present := make(map[string]bool, len(profile.Rules))
	for _, rule := range profile.Rules {
		present[rule.ID] = true
	}
	added := 0
	for _, seed := range PresetRules() {
		if present[seed.ID] {
			continue
		}
		profile.Rules = append(profile.Rules, seed)
		added++
	}
	if added == 0 {
		return 0, nil
	}
	if err := SaveProfile(store, profile); err != nil {
		return 0, fmt.Errorf("写入恢复的预置规则失败: %w", err)
	}
	return added, nil
}
