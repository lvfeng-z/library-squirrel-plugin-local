// 规则匹配阶段的输入快照与解析上下文：纯数据模型与无副作用方法，无 IO。
// 本文件声明的模型（MatchInput/LibraryIndex/ParseContext 等）不携带任何求值
// 缓存——求值加速所需的调用局部状态（如作品集分组的序列成员计数缓存）由求
// 值入口借持在模式实例上，随调用现场生存，不进匹配输入契约。
package main

import (
	"path/filepath"
	"strings"
)

// MatchInput 为单条待解析条目的匹配输入。
type MatchInput struct {
	// FileName 为文件名（含扩展名），不含目录部分。
	FileName string
	// DirNames 为从库根到直接父目录的各层目录名，索引即深度。
	DirNames []string
	// RelPath 为以 '/' 分隔的相对路径（相对库根）。
	RelPath string
	// Siblings 为同目录全部兄弟文件名（含自身）。
	Siblings []string
	// AncestorFiles 为各层祖先目录的**直接子文件名**列表，索引与 DirNames 对齐
	//（深度 d 的元素 = 目录链 DirNames[0..d] 的直接子文件，不含更深层内容）。
	// 由批级流水线从同批条目聚合派生；nil（构造点未提供）或对应层无元素时，
	// 目录终结谓词（子女全部/至少N/子女类型）对该层保守不命中。
	AncestorFiles [][]string
	// AncestorChildDirCounts 为各层祖先目录的直接子目录数（仅目录计数，不含
	// 文件），索引与 DirNames 对齐；未提供时子目录数谓词保守不命中。
	AncestorChildDirCounts []int
	// CompanionText 为伴随说明文件的内容片段（识别轮按规则命中集采集注入的
	// 普通数据字段，求值只消费不发起读盘）；CompanionTruncated 标记片段超
	// 采集上限被截断。空串=未采集或不可作为文本呈现。
	CompanionText      string
	CompanionTruncated bool
}

// ancestorFilesAt 返回深度 d 祖先目录的直接子文件名（true=数据可用且非空）。
func (in *MatchInput) ancestorFilesAt(depth int) ([]string, bool) {
	if depth < 0 || depth >= len(in.AncestorFiles) {
		return nil, false
	}
	files := in.AncestorFiles[depth]
	if len(files) == 0 {
		return nil, false
	}
	return files, true
}

// ancestorChildDirCountAt 返回深度 d 祖先目录的直接子目录数（false=数据未提供）。
func (in *MatchInput) ancestorChildDirCountAt(depth int) (int, bool) {
	if depth < 0 || depth >= len(in.AncestorChildDirCounts) {
		return 0, false
	}
	return in.AncestorChildDirCounts[depth], true
}

// LibraryIndex 为谓词求值时注入的库内数据快照。
type LibraryIndex struct {
	// AuthorNames 为库内已有作者名集合。
	AuthorNames map[string]struct{}
	// TagNames 为库内已有标签名集合。
	TagNames map[string]struct{}
	// WorkSetNames 为库内作品集名集合——集名互证索引。
	WorkSetNames map[string]struct{}
	// WorkSetIDs 为库内作品集名 → 集行 id（第五轨同一次拉取填充）：A 档
	// 「归入既有集」比对的既有 id 来源。同名多行时取后拉到的行（互证按名
	// 判定不受影响，id 仅呈现与旁路簿记用）。
	WorkSetIDs map[string]int64
}

// GroupAnalysis 为群组分析产物，描述条目所属的连续序列群组。
type GroupAnalysis struct {
	// Key 为分组键，同一群组内所有成员相同。
	Key string
	// Prefix 为群组公共前缀。
	Prefix string
	// Seq 为本条目在群组内的序号，从 1 起。
	Seq int
	// Size 为群组成员总数。
	Size int
}

// CaptureBinding 为一条正则命名捕获组的命中绑定。
type CaptureBinding struct {
	// Name 为捕获组名。
	Name string
	// Value 为该次命中的捕获文本。
	Value string
	// Segment 为本次匹配所作用的目标文本（文件名 / 相对路径或某层目录名）：
	// 供贪婪识别「未覆盖片段」范围做同段区间比对；空 = 旧绑定未记录（视为
	// 不可比对，不参与排除）。
	Segment string
	// Start / End 为 Value 在 Segment 内的字节区间 [Start, End)；Segment 为空
	// 或该组未参与本次匹配时无意义（未参与时为零值）。
	Start int
	End   int
}

// PredicateHit 为一次谓词命中记录。
type PredicateHit struct {
	// Kind 为谓词类别，取值 "author"、"tag" 或 "workSet"；谓词类型枚举定义在 pattern 文件中。
	Kind string
	// Input 为参与求值的输入文本。
	Input string
	// Name 为命中的作者名或标签名。
	Name string
}

// DirHit 为一次目录层命中记录。
type DirHit struct {
	// Depth 为命中目录的深度，与 DirNames 的索引对应。
	Depth int
	// Name 为命中的目录名。
	Name string
}

// ParseContext 为解析上下文：匹配过程产出的全部绑定；非群组成员时 Group 为 nil。
type ParseContext struct {
	// Captures 为全部命名捕获组绑定，按命中顺序追加。
	Captures []CaptureBinding
	// Group 为所属群组的分析产物，非群组成员时为 nil。
	Group *GroupAnalysis
	// DirNames 为从库根到直接父目录的各层目录名，索引即深度。
	DirNames []string
	// Depth 为条目所在目录的深度。
	Depth int
	// PredHits 为全部谓词命中记录，按命中顺序追加。
	PredHits []PredicateHit
	// DirHits 为全部目录层命中记录，按命中顺序追加。
	DirHits []DirHit
	// RefCaptures 为组合规则可见的被引成员捕获快照：提取段门段（runRefGateStage）
	// 把成员规则私有作用域的捕获以限定键「成员ID.rN.组名」（含 #canon 规范名变体）
	// 注入此处——仅组合规则的私有作用域非空，非组合规则恒为空。捕获私有不变式
	// （发现6）不动：跨规则捕获仍隔离，限定名通道为加法式注入，是引用成员捕获值
	// 的唯一通道。ruleScopedContext 不继承（每规则从空开始）、absorbScoped 不并回
	// （不外溢），贪婪识别的未覆盖片段排除也只读规则自身 Captures、不读此处。
	RefCaptures []CaptureBinding
	// RefScopeDepths 为作用域附件（refScope）供给方的门段求值结论：供给方
	// 规则 ID → 该供给方目录行实际命中的层深集合（同链同层即同目录）。由
	// 提取段门段（runRefGateStage）先行求值写入共享上下文，ruleScopedContext
	// 继承（风险6 核对点：供给方层集是文件级事实，规则私有作用域内逐层槽位
	// 的 refScope 谓词据此判层距阶梯）；absorbScoped 不并回（只读事实，无私
	// 有变更）。规则条件行的 refScope 附件经 DirAssert.check 消费——供给方
	// 未命中＝键缺席，附件谓词恒不满足（严格语义）。
	RefScopeDepths map[string]map[int]bool
}

// Capture 返回组名为 name 的最后一条绑定值；不存在时返回 ("", false)。
func (c *ParseContext) Capture(name string) (string, bool) {
	value := ""
	found := false
	for _, binding := range c.Captures {
		if binding.Name == name {
			value = binding.Value
			found = true
		}
	}
	return value, found
}

// CaptureAll 返回组名为 name 的全部绑定，按命中顺序；不存在时返回 nil。
// Capture 的末值语义（when/小标门/接线取值面）不变；重复段同名多条绑定的
// 扇出消费（提取多值）用本助手取全量。
func (c *ParseContext) CaptureAll(name string) []CaptureBinding {
	var out []CaptureBinding
	for _, binding := range c.Captures {
		if binding.Name == name {
			out = append(out, binding)
		}
	}
	return out
}

// LastDirHit 返回 Depth 最大的一条目录命中（Depth 相同时取最后一条）；无记录时返回零值与 false。
func (c *ParseContext) LastDirHit() (DirHit, bool) {
	var best DirHit
	found := false
	for _, hit := range c.DirHits {
		if !found || hit.Depth >= best.Depth {
			best = hit
			found = true
		}
	}
	return best, found
}

// ruleScopedContext 派生规则私有求值作用域（提取段逐规则取用）：捕获绑定与
// 目录/谓词命中都从空开始——同名捕获组跨规则互不遮蔽，FromAncestorDir/
// FromPredicate 只读自身规则的锚定/谓词命中（跨规则不再共享累积：共享时代
// 后求值的规则会读到先求值规则更深/更晚的命中，产出他目录剥壳的垃圾值，
// 发现6）；「取最深/取最后」语义保留在规则作用域内（规则内多模式锚定取该
// 规则内最深命中）。群组与目录名基座共享；供给方命中层集（RefScopeDepths）
// 是文件级事实，一并继承（作用域附件的层距判据在规则私有作用域内可读——
// 风险6 核对点）。
func (c *ParseContext) ruleScopedContext() *ParseContext {
	return &ParseContext{
		Group:          c.Group,
		DirNames:       c.DirNames,
		Depth:          c.Depth,
		RefScopeDepths: c.RefScopeDepths,
	}
}

// absorbScoped 并回规则私有作用域期间变更的共享态：群组字段（定群规则求值
// 写入）。捕获绑定与目录/谓词命中是规则私有的，不并回。
func (c *ParseContext) absorbScoped(scoped *ParseContext) {
	c.Group = scoped.Group
}

// refCaptureKey 限定键形态：成员ID.捕获绑定名。v4 成员规则的捕获绑定名本身
// 已为行号前缀形态 rN.组名（#canon 规范名为 rN.组名#canon），成员 ID 全局
// 唯一，天然消歧。
func refCaptureKey(memberID, bindingName string) string {
	return memberID + "." + bindingName
}

// refCaptureSnapshot 把成员规则私有作用域的捕获快照为限定键绑定序列：原绑定
// 名冠以成员 ID 前缀，#canon 规范名变体是普通绑定名、一并快照；区间字段原样
// 保留只为快照保真（本通道的取值消费只用 Name/Value）。
func refCaptureSnapshot(memberID string, scoped *ParseContext) []CaptureBinding {
	if scoped == nil {
		return nil
	}
	snapshot := make([]CaptureBinding, 0, len(scoped.Captures))
	for _, binding := range scoped.Captures {
		snapshot = append(snapshot, CaptureBinding{
			Name: refCaptureKey(memberID, binding.Name), Value: binding.Value,
			Segment: binding.Segment, Start: binding.Start, End: binding.End,
		})
	}
	return snapshot
}

// refCaptureValue 按成员 ID 与捕获绑定名取限定键快照值：取最后一条绑定（与
// Capture 的取最后语义一致）。供组合规则的 refCapture 提取（Apply 的
// FromRefCapture 分支）与 when 限定名解析（conditionOperandValue）消费；
// #canon 同序回退由调用方先行尝试（先 rN.组名#canon 后 rN.组名，对齐
// FromCapture 的取值序）。
func (c *ParseContext) refCaptureValue(memberID, bindingName string) (string, bool) {
	if c == nil {
		return "", false
	}
	value, found := "", false
	for _, binding := range c.RefCaptures {
		if binding.Name == refCaptureKey(memberID, bindingName) {
			value, found = binding.Value, true
		}
	}
	return value, found
}

// parseRefCaptureName 解析限定键形捕获名「成员ID.rN.组名」（when 条件操作数的
// 显式限定形）：首段为成员规则 ID（生成器产出的 ID 仅含字母/数字/连字符，
// 不含点），次段为行号前缀 rN（与 rowCaptureName 同型），末段为捕获组名
// （可带 #canon 规范名后缀——规范名变体是普通限定键、按书写名直接命中）。
// 返回成员 ID 与行号前缀形态的捕获绑定名（rN.组名 原样，供 refCaptureValue
// 直接消费）。非该形态（段数不是三、次段非行号前缀、首/末段为空）返回
// ok=false，调用方按自有捕获名处理（非限定名照旧走自有捕获，行为零变化）。
// 构造校验（validateExpr 的限定名放行）与求值（conditionOperandValue 的限定
// 名解析）共用本解析，两侧口径一致。
func parseRefCaptureName(name string) (memberID, bindingName string, ok bool) {
	parts := strings.Split(name, ".")
	if len(parts) != 3 || parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	if !isRowOrdinalPrefix(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1] + "." + parts[2], true
}

// isRowOrdinalPrefix 判定 s 是否为行号前缀 rN（N≥1、无前导零，rowCaptureName
// 的产出形态）。
func isRowOrdinalPrefix(s string) bool {
	if len(s) < 2 || s[0] != 'r' || s[1] == '0' {
		return false
	}
	for _, ch := range s[1:] {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

// BaseNameWithoutExt 去掉文件名的最后一段扩展名（filepath.Ext 语义）：
// 多点文件（如 "a.tar.gz"）只去最后一段得 "a.tar"；无扩展名时原样返回。
func BaseNameWithoutExt(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}
