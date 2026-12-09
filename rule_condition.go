// 条件构建语法 v4（收敛档 R1-R11，2026-10-24）：目标三分（file/dir/seq）+ 格式
// 模板（占位词点选）+ 附加条件（节点级终结谓词集）+ 值校验（名单/相等/常量）。
// 本文件为纯语法层：类型定义、模板→正则推导、静态校验、行列表→模式树编译。
// 求值扩展（目录子女终结谓词、形变归一名单、跨行相等门）在后续硬化步接入；
// 未实现的附加/值校验在编译期显式报错（绝不静默视为恒真）。
package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CondxTargetKind 为条件的目标类别（三级词表·目标三分）。
type CondxTargetKind string

// 三型有效范围：file 命中单个文件（匹配去扩展名的文件名）；dir 命中目录整个
// 子树与求值面的交集（任一层祖先，不限直接父目录）；seq 命中同目录同键成套
// 成员（计数≥下限，落单出局、不跨目录）。
const (
	// CondxTargetFile 表示目标=文件：按格式命中单个文件（匹配去扩展名的文件名）。
	CondxTargetFile CondxTargetKind = "file"
	// CondxTargetDir 表示目标=目录：按格式命中目录；对条目而言命中=该目录位于
	// 其祖先链上（子树包含，任意深度），终结谓词作用于该目录的子女/父目录。
	CondxTargetDir CondxTargetKind = "dir"
	// CondxTargetSeq 表示目标=序列：成员按模板成套（非{序号}部分跨成员相同为键）。
	CondxTargetSeq CondxTargetKind = "seq"
)

// CondxFormat 为格式段：目录名的两种问法（含这个词 / 整条按模板），
// 文件与序列只用 template 模式。
type CondxFormat struct {
	// Mode 为格式模式："template"（整条按模板，默认）或 "contains"（含这个词）。
	Mode string `json:"mode"`
	// Tpl 为 template 模式的占位词模板原文（如 "[{作者}][{作品号}][{标题}]"）。
	Tpl string `json:"tpl,omitempty"`
	// Word 为 contains 模式的包含词（按字面包含，不含占位词）。
	Word string `json:"word,omitempty"`
}

// 格式模式常量。
const (
	CondxFormatTemplate = "template"
	CondxFormatContains = "contains"
)

// CondxBadge 为值校验：附着在占位词上的封闭三选一断言（R6/R7）。
type CondxBadge struct {
	// Placeholder 为值校验作用的占位词（词表原文，如 "作者"）。
	Placeholder string `json:"placeholder"`
	// Occur 为值校验作用占位词的位次（同词根多次出现按从左到右出现序 1 起；
	// 0/1=位1 裸组名——存量单出现档案零变化；N≥2 按带 __N 后缀的组名寻址）。
	Occur int `json:"occur,omitempty"`
	// Kind 为值校验类别："library"（在库名单）| "equal"（与另一占位词相等）| "constant"（=常量）。
	Kind string `json:"kind"`
	// Dim 为 library 的名单维度（author / tag / collection）。
	Dim string `json:"dim,omitempty"`
	// Fold 为 library 的形变归一开关（_ - 与大小写折叠，折叠后仍唯一才命中）。
	Fold bool `json:"fold,omitempty"`
	// AgainstRow 为 equal 的对方行号（1 起，按行先序展平计数；须早于本行）。
	AgainstRow int `json:"againstRow,omitempty"`
	// AgainstPh 为 equal 的对方占位词（词表原文）。
	AgainstPh string `json:"againstPh,omitempty"`
	// AgainstOccur 为 equal 对方占位词的位次（语义同 Occur，作用于 AgainstPh）。
	AgainstOccur int `json:"againstOccur,omitempty"`
	// Value 为 constant 的常量值。
	Value string `json:"value,omitempty"`
}

// 值校验类别常量。
const (
	CondxBadgeLibrary  = "library"
	CondxBadgeEqual    = "equal"
	CondxBadgeConstant = "constant"
)

// CondxAttach 为节点级终结谓词（封闭集，按目标分化；R5 收口：迷你格式为终结
// 格式，不可再挂任何条件）。Kind 取封闭集常量之一。
type CondxAttach struct {
	// Kind 为终结谓词类别（见 CondxAttach* 常量）。
	Kind string `json:"kind"`
	// Tpl 为子女/父目录迷你格式的模板原文（{序号} 等占位词模板）。
	Tpl string `json:"tpl,omitempty"`
	// MinCount 为数量门槛（≥N；子女全部/至少N/子目录数/序列长度/文件大小KB）。
	MinCount int `json:"minCount,omitempty"`
	// Word 为 parentContains 的包含词。
	Word string `json:"word,omitempty"`
	// Types 为类型列表（childTypeIs / seqMemberType：image / video / document / archive）。
	Types []string `json:"types,omitempty"`
	// Value 为 fileExt 的扩展名（如 ".jpg"）。
	Value string `json:"value,omitempty"`
}

// 终结谓词类别常量（封闭集；按目标分化见 attachAllowed）。
const (
	// 目录：里面全部子女按迷你格式 ≥N（迷你格式为终结格式）。
	CondxAttachChildrenAllFormat = "childrenAllFormat"
	// 目录：里面至少 N 个子女按迷你格式。
	CondxAttachChildrenAtLeastN = "childrenAtLeastN"
	// 目录：子目录数 ≥N。
	CondxAttachChildDirCount = "childDirCount"
	// 目录：子女类型是指定类型之一。
	CondxAttachChildTypeIs = "childTypeIs"
	// 目录：位于此目录下（作用域附件，目录行专属——阶段2；来源=库根或某条
	// 供给方规则）。Value 复用为来源：供给方规则 ID（须为纯目录规则，保存期
	// 校验）或库根 sentinel RefScopeLibraryRoot；MinCount 复用为层距：
	// 1=紧邻（下一级，UI 缺省档）、N≥2=显式隔 N 级、0=任意深度哨兵值（与
	// 多段模板段距记号不同——模板段距不可写 0，附件的 0 是合法哨兵）。
	// 层距阶梯判据（裁决⑥）：候选层 c 合格 ⟺ 供给方命中且 ∃D∈供给方命中层集
	// s.t. 层距=0 时 c>D、层距=N 时 c−D=N——其身（c=D）与 above-form 天然
	// 不可成立。库根来源的命中层集恒为 {-1}（门段注入，无供给方求值），同一
	// 判据零改动即得绝对层级语义：紧邻=自根数起第 1 级（c=0）、隔 N=第 N 级
	//（c=N−1）、任意=恒真。
	CondxAttachRefScope = "refScope"

	// RefScopeLibraryRoot 作用域附件（refScope）的库根 sentinel：CondxAttach.
	// Value 取此值时来源=库的最顶层目录（非供给方规则），门段为其注入命中层集
	// {-1}（库根之上的虚拟层），层距阶梯谓词按同一算术得出绝对层级语义——
	// 紧邻=根直下第 1 级、隔 N=自根数起第 N 级、任意=恒真。保留串形态 $root
	// 与规则 ID 形态不冲突：规则 ID 由系统生成（手工=「manual-描述-时间戳」、
	// 预置=「preset-…」前缀族），不以 $ 起首，且保存期不会接受以 $ 起首的
	// 手写供给方 ID（除非恰等于本 sentinel——此时即库根语义本身）。sentinel
	// 无供给方求值、无悬空/自引用/链式/纯目录合格性问题（校验放行）。
	RefScopeLibraryRoot = "$root"

	// 目录/文件/序列：父目录名整条按迷你模板（上级断言，1 级）。
	CondxAttachParentFormat = "parentFormat"
	// 目录/文件/序列：父目录名含某词（上级断言，1 级）。
	CondxAttachParentContains = "parentContains"
	// 文件：扩展名匹配（如 ".jpg" / "jpg"）。
	CondxAttachFileExt = "fileExt"
	// 文件：文件大小 ≥N KB。
	CondxAttachFileSizeMin = "fileSizeMin"
	// 序列：序列长度 ≥N。
	CondxAttachSeqMinLength = "seqMinLength"
	// 序列：成员类型是指定类型之一。
	CondxAttachSeqMemberType = "seqMemberType"
)

// attachAllowed 为各目标允许的终结谓词类别封闭集。
var attachAllowed = map[CondxTargetKind]map[string]bool{
	CondxTargetFile: {
		CondxAttachFileExt: true, CondxAttachFileSizeMin: true,
		CondxAttachParentFormat: true, CondxAttachParentContains: true,
	},
	CondxTargetDir: {
		CondxAttachChildrenAllFormat: true, CondxAttachChildrenAtLeastN: true,
		CondxAttachChildDirCount: true, CondxAttachChildTypeIs: true,
		CondxAttachParentFormat: true, CondxAttachParentContains: true,
		CondxAttachRefScope: true,
	},
	CondxTargetSeq: {
		CondxAttachSeqMinLength: true, CondxAttachSeqMemberType: true,
		CondxAttachParentFormat: true, CondxAttachParentContains: true,
	},
}

// attachNeedsTpl / attachNeedsWord / attachNeedsCount 为各谓词的必填字段族。
var attachNeedsTpl = map[string]bool{
	CondxAttachChildrenAllFormat: true, CondxAttachChildrenAtLeastN: true, CondxAttachParentFormat: true,
}
var attachNeedsWord = map[string]bool{CondxAttachParentContains: true}
var attachNeedsCount = map[string]bool{
	CondxAttachChildrenAllFormat: true, CondxAttachChildrenAtLeastN: true,
	CondxAttachChildDirCount: true, CondxAttachFileSizeMin: true, CondxAttachSeqMinLength: true,
}

// CondxAnchor 为主体锚：v4 仅接受 nil（「基于其他条件」为二期能力，R8——
// JSON 形态预留 ref 槽，载入即拒绝，反例实例出现时加法式启用）。
type CondxAnchor struct {
	// Kind 为锚类别：当前唯一预留值 "ref"。
	Kind string `json:"kind"`
	// Row 为 ref 的对方行号（1 起；预留字段，不校验语义）。
	Row int `json:"row,omitempty"`
}

// CondxAnchorRef 为锚类别常量（预留）。
const CondxAnchorRef = "ref"

// Condx 为一条条件（行内主体声明）：目标 + 格式 + 值校验 + 终结谓词。
type Condx struct {
	// Target 为目标类别（file / dir / seq）。
	Target CondxTargetKind `json:"target"`
	// Format 为格式段（两种问法）。
	Format CondxFormat `json:"format"`
	// Badges 为值校验列表（可空）。
	Badges []CondxBadge `json:"badges,omitempty"`
	// Attach 为节点级终结谓词列表（可空）。
	Attach []CondxAttach `json:"attach,omitempty"`
	// Anchor 为主体锚（v4 必须为 nil；ref 为二期预留）。
	Anchor *CondxAnchor `json:"anchor,omitempty"`
}

// CondxRow 为行式底盘的一行：行前连接词 + 行级非 + 条件或括号子组（R1）。
type CondxRow struct {
	// Connector 为行前连接词：首行为空串，后续行 "and" / "or"。
	Connector string `json:"connector,omitempty"`
	// Negated 为行级非。
	Negated bool `json:"negated,omitempty"`
	// Condition 为行内条件；与 Group 二选一。
	Condition *Condx `json:"condition,omitempty"`
	// Group 为括号子组（递归行列表，至少一行）；与 Condition 二选一。
	Group []CondxRow `json:"group,omitempty"`
}

// condxVocab 为占位词词表（中文词 → 捕获组英文名，RE2 不支持 CJK 组名）。
// {键} 仅用于序列成员模板（标记跨成员恒同部分，产出走群组键）；
// {任意} 为非引用吞位词（派生非捕获吞位段、末位可空、可重复出现、不可被
// 提取引用）——泛化消费位（尾部码丢弃、未引用段等）专用，不与引用位争抢词表。
// 同组双词：{公共段}（新词）与 {键}（旧词）同组 key、{作品标识}（新词）与
// {作品}（旧词）同组 work——旧词为别名合法书写、同组同义（存量档案零迁移）；
// {描述} 为作品描述维度的取值词（描述声明接线见 work_fetch 终选）。
var condxVocab = map[string]string{
	"作者": "author", "集名": "setname", "序号": "seq", "标题": "title",
	"标签": "tag", "作品号": "workid", "日期": "date",
	"键": "key", "公共段": "key", "任意": "any",
	"作品标识": "work", "作品": "work", "描述": "description",
}

// condxDigits 为数字类占位词（推导为 [0-9]+）：真实日期即数字，维持纯数字类。
var condxDigits = map[string]bool{"日期": true}

// condxAlnum 为字母数字类占位词（推导为 [0-9A-Za-z]+）：编号类词按真实编号
// 形态取超集放宽——纯数字照常命中，BV 号一类字母混合编号整词可匹配。
var condxAlnum = map[string]bool{"序号": true, "作品号": true}

// condxOpenBrackets 为组界六对同型括号的开→闭映射（与组界扫描共用同一括号
// 词汇）：占位词前字面段收尾的开括号决定捕获类要排除的配对闭括号。
var condxOpenBrackets = map[rune]rune{
	'[': ']', '【': '】', '（': '）', '(': ')', '「': '」', '『': '』',
}

// tailClosingBracket 返回字面段收尾开括号的配对闭括号（字面段为空或收尾
// 不是开括号时返回 0）。
func tailClosingBracket(literal string) rune {
	r := []rune(literal)
	if len(r) == 0 {
		return 0
	}
	return condxOpenBrackets[r[len(r)-1]]
}

// condxVocabHint 为报错提示用的词表清单（稳定顺序）；旧词「键」「作品」合法
// 但不再鼓励书写，不入提示。{作品标识}（旧词 {作品}）为聚合标识专用中性取值
// 词根（命名捕获槽可用词，机制零新增——干名如 ep01 挂标签/作者等元数据语义
// 词别扭）。
const condxVocabHint = "作者/集名/序号/标题/标签/作品标识/作品号/日期/描述/公共段/任意"

// deriveOpts 为模板推导选项。
type deriveOpts struct {
	// allowKey 是否允许 {键}（仅序列成员模板）。
	allowKey bool
	// requireSeq 是否必须含 {序号}（序列成员模板）。
	requireSeq bool
}

// condxRepeatable 为可带量词（+ / *）的词位集合（重复段表达方案；词法解析
// 在本文件，正则生成由任务B 接入主流程时实现）。
var condxRepeatable = map[string]bool{"标签": true, "作者": true, "集名": true}

// condxRepeatableHint 为可带量词词位的报错清单（稳定顺序，供文案点名）。
const condxRepeatableHint = "标签/作者/集名"

// condxRepeatableEn 为允许多次出现（位次分立）的词根英文组名全集：标签/作者/
// 集名/标题/序号/作品号/日期/作品标识/描述——全部取值词各处独立取值（组名
// en__N 按位寻址）；{公共段}（key）与 {键} 维持单次出现拒绝；量词（+/*）仍
// 限 condxRepeatable 三词位，与多次出现全集解耦。
var condxRepeatableEn = map[string]bool{
	"tag": true, "author": true, "setname": true, "title": true,
	"seq": true, "workid": true, "date": true, "work": true, "description": true,
}

// condxPosName 位次化组名：位1 保持裸名 en（存量单出现零变化，决策6）；位 N≥2
// 为 en__N（双下划线+位次；组名合法字符 字母/数字/下划线，全组名均无下划线，
// 后缀无碰撞）。occur≤1 一律归位1（0=存量档案缺省）。
func condxPosName(en string, occur int) string {
	if occur <= 1 {
		return en
	}
	return fmt.Sprintf("%s__%d", en, occur)
}

// condxPosOccur 登记同词根出现并返回位次化组名（occ 为模板内出现计数，按
// tokens 从左到右出现序递增，跨 普通词/可选词位/重复段变体 统一计数）：可多次
// 出现全集（condxRepeatableEn）第 N 次出现即位 N；{公共段}/{键} 第二次出现
// 维持既有拒绝文案不变。
func condxPosOccur(occ map[string]int, word, en string) (string, error) {
	occ[en]++
	if occ[en] > 1 && !condxRepeatableEn[en] {
		return "", fmt.Errorf("模板占位词 {%s} 重复", word)
	}
	return condxPosName(en, occ[en]), nil
}

// condxRepeatWordLabels 为重复段词根英文组名到词表中文的映射（三面引用禁区
// ——生效条件 / 值校验 / 组合接线——的报错文案统一按词根中文渲染）。
var condxRepeatWordLabels = map[string]string{"tag": "标签", "author": "作者", "集名": "集名"}

// condxRepeatRefError 为重复段占位词引用禁区的统一中文文案：en 为词根英文
// 组名（标签→tag 一类），三面共用同一形态，保证文案口径一致。
func condxRepeatRefError(en string) error {
	label, ok := condxRepeatWordLabels[en]
	if !ok {
		label = en
	}
	return fmt.Errorf("「%s」为重复段占位词（多值产出），暂不能用于生效条件、值检查与条件表达式引用", label)
}

// condxRepeatEnOfCapture 从行号前缀形态或裸名捕获名取词根英文组名
// （r1.tag → tag、r1.tag#canon → tag、r1.tag__2 → tag），供引用禁区文案渲染。
func condxRepeatEnOfCapture(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSuffix(name, "#canon")
	// 位次后缀剥离（tag__2 → tag）：位次分立后重复段捕获名可带 __N，文案仍按
	// 词根中文渲染。
	if i := strings.LastIndex(name, "__"); i >= 0 {
		name = name[:i]
	}
	return name
}

// condxRepeatDesc 通过整段捕获组回放一个逻辑多值位置。
type condxRepeatDesc struct {
	En         string
	GroupIndex int
	separator  string
	replay     *regexp.Regexp
}

// condxClassEscape 转义字符在方括号字符类中的特殊字符（\ ] ^ -），使分隔
// 字面字符可安全并入排除类。
func condxClassEscape(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\]^-`, r) {
			sb.WriteByte('\\')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// deriveCondxTemplate 将模板解析为组合结构并生成整名匹配正则。
func deriveCondxTemplate(tpl string, opts deriveOpts) (string, []string, []condxRepeatDesc, []string, error) {
	root, slots, err := parseCondxSyntax(tpl, opts)
	if err != nil {
		return "", nil, nil, nil, err
	}
	return compileCondxSyntax(root, slots)
}

// dirTplSegment 多段目录模板的单段推导产物：段锚定正则（^…$，匹配单个目录
// 名）与该段捕获/重复段——绑定按段进行，各段命中各自目录名后逐段
// bindCondxCaptures。
type dirTplSegment struct {
	expr     string
	captures []string
	repeats  []condxRepeatDesc
}

// dirSegGap 段距（两段之间的层距，裁决④）：Any=true 为「之下任意层」（//）；
// 否则 N≥1 显式层距（/{N}；「/」=1 紧邻，缺省形态）。层距 0 不可书写。
type dirSegGap struct {
	Any bool `json:"any,omitempty"`
	N   int  `json:"n,omitempty"`
}

// splitDirTplSegments 把目录模板按分隔符切分为段序列与段距序列（决策1 形态：
// `/`=紧邻〔N=1〕、`//`=任意层距、`/{N}`〔花括号纯数字，N≥1〕=显式层距）。
// 边界条件：首段前/末段后不得有分隔符；空段拒绝（相邻分隔符之间没有目录段，
// 三个及以上连斜杠同理）；层距 0 不可书写、非纯数字花括号不作层距记号（回到
// 段内词法，由既有词表校验处置）。单段（无分隔符）返回单段切片、段距序列
// 为空——调用方走现行单段路径零变化。
func splitDirTplSegments(tpl string) ([]string, []dirSegGap, error) {
	segs, gaps, _, err := splitDirTplSegmentsAt(tpl)
	return segs, gaps, err
}

func splitDirTplSegmentsAt(tpl string) ([]string, []dirSegGap, []int, error) {
	var segs []string
	var gaps []dirSegGap
	offsets := []int{0}
	offset := 0
	start := 0
	i := 0
	for i < len(tpl) {
		if tpl[i] != '/' {
			i++
			continue
		}
		// 分隔符候选：吃掉连续斜杠（>2 即夹空段）。
		j := i
		for j < len(tpl) && tpl[j] == '/' {
			j++
		}
		slashes := j - i
		pos := offset + utf8.RuneCountInString(tpl[start:i]) + 1
		if slashes > 2 {
			return nil, nil, nil, condxSyntaxErr(pos, "目录模板在 %d 个连斜杠处存在空段：相邻分隔符之间没有目录名", slashes)
		}
		gap := dirSegGap{N: 1}
		k := j
		if slashes == 1 && j < len(tpl) && tpl[j] == '{' {
			// /{N} 显式层距：花括号内纯数字才作层距记号，否则 `/` 按紧邻、
			// 花括号内容留给段内词法（词表校验照常处置）。
			m := j + 1
			for m < len(tpl) && tpl[m] >= '0' && tpl[m] <= '9' {
				m++
			}
			if m > j+1 && m < len(tpl) && tpl[m] == '}' {
				n, aerr := strconv.Atoi(tpl[j+1 : m])
				if aerr != nil || n < 1 {
					return nil, nil, nil, condxSyntaxErr(pos, "目录模板「/{%s}」写法无效：N 须为 ≥1 的整数（紧邻写 /、之下任意层写 //）", tpl[j+1:m])
				}
				gap.N = n
				k = m + 1
			}
		}
		if slashes == 2 {
			gap = dirSegGap{Any: true}
		}
		if i == 0 {
			return nil, nil, nil, condxSyntaxErr(pos, "目录模板不得以分隔符开头：首段之前没有目录名")
		}
		if tpl[start:i] == "" {
			return nil, nil, nil, condxSyntaxErr(pos, "目录模板存在空段：相邻分隔符之间没有目录名")
		}
		if k >= len(tpl) {
			return nil, nil, nil, condxSyntaxErr(pos, "目录模板不得以分隔符结尾：末段之后没有目录名")
		}
		segs = append(segs, tpl[start:i])
		gaps = append(gaps, gap)
		offset += utf8.RuneCountInString(tpl[start:k])
		offsets = append(offsets, offset)
		start = k
		i = k
	}
	last := tpl[start:]
	if len(segs) == 0 {
		return []string{last}, nil, offsets, nil
	}
	segs = append(segs, last)
	return segs, gaps, offsets, nil
}

// deriveDirTplSegments 多段目录模板逐段推导（段内词表/量词/可选词位/惰性段
// 语义原样）：共享一次出现序流（决策2——同一占位词跨段出现按整条模板出现序
// 连续编号，段内出现序与段序拼接即整条书写序），返回段模式序列+段距序列。
// 单段模板等价于 deriveCondxTemplate。
func deriveDirTplSegments(tpl string) ([]dirTplSegment, []dirSegGap, error) {
	segs, gaps, slots, err := parseDirCondxSyntax(tpl)
	if err != nil {
		return nil, nil, err
	}
	out := make([]dirTplSegment, 0, len(segs))
	for _, seg := range segs {
		expr, captures, repeats, _, err := compileCondxSyntax(seg, slots)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, dirTplSegment{expr: expr, captures: captures, repeats: repeats})
	}
	return out, gaps, nil
}

// deriveCondxContains 把包含词推导为锚定正则（含这个词：任意位置字面包含）。
func deriveCondxContains(word string) (string, error) {
	if word == "" {
		return "", fmt.Errorf("包含词不能为空")
	}
	return "^.*" + regexp.QuoteMeta(word) + ".*$", nil
}

// condxCapturesOf 返回条件格式段推导出的捕获组英文名列表与重复段描述列表
// （重复段机械透传给调用方，语义消费在阶段2 绑定层）。目录目标的模板可多段
// （决策1）：捕获名与重复段按段序拼接（跨段出现序连续编号——决策2），供
// 提取/when/值校验按整条模板口径引用（如 r1.tag__2 取第 2 段的第 2 处）。
func condxCapturesOf(c *Condx) ([]string, []condxRepeatDesc, error) {
	if c.Format.Mode == CondxFormatContains {
		return nil, nil, nil
	}
	if c.Target == CondxTargetDir {
		segs, _, err := deriveDirTplSegments(c.Format.Tpl)
		if err != nil {
			return nil, nil, err
		}
		var captures []string
		var repeats []condxRepeatDesc
		for _, s := range segs {
			captures = append(captures, s.captures...)
			repeats = append(repeats, s.repeats...)
		}
		return captures, repeats, nil
	}
	_, captures, repeats, _, err := deriveCondxTemplate(c.Format.Tpl, deriveOpts{allowKey: c.Target == CondxTargetSeq})
	return captures, repeats, err
}

// validateCondx 校验单条条件：目标合法、格式可推导、值校验引用存在、终结谓词
// 属目标封闭集且必填字段齐备、主体锚为 nil。
func validateCondx(c *Condx) error {
	switch c.Target {
	case CondxTargetFile, CondxTargetDir, CondxTargetSeq:
	default:
		return fmt.Errorf("未知的目标类别: %q（file / dir / seq）", string(c.Target))
	}
	if c.Anchor != nil {
		return fmt.Errorf("暂不支持「基于其他条件」的定位写法（anchor），请删除该字段")
	}
	if c.Format.Mode == "" {
		c.Format.Mode = CondxFormatTemplate
	}
	switch c.Format.Mode {
	case CondxFormatTemplate:
		if c.Target == CondxTargetDir {
			// 目录目标：多段模板（决策1）——段界合法性（首尾/空段/层距值域）
			// 与逐段推导共用一址（单段时与既有校验等价，零变化）。
			if _, _, err := deriveDirTplSegments(c.Format.Tpl); err != nil {
				return fmt.Errorf("格式模板无效: %w", err)
			}
		} else {
			// 文件/序列目标：文件名不含「/」，含之即恒不命中的死写法——
			// 保存期拒绝（自决3，静默死形态升级校验期拒绝）。
			if strings.Contains(c.Format.Tpl, "/") {
				return fmt.Errorf("格式模板不可含「/」：层级表达属目录行，文件名里没有这个字符，写了永不命中")
			}
			if _, _, _, _, err := deriveCondxTemplate(c.Format.Tpl, deriveOpts{
				allowKey:   c.Target == CondxTargetSeq,
				requireSeq: c.Target == CondxTargetSeq,
			}); err != nil {
				return fmt.Errorf("格式模板无效: %w", err)
			}
		}
	case CondxFormatContains:
		if c.Target == CondxTargetSeq {
			return fmt.Errorf("序列目标只支持整条按模板（contains 问法不适用）")
		}
		if c.Format.Word == "" {
			return fmt.Errorf("包含词不能为空")
		}
		// 包含词按字面匹配单个目录名/文件名，含「/」恒不命中——保存期拒绝
		//（自决3：「含这个词」问法不多段）。
		if strings.Contains(c.Format.Word, "/") {
			return fmt.Errorf("包含词不可含「/」：目录名与文件名里都没有这个字符，写了永不命中")
		}
	default:
		return fmt.Errorf("未知的格式模式: %q（template / contains）", string(c.Format.Mode))
	}
	captures, repeats, _ := condxCapturesOf(c)
	captureSet := make(map[string]bool, len(captures))
	for _, en := range captures {
		captureSet[en] = true
	}
	repeatSet := make(map[string]bool, len(repeats))
	for _, rp := range repeats {
		repeatSet[rp.En] = true
	}
	for i, b := range c.Badges {
		en, known := condxVocab[b.Placeholder]
		if !known {
			return fmt.Errorf("第 %d 个值检查的占位词 {%s} 不在词表（%s）", i+1, b.Placeholder, condxVocabHint)
		}
		if b.Occur < 0 {
			return fmt.Errorf("第 %d 个值检查的出现序号 %d 无效（出现序号从 1 起）", i+1, b.Occur)
		}
		// 值检查位次化：按位次生成寻址名（位1 裸组名=存量零变化；位 N≥2 带
		// __N 后缀），captureSet/repeatSet 键同为位次名、按位判定。
		name := condxPosName(en, b.Occur)
		// 重复段占位词多值产出（单元值序列），值检查（库内已有值/相等/固定值）
		// 的单一值断言无定义——三断言的共同构造入口在此统一拒绝（按位）。
		if repeatSet[name] {
			return fmt.Errorf("第 %d 个值检查: %w", i+1, condxRepeatRefError(condxRepeatEnOfCapture(name)))
		}
		if !captureSet[name] {
			return fmt.Errorf("值检查 {%s} 引用的占位词不在本行格式模板内", b.Placeholder)
		}
		switch b.Kind {
		case CondxBadgeLibrary:
			switch b.Dim {
			case "author", "tag", "collection":
			default:
				return fmt.Errorf("值检查 {%s} 的维度无效: %q（author / tag / collection）", b.Placeholder, b.Dim)
			}
		case CondxBadgeEqual:
			if b.AgainstPh == "" {
				return fmt.Errorf("值检查 {%s} 的另一行占位词不能为空", b.Placeholder)
			}
			if _, ok := condxVocab[b.AgainstPh]; !ok {
				return fmt.Errorf("值检查 {%s} 的另一行占位词 {%s} 不在词表", b.Placeholder, b.AgainstPh)
			}
			if b.AgainstOccur < 0 {
				return fmt.Errorf("值检查 {%s} 的另一行占位词出现序号 %d 无效（出现序号从 1 起）", b.Placeholder, b.AgainstOccur)
			}
		case CondxBadgeConstant:
			if b.Value == "" {
				return fmt.Errorf("值检查 {%s} 的固定值不能为空", b.Placeholder)
			}
		default:
			return fmt.Errorf("未知的值检查类别: %q（library / equal / constant）", string(b.Kind))
		}
	}
	allowed := attachAllowed[c.Target]
	for i, a := range c.Attach {
		if !allowed[a.Kind] {
			return fmt.Errorf("第 %d 个附加条件 %q 不适用于目标 %q", i+1, a.Kind, string(c.Target))
		}
		if attachNeedsTpl[a.Kind] {
			if _, _, _, _, err := deriveCondxTemplate(a.Tpl, deriveOpts{allowKey: true}); err != nil {
				return fmt.Errorf("附加条件 %q 的模板片段无效: %w", a.Kind, err)
			}
		}
		if attachNeedsWord[a.Kind] && a.Word == "" {
			return fmt.Errorf("附加条件 %q 的包含词不能为空", a.Kind)
		}
		if attachNeedsCount[a.Kind] && a.MinCount < 1 {
			return fmt.Errorf("附加条件 %q 的数量门槛须 ≥1", a.Kind)
		}
		if a.Kind == CondxAttachFileExt && a.Value == "" {
			return fmt.Errorf("附加条件「扩展名是」（fileExt）的扩展名不能为空")
		}
		if a.Kind == CondxAttachRefScope {
			// 字段族：Value=被引用规则 ID 或库根 sentinel（必填，见
			// RefScopeLibraryRoot）；MinCount=层距（0=任意深度哨兵、1=紧邻、
			// N≥2 显式——负数无义拒绝）。被引用规则的存在性/合格性（悬空/自引用/
			// 链式/纯目录）属跨规则校验，见 rule_profile.go 的
			// validateRefScopeWiring（第二遍；库根 sentinel 放行不判）。
			if a.Value == "" {
				return fmt.Errorf("附加条件「引用目录规则」（refScope）须先选择要引用的目录规则")
			}
			if a.MinCount < 0 {
				return fmt.Errorf("附加条件「引用目录规则」（refScope）的层距无效（0=之下任意层、1=紧邻下一级、N≥2=隔 N 级），得到 %d", a.MinCount)
			}
		}
		if a.Kind == CondxAttachChildTypeIs || a.Kind == CondxAttachSeqMemberType {
			if len(a.Types) == 0 {
				return fmt.Errorf("附加条件 %q 的类型列表不能为空", a.Kind)
			}
			for _, t := range a.Types {
				switch t {
				case "image", "video", "document", "archive":
				default:
					return fmt.Errorf("附加条件 %q 的类型无效: %q（image / video / document / archive）", a.Kind, t)
				}
			}
		}
	}
	return nil
}

// validateCondxRows 校验行列表：至少一行、首行无连接词、后续行连接词合法、
// 行内条件与子组二选一且其一非空、跨行值级相等的行号引用合法（**全局先序
// 展平编号**，对方行须早于本行——求值顺序依赖，R6；子组内行的编号接续父级
// 前缀，跨组引用按全局编号裁决）。
func validateCondxRows(rows []CondxRow) error {
	return validateCondxRowsAt(rows, 0)
}

// validateCondxRowsAt 在全局行号偏移 base 上递归校验（子组传入其先序前缀）。
func validateCondxRowsAt(rows []CondxRow, base int) error {
	if len(rows) == 0 {
		return fmt.Errorf("条件行列表不能为空")
	}
	total := base + countCondxRows(rows)
	prefix := 0
	for i := range rows {
		row := &rows[i]
		if i == 0 {
			if row.Connector != "" {
				return fmt.Errorf("首行不能带行前连接词: %q", row.Connector)
			}
		} else if row.Connector != "and" && row.Connector != "or" {
			return fmt.Errorf("第 %d 行的行前连接词无效: %q（and / or）", i+1, row.Connector)
		}
		if (row.Condition == nil) == (len(row.Group) == 0) {
			return fmt.Errorf("第 %d 行须为条件行或条件组之一（非空）", i+1)
		}
		if row.Condition != nil {
			ordinal := base + prefix + 1
			if err := validateCondx(row.Condition); err != nil {
				return fmt.Errorf("第 %d 行: %w", ordinal, err)
			}
			for _, b := range row.Condition.Badges {
				if b.Kind != CondxBadgeEqual {
					continue
				}
				if b.AgainstRow < 1 || b.AgainstRow > total {
					return fmt.Errorf("第 %d 行: 值检查 {%s} 引用的另一行行号 %d 越界（共 %d 行）",
						ordinal, b.Placeholder, b.AgainstRow, total)
				}
				if b.AgainstRow >= ordinal {
					return fmt.Errorf("第 %d 行: 值检查 {%s} 引用的另一行行号 %d 须早于本行", ordinal, b.Placeholder, b.AgainstRow)
				}
			}
			prefix++
		}
		if len(row.Group) > 0 {
			if err := validateCondxRowsAt(row.Group, base+prefix); err != nil {
				return fmt.Errorf("第 %d 行条件组: %w", base+prefix+1, err)
			}
			prefix += countCondxRows(row.Group)
		}
	}
	return nil
}

// countCondxRows 统计行列表的先序展平行数（含子组内各行）。
func countCondxRows(rows []CondxRow) int {
	n := 0
	for _, row := range rows {
		if row.Condition != nil {
			n++
		}
		if len(row.Group) > 0 {
			n += countCondxRows(row.Group)
		}
	}
	return n
}

// condxLeafRow 条件行树的先序展平叶子行（括号子组递归内层；行级非行照收）：
// row 为叶子行引用（含行级非标记），no 为全局行号（1 起先序编号，与
// compileCondxRow 的 counter 推进一致——组行占其组内首行号，后续行接续组内
// 展平计数；countCondxRows 即叶子行总数）。
type condxLeafRow struct {
	row *CondxRow
	no  int
}

// condxLeafRowsOf 条件行列表的先序展平叶子行序列（行号 1..N 连续）：括号
// 子组递归下潜、组结构不产叶子行（布尔组合由 aggregateBooleanGate 消费整条
// 求值）；供行级命中寻址（内容绑定的说明项匹配行等——决策10：行级命中照常
// 按行）。
func condxLeafRowsOf(rows []CondxRow) []condxLeafRow {
	var out []condxLeafRow
	var walk func(list []CondxRow)
	walk = func(list []CondxRow) {
		for i := range list {
			row := &list[i]
			if row.Condition != nil {
				out = append(out, condxLeafRow{row: row, no: len(out) + 1})
				continue
			}
			walk(row.Group)
		}
	}
	walk(rows)
	return out
}

// condxPlainOrRows 报告条件行树是否为纯「或」行：全部是条件行（无括号子组），
// 且非首行连接词均为 or。纯「或」行的整条式子恒等于各行之或——按行编译的行
// 模式已含行级非（Not 包整行），行命中池 OR 汇聚与整条式子逐文件等值；其余
// 形态以整条式子为成员判定的命中门（且连接紧于或连接，括号子组最紧）。
func condxPlainOrRows(rows []CondxRow) bool {
	for i := range rows {
		if rows[i].Condition == nil || (i > 0 && rows[i].Connector != "or") {
			return false
		}
	}
	return true
}

// compileCondxRows 把行列表编译为模式树：且连接紧于或连接（或分支=按 or 切段，
// 段内 and 链），括号子组最紧，单子归一，行级非包裹整行——与前端行式底盘的
// 组合语义一致（前端 rowsToTree 的内核侧锚定实现）。行号（先序展平，1 起）
// 供行包装与值校验门引用；校验先行。
func compileCondxRows(rows []CondxRow) (Pattern, error) {
	if err := validateCondxRows(rows); err != nil {
		return nil, err
	}
	return compileCondxRowsAt(rows, 0)
}

// compileCondxRowsAt 在全局行号偏移 base 上递归编译。
func compileCondxRowsAt(rows []CondxRow, base int) (Pattern, error) {
	type chunk struct{ rows []CondxRow }
	var chunks []chunk
	current := chunk{}
	for i := range rows {
		if rows[i].Connector == "or" {
			chunks = append(chunks, current)
			current = chunk{}
		}
		current.rows = append(current.rows, rows[i])
	}
	chunks = append(chunks, current)
	compileChunk := func(c chunk, counter *int) (Pattern, error) {
		var subs []Pattern
		for i := range c.rows {
			p, err := compileCondxRow(&c.rows[i], counter)
			if err != nil {
				return nil, err
			}
			subs = append(subs, p)
		}
		if len(subs) == 1 {
			return subs[0], nil
		}
		return And(subs), nil
	}
	counter := base
	var branches []Pattern
	for _, c := range chunks {
		p, err := compileChunk(c, &counter)
		if err != nil {
			return nil, err
		}
		branches = append(branches, p)
	}
	if len(branches) == 1 {
		return branches[0], nil
	}
	return Or(branches), nil
}

// compileCondxRow 编译单行：条件或子组 → 模式（条件行为行包装主体）；行级非
// 包裹整行。counter 为全局行号游标（先序推进，与校验编号一致）。
func compileCondxRow(row *CondxRow, counter *int) (Pattern, error) {
	var p Pattern
	var err error
	if row.Condition != nil {
		*counter++
		p, err = compileCondx(row.Condition, *counter)
	} else {
		nested := countCondxRows(row.Group)
		p, err = compileCondxRowsAt(row.Group, *counter)
		if err == nil {
			*counter += nested
		}
	}
	if err != nil {
		return nil, err
	}
	if row.Negated {
		return Not{Inner: p}, nil
	}
	return p, nil
}

// compileCondx 编译单条条件为行包装主体（RowSubjectPattern）：行内主体（含随
// 主体终结谓词）+ 值校验门。fileSizeMin 因扫描快照暂无文件尺寸（数据缺口）
// 显式拒绝；其余谓词与值校验全部接入求值。
func compileCondx(c *Condx, ordinal int) (Pattern, error) {
	if err := validateCondx(c); err != nil {
		return nil, err
	}
	var gates []Pattern
	for _, b := range c.Badges {
		// 值校验位次化：编译名带位次后缀（位1 裸名），求值寻址与 #canon 键随
		// 之（BadgeGatePattern 以全名寻址，求值面零特判）。
		gate := &BadgeGatePattern{
			Row: ordinal, Name: condxPosName(condxVocab[b.Placeholder], b.Occur),
			Kind: b.Kind, Dim: b.Dim, Fold: b.Fold, Constant: b.Value,
		}
		if b.Kind == CondxBadgeEqual {
			gate.RightRow = b.AgainstRow
			gate.RightName = condxPosName(condxVocab[b.AgainstPh], b.AgainstOccur)
		}
		gates = append(gates, gate)
	}
	var inner Pattern
	var err error
	switch c.Target {
	case CondxTargetFile:
		inner, err = compileFileCondx(c)
	case CondxTargetDir:
		inner, err = compileDirCondx(c)
	case CondxTargetSeq:
		inner, err = compileSeqCondx(c)
	default:
		return nil, fmt.Errorf("未知的目标类别: %q", string(c.Target))
	}
	if err != nil {
		return nil, err
	}
	return &RowSubjectPattern{Ordinal: ordinal, Inner: inner, Gates: gates}, nil
}

// compileFileCondx 编译文件主体：格式模板 + fileExt（并入主体）+ 父目录两式
// （并列子式）；fileSizeMin 显式拒绝（扫描快照数据缺口）。
func compileFileCondx(c *Condx) (Pattern, error) {
	var expr string
	var captures []string
	var repeats []condxRepeatDesc
	var err error
	if c.Format.Mode == CondxFormatContains {
		expr, err = deriveCondxContains(c.Format.Word)
	} else {
		expr, captures, repeats, _, err = deriveCondxTemplate(c.Format.Tpl, deriveOpts{})
	}
	if err != nil {
		return nil, err
	}
	subject, err := newFileSubjectPattern(expr, captures, repeats)
	if err != nil {
		return nil, err
	}
	subs := []Pattern{subject}
	for _, a := range c.Attach {
		switch a.Kind {
		case CondxAttachFileExt:
			ext := strings.ToLower(a.Value)
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			subject.Ext = ext
		case CondxAttachParentFormat:
			expr, _, _, _, err := deriveCondxTemplate(a.Tpl, deriveOpts{allowKey: true})
			if err != nil {
				return nil, fmt.Errorf("附加条件 parentFormat 的模板片段无效: %w", err)
			}
			p, err := newParentNamePattern(expr)
			if err != nil {
				return nil, err
			}
			subs = append(subs, p)
		case CondxAttachParentContains:
			expr, err := deriveCondxContains(a.Word)
			if err != nil {
				return nil, err
			}
			p, err := newParentNamePattern(expr)
			if err != nil {
				return nil, err
			}
			subs = append(subs, p)
		case CondxAttachFileSizeMin:
			return nil, fmt.Errorf("附加条件 fileSizeMin 待扫描快照携带文件尺寸后接入（数据缺口，显式拒绝不静默）")
		}
	}
	if len(subs) == 1 {
		return subs[0], nil
	}
	return And(subs), nil
}

// compileDirCondx 编译目录主体：格式 + 终结谓词集（子女全部/至少N按迷你格式、
// 子目录数、子女类型、父目录两式——父目录谓词作用于**命中层目录**的父；多段
// 模板的命中层=落地段层，谓词随落地段求值，自决6）。模板可多段（决策1）：
// 单段走现行 DirSubjectPattern 路径零变化；多段走 Segments 求值路径（段模式
// 序列+段距序列）。
func compileDirCondx(c *Condx) (Pattern, error) {
	var subject *DirSubjectPattern
	if c.Format.Mode == CondxFormatContains {
		expr, err := deriveCondxContains(c.Format.Word)
		if err != nil {
			return nil, err
		}
		subject, err = newDirSubjectPattern(expr, nil, nil)
		if err != nil {
			return nil, err
		}
	} else {
		segs, gaps, err := deriveDirTplSegments(c.Format.Tpl)
		if err != nil {
			return nil, err
		}
		if len(segs) == 1 {
			subject, err = newDirSubjectPattern(segs[0].expr, segs[0].captures, segs[0].repeats)
		} else {
			subject, err = newMultiDirSubjectPattern(c.Format.Tpl, segs, gaps)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, a := range c.Attach {
		assert := DirAssert{Kind: a.Kind, MinCount: a.MinCount, Types: a.Types, Word: a.Word, Value: a.Value}
		switch a.Kind {
		case CondxAttachChildrenAllFormat, CondxAttachChildrenAtLeastN, CondxAttachParentFormat:
			mexpr, _, _, _, err := deriveCondxTemplate(a.Tpl, deriveOpts{allowKey: true})
			if err != nil {
				return nil, fmt.Errorf("附加条件 %s 的模板片段无效: %w", a.Kind, err)
			}
			re, cerr := regexp.Compile(mexpr)
			if cerr != nil {
				return nil, fmt.Errorf("附加条件 %s 的迷你正则编译失败: %w", a.Kind, cerr)
			}
			assert.re = re
		}
		subject.Asserts = append(subject.Asserts, assert)
	}
	return subject, nil
}

// compileSeqCondx 编译序列主体：成员格式模板 + seqMinLength（并入主体门槛）+
// seqMemberType（并入成员计数限定）+ 父目录两式（并列子式）。
func compileSeqCondx(c *Condx) (Pattern, error) {
	expr, captures, repeats, optCaptures, err := deriveCondxTemplate(c.Format.Tpl, deriveOpts{allowKey: true, requireSeq: true})
	if err != nil {
		return nil, err
	}
	subject, err := newSeqSubjectPattern(expr, captures, repeats, optCaptures, 2)
	if err != nil {
		return nil, err
	}
	subs := []Pattern{subject}
	for _, a := range c.Attach {
		switch a.Kind {
		case CondxAttachSeqMinLength:
			if a.MinCount > 0 {
				subject.MinSize = a.MinCount
			}
		case CondxAttachSeqMemberType:
			subject.MemberTypes = append(subject.MemberTypes, a.Types...)
		case CondxAttachParentFormat:
			expr, _, _, _, err := deriveCondxTemplate(a.Tpl, deriveOpts{allowKey: true})
			if err != nil {
				return nil, fmt.Errorf("附加条件 parentFormat 的模板片段无效: %w", err)
			}
			p, err := newParentNamePattern(expr)
			if err != nil {
				return nil, err
			}
			subs = append(subs, p)
		case CondxAttachParentContains:
			expr, err := deriveCondxContains(a.Word)
			if err != nil {
				return nil, err
			}
			p, err := newParentNamePattern(expr)
			if err != nil {
				return nil, err
			}
			subs = append(subs, p)
		}
	}
	if len(subs) == 1 {
		return subs[0], nil
	}
	return And(subs), nil
}

// CompileRuleConditions 校验并编译 v4 条件行列表为模式树（规则构造入口：
// 问答/泛化/裁决等机器规则生产方与档案装载共用——v4 档案仅认 conditions，
// 机器流同样以条件行产出，模式树只是编译缓存）。
func CompileRuleConditions(rows []CondxRow) (Pattern, error) {
	return compileCondxRows(rows)
}

// declaredConditionCaptures 收集条件行列表会绑定进解析上下文的捕获组名
// （行号前缀形态 rN.组名；库名单值校验另产出 rN.组名#canon 规范名绑定），为
// **提取引用口径**：含重复段词（rN.tag 一类多值产出词根）——提取动作可引用
// 重复段词（值由绑定层按单元值展开），故并入。供提取动作的捕获引用做构造期
// 存在性校验。行号=先序展平，与编译一致。
func declaredConditionCaptures(rows []CondxRow) map[string]bool {
	all, _, _ := declaredConditionCaptureSets(rows)
	return all
}

// declaredConditionOnlyCaptures 收集**条件可引用口径**的捕获名：与提取口径
// 同源但剔除重复段词（多值产出坐标量单一值，生效条件/组合接线暂不允许引用）。
func declaredConditionOnlyCaptures(rows []CondxRow) map[string]bool {
	_, cond, _ := declaredConditionCaptureSets(rows)
	return cond
}

// declaredConditionRepeatCaptures 收集条件行列表中的重复段词捕获名（行号
// 前缀形态，来源=condxRepeatDesc.En）：阶段1 的位置组设计使 En 不进捕获组名
// 清单，此处在声明层显式补入并打标，供三面引用禁区识别。
func declaredConditionRepeatCaptures(rows []CondxRow) map[string]bool {
	_, _, repeat := declaredConditionCaptureSets(rows)
	return repeat
}

// declaredConditionCaptureSets 单遍收集三口径集合：all=提取可引用（含重复段
// 词）、cond=条件可引用（剔除重复段词）、repeat=重复段词标记集。
func declaredConditionCaptureSets(rows []CondxRow) (all, cond, repeat map[string]bool) {
	all, cond, repeat = map[string]bool{}, map[string]bool{}, map[string]bool{}
	collectConditionCaptureSetsAt(rows, 0, all, cond, repeat)
	return all, cond, repeat
}

// collectConditionCaptureSetsAt 在全局行号偏移 base 上递归收集三口径集合。
func collectConditionCaptureSetsAt(rows []CondxRow, base int, all, cond, repeat map[string]bool) {
	prefix := 0
	for i := range rows {
		row := &rows[i]
		if row.Condition != nil {
			ordinal := base + prefix + 1
			captures, repeats, err := condxCapturesOf(row.Condition)
			if err == nil {
				for _, en := range captures {
					name := rowCaptureName(ordinal, en)
					all[name] = true
					cond[name] = true
				}
				for _, rp := range repeats {
					name := rowCaptureName(ordinal, rp.En)
					all[name] = true
					repeat[name] = true
				}
			}
			for _, b := range row.Condition.Badges {
				if b.Kind != CondxBadgeLibrary {
					continue
				}
				if en, ok := condxVocab[b.Placeholder]; ok {
					// #canon 声明名随位次名（位1 裸名零变化；位 N≥2 键位次隔离）。
					name := rowCaptureName(ordinal, condxPosName(en, b.Occur)) + "#canon"
					all[name] = true
					cond[name] = true
				}
			}
			prefix++
		}
		if len(row.Group) > 0 {
			collectConditionCaptureSetsAt(row.Group, base+prefix, all, cond, repeat)
			prefix += countCondxRows(row.Group)
		}
	}
}
