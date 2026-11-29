// 结构匹配纯函数（多文件结构性匹配独立成层方案·阶段2，第八版；决策25 补充批
// 第三批）：在逐文件求值之后、以「本轮求值文件清单 + 规则档案 + 类型索引 +
// 库级成套归属索引」为输入，按档案序对启用的作品规则逐轨求命中、各轨各算各
// 的标识（决策17——占位词取本轨命中行里的捕获、{所在目录} 取文件的直接父目
// 录、字面原样拼接，等值才挂）、按主文件轨的标识值并组成作品；全部作品规则
// 跑完之后按档案序跑说明规则（决策25·技术要点十——说明项挂靠的独立一步：值
// 等于任一已成立作品的标识值即挂，跨规则、跨作品类型），再对未被认领的文件
// 按单文件作品范围表各自成件，然后按档案序以成员作品的主文件求作品集规则的
// 成员条件、按所选归集依据三选法取值（决策20——序列群键/所属目录/手动拼接）
// 归集成集；产出两张清单（作品清单、作品集清单）与逐文件的行注记。纯函数：
// 不读盘、不进逐文件求值循环、输出与输入序确定（文件按求值清单下标、标识组
// 按首见序、轨按规约序、说明项按规则档案序×项声明序）。
package main

import (
	"fmt"
	"sort"
	"strings"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 输出数据形态（方案「数据模型」：两张清单为唯一来源 + 文件行展示用派生信息）——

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
// 〈轨〉占位由角色值承载（「未成件：缺少 ××」的轨名同此口径）。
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

// structureNoteMembers 作品的一份说明项的挂靠文件（决策25：说明成员来自说明
// 规则——来源规则随成员携带，供命中计数与快照落档归属说明规则）。
type structureNoteMembers struct {
	// Name 为说明项名（规则声明面原样）。
	Name string
	// Files 为挂靠的说明文件相对路径（求值面输入序）。
	Files []string
	// Content 为内容去向（规则声明面原样复制，清单自含）。
	Content []MetadataDimension
	// RuleID 为挂靠来源说明规则的 ID（决策25）。
	RuleID string
}

// structureWork 作品清单条目：规则、类型、主文件、各轨成员、说明文件、
// 不完整原因，另附缩略图轨有无成员的派生标记（技术要点四：创建链据此跳过
// 缩略图生成）。
type structureWork struct {
	// Key 为作品键（"f:"+主文件相对路径，与选择域的作品键同形）。
	Key string
	// RuleID 为产出本作品的规则 ID；单文件作品为空串（非规则产物）。
	RuleID string
	// WorkType 为作品类型（规则声明的作品类型；单文件作品取范围表类型）。
	WorkType string
	// MainFile 为主文件相对路径（主文件轨的成员文件）。
	MainFile string
	// Tracks 为各轨成员（轨按类型规约序；只含有成员的轨）。
	Tracks []structureTrackMembers
	// Notes 为说明文件（说明项按规则声明序；只含有挂靠文件的说明项）。
	Notes []structureNoteMembers
	// Incomplete 为不完整原因（按类型规约轨序）。
	Incomplete []structureWorkIncomplete
	// ThumbnailHasMembers 为缩略图轨有无成员的标记。
	ThumbnailHasMembers bool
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
// 成员作品。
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
}

// structureFileNote 文件行注记：属哪几件作品、轨名、未成件原因、是否在导入
// 范围——与输入文件清单同序同长。
type structureFileNote struct {
	// RelPath 为文件相对路径（回填自输入）。
	RelPath string
	// WorkKeys 为所属作品键（作品清单序；说明成员、被共用的文件各作品都记）。
	WorkKeys []string
	// TrackRole 为轨名（轨道成员的角色值；说明成员为空串——主文件即主文件轨成员）。
	TrackRole string
	// UnformedRuleID 为未成件原因指向的规则 ID（空=非规则性未成件）。
	UnformedRuleID string
	// UnformedRole 为缺失的必含轨角色值。
	UnformedRole string
	// UnformedReason 为未成件原因文案（「未成件：缺少 〈必含轨角色〉」；空=无）。
	UnformedReason string
	// InImportScope 为是否在导入范围（纳入任一作品=是；既没被任何结构纳入又
	// 不在单文件作品范围表内的文件为否）。
	InImportScope bool
}

// structureMatchResult 结构匹配产出：两张清单与文件行注记。
type structureMatchResult struct {
	// Works 为作品清单（规则作品在前按档案序，单文件作品在后按输入序）。
	Works []structureWork
	// Worksets 为作品集清单（按规则档案序、组按成员首见序）。
	Worksets []structureWorkset
	// Files 为文件行注记（与输入文件清单同序同长）。
	Files []structureFileNote
	// hits 为各卡命中上下文的登记面（提取求值一步的取值基座，决策22——复用
	// 结构匹配已算出的各卡命中上下文、不重求值；与求值输入按下标对位）。进程
	// 内求值产物：不进快照投影（snapStructWorksOf 等转换只取清单字段）。
	hits *structureHitLedger
}

// structureCardHit 一张卡对一份文件的命中事实（决策22 取值基座）：命中求值
// 上下文（捕获绑定所在，求值时的私有作用域产物）与该卡承载的匹配模式行（占
// 位词按卡内叶行序寻绑定）。ctx 与 rows 都指向匹配轮的产物，消费面只读。
type structureCardHit struct {
	ctx  *ParseContext
	rows []CondxRow
}

// structureHitLedger 提取求值一步的登记面：规则 ID → 该规则名下成员文件的卡
// 命中。作品规则=成员文件（主文件、轨成员、说明成员）各自命中卡的登记；作品
// 集规则=成员作品主文件的成员条件卡命中登记。恒非 nil（matchStructures 装配
// ——无条件命中时各映射为空）。
type structureHitLedger struct {
	// work 为作品规则登记面：规则 ID → 文件下标 → 轨角色 → 命中（轨卡）。
	work map[string]*structureWorkHits
	// workset 为作品集规则登记面：规则 ID → 成员作品主文件下标 → 首个命中的
	// 成员条件卡（组序随卡携带）。
	workset map[string]*structureWorksetHits
	// note 为说明规则登记面（决策25）：规则 ID → 挂靠文件下标集（命中件集投
	// 影的基座——说明规则没有提取动作，登记面只供命中计数取件集）。
	note map[string]map[int]bool
}

// structureWorkHits 一条作品规则的成员文件卡命中登记（按输入下标）。
type structureWorkHits struct {
	// track 为文件下标 → 轨角色值 → 命中（主文件轨与其余轨同形；一文件一轨
	// 角色先到先得，故每下标每角色至多一命中）。说明卡随决策25 退役：说明文
	// 件挂在说明规则下（本登记面不再有说明项命中）。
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

// putNote 登记一条说明规则的挂靠文件集（决策25；懒建映射）。
func (l *structureHitLedger) putNote(ruleID string, files map[int]bool) {
	if l == nil || len(files) == 0 {
		return
	}
	if l.note == nil {
		l.note = make(map[string]map[int]bool)
	}
	l.note[ruleID] = files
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

// 未成件原因文案前缀（「未成件：缺少 〈必含轨名〉」；轨名占位由角色值承载）。
const structureUnformedPrefix = "未成件：缺少 "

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
	surface   *evalSurface
	files     []ScanFile
	lib       *LibraryIndex
	types     *resourceTypeIndex
	groupKeys libraryGroupKeyIndex
	res       *structureMatchResult
	// hits 为各卡命中上下文的登记面（提取求值一步的取值基座，决策22——结构
	// 匹配已算出的各卡命中上下文在此留账，提取求值复用、不重求值）。
	hits *structureHitLedger
	// claimed 为跨规则的认领面（先到先得：已被在先规则纳入的文件不再参与
	// 后续作品规则——与聚合段同一取向）。
	claimed []bool
	// fileIdx 为相对路径 → 输入下标（作品集成员条件按作品主文件回取求值面）。
	fileIdx map[string]int
	// workKeys 为作品键 → 作品清单下标。
	workKeys map[string]int
	// workMembers 为作品下标 → 角色 → 成员相对路径（收尾物化前的累积面）。
	workMembers map[int]map[string][]string
	// workValues 为标识并组键 → 作品下标集（决策25 说明规则的挂靠查找范围：全部
	// 已成立作品——跨规则、跨作品类型按并组键等值挂，与轨挂靠同谓词）。单文件
	// 作品无规则标识不入表。
	workValues map[string][]int
	// noteMembers 为作品下标 → 说明项来源序 → 挂靠文件相对路径（决策25 说明
	// 规则挂靠步的累积面；说明项来源序=说明规则档案序×项声明序的赋序，收尾
	// 物化按此序）。
	noteMembers map[int]map[int][]string
	// noteSources 为说明项来源序 → 声明面（名+内容去向），与 noteMembers 对位。
	noteSources map[int]structureNoteMembers
	// noteClaimed 为说明规则的跨规则认领面（决策25——已被在先说明规则认领的
	// 文件不再改挂；与 m.claimed 分离：作品规则认领的轨成员仍可被说明规则挂
	// 为说明成员〔双重身份分属两条规则〕）。
	noteClaimed []bool
}

// matchStructures 结构匹配入口（纯函数、输出与输入序确定）。files 与 treeFiles
// 为求值面与全量树清单（构造聚合求值面，与聚合段同一构造口径）；rules 为规则
// 档案（档案序）；lib 为谓词求值的库内数据快照；types 为资源类型注册表投影
// 索引（缺席时作品规则按类型悬空跳过）；groupKeys 为库级成套归属索引（相对
// 路径 → 群卡分组键；nil=无库级兜底）。
func matchStructures(files, treeFiles []ScanFile, rules []RuleEntry, lib *LibraryIndex, types *resourceTypeIndex, groupKeys libraryGroupKeyIndex) *structureMatchResult {
	m := &structureMatcher{
		surface:     newEvalSurface(files, treeFiles),
		files:       files,
		lib:         lib,
		types:       types,
		groupKeys:   groupKeys,
		res:         &structureMatchResult{Files: make([]structureFileNote, len(files))},
		hits:        &structureHitLedger{work: make(map[string]*structureWorkHits), workset: make(map[string]*structureWorksetHits)},
		claimed:     make([]bool, len(files)),
		noteClaimed: make([]bool, len(files)),
		fileIdx:     make(map[string]int, len(files)),
		workKeys:    make(map[string]int, len(files)),
		workMembers: make(map[int]map[string][]string),
		workValues:  make(map[string][]int),
		noteMembers: make(map[int]map[int][]string),
		noteSources: make(map[int]structureNoteMembers),
	}
	for i := range files {
		m.res.Files[i].RelPath = files[i].RelPath
		m.fileIdx[files[i].RelPath] = i
	}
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
	// 说明规则挂靠步（决策25·技术要点十：说明规则在全部作品规则之后跑，独立
	// 一步）：按档案序取启用的说明规则，逐说明项求命中与标识值，值等于任一已
	// 成立作品的标识值即挂（跨规则、跨作品类型）；说明规则在档案序中的位置不
	// 影响能挂到哪件作品（查找范围=全部作品，不止本规则），只影响多条说明规
	// 则争同一文件时谁先。挂靠步先于单文件作品段——未被挂靠的说明文件不被认
	// 领，照旧可按范围表回落单文件作品（挂靠逻辑本身不变，只换调用时机与查
	// 找范围）；说明规则不产出作品、不参与未成件注记。
	noteRuleCount := 0
	for ri := range rules {
		rule := &rules[ri]
		if rule.Enabled && rule.Category == RuleCategoryNote && rule.Structure != nil {
			m.applyNoteRule(rule, noteRuleCount)
			noteRuleCount++
		}
	}
	m.materializeNoteMembers()
	m.applySingleFileScope()
	takenSets := make(map[string]bool) // 作品集先到先得（作品键 → 已归属在先规则）
	for ri := range rules {
		rule := &rules[ri]
		if !rule.Enabled || rule.Category != RuleCategoryWorkset || rule.Structure == nil {
			continue
		}
		m.applyWorksetRule(rule, takenSets)
	}
	for i := range m.res.Files {
		m.res.Files[i].InImportScope = len(m.res.Files[i].WorkKeys) > 0
	}
	m.res.hits = m.hits
	return m.res
}

// structureMatchInputOf 构造单文件求值输入（聚合求值面同键同序 + 逐文件循环
// 同款的伴随内容注入）。
func structureMatchInputOf(surface *evalSurface, file ScanFile) *MatchInput {
	in := surface.matchInputOf(file)
	in.CompanionText, in.CompanionTruncated = file.CompanionText, file.CompanionTruncated
	return in
}

// applyWorkRule 一条作品规则的求值（技术要点二；决策25 收口——说明项不再属
// 于作品规则，说明文件的挂靠在全部作品规则跑完之后的独立一步，见
// applyNoteRule）：逐轨求命中，各轨各算各的标识（决策17——占位词取本轨命中
// 行里的捕获、{所在目录} 取文件的直接父目录、字面原样拼接）；主文件轨（规约
// 首个必含角色）的值决定是哪件作品——命中按标识值分组，一组里每份主文件各成
// 一件作品；其余轨各自算出的标识值落在某组主文件的标识值上即挂到那组全部作
// 品，对不上的挂不上；主文件与挂上的文件记认领；某标识值下只有非必含轨命中
// 的，文件记未成件；逐轨对照类型规约记不完整原因。各作品的标识值随成立记入
// workValues（说明规则挂靠步的查找范围——全部已成立作品）。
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
	// 逐轨求命中（先前规则已认领的文件不参与本规则）。
	trackCtx := make([][]*ParseContext, len(m.files))
	for i := range m.files {
		if m.claimed[i] {
			continue
		}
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
	// 按卡命中登记（决策22·提取求值一步的取值基座）：随挂靠面只登记「成件成
	// 员」的命中（未成件文件不产声明——技术要点十第 2 条），键=文件下标。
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
		if m.claimed[i] || trackCtx[i][mainIdx] == nil {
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
	// 每份主文件各成一件作品；同组的其余轨的文件随后挂到这几件上。组的标识并
	// 组键随作品成立记入 workValues（决策25 说明规则挂靠步的查找面——按并组键
	// 等值查挂，与轨挂靠同谓词：挂靠逻辑不变、只换查找范围；呈现拼接值不作查
	// 找键——不同拼接形态拼出同串〔如字面分隔与相邻占位项〕不等于同键）。
	for _, key := range groupOrder {
		g := groups[key]
		for _, mi := range g.mains {
			w := structureWork{
				Key:      "f:" + m.files[mi].RelPath,
				RuleID:   rule.ID,
				WorkType: s.WorkType,
				MainFile: m.files[mi].RelPath,
			}
			m.res.Works = append(m.res.Works, w)
			wi := len(m.res.Works) - 1
			m.workKeys[w.Key] = wi
			g.works = append(g.works, wi)
			m.workMembers[wi] = map[string][]string{mainRole: {m.files[mi].RelPath}}
			m.claimed[mi] = true
			m.fileAttachMain(mi, w.Key, mainRole)
			putTrack(mi, mainRole, mainIdx)
		}
		m.workValues[key] = append(m.workValues[key], g.works...)
	}
	// 其余轨按标识值挂到同组作品（轨在声明序内先到先得——一文件一轨角色）；
	// 组缺席的命中记入未成件候选（说明文件不进本候选——决策25 未成件注记不
	// 涉及说明文件）。主文件轨在本规则内独占：主文件命中不再参与其余轨。
	takenRole := make([]bool, len(m.files))
	otherKeyFiles := make(map[string]map[int]bool)
	var otherKeyOrder []string
	recordOther := func(key string, i int) {
		set, ok := otherKeyFiles[key]
		if !ok {
			set = make(map[int]bool)
			otherKeyFiles[key] = set
			otherKeyOrder = append(otherKeyOrder, key)
		}
		set[i] = true
	}
	for t := range tracks {
		if t == mainIdx || tracks[t].pattern == nil {
			continue
		}
		role := tracks[t].decl.Role
		for i := range m.files {
			if m.claimed[i] || takenRole[i] || trackCtx[i][t] == nil {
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
				recordOther(key, i)
				continue
			}
			takenRole[i] = true
			m.claimed[i] = true
			for _, wi := range g.works {
				m.workMembers[wi][role] = append(m.workMembers[wi][role], m.files[i].RelPath)
			}
			m.fileAttachMember(i, g.works, role)
			putTrack(i, role, t)
		}
	}
	// 命中登记入账（提取求值一步的取值基座——决策22；说明卡随决策25 退役，
	// 说明文件的命中登记在说明规则挂靠步）。
	m.hits.putWork(rule.ID, hitTrack)
	// 未成件标注：某标识值下只有非必含轨的命中、没有必含轨——没有作品，这些
	// 文件记「未成件：缺少 〈必含轨角色〉」（已成件的文件不标）。说明文件不再
	// 参与本注记（决策25——说明文件的命中与未挂由说明规则挂靠步处置，不落
	// 「未成件」）。
	for _, key := range otherKeyOrder {
		for i := range otherKeyFiles[key] {
			if m.claimed[i] || m.res.Files[i].UnformedReason != "" {
				continue
			}
			m.res.Files[i].UnformedRuleID = rule.ID
			m.res.Files[i].UnformedRole = mainRole
			m.res.Files[i].UnformedReason = structureUnformedPrefix + mainRole
		}
	}
	// 收尾：物化各作品的轨成员（规约序）、完整性（规约逐轨对照）与缩略图轨
	// 标记。说明文件（决策25）在说明规则挂靠步之后统一物化
	//（materializeNoteMembers）。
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

// applyNoteRule 一条说明规则的挂靠步（决策25·技术要点十「说明规则在全部作品
// 规则之后跑」）：逐说明项、逐文件求命中与标识值（取值面与资源轨同一语义——
// 占位词取本项命中行里的捕获、{所在目录} 取文件的直接父目录、字面原样拼接，
// 决策18），值等于任一已成立作品的标识值即挂到那（几）件作品上——查找范围=
// workValues 全表（跨规则、跨作品类型：一条说明规则可以同时挂到视频作品和图
// 片作品；等值谓词=标识并组键相等，与轨挂靠同一口径——挂靠逻辑不变、只换查
// 找范围）；标识为空或取不到即不挂（说明文件恒可选——决策18）；已被在先说明
// 规则认领的文件不再改挂（noteClaimed——多条说明规则争同一文件靠前者先；作
// 品规则认领的轨成员不受此限，双重身份分属两条规则照常）。挂上的文件记认领
// （m.claimed——不回落单文件作品）并入作品说明成员；未挂靠不记未成件注记（说
// 明规则不产出作品、不参与未成件）。noteSeq 为本规则说明项的来源序基位（说明
// 规则档案序×项声明序的赋序，收尾物化按此序）。
func (m *structureMatcher) applyNoteRule(rule *RuleEntry, noteSeqBase int) {
	s := rule.Structure
	noteFiles := make(map[int]bool)
	for n := range s.Notes {
		note := &s.Notes[n]
		if len(note.Rows) == 0 {
			continue
		}
		p, err := CompileRuleConditions(note.Rows)
		if err != nil {
			continue // 行编译失败整项不参与（宁缺勿错，与载入校验双保险）
		}
		seq := noteSeqBase + n
		for i := range m.files {
			if m.noteClaimed[i] {
				continue
			}
			in := structureMatchInputOf(m.surface, m.files[i])
			ctx := &ParseContext{DirNames: m.files[i].DirNames, Depth: len(m.files[i].DirNames)}
			if !p.Evaluate(in, m.lib, ctx) {
				continue
			}
			key, _, ok := structureIdentityValue(note.Identity, ctx, note.Rows, &m.files[i])
			if !ok {
				continue // 标识为空（可空——决策18）或取不到：不挂、不认领
			}
			wiList := m.workValues[key]
			if len(wiList) == 0 {
				continue // 值不落在任何已成立作品上：不挂、不记未成件（决策25）
			}
			m.noteClaimed[i] = true
			m.claimed[i] = true
			noteFiles[i] = true
			for _, wi := range wiList {
				set := m.noteMembers[wi]
				if set == nil {
					set = make(map[int][]string)
					m.noteMembers[wi] = set
				}
				set[seq] = append(set[seq], m.files[i].RelPath)
			}
			m.fileAttachMember(i, wiList, "")
			m.noteSources[seq] = structureNoteMembers{Name: note.Name, Content: note.Content, RuleID: rule.ID}
		}
	}
	// 命中登记入账（命中件集投影的基座——说明规则没有提取动作，登记面只供
	// structureRuleHitFileSets 取件集）。
	m.hits.putNote(rule.ID, noteFiles)
}

// materializeNoteMembers 说明成员的收尾物化（决策25）：各作品的说明文件按说
// 明项来源序（说明规则档案序×项声明序）落进作品清单条目（声明面名+内容去向
// 随成员携带）；只有挂靠文件的说明项入列。
func (m *structureMatcher) materializeNoteMembers() {
	for wi := range m.res.Works {
		set := m.noteMembers[wi]
		if len(set) == 0 {
			continue
		}
		seqs := make([]int, 0, len(set))
		for seq := range set {
			seqs = append(seqs, seq)
		}
		sort.Ints(seqs)
		w := &m.res.Works[wi]
		for _, seq := range seqs {
			files := set[seq]
			if len(files) == 0 {
				continue
			}
			src := m.noteSources[seq]
			w.Notes = append(w.Notes, structureNoteMembers{Name: src.Name, Files: files, Content: src.Content, RuleID: src.RuleID})
		}
	}
}

// applySingleFileScope 单文件作品段：没被任何规则认领且扩展名在单文件作品范围
// 表内的文件各自成单文件作品（类型与主角色取自范围表）；范围外文件不在此成件
// （行注记维持不在导入范围）。
func (m *structureMatcher) applySingleFileScope() {
	for i := range m.files {
		if m.claimed[i] {
			continue
		}
		row, ok := singleFileScopeOfName(m.files[i].FileName)
		if !ok {
			continue
		}
		w := structureWork{
			Key:      "f:" + m.files[i].RelPath,
			WorkType: row.resourceType,
			MainFile: m.files[i].RelPath,
			Tracks:   []structureTrackMembers{{Role: row.mainRole, Files: []string{m.files[i].RelPath}}},
		}
		m.res.Works = append(m.res.Works, w)
		m.workKeys[w.Key] = len(m.res.Works) - 1
		m.claimed[i] = true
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

// applyWorksetRule 一条作品集规则的求值：候选是一切作品，以成员作品的主文件
// 求成员条件（成员条件组按声明序求值，首个命中且归集依据取值可得（非空）的
// 组承载取值面——命中但取值不可得时换下一组）；按所选归集依据取值（决策20
// 三选一；seqKey 档键按成套范围两档——缺省同目录内成套键=目录键加序列各段、
// 跨目录成套键=序列各段，决策24），值相同且至少一件即成集（组按成员首见序）；
// 集名在组内每个成员上按占位词组合求值，全组取得到且相同才采用，否则集名=该
// 组的归集依据取值并记兜底（集名来自兜底）；归入后集归属以规则为准——已被在
// 先作品集规则归属的作品不再改判（先到先得）。
func (m *structureMatcher) applyWorksetRule(rule *RuleEntry, taken map[string]bool) {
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
		return
	}
	type candidate struct {
		workIdx int
		file    int
		group   int
		ctx     *ParseContext
		rows    []CondxRow
	}
	var setOrder []string
	candsByKey := make(map[string][]candidate)
	valueByKey := make(map[string]string)
	for wi := range m.res.Works {
		w := &m.res.Works[wi]
		if taken[w.Key] {
			continue
		}
		fi, ok := m.fileIdx[w.MainFile]
		if !ok {
			continue
		}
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
			if _, seen := candsByKey[key]; !seen {
				setOrder = append(setOrder, key)
			}
			candsByKey[key] = append(candsByKey[key], candidate{workIdx: wi, file: fi, group: members[mi].ordinal, ctx: ctx, rows: members[mi].rows})
			valueByKey[key] = value
			break // 一作品一组：首个命中的成员条件组承载取值面
		}
	}
	// 按卡命中登记面（决策22·提取求值一步的取值基座）：成员作品主文件的
	// 首个命中成员条件卡（一作品一组先到先得，登记面同口径）。
	wh := &structureWorksetHits{member: make(map[int]structureCardHit), group: make(map[int]int)}
	for _, key := range setOrder {
		cands := candsByKey[key]
		set := structureWorkset{RuleID: rule.ID, IdentityValue: valueByKey[key]}
		nameOK := len(cands) > 0
		var nameValue string
		for ci := range cands {
			v, ok := structureComposeDisplay(s.Name, cands[ci].ctx, cands[ci].rows)
			// 取不到或取到空串（拼接项捕获空段的防御形态）都不作集名，照走兜底。
			if !ok || v == "" {
				nameOK = false
				break
			}
			if ci == 0 {
				nameValue = v
			} else if v != nameValue {
				nameOK = false
				break
			}
		}
		if nameOK {
			set.Name = nameValue
		} else {
			// 集名取不到或组内不一致：集照常成立，集名=该组的归集依据取值，
			// 并记「集名来自兜底」（解析视图注明「集名取自作品集标识」）。
			set.Name = set.IdentityValue
			set.NameFromFallback = true
		}
		for ci := range cands {
			w := &m.res.Works[cands[ci].workIdx]
			set.MemberWorkKeys = append(set.MemberWorkKeys, w.Key)
			taken[w.Key] = true
			// 按卡命中登记（决策22·提取求值一步的取值基座）：成员作品主文件
			// 的首个命中成员条件卡（组序=落档序，memberGroup 引用键）。
			wh.member[cands[ci].file] = structureCardHit{ctx: cands[ci].ctx, rows: cands[ci].rows}
			wh.group[cands[ci].file] = cands[ci].group
		}
		m.res.Worksets = append(m.res.Worksets, set)
	}
	m.hits.putWorkset(rule.ID, wh)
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

// structureRuleHitFileSets 结构规则命中件集的纯函数投影（决策23 预览命中数的
// 口径基座，与规则管理页 structureRuleHitCounts 同口径——识别快照面的同构实
// 现，两处共同锚定「草稿预览命中数=保存后重识别」）：作品规则=其名下各作品
// 的成员文件（主文件+轨成员）去重件集 ∪ 未成件注记指向本规则的行；作品集规
// 则=各集成员作品的主文件件集（成员条件以作品主文件求值）；说明规则（决策25
// ）=其名下各说明项挂靠的说明文件去重件集。单文件作品（RuleID 空）不计。返
// 回 规则 ID → 相对路径件集（恒非 nil 条目）。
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
		// 说明文件不归属作品规则（决策25——说明成员来自说明规则，其命中件集
		// 走说明规则登记面，见下方 hits.note）。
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
	for i := range res.Files {
		add(res.Files[i].UnformedRuleID, res.Files[i].RelPath)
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
