// 结构匹配纯函数（多文件结构性匹配独立成层方案·阶段2，第八版；CF 决策26/27）：
// 在逐文件求值之后、以「本轮求值文件清单 + 规则档案 + 类型索引 + 库级成套归属
// 索引」为输入，先跑说明规则的配对求值（决策26——主文件模式×说明文件模式×文
// 件间关系，产出主文件上的内容声明、值=说明文件正文；说明文件模式命中的文件
// 记认领不导入），再按档案序对启用的作品规则逐轨求命中、各轨各算各的标识（决
// 策17——占位词取本轨命中行里的捕获、{所在目录} 取文件的直接父目录、字面原样
// 拼接，等值才挂）、按主文件轨的标识值并组成作品；随后对未被认领的文件按单文
// 件作品范围表各自成件，然后按档案序以成员作品的主文件求作品集规则的成员条件、
// 按所选归集依据三选法取值（决策20——序列群键/所属目录/手动拼接）归集成集；
// 产出两张清单（作品清单、作品集清单）、配对求值的内容声明与逐文件的行注记。
// 纯函数：不读盘、不进逐文件求值循环、输出与输入序确定（文件按求值清单下标、
// 标识组按首见序、轨按规约序、配对声明按规则档案序×说明项序×配对序）。
package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 输出数据形态（方案「数据模型」：两张清单为唯一来源 + 文件行展示用派生信息）——

// —— 候选稳定键（识别清单、选择索引与裁决的寻址面）——

// structureRuleWorkKey 规则候选稳定键＝规则 ID＋主导文件相对路径：同一字面路径
// 经不同规则成件时各自保留候选。键按「f:规则ID:相对路径」串接，消费面不按键反
// 解成分（作品清单条目自带 RuleID 与 MainFile），分隔符仅作域标记。
func structureRuleWorkKey(ruleID, mainRel string) string {
	return "f:" + ruleID + ":" + mainRel
}

// structureSingleFileWorkKey 默认单文件候选键：独立命名空间（fs: 前缀域，与
// 规则候选键域不相交——单文件候选不受规则 ID 语义影响）。
func structureSingleFileWorkKey(mainRel string) string {
	return "fs:" + mainRel
}

// structureWorkIncomplete 作品的完整性缺口：越上界（over）或缺下界（missing）。
// 数量口径与主程序类型规约同一（决策9：不另立约束、不拦截、照常成件）。
type structureWorkIncomplete struct {
	// Role 为缺口所在的轨角色（角色值；呈现名映射归解析视图呈现层）。
	Role string
	// Kind 为缺口类别：structureIncompleteMissing / structureIncompleteOver。
	Kind string
	// Count 为 over 时的成员数；missing 恒 0。
	Count int
	// Bound 为 over 时的规约上界；missing 恒 0。
	Bound int
}

// 缺口类别取值。
const (
	// structureIncompleteMissing 数量下界 ≥1 的轨没有成员。
	structureIncompleteMissing = "missing"
	// structureIncompleteOver 非必含轨成员数超过类型规约上界。
	structureIncompleteOver = "over"
)

// reason 组合呈现文案：「不完整：缺少 〈轨〉」/「不完整：〈轨〉 N 份（上界 M）」；
// 〈轨〉占位由角色值承载。
func (ic structureWorkIncomplete) reason() string {
	if ic.Kind == structureIncompleteOver {
		return fmt.Sprintf("不完整：%s %d 份（上界 %d）", ic.Role, ic.Count, ic.Bound)
	}
	return "不完整：缺少 " + ic.Role
}

// structureTrackMembers 作品的一张轨的成员（轨按类型规约序，只含有成员的轨）。
type structureTrackMembers struct {
	// Role 为轨角色（类型规约的轨角色值）。
	Role string
	// Files 为成员文件相对路径（求值面输入序）。
	Files []string
}

// structureWork 作品清单条目：规则、类型、主文件、各轨成员、不完整原因，另附
// 缩略图轨有无成员的派生标记（技术要点四：创建链据此跳过缩略图生成）。
type structureWork struct {
	// Key 为候选稳定键（structureRuleWorkKey——规则 ID＋主导文件相对路径；
	// 单文件作品为 structureSingleFileWorkKey 独立命名空间，与选择域的作品键
	// 同形）。同一字面路径经不同规则成件时各自保留候选、按键寻址。
	Key string
	// RuleID 为产出本作品的规则 ID；单文件作品为空串（非规则产物）。
	RuleID string
	// WorkType 为作品类型（规则声明的作品类型；单文件作品取范围表类型）。
	WorkType string
	// MainFile 为主文件相对路径（主文件轨的成员文件）。
	MainFile string
	// Tracks 为各轨成员（轨按类型规约序；只含有成员的轨）。
	Tracks []structureTrackMembers
	// Incomplete 为不完整原因（按类型规约轨序）。
	Incomplete []structureWorkIncomplete
	// ThumbnailHasMembers 为缩略图轨有无成员的标记。
	ThumbnailHasMembers bool
	// SiteUploadTimeMs / SiteUpdateTimeMs 为站点上传/更新时间（毫秒时间戳；
	// CE·决策2：资源轨各文件创建时间最小值/修改时间最大值；0=未设）。扫描字段
	// 为 UnixNano，求值末端换算为毫秒输出。
	SiteUploadTimeMs int64
	SiteUpdateTimeMs int64
}

// incompleteReasons 组合全部不完整原因文案（按规约轨序）。
func (w *structureWork) incompleteReasons() []string {
	out := make([]string, 0, len(w.Incomplete))
	for _, ic := range w.Incomplete {
		out = append(out, ic.reason())
	}
	return out
}

// structureWorkset 作品集清单条目：规则、标识值、集名、集名是否来自兜底、
// 成员作品，以及 CE 四项站点侧元数据的求值结果（集的简介、封面、配到的说明
// 文件数、父集值与父集本批存在性）。
type structureWorkset struct {
	// RuleID 为产出本作品集的规则 ID。
	RuleID string
	// IdentityValue 为该组的归集依据取值（决策20 三选一的呈现形态；并组按内
	// 部键等值）。
	IdentityValue string
	// Name 为集名；兜底时=该组的归集依据取值。
	Name string
	// NameFromFallback 标记集名来自兜底（组内取不到或不一致——解析视图据此
	// 注明「集名取自作品集标识」）。
	NameFromFallback bool
	// MemberWorkKeys 为成员作品键（作品清单序）。
	MemberWorkKeys []string
	// SetDescription 为集的站点简介（CE·决策1；说明文件正文优先于集的元数据
	// 提取值——自决）；空串=未设。
	SetDescription string
	// SetDescriptionFromNote 标记简介取自说明文件正文（false 且简介非空=取自
	// 集的元数据提取值）。
	SetDescriptionFromNote bool
	// CoverWorkKey 为封面作品键（CE·决策3：对集内成员作品的主文件按 cover.rows
	// 求值，命中者按成员序取第一件）；空串=未命中。
	CoverWorkKey string
	// CoverHitCount 为封面条件命中的成员作品数（>1 供解析视图提示「封面命中
	// 多件」）。
	CoverHitCount int
	// NoteFileCount 为配到本集的说明文件份数（去重按说明文件；>1 供解析视图
	// 提示「有多份说明文件配到本集」）。
	NoteFileCount int
	// ParentValue 为父集标识取值（CE·决策4：形态同集名，全组取得到且相同才
	// 采用）；空串=不送父集。
	ParentValue string
	// ParentMissing 标记父集值在本批没有任何集的标识值等于它（全部集求完后一
	// 遍判定；解析视图据此提示「父集未在本次识别中出现」）。
	ParentMissing bool
}

// structureFileNote 文件行注记：属哪几件作品、轨名、是否在导入范围、说明规则
// 与作品集规则的说明文件命中登记——与输入文件清单同序同长。
type structureFileNote struct {
	// RelPath 为文件相对路径（回填自输入）。
	RelPath string
	// WorkKeys 为所属作品键（作品清单序；被共用的文件各作品都记）。
	WorkKeys []string
	// TrackRole 为轨名（轨道成员的角色值；非轨成员为空串）。
	TrackRole string
	// InImportScope 为是否在导入范围（纳入任一作品=是；既没被任何结构纳入又
	// 不在单文件作品范围表内的文件为否；说明规则说明文件模式命中的文件被认领
	// 不导入——CF 决策26/27；作品集规则集的说明文件模式命中的文件同样认领不
	// 导入——CE，也为否）。
	InImportScope bool
	// NoteRuleIDs 为说明规则的命中登记（CF 决策26/27）：说明文件模式命中本文
	// 件的规则 ID 集（档案序去重）——本文件是这些规则的说明文件候选（认领不
	// 导入）；解析视图注明「没有配到任何文件」=本集非空且 NoteTargets 为 0。
	NoteRuleIDs []string
	// NoteTargets 为本文件作为说明文件配对成功的主文件数（跨规则合计；配对成
	// 败只裁剪声明产出，不裁剪命中登记）。
	NoteTargets int
	// WorksetNoteRuleIDs 为作品集规则「集的说明文件」模式命中本文的规则 ID 集
	// （CE·决策1；档案序去重）——本文件是这些规则的集的说明文件候选（认领不
	// 导入）；解析视图注明「说明文件没有配到任何集」=本集非空且
	// WorksetNoteSets 为 0。
	WorksetNoteRuleIDs []string
	// WorksetNoteSets 为本文件作为集的说明文件配到的集数（跨规则合计，按集去
	// 重；配对成败不裁剪命中登记）。
	WorksetNoteSets int
}

// structureMatchResult 结构匹配产出：两张清单、配对求值的内容声明与文件行注记。
type structureMatchResult struct {
	// Works 为作品清单（规则作品在前按档案序，单文件作品在后按输入序）。
	Works []structureWork
	// Worksets 为作品集清单（按规则档案序、组按成员首见序）。
	Worksets []structureWorkset
	// Files 为文件行注记（与输入文件清单同序同长）。
	Files []structureFileNote
	// NoteDecls 为说明规则配对求值产出的内容声明（CF 决策26/27——主文件相对
	// 路径 → 声明序列，值=配对说明文件的正文整段、来源=内容；产出序=规则档案
	// 序×说明项序×主文件输入序×说明文件输入序）。进程内求值产物：由接线面并入
	// 主文件结论走现行合成（识别轮 applyNoteContentConclusions / 流水线
	// appendNoteContentDecisions），不进快照投影。
	NoteDecls map[string][]MetadataDeclaration
	// hits 为各卡命中上下文的登记面（提取求值一步的取值基座，决策22——复用
	// 结构匹配已算出的各卡命中上下文、不重求值；与求值输入按下标对位）。进程
	// 内求值产物：不进快照投影（snapStructWorksOf 等转换只取清单字段）。
	hits *structureHitLedger
	// WorkDecls 为每候选提取声明（跨规则隔离面）：候选稳定键 → 本规则对该候选
	// 各成员文件按所引用卡产出的声明序列（动作序×成员序）。同一共享轨文件被
	// 多条规则各自提取时，各候选只取本规则的值。
	WorkDecls map[string][]MetadataDeclaration
	// Conflicts 按扫描清单主文件相对路径归组，保留作品清单顺序。
	Conflicts []structureConflictGroup
}

type structureConflictGroup struct {
	// IdentityKey 为当前会话内的冲突组键。
	IdentityKey string
	// CandidateKeys 为组内候选稳定键（作品清单序）。
	CandidateKeys []string
}

// structureCardHit 一张卡对一份文件的命中事实（决策22 取值基座）：命中求值
// 上下文（捕获绑定所在，求值时的私有作用域产物）与该卡承载的匹配模式行（占
// 位词按卡内叶行序寻绑定）。ctx 与 rows 都指向匹配轮的产物，消费面只读。
type structureCardHit struct {
	ctx  *ParseContext
	rows []CondxRow
}

// structureHitLedger 提取求值一步的登记面：规则 ID → 该规则名下成员文件的卡
// 命中。作品规则=成员文件（主文件、轨成员）各自命中卡的登记；作品集规则=成员
// 作品主文件的成员条件卡命中登记；说明规则=配对求值触及的文件集（两边模式命中
// 即登记——主文件模式命中 ∪ 说明文件模式命中，配对成败不裁剪）。恒非 nil
// （matchStructures 装配——无条件命中时各映射为空）。
type structureHitLedger struct {
	// work 为作品规则登记面：规则 ID → 文件下标 → 轨角色 → 命中（轨卡）。
	work map[string]*structureWorkHits
	// workset 为作品集规则登记面：规则 ID → 成员作品主文件下标 → 首个命中的
	// 成员条件卡（组序随卡携带）。
	workset map[string]*structureWorksetHits
	// note 为说明规则登记面（CF 决策26/27）：规则 ID → 命中文件下标集（主文件
	// 模式与说明文件模式命中并集；说明规则没有提取动作，登记面只供命中计数取
	// 件集）。
	note map[string]map[int]bool
}

// structureWorkHits 一条作品规则的成员文件卡命中登记（按输入下标）。
type structureWorkHits struct {
	// track 为文件下标 → 轨角色值 → 命中（主文件轨与其余轨同形；一文件一轨
	// 角色先到先得，故每下标每角色至多一命中）。说明卡随决策25 退役：说明规
	// 则的命中登记走 hits.note（CF 决策26/27），本登记面不再有说明项命中。
	track map[int]map[string]structureCardHit
}

// structureWorksetHits 一条作品集规则的成员作品主文件卡命中登记（按输入下标
// ——同一主文件在多条候选组重叠时按首个命中组登记，与归集取值面同口径）。
type structureWorksetHits struct {
	// member 为文件下标 → 首个命中的成员条件卡。
	member map[int]structureCardHit
	// group 为文件下标 → 首个命中组的落档组序（1 起，structure.members 序——
	// 提取动作的 memberGroup 引用键）。
	group map[int]int
}

// worksetNoteHit 作品集说明文件模式的一次命中（CE·技术要点三）：说明项在规则
// SetNotes 里的下标、命中文件输入下标与命中求值上下文（对上条件的取值基座）。
type worksetNoteHit struct {
	noteIdx int
	fileIdx int
	ctx     *ParseContext
}

// putWork 登记一条作品规则的轨卡命中（懒建映射；ctx 为 nil 的未命中不登记）。
func (l *structureHitLedger) putWork(ruleID string, track map[int]map[string]structureCardHit) {
	if l == nil || len(track) == 0 {
		return
	}
	if l.work == nil {
		l.work = make(map[string]*structureWorkHits)
	}
	l.work[ruleID] = &structureWorkHits{track: track}
}

// putNote 登记一条说明规则的命中文件集（CF 决策26/27；懒建映射、并集累计——
// 同规则多个说明项各触及的文件并成一个件集）。
func (l *structureHitLedger) putNote(ruleID string, files map[int]bool) {
	if l == nil || len(files) == 0 {
		return
	}
	if l.note == nil {
		l.note = make(map[string]map[int]bool)
	}
	set := l.note[ruleID]
	if set == nil {
		set = make(map[int]bool, len(files))
		l.note[ruleID] = set
	}
	for i := range files {
		set[i] = true
	}
}

// putWorkset 登记一条作品集规则的成员主文件命中（懒建映射）。
func (l *structureHitLedger) putWorkset(ruleID string, hits *structureWorksetHits) {
	if l == nil || hits == nil || len(hits.member) == 0 {
		return
	}
	if l.workset == nil {
		l.workset = make(map[string]*structureWorksetHits)
	}
	l.workset[ruleID] = hits
}

// —— 类型索引的结构侧读出口（resourceTypeIndex 本体自 aggregation.go 迁入
// 本文件——方案「涉及模块」：类型索引迁入新文件；规约序、逐角色基数与主文件
// 轨的读出口供完整性口径消费）——

// structureSpecRoles 取类型规约的角色序列（规约序；nil 条目跳过）。
func (idx *resourceTypeIndex) structureSpecRoles(workType string) []*sdkdto.StoreRoleSpec {
	if idx == nil {
		return nil
	}
	spec, ok := idx.byType[workType]
	if !ok {
		return nil
	}
	out := make([]*sdkdto.StoreRoleSpec, 0, len(spec.Roles))
	for _, r := range spec.Roles {
		if r != nil && r.StoreType != "" {
			out = append(out, r)
		}
	}
	return out
}

// structureRoleBounds 取类型规约中角色的基数（Min/Max；角色不在册返回 false）。
func (idx *resourceTypeIndex) structureRoleBounds(workType, role string) (min, max int32, ok bool) {
	for _, r := range idx.structureSpecRoles(workType) {
		if r.StoreType == role {
			return r.Min, r.Max, true
		}
	}
	return 0, 0, false
}

// structureMainTrackRole 取类型规约的主文件轨角色（规约序里首个 Min≥1 的角色；
// 自决：自定义类型有多个必含轨时取第一个；无必含角色返回空串）。
func (idx *resourceTypeIndex) structureMainTrackRole(workType string) string {
	for _, r := range idx.structureSpecRoles(workType) {
		if r.Min >= 1 {
			return r.StoreType
		}
	}
	return ""
}

// —— 命中上下文的取值面（与聚合段标识取值同一语义的轨内形态）——

// structureCtxCapture 在一份命中上下文内按行序取首个能供值的捕获（行号前缀
// 绑定 rN.组名，行序汇流与逐文件求值面同口径）。取不到返回 false。
func structureCtxCapture(ctx *ParseContext, rows []CondxRow, name string) (string, bool) {
	if ctx == nil {
		return "", false
	}
	for _, leaf := range condxLeafRowsOf(rows) {
		if v, ok := ctx.Capture(rowCaptureName(leaf.no, name)); ok {
			return v, true
		}
	}
	return "", false
}

// structureIdentityValue 一份标识组合的求值（第八版·技术要点二：各轨、各说明
// 项各算各的标识）：占位词取本轨（或本说明项）命中行里的捕获，{所在目录} 保
// 留名取文件的直接父目录（决策19），字面原样拼接；标识为空或任一项取不到即
// 挂不上（整体不可得）。返回并组键（各部分以 NUL 分隔，防歧义）与呈现拼接值
// （字面按原文，目录项取目录链原文）。
func structureIdentityValue(parts []StructureIdentityPart, ctx *ParseContext, rows []CondxRow, file *ScanFile) (key, value string, ok bool) {
	if len(parts) == 0 {
		return "", "", false
	}
	keyParts := make([]string, 0, len(parts))
	displayParts := make([]string, 0, len(parts))
	for i := range parts {
		p := &parts[i]
		var kv, dv string
		switch {
		case p.Capture == structureIdentityDirectoryCapture:
			if file == nil {
				return "", "", false
			}
			// {所在目录}：并组键取目录聚合键（与目录分组同键域），呈现值取
			// 目录链原文（从库根算起的完整路径）。
			kv, dv = dirGroupKey(file.DirNames), strings.Join(file.DirNames, "/")
		case p.Capture != "":
			v, got := structureCtxCapture(ctx, rows, p.Capture)
			if !got {
				return "", "", false
			}
			kv, dv = v, v
		case p.Literal != "":
			kv, dv = p.Literal, p.Literal
		default:
			return "", "", false // 空部分（构造校验拒绝的形态，防御性不可得）
		}
		keyParts = append(keyParts, kv)
		displayParts = append(displayParts, dv)
	}
	return strings.Join(keyParts, "\x00"), strings.Join(displayParts, ""), true
}

// structureComposeDisplay 占位词组合的呈现拼接（集名求值用）：占位词逐项取值、
// 字面原样，任一占位项取不到即不可得。
func structureComposeDisplay(parts []StructureIdentityPart, ctx *ParseContext, rows []CondxRow) (string, bool) {
	if len(parts) == 0 {
		return "", false
	}
	var sb strings.Builder
	for i := range parts {
		p := &parts[i]
		switch {
		case p.Capture != "":
			v, ok := structureCtxCapture(ctx, rows, p.Capture)
			if !ok {
				return "", false
			}
			sb.WriteString(v)
		case p.Literal != "":
			sb.WriteString(p.Literal)
		default:
			return "", false
		}
	}
	return sb.String(), true
}

// —— 求值器 ——
//
// structureMatcher 结构匹配求值器：装配一次、按档案序逐条规则消费（纯内存态，
// 不回写输入）。

type structureMatcher struct {
	surface         *evalSurface
	files           []ScanFile
	lib             *LibraryIndex
	types           *resourceTypeIndex
	groupKeys       libraryGroupKeyIndex
	worksetProgress func(done, total int)
	res             *structureMatchResult
	// hits 为各卡命中上下文的登记面（提取求值一步的取值基座，决策22——结构
	// 匹配已算出的各卡命中上下文在此留账，提取求值复用、不重求值）。
	hits *structureHitLedger
	// workClaimed 为已被规则作品纳入的文件（主导或任一轨成员）：默认单文件成件
	// 的排除面。作品规则之间不互斥——各规则独立求命中，同一文件可同时是多条
	// 规则的成员或不同规则的候选主导（冲突归组裁决）。
	workClaimed []bool
	// noteClaimed 为说明来源/作品集说明文件命中的文件：只排除默认单文件成件
	//——显式作品规则照常可将其用作资源轨或候选主导，并照常查主导冲突。
	noteClaimed []bool
	// fileIdx 为相对路径 → 输入下标（作品集成员条件按作品主文件回取求值面）。
	fileIdx map[string]int
	// workKeys 为作品键 → 作品清单下标。
	workKeys map[string]int
	// workMembers 为作品下标 → 角色 → 成员相对路径（收尾物化前的累积面）。
	workMembers map[int]map[string][]string
	// worksetNoteHits 为作品集说明文件模式的命中缓存（规则 ID → 命中序列，产
	// 出序=说明项序×文件输入序）：认领（成件之前）与配对求值（集成立之后）共
	// 用同一命中，不重求值。
	worksetNoteHits map[string][]worksetNoteHit
}

// matchStructures 结构匹配入口（纯函数、输出与输入序确定）。files 与 treeFiles
// 为求值面与全量树清单（构造聚合求值面，与聚合段同一构造口径）；rules 为规则
// 档案（档案序）；lib 为谓词求值的库内数据快照；types 为资源类型注册表投影
// 索引（缺席时作品规则按类型悬空跳过）；groupKeys 为库级成套归属索引（相对
// 路径 → 群卡分组键；nil=无库级兜底）。
func matchStructures(files, treeFiles []ScanFile, rules []RuleEntry, lib *LibraryIndex, types *resourceTypeIndex, groupKeys libraryGroupKeyIndex, worksetProgress ...func(done, total int)) *structureMatchResult {
	m := &structureMatcher{
		surface:         newEvalSurface(files, treeFiles),
		files:           files,
		lib:             lib,
		types:           types,
		groupKeys:       groupKeys,
		worksetProgress: firstProgressCallback(worksetProgress),
		res:             &structureMatchResult{Files: make([]structureFileNote, len(files))},
		hits:            &structureHitLedger{work: make(map[string]*structureWorkHits), workset: make(map[string]*structureWorksetHits)},
		workClaimed:     make([]bool, len(files)),
		noteClaimed:     make([]bool, len(files)),
		fileIdx:         make(map[string]int, len(files)),
		workKeys:        make(map[string]int, len(files)),
		workMembers:     make(map[int]map[string][]string),
		worksetNoteHits: make(map[string][]worksetNoteHit),
	}
	for i := range files {
		m.res.Files[i].RelPath = files[i].RelPath
		m.fileIdx[files[i].RelPath] = i
	}
	// 说明规则的配对求值（CF 决策26/27·技术要点二——说明规则在成件之前、与
	// 逐文件求值同性质的一步）：逐条说明规则按主文件模式×说明文件模式×文件间
	// 关系配对，产出主文件上的内容声明（值=说明文件正文，采集相已注入
	// CompanionText）与行注记的说明文件登记（认领不导入）。
	m.applyNoteRules(rules)
	// 作品集说明文件的命中登记（CE·技术要点三；在成件之前、与说明规则同款）：
	// setNotes 模式命中的文件记认领（不导入）与行注记；配到零个集的说明文件同
	// 样不导入、不报错（边界条件）。命中在 applyWorksetRule 里复用，不重求值。
	m.applyWorksetNoteClaims(rules)
	for ri := range rules {
		rule := &rules[ri]
		if !rule.Enabled || rule.Structure == nil {
			continue
		}
		switch rule.Category {
		case RuleCategoryWork:
			m.applyWorkRule(rule)
		}
	}
	m.applySingleFileScope()
	// 作品集匹配相的进度分母（任务计数步骤，无副作用——只按匹配循环同一口径
	// 数任务：启用的作品集规则数 × 作品清单数，作品清单在此已全部物化）：相开
	// 始发 0 拍、规则循环内逐作品推进、相尾发终拍。无回调时分母为 0，整段不发
	// 布（任务流扫描等无进度消费面的调用零开销）。
	beat := &worksetProgressBeat{publish: m.worksetProgress}
	for ri := range rules {
		if rule := &rules[ri]; rule.Enabled && rule.Category == RuleCategoryWorkset && rule.Structure != nil {
			beat.total += len(m.res.Works)
		}
	}
	beat.start()
	takenSets := make(map[string]bool) // 作品集先到先得（作品键 → 已归属在先规则）
	for ri := range rules {
		rule := &rules[ri]
		if !rule.Enabled || rule.Category != RuleCategoryWorkset || rule.Structure == nil {
			continue
		}
		m.applyWorksetRule(rule, takenSets, beat)
	}
	beat.finish()
	// 作品级站点时间（CE·决策2；作品清单已成型——规则作品与单文件作品的轨成员
	// 都已物化）。
	m.applyWorkSiteTimes()
	// 父集值的本批存在性标记（CE·决策4：全部集的父集求值完之后一遍判定）。
	m.finalizeWorksetParents()
	for i := range m.res.Files {
		m.res.Files[i].InImportScope = len(m.res.Files[i].WorkKeys) > 0
	}
	m.res.hits = m.hits
	return m.res
}

// firstProgressCallback 取首个非空的进度回调（可变参缺省形态：无回调时回 nil，
// 调用方按 nil 判空跳过发布）。
func firstProgressCallback(callbacks []func(done, total int)) func(done, total int) {
	for _, cb := range callbacks {
		if cb != nil {
			return cb
		}
	}
	return nil
}

// structureMatchInputOf 构造单文件求值输入（聚合求值面同键同序 + 逐文件循环
// 同款的伴随内容注入）。
func structureMatchInputOf(surface *evalSurface, file ScanFile) *MatchInput {
	in := surface.matchInputOf(file)
	in.CompanionText, in.CompanionTruncated = file.CompanionText, file.CompanionTruncated
	return in
}

// applyWorkRule 一条作品规则的求值（技术要点二）：逐轨求命中，各轨各算各的
// 标识（决策17——占位词取本轨命中行里的捕获、{所在目录} 取文件的直接父目录、
// 字面原样拼接）；主文件轨（规约首个必含角色）的值决定是哪件作品——命中按标
// 识值分组，一组里每份主文件各成一件作品；其余轨各自算出的标识值落在某组主文
// 件的标识值上即挂到那组全部作品，对不上的挂不上；主文件与挂上的文件记认领；
// 逐轨对照类型规约记不完整原因。
func (m *structureMatcher) applyWorkRule(rule *RuleEntry) {
	s := rule.Structure
	if !m.types.has(s.WorkType) {
		return // 类型悬空（锚定停用的双保险）
	}
	mainRole := m.types.structureMainTrackRole(s.WorkType)
	if mainRole == "" {
		return
	}
	// 编译：轨各自整条求值（轨内整条求值，跨行相等值校验可用）。
	type compiledTrack struct {
		decl    *StructureTrack
		pattern Pattern
	}
	tracks := make([]compiledTrack, len(s.Tracks))
	mainIdx := -1
	for i := range s.Tracks {
		tracks[i].decl = &s.Tracks[i]
		if len(tracks[i].decl.Rows) == 0 {
			continue
		}
		p, err := CompileRuleConditions(tracks[i].decl.Rows)
		if err != nil {
			continue // 行编译失败整轨不参与（宁缺勿错，与载入校验双保险）
		}
		tracks[i].pattern = p
		if tracks[i].decl.Role == mainRole && mainIdx < 0 {
			mainIdx = i
		}
	}
	if mainIdx < 0 {
		return // 主文件轨声明缺失，无从成件（锚定停用的双保险）
	}
	// 逐轨求命中（作品规则之间不互斥——各规则独立求命中，同一文件可在多条
	// 规则下各归其位；规则内的轨位先后由下方 takenRole 裁）。
	trackCtx := make([][]*ParseContext, len(m.files))
	for i := range m.files {
		in := structureMatchInputOf(m.surface, m.files[i])
		trackCtx[i] = make([]*ParseContext, len(s.Tracks))
		for t := range tracks {
			if tracks[t].pattern == nil {
				continue
			}
			ctx := &ParseContext{DirNames: m.files[i].DirNames, Depth: len(m.files[i].DirNames)}
			if tracks[t].pattern.Evaluate(in, m.lib, ctx) {
				trackCtx[i][t] = ctx
			}
		}
	}
	// 主文件轨命中按标识值分组（主文件轨的值决定是哪件作品——技术要点二）；
	// 组按首见序、组内主文件按输入序。
	// 按卡命中登记（决策22·提取求值一步的取值基座）：只登记「成件成员」的
	// 命中，键=文件下标。
	hitTrack := make(map[int]map[string]structureCardHit)
	putTrack := func(i int, role string, t int) {
		if trackCtx[i][t] == nil {
			return
		}
		set := hitTrack[i]
		if set == nil {
			set = make(map[string]structureCardHit)
			hitTrack[i] = set
		}
		set[tracks[t].decl.Role] = structureCardHit{ctx: trackCtx[i][t], rows: tracks[t].decl.Rows}
	}
	type workGroup struct {
		value string
		mains []int
		works []int
	}
	var groupOrder []string
	groups := make(map[string]*workGroup)
	for i := range m.files {
		if trackCtx[i][mainIdx] == nil {
			continue
		}
		key, value, ok := structureIdentityValue(tracks[mainIdx].decl.Identity, trackCtx[i][mainIdx], tracks[mainIdx].decl.Rows, &m.files[i])
		if !ok {
			continue // 标识为空或取不到即挂不上
		}
		g := groups[key]
		if g == nil {
			g = &workGroup{value: value}
			groups[key] = g
			groupOrder = append(groupOrder, key)
		}
		g.mains = append(g.mains, i)
	}
	// 每份主文件各成一件作品；同组的其余轨的文件随后挂到这几件上。主文件在本
	// 规则内独占主文件位（takenRole 先占——不再参与本规则其余轨）。
	takenRole := make([]bool, len(m.files))
	for _, key := range groupOrder {
		g := groups[key]
		for _, mi := range g.mains {
			w := structureWork{
				Key:      structureRuleWorkKey(rule.ID, m.files[mi].RelPath),
				RuleID:   rule.ID,
				WorkType: s.WorkType,
				MainFile: m.files[mi].RelPath,
			}
			m.res.Works = append(m.res.Works, w)
			wi := len(m.res.Works) - 1
			m.workKeys[w.Key] = wi
			g.works = append(g.works, wi)
			m.workMembers[wi] = map[string][]string{mainRole: {m.files[mi].RelPath}}
			takenRole[mi] = true
			m.workClaimed[mi] = true
			m.fileAttachMain(mi, w.Key, mainRole)
			putTrack(mi, mainRole, mainIdx)
		}
	}
	// 其余轨按标识值挂到同组作品（轨在声明序内先到先得——一文件一轨角色）；
	// 组缺席的命中不挂（CG：未成件注记退役）。
	for t := range tracks {
		if t == mainIdx || tracks[t].pattern == nil {
			continue
		}
		role := tracks[t].decl.Role
		for i := range m.files {
			if takenRole[i] || trackCtx[i][t] == nil {
				continue
			}
			// 本轨各算各的标识（决策17）：值落在某组主文件的标识值上即挂到
			// 那组作品，对不上的挂不上。
			key, _, ok := structureIdentityValue(tracks[t].decl.Identity, trackCtx[i][t], tracks[t].decl.Rows, &m.files[i])
			if !ok {
				continue
			}
			g := groups[key]
			if g == nil {
				continue
			}
			takenRole[i] = true
			m.workClaimed[i] = true
			for _, wi := range g.works {
				m.workMembers[wi][role] = append(m.workMembers[wi][role], m.files[i].RelPath)
			}
			m.fileAttachMember(i, g.works, role)
			putTrack(i, role, t)
		}
	}
	// 命中登记入账（提取求值一步的取值基座——决策22；说明规则的命中面独立
	// 登记 hits.note——CF 决策26/27）。
	m.hits.putWork(rule.ID, hitTrack)
	// 收尾：物化各作品的轨成员（规约序）、完整性（规约逐轨对照）与缩略图轨
	// 标记（CF 决策26/27——说明文件与作品解耦，作品清单不再有说明成员物化步）。
	specRoles := m.types.structureSpecRoles(s.WorkType)
	for _, key := range groupOrder {
		for _, wi := range groups[key].works {
			w := &m.res.Works[wi]
			members := m.workMembers[wi]
			for _, sr := range specRoles {
				if files := members[sr.StoreType]; len(files) > 0 {
					w.Tracks = append(w.Tracks, structureTrackMembers{Role: sr.StoreType, Files: files})
				}
			}
			for _, sr := range specRoles {
				count := len(members[sr.StoreType])
				switch {
				case sr.Min >= 1 && count == 0:
					w.Incomplete = append(w.Incomplete, structureWorkIncomplete{Role: sr.StoreType, Kind: structureIncompleteMissing})
				case sr.Max > 0 && count > int(sr.Max):
					w.Incomplete = append(w.Incomplete, structureWorkIncomplete{Role: sr.StoreType, Kind: structureIncompleteOver, Count: count, Bound: int(sr.Max)})
				}
			}
			w.ThumbnailHasMembers = len(members[sdkdto.StoreRoleThumbnail]) > 0
		}
	}
}

// —— 说明规则的配对求值（CF 决策26/27·技术要点一：主文件模式×说明文件模式×
// 文件间关系；在成件之前求值、不涉及作品——matchStructures 的第一步）——

// applyNoteRules 逐条说明规则的配对求值：逐说明项把主文件模式与说明文件模式
// 各编译为整条求值的模式（轨内整条求值同款——编译失败整项不参与，宁缺勿错，
// 与载入校验双保险），逐文件求两边命中（带捕获——关系取值的基座）；说明文件
// 模式命中的文件记认领（不再参与作品规则与单文件成件、不导入——配对成败不影响
// 认领，配到零个主文件的说明文件同样不导入、不报错）并在行注记登记规则 ID。
// 对每一对（主文件命中，说明文件命中）检查文件间关系（noteLinkHolds），全部
// 关系成立即为该主文件产出内容声明（值=说明文件的正文整段——CompanionText
// 由采集相注入、求值器不读盘；正文空/全空白=取不到值零声明，配对事实照记）。
// 声明与命中登记产出序确定：规则档案序×说明项序×主文件输入序×说明文件输入序；
// 命中登记=两边模式命中文件的并集（配对成败不裁剪，供命中计数）。主文件命中
// 不认领：主文件是任何一个文件
// （声明5 五种都允许），照常参与后续成件。
func (m *structureMatcher) applyNoteRules(rules []RuleEntry) {
	for ri := range rules {
		rule := &rules[ri]
		if !rule.Enabled || rule.Category != RuleCategoryNote || rule.Structure == nil {
			continue
		}
		for ni := range rule.Structure.Notes {
			note := &rule.Structure.Notes[ni]
			if note.Target == nil || len(note.Target.Rows) == 0 ||
				note.Source == nil || len(note.Source.Rows) == 0 ||
				note.Link == nil || len(note.Content) == 0 {
				continue // 形态残缺整项不参与（保存校验拦的形态，防御双保险）
			}
			targetPat, err := CompileRuleConditions(note.Target.Rows)
			if err != nil {
				continue
			}
			sourcePat, err := CompileRuleConditions(note.Source.Rows)
			if err != nil {
				continue
			}
			type sideHit struct {
				idx int
				ctx *ParseContext
			}
			var targets, sources []sideHit
			touch := make(map[int]bool)
			for i := range m.files {
				in := structureMatchInputOf(m.surface, m.files[i])
				tctx := &ParseContext{DirNames: m.files[i].DirNames, Depth: len(m.files[i].DirNames)}
				if targetPat.Evaluate(in, m.lib, tctx) {
					targets = append(targets, sideHit{idx: i, ctx: tctx})
					touch[i] = true
				}
				sctx := &ParseContext{DirNames: m.files[i].DirNames, Depth: len(m.files[i].DirNames)}
				if sourcePat.Evaluate(in, m.lib, sctx) {
					sources = append(sources, sideHit{idx: i, ctx: sctx})
					touch[i] = true
					// 说明文件记认领（只排除默认单文件成件——显式作品规则仍可
					// 将其用作资源轨或候选主导）与行注记登记（规则 ID，档案序
					// 去重）。
					m.noteClaimed[i] = true
					n := &m.res.Files[i]
					if !slices.Contains(n.NoteRuleIDs, rule.ID) {
						n.NoteRuleIDs = append(n.NoteRuleIDs, rule.ID)
					}
				}
			}
			m.hits.putNote(rule.ID, touch)
			for _, th := range targets {
				for _, sh := range sources {
					if !m.noteLinkHolds(note.Link, th.ctx, note.Target.Rows, &m.files[th.idx],
						sh.ctx, note.Source.Rows, &m.files[sh.idx]) {
						continue
					}
					m.res.Files[sh.idx].NoteTargets++
					// 正文空/全空白=取不到值零声明（声明值保留原文整段，判空取
					// 空白口径与既有内容相一致）。
					if strings.TrimSpace(m.files[sh.idx].CompanionText) == "" {
						continue
					}
					for _, dim := range note.Content {
						if m.res.NoteDecls == nil {
							m.res.NoteDecls = make(map[string][]MetadataDeclaration)
						}
						m.res.NoteDecls[m.files[th.idx].RelPath] = append(m.res.NoteDecls[m.files[th.idx].RelPath], MetadataDeclaration{
							Dimension: dim,
							Value:     m.files[sh.idx].CompanionText,
							Source:    SourceContent,
							Truncated: m.files[sh.idx].CompanionTruncated,
							RuleID:    rule.ID,
							// OriginName=供值说明文件名（CF 阶段3 加法字段）——解析
							// 视图注明「描述来自哪份说明文件」的数据位。
							OriginName: m.files[sh.idx].FileName,
						})
					}
				}
			}
		}
	}
}

// noteLinkHolds 文件间关系的判定（CF 决策5）：equal 的每一对两边各按拼接行取
// 值（structureNoteLinkPartValue）拼接后两串须相同，各对之间「且」；
// sameDirectory 为真时另要求两个文件的直接父目录相同。任一对取值不可得即关系
// 不成立（整体不可得——与标识任一项取不到即挂不上同一取向）。
func (m *structureMatcher) noteLinkHolds(link *StructureNoteLink, tctx *ParseContext, trows []CondxRow, tfile *ScanFile,
	sctx *ParseContext, srows []CondxRow, sfile *ScanFile) bool {
	for i := range link.Equal {
		pair := &link.Equal[i]
		tv, ok := structureNoteLinkPartValue(pair.Target, tctx, trows)
		if !ok {
			return false
		}
		sv, ok := structureNoteLinkPartValue(pair.Source, sctx, srows)
		if !ok {
			return false
		}
		if tv != sv {
			return false
		}
	}
	if link.SameDirectory && dirGroupKey(tfile.DirNames) != dirGroupKey(sfile.DirNames) {
		return false
	}
	return true
}

// structureNoteLinkPartValue 关系一对的单边拼接行取值（CF 决策5）：占位项取本
// 边命中行里该占位词该位次的捕获（structureNoteCapture）、字面项原样，逐项按
// 字面拼接。任一项取不到即整行不可得；空项（构造校验拒绝的形态）防御性不可得。
func structureNoteLinkPartValue(parts []StructureNoteLinkPart, ctx *ParseContext, rows []CondxRow) (string, bool) {
	var sb strings.Builder
	for j := range parts {
		p := &parts[j]
		switch {
		case p.Capture != "":
			v, ok := structureNoteCapture(ctx, rows, p.Capture, p.Occur)
			if !ok {
				return "", false
			}
			sb.WriteString(v)
		case p.Literal != "":
			sb.WriteString(p.Literal)
		default:
			return "", false
		}
	}
	return sb.String(), true
}

// structureNoteCapture 命中行内的占位词位次取值：位次=位次化绑定名（condxPosName
// ——模板切流的跨行连续编号，声明面 structureRowCaptureCounts 定界；位次 0=位1
// 缺省），按叶行序找首个供值行，该行 #canon 规范名绑定（库内名单小标的形变归一
// 产出）优先且单值，无规范名取该行位次原始绑定（扇出面取绑定序首个，保守单值）。
// 全行无绑定=取值缺失，返回 false。
func structureNoteCapture(ctx *ParseContext, rows []CondxRow, name string, occur int) (string, bool) {
	if ctx == nil {
		return "", false
	}
	pos := condxPosName(name, occur)
	for _, leaf := range condxLeafRowsOf(rows) {
		bound := rowCaptureName(leaf.no, pos)
		if v, ok := ctx.Capture(bound + "#canon"); ok {
			return v, true
		}
		if v, ok := ctx.Capture(bound); ok {
			return v, true
		}
	}
	return "", false
}

// applySingleFileScope 单文件作品段：没被任何规则作品纳入、也不是说明来源命中
// （两类命中只排除默认单文件成件——显式作品规则仍可使用这些文件）且扩展名在
// 单文件作品范围表内的文件各自成单文件作品（类型与主角色取自范围表）；范围外
// 文件不在此成件（行注记维持不在导入范围）。
func (m *structureMatcher) applySingleFileScope() {
	for i := range m.files {
		if m.workClaimed[i] || m.noteClaimed[i] {
			continue
		}
		row, ok := singleFileScopeOfName(m.files[i].FileName)
		if !ok {
			continue
		}
		w := structureWork{
			Key:      structureSingleFileWorkKey(m.files[i].RelPath),
			WorkType: row.resourceType,
			MainFile: m.files[i].RelPath,
			Tracks:   []structureTrackMembers{{Role: row.mainRole, Files: []string{m.files[i].RelPath}}},
		}
		m.res.Works = append(m.res.Works, w)
		m.workKeys[w.Key] = len(m.res.Works) - 1
		m.fileAttachMain(i, w.Key, row.mainRole)
	}
}

// worksetGroupingValue 作品集归集依据的取值（决策20 三选一；seqKey 档的成套
// 范围两档见决策24）：seqKey=成员条件里那一条序列行求值得到的序列各段（行内
// 群产物优先、库级群卡键兜底——成员主文件的序列群归属），键按成套范围两档——
// 同目录内成套（缺省）＝目录键加序列各段、跨目录成套（scope=crossDir）＝序列
// 各段（不含目录）；directory=成员作品主文件的直接父目录（从库根算起的完整
// 路径呈现、目录聚合键并组——「一个目录一个集」）；manual=按拼接项逐项取值
// （占位词取成员条件命中行里的捕获、字面原样）。取不到即该作品不入集；取值
// 为空串与取不到同口径——跨目录档的纯序列（只有序号无命名段）群键、库根直下
// 文件的所属目录、拼接项捕获空串，都不作归集依据（空值不聚成空名集，与作品
// 标识任一项取不到即挂不上同一取向），该作品换下一成员条件组、全组取不到则
// 不入集。缺省档的纯序列群键空串不作空值判死——目录锚承载键（一目录一集，
// 场景15），兜底集名取直接父目录名；目录锚与序列各段双缺（库根直下加纯序列）
// 键仍为空，同不归集。
func (m *structureMatcher) worksetGroupingValue(g *StructureGrouping, ctx *ParseContext, rows []CondxRow, file *ScanFile) (key, value string, ok bool) {
	if g == nil || file == nil {
		return "", "", false
	}
	switch g.Mode {
	case StructureGroupingSeqKey:
		// 序列各段（群键）：行内群产物在场即以行内求值为准（cb-wsname——行内
		// 空键不落库级兜底）；缺席时按库级群卡键兜底（空键不入索引，同取不到）。
		seqKey := ""
		haveSeqKey := false
		if ctx != nil && ctx.Group != nil {
			seqKey, haveSeqKey = ctx.Group.Key, true
		} else if v, got := m.groupKeys.groupKeyOf(file.RelPath); got {
			seqKey, haveSeqKey = v, true
		}
		if g.Scope == StructureGroupingScopeCrossDir {
			// 跨目录成套（决策24）：键=序列各段、不含目录。群键空串（纯序列
			// 只有序号无命名段——该形态已被保存校验拦截，旧档不迁移，求值侧
			// 防御留作兜底）与序列段取不到同口径——不归集。
			if !haveSeqKey || seqKey == "" {
				return "", "", false
			}
			return seqKey, seqKey, true
		}
		// 同目录内成套（缺省，决策24）：键=成员主文件所在目录的目录键加序列
		// 各段——同一目录多套序列按各段分成几个集；纯序列（行内群键空串=
		// 模板只有 {序号}）时目录锚承载键，一目录一集，兜底集名取直接父目录
		// 名（场景15）。序列段取不到仍不归集；库根直下加纯序列（目录锚与各
		// 段双缺）键为空同不归集。
		if !haveSeqKey {
			return "", "", false
		}
		dirKey := dirGroupKey(file.DirNames)
		if dirKey == "" && seqKey == "" {
			return "", "", false
		}
		if seqKey == "" {
			return dirKey, dirLeafNameOf(file.DirNames), true
		}
		return dirKey + "\x00" + seqKey, seqKey, true
	case StructureGroupingDirectory:
		key, value, ok = dirGroupKey(file.DirNames), strings.Join(file.DirNames, "/"), true
	case StructureGroupingManual:
		key, value, ok = structureIdentityValue(g.Parts, ctx, rows, file)
	}
	if !ok || value == "" {
		return "", "", false
	}
	return key, value, true
}

// dirLeafNameOf 目录链的直接父目录名（末段）：缺省档纯序列的兜底集名取法
// （场景15——模板只有 {序号} 时集名=目录名）。与「所属目录」选法的兜底集名
// （从库根算起的完整路径）不同源：这里只取末段目录名。库根直下为空串（该
// 形态已被上方的键判空拒绝，不会作为兜底集名出现在集上）。
func dirLeafNameOf(dirNames []string) string {
	if len(dirNames) == 0 {
		return ""
	}
	return dirNames[len(dirNames)-1]
}

// worksetSeqCountsCache 作品集分组调用局部的序列成员计数缓存：键=（条件身份，
// 目录键），值=该目录兄弟清单按成员过滤后的 序列键→成员数 计数表。缓存随单条
// 作品集规则生存（求值入口挂载到组内序列主体模式、规则求值结束摘除），跨规则
// 不共享；目录键取完整目录聚合键（同名子目录各成各表）。结构匹配求值单线程，
// 表读写无需互斥。
type worksetSeqCountsCache struct {
	tables map[worksetSeqCountsKey]map[string]int
}

// worksetSeqCountsKey 计数表缓存键：条件身份=序列主体模式实例（每组成员条件
// 每条规则现场编译，实例即该条件在本规则生存期内的稳定身份），目录键=完整目
// 录聚合键。
type worksetSeqCountsKey struct {
	cond   *SeqSubjectPattern
	dirKey string
}

func newWorksetSeqCountsCache() *worksetSeqCountsCache {
	return &worksetSeqCountsCache{tables: make(map[worksetSeqCountsKey]map[string]int)}
}

// countsOf 取（条件，目录）的成员计数表：首见构表（seqMemberCounts 按兄弟清
// 单逐项计数），后续直接查表。
func (c *worksetSeqCountsCache) countsOf(cond *SeqSubjectPattern, dirKey string, siblings []string) map[string]int {
	key := worksetSeqCountsKey{cond: cond, dirKey: dirKey}
	if counts, ok := c.tables[key]; ok {
		return counts
	}
	counts := cond.seqMemberCounts(siblings)
	c.tables[key] = counts
	if worksetSeqCountsBuildProbe != nil {
		worksetSeqCountsBuildProbe(cond, dirKey)
	}
	return counts
}

// worksetSeqCountsBuildProbe 计数表构建的测试探针（测试钩子；生产路径保持 nil、
// 不消费、不保留探针状态）：每次构表回调（条件，目录键），供等价性测试断言
// 每条件与目录最多构表一次。
var worksetSeqCountsBuildProbe func(cond *SeqSubjectPattern, dirKey string)

// collectSeqPatterns 收集模式树内全部序列主体模式（成员条件组可多行——序列行
// 嵌在行包装内，或行间且/或/非组合），供作品集求值入口挂载调用局部计数缓存。
func collectSeqPatterns(p Pattern, out []*SeqSubjectPattern) []*SeqSubjectPattern {
	switch t := p.(type) {
	case *SeqSubjectPattern:
		out = append(out, t)
	case *RowSubjectPattern:
		out = collectSeqPatterns(t.Inner, out)
		for _, gate := range t.Gates {
			out = collectSeqPatterns(gate, out)
		}
	case And:
		for _, sub := range t {
			out = collectSeqPatterns(sub, out)
		}
	case Or:
		for _, sub := range t {
			out = collectSeqPatterns(sub, out)
		}
	case Not:
		out = collectSeqPatterns(t.Inner, out)
	}
	return out
}

// worksetProgressStride 作品集匹配相进度步长：作品主文件检查每累计推进这么多
// 件发一拍（万级作品 × 多条规则的相内拍频控制，与求值相步长同一量级）。
const worksetProgressStride = 2000

// worksetProgressBeat 作品集匹配相的进度拍：分母在相开始时按任务计数步骤定稳
// （启用的作品集规则数 × 作品清单数），推进点在规则循环内每件作品至多一次
// （步长内累计、跨步长发拍，相尾补发终拍）。publish 为 nil 时全程空操作（无
// 进度消费面的调用零开销）；beat 为 nil 的调用（候选试算面）同此。
type worksetProgressBeat struct {
	publish func(done, total int)
	done    int
	total   int
}

func (b *worksetProgressBeat) start() {
	if b == nil || b.publish == nil {
		return
	}
	b.publish(0, b.total)
}

func (b *worksetProgressBeat) advance() {
	if b == nil || b.publish == nil {
		return
	}
	b.done++
	if b.done%worksetProgressStride == 0 {
		b.publish(b.done, b.total)
	}
}

// finish 相尾终拍：补发最后一个步长内未满的累计值——阶段结束前的计数如实发
// 布（终值可小于分母：被在先规则归属的作品不再重查，不虚报完成）。
func (b *worksetProgressBeat) finish() {
	if b == nil || b.publish == nil || b.done%worksetProgressStride == 0 {
		return
	}
	b.publish(b.done, b.total)
}

// applyWorksetRule 一条作品集规则的求值：候选是一切作品，以成员作品的主文件
// 求成员条件（成员条件组按声明序求值，首个命中且归集依据取值可得（非空）的
// 组承载取值面——命中但取值不可得时换下一组）；按所选归集依据取值（决策20
// 三选一；seqKey 档键按成套范围两档——缺省同目录内成套键=目录键加序列各段、
// 跨目录成套键=序列各段，决策24），值相同且至少一件即成集（组按成员首见序）；
// 集名在组内每个成员上按占位词组合求值，全组取得到且相同才采用，否则集名=该
// 组的归集依据取值并记兜底（集名来自兜底）；归入后集归属以规则为准——已被在
// 先作品集规则归属的作品不再改判（先到先得）。
type worksetGroup struct {
	key, value string
	members    []worksetCandidate
}

func (m *structureMatcher) worksetGroups(rule *RuleEntry, taken map[string]bool, beat *worksetProgressBeat) []worksetGroup {
	s := rule.Structure
	type compiledMember struct {
		rows    []CondxRow
		pattern Pattern
		ordinal int // 落档组序（structure.members 序，1 起——提取引用 memberGroup 键）
	}
	members := make([]compiledMember, 0, len(s.Members))
	for i := range s.Members {
		if len(s.Members[i].Rows) == 0 {
			continue
		}
		p, err := CompileRuleConditions(s.Members[i].Rows)
		if err != nil {
			continue // 编译失败整组不参与（宁缺勿错，与载入校验双保险）
		}
		members = append(members, compiledMember{rows: s.Members[i].Rows, pattern: p, ordinal: i + 1})
	}
	if len(members) == 0 {
		return nil
	}
	// 序列成员计数缓存（本规则求值期生效）：挂载到全部成员条件组内的序列主体
	// 模式、返回前摘除——缓存随单条规则生存（模式实例为本规则现场编译，跨规
	// 则不共享），摘除后序列条件回到原逐项扫描求值。
	cache := newWorksetSeqCountsCache()
	var seqs []*SeqSubjectPattern
	for i := range members {
		seqs = collectSeqPatterns(members[i].pattern, seqs)
	}
	for _, sp := range seqs {
		sp.worksetCounts = cache
	}
	defer func() {
		for _, sp := range seqs {
			sp.worksetCounts = nil
		}
	}()
	var groups []worksetGroup
	groupByKey := make(map[string]int)
	for wi := range m.res.Works {
		w := &m.res.Works[wi]
		if taken[w.Key] {
			continue
		}
		fi, ok := m.fileIdx[w.MainFile]
		if !ok {
			continue
		}
		beat.advance() // 每件作品至多推进一次（成员条件尝试次数不计数）
		in := structureMatchInputOf(m.surface, m.files[fi])
		for mi := range members {
			ctx := &ParseContext{DirNames: m.files[fi].DirNames, Depth: len(m.files[fi].DirNames)}
			if !members[mi].pattern.Evaluate(in, m.lib, ctx) {
				continue
			}
			key, value, ok := m.worksetGroupingValue(s.Grouping, ctx, members[mi].rows, &m.files[fi])
			if !ok {
				continue // 归集依据取不到——该作品不入集，换下一成员条件组
			}
			gi, seen := groupByKey[key]
			if !seen {
				gi = len(groups)
				groupByKey[key] = gi
				groups = append(groups, worksetGroup{key: key})
			}
			group := &groups[gi]
			group.members = append(group.members, worksetCandidate{workIdx: wi, file: fi, group: members[mi].ordinal, ctx: ctx, rows: members[mi].rows})
			group.value = value
			break // 一作品一组：首个命中的成员条件组承载取值面
		}
	}
	return groups
}

// nameOf 仅消费组内作品的成员条件取值；缺值或取值不一致时用归集依据显示。
func (g worksetGroup) nameOf(parts []StructureIdentityPart) (name string, fallback bool) {
	for i, member := range g.members {
		value, ok := structureComposeDisplay(parts, member.ctx, member.rows)
		if !ok || value == "" || (i > 0 && name != value) {
			return g.value, true
		}
		name = value
	}
	return name, false
}

func (m *structureMatcher) applyWorksetRule(rule *RuleEntry, taken map[string]bool, beat *worksetProgressBeat) {
	groups := m.worksetGroups(rule, taken, beat)
	if len(groups) == 0 {
		return
	}
	s := rule.Structure
	// 封面条件行每规则编译一次（集内逐件成员求值共用；编译失败宁缺勿错——与
	// 载入校验双保险）。
	var coverPat Pattern
	if s.Cover != nil && len(s.Cover.Rows) > 0 {
		if p, err := CompileRuleConditions(s.Cover.Rows); err == nil {
			coverPat = p
		}
	}
	// 按卡命中登记面（决策22·提取求值一步的取值基座）：成员作品主文件的
	// 首个命中成员条件卡（一作品一组先到先得，登记面同口径）。
	wh := &structureWorksetHits{member: make(map[int]structureCardHit), group: make(map[int]int)}
	for _, group := range groups {
		cands := group.members
		set := structureWorkset{RuleID: rule.ID, IdentityValue: group.value}
		set.Name, set.NameFromFallback = group.nameOf(s.Name)
		for ci := range cands {
			w := &m.res.Works[cands[ci].workIdx]
			set.MemberWorkKeys = append(set.MemberWorkKeys, w.Key)
			taken[w.Key] = true
			// 按卡命中登记（决策22·提取求值一步的取值基座）：成员作品主文件
			// 的首个命中成员条件卡（组序=落档序，memberGroup 引用键）。
			wh.member[cands[ci].file] = structureCardHit{ctx: cands[ci].ctx, rows: cands[ci].rows}
			wh.group[cands[ci].file] = cands[ci].group
		}
		// CE 四项（技术要点一：集成立之后求值）：说明文件正文、集的元数据、
		// 封面、父集。说明文件先求——简介以说明文件正文优先（决策·自决）；
		// 集的元数据在简介仍为空时补位。
		m.applyWorksetSetNotes(&set, rule, cands)
		applyWorksetSetMetadata(&set, s.SetMetadata, cands)
		m.applyWorksetCover(&set, coverPat, cands)
		applyWorksetParent(&set, s.Parent, cands)
		m.res.Worksets = append(m.res.Worksets, set)
	}
	m.hits.putWorkset(rule.ID, wh)
}

// worksetCandidate 作品集成员候选（applyWorksetRule 的候选面）：成员作品下标、
// 其主文件输入下标、承载取值面的成员条件卡（组序）与该卡命中上下文。ctx/rows
// 即 structureHitLedger.workset 登记的同对象（决策22 提取求值同一基座），集元
// 数据、父集、封面都在这份命中上下文上取值。
type worksetCandidate struct {
	workIdx int
	file    int
	group   int
	ctx     *ParseContext
	rows    []CondxRow
}

// applyWorksetNoteClaims 作品集说明文件的命中登记（CE·技术要点三；在成件之前）：
// 逐条作品集规则把 setNotes[].source 命中的文件记认领（不导入——与说明规则的
// 说明文件同款）并在行注记登记规则 ID；命中缓存供 applyWorksetRule 的配对求值
// 复用（同一命中面，不重求值）。配对成败不裁剪登记：配到零个集的说明文件同样
// 认领、不报错，解析视图据 WorksetNoteSets 为 0 注明。
func (m *structureMatcher) applyWorksetNoteClaims(rules []RuleEntry) {
	for ri := range rules {
		rule := &rules[ri]
		if !rule.Enabled || rule.Category != RuleCategoryWorkset || rule.Structure == nil || len(rule.Structure.SetNotes) == 0 {
			continue
		}
		sources := worksetNoteSourcePatterns(rule.Structure.SetNotes)
		for ni := range sources {
			if sources[ni] == nil {
				continue
			}
			for i := range m.files {
				in := structureMatchInputOf(m.surface, m.files[i])
				ctx := &ParseContext{DirNames: m.files[i].DirNames, Depth: len(m.files[i].DirNames)}
				if !sources[ni].Evaluate(in, m.lib, ctx) {
					continue
				}
				m.noteClaimed[i] = true
				if !slices.Contains(m.res.Files[i].WorksetNoteRuleIDs, rule.ID) {
					m.res.Files[i].WorksetNoteRuleIDs = append(m.res.Files[i].WorksetNoteRuleIDs, rule.ID)
				}
				m.worksetNoteHits[rule.ID] = append(m.worksetNoteHits[rule.ID], worksetNoteHit{noteIdx: ni, fileIdx: i, ctx: ctx})
			}
		}
	}
}

func worksetNoteSourcePatterns(notes []StructureSetNote) []Pattern {
	sources := make([]Pattern, len(notes))
	for i, note := range notes {
		if note.Source == nil || len(note.Source.Rows) == 0 {
			continue
		}
		if pattern, err := CompileRuleConditions(note.Source.Rows); err == nil {
			sources[i] = pattern
		}
	}
	return sources
}

func (m *structureMatcher) matchesWorksetNoteSource(fi int, sources []Pattern) bool {
	for _, source := range sources {
		if source == nil {
			continue
		}
		file := m.files[fi]
		ctx := &ParseContext{DirNames: file.DirNames, Depth: len(file.DirNames)}
		if source.Evaluate(structureMatchInputOf(m.surface, file), m.lib, ctx) {
			return true
		}
	}
	return false
}

// applyWorksetSetNotes 集的说明文件配对求值（CE·技术要点三）：对每条 setNotes
// 在命中集里逐（说明文件, 集）判对上条件——说明文件侧按拼接行取值与集的归集依
// 据取值比较，各对之间「且」；sameDirectory 另要求说明文件与集内第一件成员主
// 文件的直接父目录相同。关系成立即计一份配到本集的说明文件（按文件去重，配对
// 成败不因正文空而裁剪），并给说明文件行记「配到几个集」；正文非空且内容去向
// 为作品集简介时作为该集的简介候选——多个候选按说明项序×文件输入序取第一份，
// 其余只记数（供解析视图提示）。
func (m *structureMatcher) applyWorksetSetNotes(set *structureWorkset, rule *RuleEntry, cands []worksetCandidate) {
	hits := m.worksetNoteHits[rule.ID]
	if len(hits) == 0 || len(cands) == 0 {
		return
	}
	firstMemberFile := cands[0].file
	seenFiles := make(map[int]bool)
	for hi := range hits {
		hit := &hits[hi]
		if hit.noteIdx < 0 || hit.noteIdx >= len(rule.Structure.SetNotes) {
			continue
		}
		note := &rule.Structure.SetNotes[hit.noteIdx]
		if note.Source == nil || len(note.Source.Rows) == 0 || len(note.Content) == 0 {
			continue
		}
		if !m.worksetSetNoteLinkHolds(note.Link, note.Source.Rows, hit.ctx, hit.fileIdx, set.IdentityValue, firstMemberFile) {
			continue
		}
		if !seenFiles[hit.fileIdx] {
			seenFiles[hit.fileIdx] = true
			set.NoteFileCount++
			m.res.Files[hit.fileIdx].WorksetNoteSets++
		}
		// 简介候选：作品集简介是唯一合法去向（构造校验），正文空/全空白取不到值
		// ——配对事实照记，只不产简介。
		if !worksetNoteCarriesDescription(note.Content) || set.SetDescription != "" {
			continue
		}
		if strings.TrimSpace(m.files[hit.fileIdx].CompanionText) == "" {
			continue
		}
		set.SetDescription = m.files[hit.fileIdx].CompanionText
		set.SetDescriptionFromNote = true
	}
}

// worksetSetNoteLinkHolds 说明文件与集的对上条件判定（CE·技术要点三）：equal
// 的每条（说明文件侧拼接行）取值须等于集的值，各条之间「且」；sameDirectory
// 为真时另要求说明文件与集内第一件成员主文件的直接父目录相同。任一条取不到或
// 关系形态为空即不成立（没有关系的说明文件不得配到任何集）。
func (m *structureMatcher) worksetSetNoteLinkHolds(link *StructureSetNoteLink, noteRows []CondxRow, ctx *ParseContext, noteFileIdx int, identity string, firstMemberFile int) bool {
	if link == nil || (len(link.Equal) == 0 && !link.SameDirectory) {
		return false
	}
	for i := range link.Equal {
		v, ok := structureNoteLinkPartValue(link.Equal[i], ctx, noteRows)
		if !ok || v != identity {
			return false
		}
	}
	if link.SameDirectory {
		if noteFileIdx < 0 || noteFileIdx >= len(m.files) ||
			firstMemberFile < 0 || firstMemberFile >= len(m.files) {
			return false
		}
		if dirGroupKey(m.files[noteFileIdx].DirNames) != dirGroupKey(m.files[firstMemberFile].DirNames) {
			return false
		}
	}
	return true
}

// worksetNoteCarriesDescription 内容去向是否含作品集简介（本批唯一合法值；构造
// 校验拦截的形态防御性不产简介）。
func worksetNoteCarriesDescription(content []StructureSetNoteContent) bool {
	for _, c := range content {
		if c == StructureSetNoteContentWorksetDescription {
			return true
		}
	}
	return false
}

// applyWorksetSetMetadata 集的元数据提取求值（CE·技术要点二）：对集内每件成员
// 在归集依据命中的成员条件卡上下文上按占位词+位次取值（structureNoteCapture
// ——与说明规则拼接行同一位次口径）；全组取到且相同才采用（与集名同口径），
// 否则不设该字段。说明文件正文优先（集简介非空即不再取提取值）。本批只认「简
// 介」与占位词来源（构造校验拦截的形态防御性跳过）。
func applyWorksetSetMetadata(set *structureWorkset, items []StructureSetMetadata, cands []worksetCandidate) {
	if set.SetDescription != "" || len(items) == 0 || len(cands) == 0 {
		return
	}
	for i := range items {
		item := &items[i]
		if item.Dimension != DimDescription || item.From != FromCapture || item.Capture == "" {
			continue
		}
		value := ""
		ok := true
		for ci := range cands {
			v, got := structureNoteCapture(cands[ci].ctx, cands[ci].rows, item.Capture, item.Occur)
			if !got || v == "" {
				ok = false
				break
			}
			if ci == 0 {
				value = v
			} else if v != value {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		set.SetDescription = value
		set.SetDescriptionFromNote = false
		return // 本批同维度至多一项（构造校验），多条时首项生效
	}
}

// applyWorksetCover 封面求值（CE·技术要点四）：对集内每件成员作品的主文件（求
// 值输入与成员条件同一基座）按成员序求 cover.rows，命中者记数；第一件命中者作
// 封面作品键。命中多件时只取第一件，命中件数供解析视图提示「封面命中多件」。
func (m *structureMatcher) applyWorksetCover(set *structureWorkset, coverPat Pattern, cands []worksetCandidate) {
	if coverPat == nil || len(cands) == 0 {
		return
	}
	for ci := range cands {
		fi := cands[ci].file
		if fi < 0 || fi >= len(m.files) {
			continue
		}
		in := structureMatchInputOf(m.surface, m.files[fi])
		ctx := &ParseContext{DirNames: m.files[fi].DirNames, Depth: len(m.files[fi].DirNames)}
		if !coverPat.Evaluate(in, m.lib, ctx) {
			continue
		}
		set.CoverHitCount++
		if set.CoverWorkKey == "" {
			set.CoverWorkKey = m.res.Works[cands[ci].workIdx].Key
		}
	}
}

// applyWorksetParent 父集标识求值（CE·技术要点五）：在归集依据命中的成员上按
// 拼接行取值（形态同集名：占位项带位次、字面项原样）；全组取得到且相同才采用
// （与集名同口径），否则不送父集。本批存在性由 finalizeWorksetParents 统一判。
func applyWorksetParent(set *structureWorkset, parts []StructureIdentityPart, cands []worksetCandidate) {
	if len(parts) == 0 || len(cands) == 0 {
		return
	}
	value := ""
	ok := true
	for ci := range cands {
		v, got := structureComposeDisplay(parts, cands[ci].ctx, cands[ci].rows)
		if !got || v == "" {
			ok = false
			break
		}
		if ci == 0 {
			value = v
		} else if v != value {
			ok = false
			break
		}
	}
	if ok {
		set.ParentValue = value
	}
}

// finalizeWorksetParents 父集值的本批存在性标记（CE·决策4；全部集求完后一遍）：
// 父集值当且仅当本批没有任何集的归集依据取值等于它时标记「本批未出现」——父集
// 是用户手建等情形据此提示（阶段4）。无父集值的集不判。
func (m *structureMatcher) finalizeWorksetParents() {
	values := make(map[string]bool, len(m.res.Worksets))
	for i := range m.res.Worksets {
		values[m.res.Worksets[i].IdentityValue] = true
	}
	for i := range m.res.Worksets {
		ws := &m.res.Worksets[i]
		if ws.ParentValue == "" {
			continue
		}
		ws.ParentMissing = !values[ws.ParentValue]
	}
}

// applyWorkSiteTimes 作品级站点时间求值（CE·决策2）：资源轨各文件的创建时间最
// 小值=站点上传时间、修改时间最大值=站点更新时间；读不到（0）的文件不参与，
// 全部为 0 则不设。扫描字段为 UnixNano，输出前换算为毫秒（契约字段是毫秒时间
// 戳）——只读已注入的扫描字段，不读盘。
func (m *structureMatcher) applyWorkSiteTimes() {
	for wi := range m.res.Works {
		w := &m.res.Works[wi]
		var minCreated, maxMod int64
		for ti := range w.Tracks {
			for _, rel := range w.Tracks[ti].Files {
				fi, ok := m.fileIdx[rel]
				if !ok {
					continue
				}
				f := &m.files[fi]
				if f.CreatedTime > 0 && (minCreated == 0 || f.CreatedTime < minCreated) {
					minCreated = f.CreatedTime
				}
				if f.ModTime > 0 && f.ModTime > maxMod {
					maxMod = f.ModTime
				}
			}
		}
		if minCreated > 0 {
			w.SiteUploadTimeMs = minCreated / int64(time.Millisecond)
		}
		if maxMod > 0 {
			w.SiteUpdateTimeMs = maxMod / int64(time.Millisecond)
		}
	}
}

// fileAttachMain 主文件入组：行注记补作品键与主文件轨角色。
func (m *structureMatcher) fileAttachMain(i int, workKey, role string) {
	note := &m.res.Files[i]
	note.WorkKeys = append(note.WorkKeys, workKey)
	if note.TrackRole == "" {
		note.TrackRole = role
	}
}

// fileAttachMember 成员入组：行注记补作品键；有轨角色时补轨名（首个）。
func (m *structureMatcher) fileAttachMember(i int, workIdxes []int, role string) {
	note := &m.res.Files[i]
	for _, wi := range workIdxes {
		key := m.res.Works[wi].Key
		dup := false
		for _, k := range note.WorkKeys {
			if k == key {
				dup = true
				break
			}
		}
		if !dup {
			note.WorkKeys = append(note.WorkKeys, key)
		}
	}
	if role != "" && note.TrackRole == "" {
		note.TrackRole = role
	}
}

// —— 提取求值一步（决策22·技术要点十：结构匹配之后、内容声明合成之前的独立
// 一步；取值复用结构匹配已算出的各卡命中上下文，不重求值）——

// structureHitCapture 在一份卡命中上下文内按命中行取占位词值（决策22 第 3 条：
// 值取自文件实际命中的那一行里的同名占位词——多行卡命中哪行取哪行）：按卡内
// 叶行序找首个供值行，该行的 #canon 规范名绑定（库内名单小标的形变归一产出）
// 优先且单值，无规范名取该行同名原始绑定全量（重复段同名多条=扇出面，绑定序）。
// 全行无绑定=取值缺失，返回 nil。
func structureHitCapture(hit structureCardHit, name string) []string {
	if hit.ctx == nil {
		return nil
	}
	for _, leaf := range condxLeafRowsOf(hit.rows) {
		key := rowCaptureName(leaf.no, name)
		if v, ok := hit.ctx.Capture(key + "#canon"); ok {
			return []string{v}
		}
		if bindings := hit.ctx.CaptureAll(key); len(bindings) > 0 {
			out := make([]string, 0, len(bindings))
			for _, b := range bindings {
				out = append(out, b.Value)
			}
			return out
		}
	}
	return nil
}

// structureExtractionDeclarations 提取求值一步的取值面（纯函数、输出序确定）：
// 对登记面里的成员文件按规则提取动作所引用卡的命中上下文取值产声明——作品规
// 则=成员文件（主文件、轨成员）各得所引用轨卡的命中取值；作品集规则=成员作
// 品主文件按成员条件卡（组序）取值。声明落在成员文件上（返回 相对路径 → 声明
// 序列），产出序=规则档案序×动作序（同文件多条声明按此序追加）；声明
// Source=SourceFilename、归属产出规则。文件未命中被引用卡＝取值缺失零产出
// （技术要点十第 3 条）；来源非 capture / 无卡引用 / 卡缺席的动作按构造校验拒
// 绝形态防御性跳过（宁缺勿错）。集名维度在构造校验拒绝
// （validateStructureExtractions），本函数不再判（求值面只认合法形态）；说明规
// 则没有提取动作（决策25 收窄——本函数不消费说明规则，说明文件的声明只走内
// 容绑定通路），说明文件卡引用随决策25 退役。
func structureExtractionDeclarations(res *structureMatchResult, files []ScanFile, rules []RuleEntry) map[string][]MetadataDeclaration {
	if res == nil || res.hits == nil {
		return nil
	}
	out := make(map[string][]MetadataDeclaration)
	appendDecl := func(rel string, decl MetadataDeclaration) {
		out[rel] = append(out[rel], decl)
	}
	for ri := range rules {
		rule := &rules[ri]
		if !rule.Enabled || rule.Structure == nil || len(rule.Extractions) == 0 {
			continue
		}
		switch rule.Category {
		case RuleCategoryWork:
			wh := res.hits.work[rule.ID]
			if wh == nil {
				continue
			}
			for _, action := range rule.Extractions {
				if action.From != FromCapture || action.Card == nil || action.Card.TrackRole == "" {
					continue
				}
				for i := range files {
					hit, ok := wh.track[i][action.Card.TrackRole]
					if !ok {
						continue
					}
					for _, v := range structureHitCapture(hit, action.CaptureName) {
						appendDecl(files[i].RelPath, MetadataDeclaration{
							Dimension: action.Dimension, Value: v, Source: SourceFilename,
							RoleName: action.RoleName, RuleID: rule.ID,
						})
					}
				}
			}
		case RuleCategoryWorkset:
			wh := res.hits.workset[rule.ID]
			if wh == nil {
				continue
			}
			for _, action := range rule.Extractions {
				if action.From != FromCapture || action.Card == nil || action.Card.MemberGroup <= 0 {
					continue
				}
				for i := range files {
					if wh.group[i] != action.Card.MemberGroup {
						continue
					}
					for _, v := range structureHitCapture(wh.member[i], action.CaptureName) {
						appendDecl(files[i].RelPath, MetadataDeclaration{
							Dimension: action.Dimension, Value: v, Source: SourceFilename,
							RoleName: action.RoleName, RuleID: rule.ID,
						})
					}
				}
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// applyWorkDeclarations 每候选提取声明（跨规则隔离面）：同一共享轨文件被多条
// 规则各自成件时，各候选只收本规则提取动作产出的声明——按候选稳定键归集（
// 作品清单序×动作序×轨序×轨内文件序），与本文件级归集（structureExtraction-
// Declarations——逐文件接线面）并存，识别清单按候选键寻址各自的值。结果写入
// res.WorkDecls。
func (res *structureMatchResult) applyWorkDeclarations(files []ScanFile, rules []RuleEntry) {
	if res == nil || res.hits == nil {
		return
	}
	idxByRel := make(map[string]int, len(files))
	for i := range files {
		idxByRel[files[i].RelPath] = i
	}
	for wi := range res.Works {
		w := &res.Works[wi]
		if w.RuleID == "" {
			continue // 单文件作品无规则提取动作
		}
		wh := res.hits.work[w.RuleID]
		if wh == nil {
			continue
		}
		for ri := range rules {
			rule := &rules[ri]
			if rule.ID != w.RuleID || !rule.Enabled || rule.Structure == nil {
				continue
			}
			for _, action := range rule.Extractions {
				if action.From != FromCapture || action.Card == nil || action.Card.TrackRole == "" {
					continue
				}
				for _, t := range w.Tracks {
					if t.Role != action.Card.TrackRole {
						continue
					}
					for _, rel := range t.Files {
						fi, ok := idxByRel[rel]
						if !ok {
							continue
						}
						hit, ok := wh.track[fi][action.Card.TrackRole]
						if !ok {
							continue
						}
						for _, v := range structureHitCapture(hit, action.CaptureName) {
							if res.WorkDecls == nil {
								res.WorkDecls = make(map[string][]MetadataDeclaration)
							}
							res.WorkDecls[w.Key] = append(res.WorkDecls[w.Key], MetadataDeclaration{
								Dimension: action.Dimension, Value: v, Source: SourceFilename,
								RoleName: action.RoleName, RuleID: rule.ID,
							})
						}
					}
				}
			}
		}
	}
}

// resolveStructConflicts 比较本轮清单内的规则作品主文件相对路径。
func (res *structureMatchResult) resolveStructConflicts(files []ScanFile, progress func(done, total int)) (candidateCount, pathCount int) {
	if res == nil {
		return 0, 0
	}
	paths := make(map[string]struct{}, len(files))
	for _, file := range files {
		paths[file.RelPath] = struct{}{}
	}
	var order []string
	groups := make(map[string][]string)
	for _, work := range res.Works {
		if work.RuleID == "" || work.MainFile == "" {
			continue
		}
		if _, ok := paths[work.MainFile]; !ok {
			continue
		}
		candidateCount++
		if groups[work.MainFile] == nil {
			order = append(order, work.MainFile)
		}
		groups[work.MainFile] = append(groups[work.MainFile], work.Key)
	}
	pathCount = len(order)
	if progress != nil && pathCount > 0 {
		progress(0, pathCount)
	}
	res.Conflicts = nil
	for _, path := range order {
		if candidates := groups[path]; len(candidates) > 1 {
			res.Conflicts = append(res.Conflicts, structureConflictGroup{
				IdentityKey: "rel:" + path, CandidateKeys: candidates,
			})
		}
	}
	if progress != nil && pathCount > 0 {
		progress(pathCount, pathCount)
	}
	return candidateCount, pathCount
}

// structureRuleHitFileSets 结构规则命中件集的纯函数投影（决策23 预览命中数的
// 口径基座，与规则管理页 structureRuleHitCounts 同口径——识别快照面的同构实
// 现，两处共同锚定「草稿预览命中数=保存后重识别」）：作品规则=其名下各作品
// 的成员文件（主文件+轨成员）去重件集（CG：命中数只算成件成员）；作品集规
// 则=各集成员作品的主文件件集（成员条件以作品主文件求值）；说明规则（CF 决策
// 26/27）=配对求值触及的文件件集（主文件模式与说明文件模式命中并集，登记面
// hits.note）。单文件作品（RuleID 空）不计。返回 规则 ID → 相对路径件集（恒
// 非 nil 条目）。
func structureRuleHitFileSets(res *structureMatchResult) map[string]map[string]bool {
	sets := make(map[string]map[string]bool)
	add := func(ruleID, rel string) {
		if ruleID == "" || rel == "" {
			return
		}
		set := sets[ruleID]
		if set == nil {
			set = make(map[string]bool)
			sets[ruleID] = set
		}
		set[rel] = true
	}
	workMain := make(map[string]string, len(res.Works))
	for i := range res.Works {
		w := &res.Works[i]
		workMain[w.Key] = w.MainFile
		if w.RuleID == "" {
			continue // 单文件作品（范围表产物，无规则归属）不计
		}
		add(w.RuleID, w.MainFile)
		for _, t := range w.Tracks {
			for _, rel := range t.Files {
				add(w.RuleID, rel)
			}
		}
		// 说明文件不归属作品规则（CF 决策26/27——说明文件与作品解耦，其命中
		// 件集走说明规则登记面，见下方 hits.note）。
	}
	for i := range res.Worksets {
		ws := &res.Worksets[i]
		for _, key := range ws.MemberWorkKeys {
			add(ws.RuleID, workMain[key])
		}
	}
	for ruleID, files := range res.hits.note {
		for i := range files {
			add(ruleID, res.filesRel(i))
		}
	}
	return sets
}

// filesRel 输入下标 → 相对路径（登记面投影用；越界返回空串——游标异常形态
// 防御）。
func (r *structureMatchResult) filesRel(i int) string {
	if i < 0 || i >= len(r.Files) {
		return ""
	}
	return r.Files[i].RelPath
}

// —— 求值基建（自原 aggregation.go 迁入：结构匹配层与逐文件求值共用的
// 类型索引、求值面与库级群键索引；方案「涉及模块」：类型索引迁入新文件）——

// resourceTypeIndex 资源类型注册表投影索引：ListResourceTypes 投影的一次拉取
// 视图（内置 6 类+插件自定义类型，含轨角色基数与必含标记）。求值器只消费本
// 索引、不发起查询（纯度红线）；拉取发生在识别轮装配处（与库内谓词索引同款
// 轮级取数）。
type resourceTypeIndex struct {
	// byType 为类型值 → 规约。
	byType map[string]*sdkdto.ResourceTypeSpec
}

// newResourceTypeIndex 从投影条目构造索引（nil 条目与空类型值跳过）。
func newResourceTypeIndex(items []*sdkdto.ResourceTypeSpec) *resourceTypeIndex {
	idx := &resourceTypeIndex{byType: make(map[string]*sdkdto.ResourceTypeSpec, len(items))}
	for _, item := range items {
		if item == nil || item.ResourceType == "" {
			continue
		}
		idx.byType[item.ResourceType] = item
	}
	return idx
}

// has 报告作品类型是否在册（索引缺席时恒为不在册——作品规则按类型悬空处理）。
func (idx *resourceTypeIndex) has(workType string) bool {
	if idx == nil {
		return false
	}
	_, ok := idx.byType[workType]
	return ok
}

// fetchResourceTypeIndex 从宿主拉取资源类型注册表投影（插件侧一次拉取缓存消费
// 的轮级形态：识别轮装配处调用，与 BuildLibraryIndex 同款轮级取数；求值器内
// 不缓存不重查）。上下文缺席或查询失败返回 nil 并告警——调用方按无类型规约
// 处置（作品规则类型悬空停用）。
func fetchResourceTypeIndex(ctx sdkdto.PluginContext, warnf func(string, ...any)) *resourceTypeIndex {
	if ctx == nil {
		return nil
	}
	resp, err := ctx.ListResourceTypes()
	if err != nil {
		if warnf != nil {
			warnf("查询资源类型注册表失败，作品规则按类型悬空停用处理: %v", err)
		}
		return nil
	}
	if resp == nil {
		return nil
	}
	return newResourceTypeIndex(resp.Items)
}

// evalSurface 结构匹配层与逐文件求值循环共用的求值面：文件清单（求值序）与
// 同目录兄弟、各层祖先直接子文件/子目录数的聚合表——构造口径与
// mergedRecognition / RunPipeline 一致，结构匹配的条件行求值由此取得与逐文件
// 求值循环相同的输入面。
type evalSurface struct {
	// files 为求值面文件清单（输入序）。
	files []ScanFile
	// siblingsByDir 为求值面的同目录兄弟全集（键=目录名序列的 NUL 连接）。
	siblingsByDir map[string][]string
	// treeSiblings 为全量树的同目录兄弟全集（增量批时跨被跳目录聚合）。
	treeSiblings map[string][]string
	// childDirsByParent 为各层祖先目录的直接子目录名集合。
	childDirsByParent map[string]map[string]struct{}
}

// newEvalSurface 从求值面与全量树清单构造求值面（两清单同一时聚合表只算一份
// 口径——兄弟表按求值面、树面表与子目录聚合按树面）。
func newEvalSurface(files, treeFiles []ScanFile) *evalSurface {
	siblingsByDir := make(map[string][]string, len(files))
	for _, file := range files {
		key := dirGroupKey(file.DirNames)
		siblingsByDir[key] = append(siblingsByDir[key], file.FileName)
	}
	treeSiblings := make(map[string][]string, len(treeFiles))
	childDirsByParent := make(map[string]map[string]struct{})
	for _, file := range treeFiles {
		key := dirGroupKey(file.DirNames)
		treeSiblings[key] = append(treeSiblings[key], file.FileName)
		for d := 0; d+1 < len(file.DirNames); d++ {
			parentKey := dirGroupKey(file.DirNames[:d+1])
			set, ok := childDirsByParent[parentKey]
			if !ok {
				set = make(map[string]struct{})
				childDirsByParent[parentKey] = set
			}
			set[file.DirNames[d+1]] = struct{}{}
		}
	}
	return &evalSurface{
		files:             files,
		siblingsByDir:     siblingsByDir,
		treeSiblings:      treeSiblings,
		childDirsByParent: childDirsByParent,
	}
}

// matchInputOf 构造单文件的求值输入（与逐文件求值循环同键同序）。
func (s *evalSurface) matchInputOf(file ScanFile) *MatchInput {
	return &MatchInput{
		FileName:               file.FileName,
		DirNames:               file.DirNames,
		RelPath:                file.RelPath,
		Siblings:               s.siblingsByDir[dirGroupKey(file.DirNames)],
		AncestorFiles:          ancestorFilesLevels(file.DirNames, s.treeSiblings),
		AncestorChildDirCounts: ancestorChildDirCounts(file.DirNames, s.childDirsByParent),
	}
}

// libraryGroupKeyIndex 库级序列群键反查索引（成员相对路径 → 群卡分组键）：由
// 分组层群卡按成员路径反查（同 workset_order.go buildGroupSeqIndex 口径：群卡
// 成员覆盖规则定群与结构群两类，含已识别成员——其文件行不落群组键、群归属只
// 在群卡），供作品集归集依据选「序列群键」时的库级兜底使用（行内群产物缺席
// 才取）。nil/缺项=该成员无库级群归属。
type libraryGroupKeyIndex map[string]string

// groupKeyOf 按成员相对路径反查库级群卡键。
func (idx libraryGroupKeyIndex) groupKeyOf(relPath string) (string, bool) {
	key, ok := idx[relPath]
	if !ok || key == "" {
		return "", false
	}
	return key, true
}

// put 收录一条成员群键（空路径或空键不计，nil 索引静默忽略）。
func (idx libraryGroupKeyIndex) put(relPath, key string) {
	if idx == nil || relPath == "" || key == "" {
		return
	}
	idx[relPath] = key
}
