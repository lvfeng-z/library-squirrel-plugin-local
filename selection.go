// 资源选择域：从识别全景快照推导可选作品与集结构（最小选择粒度=作品；作品
// 清单为唯一来源——每件作品按主文件+各轨成员+说明文件并成一件，说明成员只供
// 内容不进创建链；集=作品集清单的集（规则+标识值）与序列群集兜底），
// 承载选择集的持久化校验、创建编排动作（异步化：创建前目录级 mtime 对账〔逐
// 文件存在性核对已并入 verify 哈希循环，见 hashWorkFilesAllOrNothing〕→ 一次
// CreateTask 走 Create 过滤产出分支 → 选择集清理，均移独立 goroutine；进度与
// 终态经 createProgress/createDone 事件推送）与会话模式任务产出的目录含义链
// 构造（取快照回放结论，不触发目录问答）。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// —— 作品键 ——

// 作品键前缀：保证键非空且与裸相对路径可区分。单文件作品键=前缀+该文件相对
// 路径；聚合作品键=前缀+主导文件相对路径（键前缀维持单一，前端作品索引按成员
// 循环天然兼容）。序列群成员与落单文件同形，差别仅在是否属集。
const workKeyPrefixFile = "f:"

// 作品呈现状态词汇（状态过滤与置灰判定用；worst-of-files 口径）。
const (
	workStateIdentified = "identified" // 全部文件已识别且无待裁决
	workStateClueful    = "clueful"    // 含有价值未识别文件
	workStatePlain      = "plain"      // 含无线索未识别文件
	workStatePending    = "pending"    // 含待裁决文件（未定论，不可选）
	workStateIgnored    = "ignored"    // 全部文件已忽略
)

// workSetKey 序列群集（兜底形态）键：目录键 + NUL + 分组键（目录键为 '/' 路径
// 不含 NUL，连接无歧义）。
func workSetKey(dirRelKey, groupKey string) string {
	return dirRelKey + "\x00" + groupKey
}

// structWorksetKey 作品集清单条目的集键：规则 ID + 标识值共同标识一个集（同规
// 则同标识值=同一集；集名可来自兜底不参与集身份）。NUL 前缀与 workSetKey 的
// 「目录键+NUL+群组键」形态不相交（目录键为 '/' 路径不含 NUL），两类集键不会
// 误并为同一集。
func structWorksetKey(ws *SnapStructWorkset) string {
	return "\x00set\x00" + ws.RuleID + "\x00" + ws.IdentityValue
}

// SelectableWork 可选作品：选择的最小粒度。作品清单条目的选择域投影——单文件
// 作品（范围表作品与仅主文件成件的规则作品）Files 恒一条；多文件作品（各轨成
// 员+说明文件）Files 多成员、首位=主文件，作品级结论〔集归属/呈现态〕按主文件
// 结论取值。说明成员随作品联动计入 CompanionCount（内容只供、不进创建链哈希
// 面）。
type SelectableWork struct {
	// WorkID 作品键（workKeyPrefixFile + 主文件相对路径——作品清单条目键同形）。
	WorkID string `json:"workId"`
	// DirRelKey 所属目录键（'/' 路径，库根直下为空串；多文件作品=主文件目录键）。
	DirRelKey string `json:"dirRelKey"`
	// Files 作品全部成员的相对路径（首位恒=主文件，轨成员按轨序接续，说明成员
	// 殿后；说明成员随作品联动，亦在清单内）。
	Files []string `json:"files"`
	// CompanionCount 说明成员数（说明文件不进创建链哈希面——「含说明 N」「另有
	// 说明文件 N」类文案由前端按本位与 Files 数派生）。无说明成员的作品零值省略。
	CompanionCount int `json:"companionCount,omitempty"`
	// SetKey 所属集键（作品集清单的集与序列群集非空；不成集的作品空）。
	SetKey string `json:"setKey,omitempty"`
	// Selectable 可选=文件已识别且无待裁决（未识别与待裁决均不可选——
	// 任务数据=识别结论的闭环保持完整）。
	Selectable bool `json:"selectable"`
	// State 呈现状态（状态过滤与置灰用，单文件口径）。
	State string `json:"state"`
}

// WorkSetView 集的呈现视图：作品集清单的集（规则+标识值，集名带「来自兜底」
// 标记）与序列群集兜底（目录+文件行群组键）同构——成员作品键按集内序排列。
type WorkSetView struct {
	// SetKey 集键；DirRelKey 所在目录键（跨目录集取首成员目录键）；
	// Key 呈现键（作品集清单的集=集名，序列群集=分组键/公共前缀）。
	SetKey    string `json:"setKey"`
	DirRelKey string `json:"dirRelKey"`
	Key       string `json:"key"`
	// NameFromFallback 标记集名来自兜底（组内占位词取不到或不一致，集名=该组
	// 的作品集标识取值——解析视图据此注明「集名取自作品集标识」）。序列群集
	// 不带本标记。
	NameFromFallback bool `json:"nameFromFallback,omitempty"`
	// Members 成员作品键（集内序）。
	Members []string `json:"members"`
}

// WorkDomain 识别快照推导的选择域：全部作品与集，及按作品键的索引。
type WorkDomain struct {
	// Works 全部作品（快照文件序=目录主序的确定序）。
	Works []*SelectableWork `json:"works"`
	// Sets 全部集（目录与分组键字典序）。
	Sets []*WorkSetView `json:"sets"`
	// byWork 作品键索引（非序列化）。
	byWork map[string]*SelectableWork
}

// Work 按作品键取作品（未命中 nil）。
func (d *WorkDomain) Work(workID string) *SelectableWork {
	if d == nil {
		return nil
	}
	return d.byWork[workID]
}

// ResolveAll 批量按作品键取作品；未命中的键收集于 missing（快照重识别后选择集
// 悬空项的呈现依据）。
func (d *WorkDomain) ResolveAll(workIDs []string) (works []*SelectableWork, missing []string) {
	if d == nil {
		return nil, append([]string(nil), workIDs...)
	}
	for _, id := range workIDs {
		if work := d.byWork[id]; work != nil {
			works = append(works, work)
			continue
		}
		missing = append(missing, id)
	}
	return works, missing
}

// workVitality 作品的可选性与呈现状态（worst-of-files：任一文件未识别/待裁决
// 即拉低整体；全部文件已忽略呈现 ignored 态）。
func workVitality(fileByPath map[string]*SnapFile, ignored map[string]bool, files []string) (selectable bool, state string) {
	allIgnored := true
	hasPending, hasPlain, hasClueful := false, false, false
	for _, rel := range files {
		rec := fileByPath[rel]
		if rec == nil {
			// 快照无此文件记录（游标异常形态）：按不可选的无线索处理
			hasPlain = true
			allIgnored = false
			continue
		}
		if len(rec.PendingDims) > 0 {
			hasPending = true
		}
		switch rec.State {
		case snapStateIdentified:
			// 已识别文件不拉低作品呈现态
		case snapStateClueful:
			hasClueful = true
		default:
			hasPlain = true
		}
		if !ignored[rel] {
			allIgnored = false
		}
	}
	switch {
	case allIgnored:
		return false, workStateIgnored
	case hasPending:
		return false, workStatePending
	case hasPlain:
		return false, workStatePlain
	case hasClueful:
		return false, workStateClueful
	default:
		return true, workStateIdentified
	}
}

// DeriveWorkDomain 从识别全景快照推导选择域：作品清单（快照 Works 分节）为
// 唯一来源——每件作品按主文件+各轨成员+说明文件并成一件（说明成员计
// CompanionCount，不进创建链的哈希面）；范围外文件不在作品清单内，天然不出
// 现在选择域（不可选）。集归属改读作品集清单（快照 Worksets 分节）：成员作品
// 按「规则+标识值」识别一个集（集可跨目录，集名与「来自兜底」标记随集视图携
// 带）；不在任何作品集的作品，主文件带群组键的按「目录+分组键」归集为既有序
// 列群集兜底——集归属以作品集规则为准、序列群集退居其次（方案·场景8）。
//
// 集内序：作品集清单的集取群卡身份序（buildGroupSeqIndex 口径：群卡反查为主、
// 文件行群组序兜底），无群卡身份的成员按清单成员序稳定殿后；序列群集按快照
// GroupSeq。集视图以作品为成员（多文件作品整体入集、整件为一成员）。
//
// ignored 为会话已忽略项（相对路径集合，呈现态用；忽略不剥夺可选性——已识别
// 的忽略项仍可被显式选为任务）。可选性/呈现态只看主文件（worst-of-files 的
// 单文件口径：说明成员与伴随轨不拉低作品，否则纯轨道伴随恒 plain、多文件
// 作品结构性不可选）。
func DeriveWorkDomain(snap *RecognitionSnapshot, ignored map[string]bool) *WorkDomain {
	domain := &WorkDomain{byWork: make(map[string]*SelectableWork), Works: []*SelectableWork{}, Sets: []*WorkSetView{}}
	if snap == nil {
		return domain
	}
	fileByPath := make(map[string]*SnapFile, len(snap.Files))
	for i := range snap.Files {
		fileByPath[snap.Files[i].RelPath] = &snap.Files[i]
	}
	// 作品清单 → 选择域作品：主文件居 Files 首位（作品级结论=主文件结论——
	// 目录键、可选性都按其取值），轨成员按轨序接续，说明成员殿后并计数
	//（双身份成员〔既落轨又供说明〕只按轨入列一次）。
	for i := range snap.Works {
		w := &snap.Works[i]
		main := fileByPath[w.MainFile]
		if main == nil {
			continue // 快照缺主文件记录（游标异常形态）：跳过不呈现
		}
		files := []string{w.MainFile}
		seen := map[string]bool{w.MainFile: true}
		companion := 0
		for _, t := range w.Tracks {
			for _, rel := range t.Files {
				if seen[rel] {
					continue
				}
				seen[rel] = true
				files = append(files, rel)
			}
		}
		for _, n := range w.Notes {
			for _, rel := range n.Files {
				if seen[rel] {
					continue
				}
				seen[rel] = true
				companion++
				files = append(files, rel)
			}
		}
		work := &SelectableWork{
			WorkID:         w.Key,
			DirRelKey:      main.DirRelKey,
			Files:          files,
			CompanionCount: companion,
		}
		domain.Works = append(domain.Works, work)
		domain.byWork[work.WorkID] = work
	}
	// 作品集清单 → 集：成员作品按集键归集（集键=规则 ID+标识值；集名与「来自
	// 兜底」标记取首成员出现时的集条目值——同一集条目内恒同值）。
	setMembers := make(map[string][]*SelectableWork)
	setDirs := make(map[string]string)
	setDisplay := make(map[string]string)
	setFallback := make(map[string]bool)
	setFromRule := make(map[string]bool)
	for i := range snap.Worksets {
		ws := &snap.Worksets[i]
		setKey := structWorksetKey(ws)
		first := true
		for _, wk := range ws.MemberWorkKeys {
			work := domain.byWork[wk]
			if work == nil {
				continue // 成员作品缺位（游标异常形态）：跳过该成员
			}
			work.SetKey = setKey
			setMembers[setKey] = append(setMembers[setKey], work)
			if first {
				setDirs[setKey] = work.DirRelKey
				setDisplay[setKey] = ws.Name
				setFallback[setKey] = ws.NameFromFallback
				first = false
			}
		}
		if first {
			continue // 成员全部缺位（异常形态）：空集不呈现
		}
		setFromRule[setKey] = true
	}
	// 序列群集兜底：不在任何作品集的作品，主文件带群组键的按「目录+分组键」
	// 归集（集归属以作品集规则为准，序列群集退居其次）。
	for _, work := range domain.Works {
		if work.SetKey != "" {
			continue
		}
		main := fileByPath[work.Files[0]]
		if main == nil || main.GroupKey == "" {
			continue
		}
		setKey := workSetKey(main.DirRelKey, main.GroupKey)
		work.SetKey = setKey
		setMembers[setKey] = append(setMembers[setKey], work)
		if _, seen := setDirs[setKey]; !seen {
			setDirs[setKey] = main.DirRelKey
			setDisplay[setKey] = main.GroupKey
		}
	}
	// 可选性/呈现态：只看主文件（Files 首位）。
	for _, work := range domain.Works {
		work.Selectable, work.State = workVitality(fileByPath, ignored, work.Files[:1])
	}
	// 集视图：集间按集键字典序；集内序按上文口径。
	groupSeq := buildGroupSeqIndex(snap)
	for _, setKey := range sortedKeys(setMembers) {
		members := setMembers[setKey]
		if setFromRule[setKey] {
			// 作品集清单的集：有群卡身份的成员按群卡序（群卡反查优先、文件行
			// 群组序兜底）；无群卡身份的成员保持清单成员序（稳定排序比较器只
			// 对成序成员生效，其余按原序殿后）。
			sort.SliceStable(members, func(i, j int) bool {
				gi, oki := groupSeq[members[i].Files[0]]
				gj, okj := groupSeq[members[j].Files[0]]
				if !oki || !okj {
					return false
				}
				return seqMemberLess(gi.seq, gi.seqText, gj.seq, gj.seqText)
			})
		} else {
			sort.SliceStable(members, func(i, j int) bool {
				return fileByPath[members[i].Files[0]].GroupSeq < fileByPath[members[j].Files[0]].GroupSeq
			})
		}
		ids := make([]string, 0, len(members))
		for _, member := range members {
			ids = append(ids, member.WorkID)
		}
		domain.Sets = append(domain.Sets, &WorkSetView{
			SetKey: setKey, DirRelKey: setDirs[setKey], Key: setDisplay[setKey],
			NameFromFallback: setFallback[setKey], Members: ids,
		})
	}
	return domain
}

// domainViewOf 选择域的前端投影：条目成员数组按预览上限截断——作品的轨道
// （Files）与集的成员作品键（Members）截前 panoramaMemberPreviewLimit 个（浅拷贝
// 条目，不动推导域本体；getPanorama domain 分节分页按同一截断逐条投影，语义
// 守卫=逐页拼接与本全量投影逐条全等，两侧同截断）。截断仅出线层：创建/守卫链
// 等服务端动作仍消费全量域（workDomainOf），选择/创建按作品键寻址不受影响。
func domainViewOf(domain *WorkDomain) *WorkDomain {
	if domain == nil {
		return nil
	}
	view := &WorkDomain{
		Works: make([]*SelectableWork, len(domain.Works)),
		Sets:  make([]*WorkSetView, len(domain.Sets)),
	}
	for i, w := range domain.Works {
		cw := *w
		cw.Files = previewWireMembers(cw.Files)
		view.Works[i] = &cw
	}
	for i, s := range domain.Sets {
		cs := *s
		cs.Members = previewWireMembers(cs.Members)
		view.Sets[i] = &cs
	}
	return view
}

// ignoredSetOf 会话忽略项 → 相对路径集合。
func ignoredSetOf(sess *WorkbenchSession) map[string]bool {
	ignored := make(map[string]bool, len(sess.Ignored))
	for _, rel := range sess.Ignored {
		ignored[rel] = true
	}
	return ignored
}

// —— 冲突裁决与创建资格域（识别清单/选择索引/裁决按候选稳定键寻址）——

// WorkbenchArbitration 冲突组裁决记录：保留候选与裁决时点的组内候选集。候选集
// 随裁决落会话——重识别后的沿用判定需要「组是否变化」的对照面（组身份键同而
// 候选集漂移〔新增/删除〕即重新待裁），只记保留候选无法检出成员漂移。
type WorkbenchArbitration struct {
	// KeptWork 保留候选的作品稳定键（该组仅此件可创建）。
	KeptWork string `json:"keptWork"`
	// CandidateKeys 裁决时点的组内候选稳定键全集（快照冲突分节的组内序）。
	CandidateKeys []string `json:"candidateKeys"`
}

// conflictArbitrationFace 冲突裁决面：按快照冲突组分节与会话裁决推导各候选的
// 创建资格（选择写入、裁决动作、创建编排与过滤产出复核共用同一推导源——行为
// 不漂移）。资格口径：候选不在任何冲突组=可创建；在组内时仅当该组已有有效
// 裁决且保留候选=本件才可创建（裁决未提交时组内候选均不可创建）。
type conflictArbitrationFace struct {
	// keptByGroup 有效裁决：组身份键 → 保留候选作品键（仅收组在册且保留候选
	// 仍属该组的条目；组消失或候选漂移的过期裁决不在此列）。
	keptByGroup map[string]string
	// groupOf 候选作品键 → 所属冲突组（组内成员寻址；无组候选缺席）。
	groupOf map[string]*SnapStructConflict
}

// conflictArbitrationFaceOf 冲突裁决面推导（snap.Conflicts 为组事实，arbitrations
// 为会话裁决；两者可为零值——无冲突库恒放行）。
func conflictArbitrationFaceOf(snap *RecognitionSnapshot, arbitrations map[string]WorkbenchArbitration) *conflictArbitrationFace {
	face := &conflictArbitrationFace{
		keptByGroup: map[string]string{},
		groupOf:     map[string]*SnapStructConflict{},
	}
	if snap == nil {
		return face
	}
	for i := range snap.Conflicts {
		c := &snap.Conflicts[i]
		for _, key := range c.CandidateKeys {
			face.groupOf[key] = c
		}
		if arb, ok := arbitrations[c.IdentityKey]; ok && slicesContains(c.CandidateKeys, arb.KeptWork) {
			face.keptByGroup[c.IdentityKey] = arb.KeptWork
		}
	}
	return face
}

// creatable 候选的冲突侧创建资格（文件 vitality 的可选性另行按 Selectable 判定）。
func (f *conflictArbitrationFace) creatable(workKey string) bool {
	c, ok := f.groupOf[workKey]
	if !ok {
		return true
	}
	return f.keptByGroup[c.IdentityKey] == workKey
}

// arbitrated 组是否已有有效裁决（保留候选在组内）。
func (f *conflictArbitrationFace) arbitrated(c *SnapStructConflict) bool {
	_, ok := f.keptByGroup[c.IdentityKey]
	return ok
}

// slicesContains 稳定键清单的成员判定（候选组内寻址的小面，避免为单点引入
// slices 依赖漂移）。
func slicesContains(keys []string, want string) bool {
	for _, key := range keys {
		if key == want {
			return true
		}
	}
	return false
}

// reconcileArbitrations 重识别后的裁决对账：组身份键不变且候选集与裁决时点
// 等值、保留候选仍属组，三者齐备才沿用；其余丢弃（候选新增、删除或身份改变=
// 重新待裁；只剩一件候选=冲突自然解除，组已不在冲突分节）。候选集比较按键集
// 等值（组内序随作品清单序漂移不构成组变化——规则重排不改候选成员）。返回
// 沿用后的裁决表（无沿用条目返回 nil）。
func reconcileArbitrations(arbitrations map[string]WorkbenchArbitration, conflicts []SnapStructConflict) map[string]WorkbenchArbitration {
	if len(arbitrations) == 0 {
		return nil
	}
	groups := make(map[string]*SnapStructConflict, len(conflicts))
	for i := range conflicts {
		groups[conflicts[i].IdentityKey] = &conflicts[i]
	}
	var kept map[string]WorkbenchArbitration
	for identityKey, arb := range arbitrations {
		c := groups[identityKey]
		if c == nil || !slicesContains(c.CandidateKeys, arb.KeptWork) || !sameCandidateSet(arb.CandidateKeys, c.CandidateKeys) {
			continue
		}
		if kept == nil {
			kept = make(map[string]WorkbenchArbitration, len(arbitrations))
		}
		kept[identityKey] = arb
	}
	return kept
}

// migrateConflictArbitrations 仅在新旧两组的候选集合完全一致且唯一对应时迁移裁决。
func migrateConflictArbitrations(arbitrations map[string]WorkbenchArbitration, oldGroups, newGroups []SnapStructConflict) map[string]WorkbenchArbitration {
	if len(arbitrations) == 0 {
		return nil
	}
	oldIndex := indexConflictCandidateSets(oldGroups)
	newIndex := indexConflictCandidateSets(newGroups)
	var migrated map[string]WorkbenchArbitration
	for signature, old := range oldIndex {
		next := newIndex[signature]
		if old == nil || next == nil {
			continue
		}
		arb, ok := arbitrations[old.IdentityKey]
		if !ok || !slicesContains(old.CandidateKeys, arb.KeptWork) || !sameCandidateSet(arb.CandidateKeys, old.CandidateKeys) {
			continue
		}
		if migrated == nil {
			migrated = make(map[string]WorkbenchArbitration)
		}
		migrated[next.IdentityKey] = arb
	}
	return migrated
}

// indexConflictCandidateSets 以排序后的候选键编码索引冲突组，有歧义的集合以 nil 标记。
func indexConflictCandidateSets(groups []SnapStructConflict) map[string]*SnapStructConflict {
	index := make(map[string]*SnapStructConflict, len(groups))
	identities := make(map[string]int, len(groups))
	for _, group := range groups {
		identities[group.IdentityKey]++
	}
	for i := range groups {
		group := &groups[i]
		keys := slices.Clone(group.CandidateKeys)
		slices.Sort(keys)
		signature, _ := json.Marshal(keys)
		key := string(signature)
		if _, exists := index[key]; exists || identities[group.IdentityKey] != 1 {
			index[key] = nil
		} else {
			index[key] = group
		}
	}
	return index
}

// sameCandidateSet 候选集等值判定（序不敏感）：裁决时点候选集与当前组候选集
// 逐键等值（重复键不存在——组内候选按作品清单序收集，键唯一）。
func sameCandidateSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, key := range a {
		set[key] = true
	}
	for _, key := range b {
		if !set[key] {
			return false
		}
		delete(set, key)
	}
	return true
}

// reviewSelectedConflicts 创建前的冲突与裁决复核（改选与过期勾选的后端复核点）：
// 按最新快照冲突组与会话裁决对所选作品逐件重查，产出可创建子集与未裁决提示。
// 未裁决组=该组无有效裁决且至少含一件所选作品——提示数据面（冲突组清单与将
// 跳过的作品）供「取消创建/跳过有冲突组」确认；已裁决组的非保留候选属过期
// 勾选，直接从可创建子集覆盖（不进提示）。组序=快照冲突分节序、跳过清单按
// 作品键稳定序。
type createConflictReview struct {
	// creatable 复核后可创建的所选作品子集（入参序）。
	creatable []*SelectableWork
	// prompt 未裁决提示数据面（无未裁决组=nil——直接按可创建子集放行）。
	prompt *createConflictPrompt
}

func reviewSelectedConflicts(snap *RecognitionSnapshot, arbitrations map[string]WorkbenchArbitration, works []*SelectableWork) createConflictReview {
	face := conflictArbitrationFaceOf(snap, arbitrations)
	review := createConflictReview{creatable: make([]*SelectableWork, 0, len(works))}
	selectedInGroup := map[string]bool{}
	for _, w := range works {
		if c, ok := face.groupOf[w.WorkID]; ok && !face.arbitrated(c) {
			selectedInGroup[c.IdentityKey] = true
		}
	}
	var prompt *createConflictPrompt
	if len(selectedInGroup) > 0 {
		prompt = &createConflictPrompt{}
		if snap != nil {
			for i := range snap.Conflicts {
				c := &snap.Conflicts[i]
				if !selectedInGroup[c.IdentityKey] {
					continue
				}
				view := workbenchConflictGroupView{IdentityKey: c.IdentityKey}
				for _, key := range c.CandidateKeys {
					cv := workbenchConflictCandidateView{WorkKey: key}
					if w := domainWorkByKey(works, key); w != nil && len(w.Files) > 0 {
						cv.MainFile = w.Files[0]
					}
					cv.RuleID = structRuleIDOf(snap, key)
					view.Candidates = append(view.Candidates, cv)
				}
				prompt.Groups = append(prompt.Groups, view)
			}
		}
	}
	for _, w := range works {
		if !face.creatable(w.WorkID) {
			if c, ok := face.groupOf[w.WorkID]; ok && !face.arbitrated(c) && prompt != nil {
				prompt.Skipped = append(prompt.Skipped, w.WorkID)
			}
			continue
		}
		review.creatable = append(review.creatable, w)
	}
	if prompt != nil {
		sort.Strings(prompt.Skipped)
	}
	review.prompt = prompt
	return review
}

// domainWorkByKey 按作品键从所选作品集中取作品（提示数据面的主文件呈现名）。
func domainWorkByKey(works []*SelectableWork, key string) *SelectableWork {
	for _, w := range works {
		if w.WorkID == key {
			return w
		}
	}
	return nil
}

// structRuleIDOf 候选键的规则 ID（快照作品清单反查；单文件候选=空串）。
func structRuleIDOf(snap *RecognitionSnapshot, workKey string) string {
	if snap == nil {
		return ""
	}
	for i := range snap.Works {
		if snap.Works[i].Key == workKey {
			return snap.Works[i].RuleID
		}
	}
	return ""
}

// createConflictPrompt 创建前未裁决冲突的提示数据面（后端动作+数据面，弹窗呈现
// 归阶段3）：涉及的冲突组（组内候选各带寻址键与呈现信息）及按当前选择将被跳过
// 的作品键。「取消创建」=前端不再发起（本提示应答时未置发起标记，零任务零
// 残留）；「跳过有冲突组」=以 skipConflicts 载荷重发 createTasks，仅可创建子集
// 产出任务（跳过不写入裁决）。
type createConflictPrompt struct {
	// Groups 涉及的未裁决冲突组（快照冲突分节序）。
	Groups []workbenchConflictGroupView `json:"groups,omitempty"`
	// Skipped 将跳过的已选作品键（所选作品中因未裁决组不可创建者；作品键稳定序）。
	Skipped []string `json:"skipped,omitempty"`
}

// workbenchConflictGroupView 冲突组的提示呈现条目：身份键寻址 + 组内候选清单。
type workbenchConflictGroupView struct {
	IdentityKey string                           `json:"identityKey"`
	Candidates  []workbenchConflictCandidateView `json:"candidates"`
}

// workbenchConflictCandidateView 冲突候选的提示呈现条目：作品稳定键（裁决与
// 选择寻址）、主导文件相对路径与产出规则 ID（呈现拼接归阶段3）。
type workbenchConflictCandidateView struct {
	WorkKey  string `json:"workKey"`
	MainFile string `json:"mainFile"`
	RuleID   string `json:"ruleId,omitempty"`
}

// dirMeaningChains 快照目录树 → 各目录的层含义链（根至该目录逐层累积；根层深 0
// 无规则索引、不承载含义）。会话模式任务产出的元数据取本链（快照内规则回放
// 结论），不经目录分类问答——会话模式对 ClassifyDir 结构性零调用。
func dirMeaningChains(snap *RecognitionSnapshot) map[string][]PathMeaning {
	chains := make(map[string][]PathMeaning)
	if snap == nil {
		return chains
	}
	byKey := make(map[string]*SnapDir, len(snap.Dirs))
	for i := range snap.Dirs {
		byKey[snap.Dirs[i].RelKey] = &snap.Dirs[i]
	}
	var chainOf func(dirKey string) []PathMeaning
	chainOf = func(dirKey string) []PathMeaning {
		if cached, ok := chains[dirKey]; ok {
			return cached
		}
		var chain []PathMeaning
		if node := byKey[dirKey]; node != nil {
			if parentKey := dirRelKeyOf(dirKey); parentKey != dirKey {
				chain = append(chain, chainOf(parentKey)...)
			}
			chain = append(chain, node.Meanings...)
		}
		chains[dirKey] = chain
		return chain
	}
	for _, key := range sortedKeys(byKey) {
		chainOf(key)
	}
	return chains
}

// —— 选择集持久化（经会话管理器同点串行）——

// SetSelection 全量替换资源选择集（作品键集合）：逐键校验存在于当前选择域且
// 可选（未识别/待裁决的作品不可选）、冲突侧可创建（裁决未提交的冲突组候选与
// 已裁决组的非保留候选不可创建），键去重后按稳定序落库。作品为原子——
// 本接口只接受作品键（每件恰一文件）。
func (m *SessionManager) SetSelection(root string, workIDs []string) (*WorkbenchSession, error) {
	sess, err := m.cachedSession(root) // 只读校验前置读：共享只读实例
	if err != nil {
		return nil, err
	}
	if sess.Snapshot == nil {
		return nil, fmt.Errorf("该会话尚未完成全量识别，无选择域可选")
	}
	domain := DeriveWorkDomain(sess.Snapshot, ignoredSetOf(sess))
	face := conflictArbitrationFaceOf(sess.Snapshot, sess.Arbitrations)
	seen := make(map[string]bool, len(workIDs))
	ordered := make([]string, 0, len(workIDs))
	for _, id := range workIDs {
		work := domain.Work(id)
		if work == nil {
			return nil, fmt.Errorf("作品键 %q 不在当前识别全景的选择域内（识别结构可能已变化），请刷新后重选", id)
		}
		if !work.Selectable {
			return nil, fmt.Errorf("作品 %s 尚不可选（含未识别或待裁决文件，须先完成解析）", displayOfWork(work))
		}
		if !face.creatable(id) {
			return nil, fmt.Errorf("作品 %s 所在主导文件冲突组尚未裁决保留项（或保留项已改判他人），暂不可创建，请先完成冲突裁决", displayOfWork(work))
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	return m.mutateSession(root, func(sess *WorkbenchSession) error {
		sess.Selection = ordered
		return nil
	})
}

// ArbitrateConflict 冲突组裁决（逐组）：target=组身份键、keptWork=保留候选作品
// 稳定键。组须在当前快照冲突分节在册、保留候选须属组；写入后该组仅保留候选
// 可创建。改选语义（确认改选）：原保留候选失去创建资格，从当前勾选中移除；
// 新保留候选不由本动作代勾（由用户勾选）。取消改选=前端不发起本动作，原裁决
// 与勾选保持不变。
func (m *SessionManager) ArbitrateConflict(root, identityKey, keptWork string) (*WorkbenchSession, error) {
	sess, err := m.cachedSession(root)
	if err != nil {
		return nil, err
	}
	if sess.Snapshot == nil {
		return nil, fmt.Errorf("该会话尚未完成全量识别，无冲突组可裁决")
	}
	var group *SnapStructConflict
	for i := range sess.Snapshot.Conflicts {
		if sess.Snapshot.Conflicts[i].IdentityKey == identityKey {
			group = &sess.Snapshot.Conflicts[i]
			break
		}
	}
	if group == nil {
		return nil, fmt.Errorf("冲突组已不在当前识别全景内（识别结构可能已变化），请刷新后重试")
	}
	if !slicesContains(group.CandidateKeys, keptWork) {
		return nil, fmt.Errorf("保留候选不在该冲突组内（组内候选：%s）", strings.Join(group.CandidateKeys, "、"))
	}
	return m.mutateSession(root, func(sess *WorkbenchSession) error {
		if prev, ok := sess.Arbitrations[identityKey]; ok && prev.KeptWork != keptWork &&
			slicesContains(group.CandidateKeys, prev.KeptWork) {
			// 改选：原保留候选失去创建资格，从当前勾选中移除（新保留候选由用户勾选）
			kept := sess.Selection[:0]
			for _, id := range sess.Selection {
				if id != prev.KeptWork {
					kept = append(kept, id)
				}
			}
			sess.Selection = kept
		}
		if sess.Arbitrations == nil {
			sess.Arbitrations = make(map[string]WorkbenchArbitration, 1)
		}
		sess.Arbitrations[identityKey] = WorkbenchArbitration{KeptWork: keptWork, CandidateKeys: append([]string(nil), group.CandidateKeys...)}
		return nil
	})
}

// displayOfWork 作品的人话指称（告警与错误文案用）：指其主导文件相对路径
// （Files 首位；键形态含规则域前缀不直读——呈现取结构化成员，不按键反解）。
func displayOfWork(work *SelectableWork) string {
	main := work.WorkID
	if len(work.Files) > 0 {
		main = work.Files[0]
	}
	return fmt.Sprintf("「%s」", main)
}

// —— 创建前磁盘对账（守卫）——

// ReconcileSelectionDisk 选择集对磁盘现状复核（守卫链仅目录级）：所涉目录的
// mtime 与识别快照游标比对（识别后有新增/删除/移动即目录 mtime 漂移、阻断），
// 阻断文案提示重新识别受影响子树。目录键集=各作品成员文件所属目录（聚合作品
// 成员可跨目录，逐成员核对；单文件作品恒=作品自身目录键，与既有路径逐键等价）。
//
// 逐文件存在性核对已并入 verify 哈希循环（守卫链与会话瘦身四刀之四：全库
// 选择集 15 万级文件的守卫链串行 Stat 是 27.7s 的主要构成——文件级核对移至
// hashWorkFilesAllOrNothing 的 Stat，失败即整次创建中断、对账文案经中止原因
// 收流；守卫链只留目录级游标抽查，真实库约 6,210 目录，秒级）。
func ReconcileSelectionDisk(root string, snap *RecognitionSnapshot, works []*SelectableWork) error {
	fileByPath := make(map[string]*SnapFile)
	if snap != nil {
		for i := range snap.Files {
			fileByPath[snap.Files[i].RelPath] = &snap.Files[i]
		}
	}
	seenDir := make(map[string]bool, len(works))
	checkDir := func(dirRelKey string) error {
		if seenDir[dirRelKey] {
			return nil
		}
		seenDir[dirRelKey] = true
		want, ok := snap.DirMtimes[dirRelKey]
		if !ok {
			return nil
		}
		fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(dirRelKey)))
		if err != nil {
			return fmt.Errorf("磁盘对账未通过：所选目录 %s 不可访问，请重新识别后再创建", displayDirKey(dirRelKey))
		}
		if fi.ModTime().UnixNano() != want {
			return fmt.Errorf("磁盘对账未通过：目录 %s 在识别后有变动（新增、删除或移动过文件），请重新识别后再创建", displayDirKey(dirRelKey))
		}
		return nil
	}
	for _, work := range works {
		if len(work.Files) <= 1 {
			if err := checkDir(work.DirRelKey); err != nil {
				return err
			}
			continue
		}
		// 多成员作品：逐成员取目录键（快照记录缺席的成员回退作品目录键）。
		checked := 0
		for _, rel := range work.Files {
			dirRelKey := work.DirRelKey
			if f := fileByPath[rel]; f != nil {
				dirRelKey = f.DirRelKey
			}
			if err := checkDir(dirRelKey); err != nil {
				return err
			}
			checked++
		}
		if checked == 0 {
			if err := checkDir(work.DirRelKey); err != nil {
				return err
			}
		}
	}
	return nil
}

// displayDirKey 目录键的展示形态（库根直下显示为「库根」）。
func displayDirKey(dirRelKey string) string {
	if dirRelKey == "" {
		return "库根"
	}
	return dirRelKey
}

// —— 创建编排动作 ——

// defaultCreateTaskName 默认任务名：本地导入 · <库根名> · N 件作品（库根名=库根
// basename；N=选择集作品数）。前端名称确认对话框的预填与后端空名兜底共用本规则。
func defaultCreateTaskName(root string, workCount int) string {
	return fmt.Sprintf("本地导入 · %s · %d 件作品", filepath.Base(root), workCount)
}

// resolveCreateTaskName 任务名裁决：空白输入（空串/全空白）按默认名兜底，非空白
// 输入裁剪首尾空白后采用——编排侧（通知文案）与过滤产出侧（父行命名）共用本
// 函数，单一裁决点（两侧行为不漂移）。
func resolveCreateTaskName(taskName, root string, workCount int) string {
	if name := strings.TrimSpace(taskName); name != "" {
		return name
	}
	return defaultCreateTaskName(root, workCount)
}

// —— 创建编排与过滤产出之间的进程内传值 ——
//
// 宿主 CreateTask RPC 同步覆盖完整产出流（过滤产出分支的流式应答被宿主消费完才
// 返回），编排动作据此在调用前暂存任务名原文、调用后读取批次摘要——两侧值在 RPC
// 返回时均已就绪，无需跨请求持久化（传值槽不落会话存储，重启即弃）。

// stageCreateTaskName 暂存创建任务名原文（ApplyCreateTasks 在宿主 CreateTask 调
// 用前置入）并重置该库根的批次摘要槽（防上一次残留被本次编排误读）。
func (m *SessionManager) stageCreateTaskName(root, taskName string) {
	m.createCarryMu.Lock()
	defer m.createCarryMu.Unlock()
	if m.stagedTaskNames == nil {
		m.stagedTaskNames = make(map[string]string)
	}
	m.stagedTaskNames[root] = taskName
	delete(m.batchSummaries, root)
}

// takeStagedCreateTaskName 取出并清除暂存的创建任务名（过滤产出分支消费；缺席=
// 空串——直驱路径经 resolveCreateTaskName 按默认名兜底）。
func (m *SessionManager) takeStagedCreateTaskName(root string) string {
	m.createCarryMu.Lock()
	defer m.createCarryMu.Unlock()
	name := m.stagedTaskNames[root]
	delete(m.stagedTaskNames, root)
	return name
}

// recordCreateBatchSummary 记录一次过滤产出的批次摘要（emitSelectedWorks 产出
// 完成时回写）。
func (m *SessionManager) recordCreateBatchSummary(root string, summary createBatchSummary) {
	m.createCarryMu.Lock()
	defer m.createCarryMu.Unlock()
	if m.batchSummaries == nil {
		m.batchSummaries = make(map[string]createBatchSummary)
	}
	m.batchSummaries[root] = summary
}

// takeCreateBatchSummary 取出并清除批次摘要（编排动作在宿主 CreateTask 返回后
// 读取；缺席=零值——宿主桩直答等无产出路径无摘要，文案不追加归属附注）。
func (m *SessionManager) takeCreateBatchSummary(root string) createBatchSummary {
	m.createCarryMu.Lock()
	defer m.createCarryMu.Unlock()
	summary := m.batchSummaries[root]
	delete(m.batchSummaries, root)
	return summary
}

// createBatchSummary 一次工作台创建的批次摘要（emitSelectedWorks 产出完成
// 时记录、编排动作在宿主 CreateTask 返回后读取）：子行总数与非 local 子行的
// 归属分布供通知文案的归属附注，整件放弃计数与样本供放弃附注。
type createBatchSummary struct {
	// total 产出的子行总数。
	total int
	// nonLocalBySite 非 local 子行的归属分布（站点展示名→件数，站点按首见序）。
	nonLocalBySite []siteFileCount
	// dropped 整件放弃的件数（聚合作品成员对账失败——任一成员缺失/哈希不可读，
	// 放弃半径=作品级；单文件作品的哈希失败同计）；dropSample 首件样本的呈现名
	//（相对路径），通知文案「放弃 N 件」的数据面。
	dropped    int
	dropSample string
}

// siteFileCount 单站点的非 local 子行计数（批次内归属同一真实域站点的子行数）。
type siteFileCount struct {
	siteName string
	files    int
}

// addNonLocal 记录一件非 local 子行的归属站点（按展示名归并计数）。
func (s *createBatchSummary) addNonLocal(siteName string) {
	for i := range s.nonLocalBySite {
		if s.nonLocalBySite[i].siteName == siteName {
			s.nonLocalBySite[i].files++
			return
		}
	}
	s.nonLocalBySite = append(s.nonLocalBySite, siteFileCount{siteName: siteName, files: 1})
}

// —— 已随 createTasks 异步化（大载荷分页方案·设计 C）退役删除：原 CreateTasksOutcome
//（编排动作的同步返回结构）随编排动作改为立即应答 started 而删除，创建结论经
// createDone 事件推送（runCreateTasks）。

// buildCreateTasksMessage 创建完成的通知文案（剧本帧6）：已创建任务「名」：N 件
// 作品，共 M 个子任务，用时 X 分钟；批次含非 local 归属子行时按归属分布追加
// 「其中 n 件归属 站点名」（逐站点一段、顿号连写）。文案按归属分布组织，与父行
// 形态正交（归属附注分支不随父行分组形态变化）。
func buildCreateTasksMessage(taskName string, works, tasks int, elapsed time.Duration, summary createBatchSummary) string {
	message := fmt.Sprintf("已创建任务「%s」：%d 件作品，共 %d 个子任务，%s", taskName, works, tasks, formatCreateElapsed(elapsed))
	parts := make([]string, 0, len(summary.nonLocalBySite))
	for _, site := range summary.nonLocalBySite {
		parts = append(parts, fmt.Sprintf("%d 件归属 %s", site.files, site.siteName))
	}
	if len(parts) > 0 {
		message += "；其中 " + strings.Join(parts, "、")
	}
	if summary.dropped > 0 {
		message += fmt.Sprintf("；放弃 %d 件（样本 %s：成员文件已变化或不可读，请重扫后重选）", summary.dropped, summary.dropSample)
	}
	return message
}

// formatCreateElapsed 创建用时文案（剧本帧6「用时 14 分钟」形态）：满 1 分钟按
// 四舍五入整分钟（下限 1），不足 1 分钟固定「用时不足 1 分钟」。
func formatCreateElapsed(elapsed time.Duration) string {
	if elapsed < time.Minute {
		return "用时不足 1 分钟"
	}
	minutes := int(elapsed.Minutes() + 0.5)
	if minutes < 1 {
		minutes = 1
	}
	return fmt.Sprintf("用时 %d 分钟", minutes)
}

// —— 创建异步事件与运行态（createTasks 立即应答后的进度与终态推送，设计 C）——

// 创建事件种类（workbenchTopicEvent 通道的 kind 词汇）。
const (
	// workbenchEventCreateProgress 创建进度（两相）：核对文件（verify，逐作品
	// 哈希推进）→ 创建子任务（create，发射循环计数）。
	workbenchEventCreateProgress = "createProgress"
	// workbenchEventCreateDone 创建终态：成功携带摘要文案（选择集已清空）；失败
	// 保留选择集并按决策4 统一回滚携带在途清理与重试信息（剧本帧5）。
	workbenchEventCreateDone = "createDone"
)

// 创建进度相词汇。
const (
	createPhaseVerify = "verify" // 核对文件（逐作品哈希推进）
	createPhaseCreate = "create" // 创建子任务（发射循环计数）
)

// createRunRegistry 创建运行态登记表（归一化库根 → *createRunState）：同库根
// 创建在跑互斥 + 发射进度槽（失败路径「已创建 X/N 个子任务」的数据源）。落位
// 说明：SessionManager 结构面本阶段禁扩（session.go 限定只改 createTasks case
// 与应答字段），运行态以包级登记表承载——键经 normalizeLibraryRoot 归一（跨
// 管理器实例唯一识别同一库；生产进程单管理器，测试库根互不相交）。
var createRunRegistry sync.Map

// createRunState 单库根的创建运行态。
type createRunState struct {
	mu      sync.Mutex
	running bool
	// emitted / planned 已发射与计划子行总数（发射侧逐批落账；planned=0 表示
	// 发射未开始——失败路径据此区分「零产出失败」与「部分完成中断」）。
	emitted int
	planned int
	// cancelled 取消位（cancelCreate 工作台动作置位，甲3/决策3）：verify/发射
	// 循环经 runCtx 传播感知（cancelFn 一并取消），收流不发末批 last=宿主未收批
	// 统一回滚；置位后创建侧终态走取消文案（finishCancelledCreate）。
	cancelled bool
	// committed 原子提交点（风险10）：末批 last 已发（或降级纯内联整体发射）
	//——其后到达的取消请求应答「已完成」、不置取消位、不回滚已收批产出。
	committed bool
	// cancelFn 在途创建的 runCtx 取消函数（verify 发射循环注册 arm/收尾 disarm；
	// 置位取消位时同步调用，令读循环 4MB 分块处立即感知）。
	cancelFn context.CancelFunc
	// done 发射侧收尾信号（emitSelectedWorks 全部退出路径关闭）：宿主创建流
	// 提前终结时编排侧等待发射侧落定的观测点——关闭即核对 worker 池已收流、
	// 发射进度槽已定格（哈希缓存回写在其后进行，不纳入等待）。
	done chan struct{}
}

// createRunKey 创建运行态登记键（归一化库根，与会话键同一归一函数）。
func createRunKey(root string) string {
	return normalizeLibraryRoot(root)
}

// beginCreateRun 登记创建启动（重置进度槽与取消/提交位）：已在跑返回假——同库根
// 重复 createTasks 在守卫链以「创建进行中」拒绝。
func beginCreateRun(root string) bool {
	st, _ := createRunRegistry.LoadOrStore(createRunKey(root), &createRunState{})
	state := st.(*createRunState)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.running {
		return false
	}
	state.running, state.emitted, state.planned = true, 0, 0
	state.cancelled, state.committed, state.cancelFn = false, false, nil
	state.done = nil
	return true
}

// endCreateRun 结束创建运行并摘除登记（进度槽如需保留由调用方先行读取）。
func endCreateRun(root string) {
	if st, ok := createRunRegistry.LoadAndDelete(createRunKey(root)); ok {
		state := st.(*createRunState)
		state.mu.Lock()
		state.running = false
		state.mu.Unlock()
	}
}

// recordCreateEmitProgress 落发射进度（发射侧每批回调；与终态读取间以 CreateTask
// RPC 返回为大致界，失败时读到的是最近一批的快照——「已创建 X/N」按此近似）。
func recordCreateEmitProgress(root string, emitted, planned int) {
	st, _ := createRunRegistry.LoadOrStore(createRunKey(root), &createRunState{})
	state := st.(*createRunState)
	state.mu.Lock()
	state.emitted, state.planned = emitted, planned
	state.mu.Unlock()
}

// takeCreateEmitProgress 读取并清零发射进度（失败路径部分完成信息数据源）。
func takeCreateEmitProgress(root string) (emitted, planned int) {
	if st, ok := createRunRegistry.Load(createRunKey(root)); ok {
		state := st.(*createRunState)
		state.mu.Lock()
		emitted, planned, state.emitted, state.planned = state.emitted, state.planned, 0, 0
		state.mu.Unlock()
	}
	return emitted, planned
}

// —— 取消通路（甲3/决策3）：cancelCreate 工作台动作 → 取消位置位 → verify/
// 发射循环收流 → 宿主未收批统一回滚 → 取消终态 —— //

// cancelCreate 动作的受理结论词汇（应答 CancelState 字段值）。
const (
	// createCancelAccepted 取消已受理：取消位置位（runCtx 已取消），创建侧
	// 提前收流（不发末批 last），宿主回滚在途行，终态经 createDone 事件到达。
	createCancelAccepted = "cancelling"
	// createCancelCompleted 恰好已完成：末批 last 已发（原子提交点已过，风险10）
	//——取消语义不成立，不清理、照常发完成通知。
	createCancelCompleted = "completed"
	// createCancelIdle 无在途创建（已收尾或从未发起）。
	createCancelIdle = "idle"
)

// requestCreateCancel 受理取消请求（请求循环调用，创建在独立 goroutine 不受
// 阻塞）：无在途=idle；原子提交点已过=completed（不置位不回滚，风险10）；否则
// 置取消位并同步取消 runCtx（读循环 4MB 分块处感知）=accepted。核对相与发射相
// （含重叠期）均可用；零发射阶段（verify 中）取消则无开批父无行可删、直接终态。
func requestCreateCancel(root string) string {
	st, ok := createRunRegistry.Load(createRunKey(root))
	if !ok {
		return createCancelIdle
	}
	state := st.(*createRunState)
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.running {
		return createCancelIdle
	}
	if state.committed {
		return createCancelCompleted
	}
	state.cancelled = true
	if state.cancelFn != nil {
		state.cancelFn()
	}
	return createCancelAccepted
}

// isCreateCancelled 读取取消位（runCreateTasks 终态分派用；循环内感知走 runCtx）。
func isCreateCancelled(root string) bool {
	if st, ok := createRunRegistry.Load(createRunKey(root)); ok {
		state := st.(*createRunState)
		state.mu.Lock()
		defer state.mu.Unlock()
		return state.cancelled
	}
	return false
}

// createRunCommitted 读取原子提交位（风险10：已收批的创建照常成功收尾）。
func createRunCommitted(root string) bool {
	if st, ok := createRunRegistry.Load(createRunKey(root)); ok {
		state := st.(*createRunState)
		state.mu.Lock()
		defer state.mu.Unlock()
		return state.committed
	}
	return false
}

// markCreateCommitted 落原子提交位（末批 last 已发/纯内联整体发射后由发射侧
// 调用；取消与完成的窄竞态在此收敛——置位后的取消请求一律应答「已完成」）。
func markCreateCommitted(root string) {
	if st, ok := createRunRegistry.Load(createRunKey(root)); ok {
		state := st.(*createRunState)
		state.mu.Lock()
		state.committed = true
		state.mu.Unlock()
	}
}

// armCreateRunCancel 登记在途创建的 runCtx 取消函数（verify 发射循环起始调用；
// 无运行态=直驱路径，无取消面，静默）。登记时取消位已在（置位先于登记的窄窗
// ——如 CreateTask RPC 入口即取消）则立即取消，取消位不丢失。
func armCreateRunCancel(root string, cancel context.CancelFunc) {
	st, ok := createRunRegistry.Load(createRunKey(root))
	if !ok {
		return
	}
	state := st.(*createRunState)
	state.mu.Lock()
	state.cancelFn = cancel
	cancelled := state.cancelled && !state.committed
	state.mu.Unlock()
	if cancelled {
		cancel()
	}
}

// disarmCreateRunCancel 摘除取消函数（发射循环收尾调用，防运行态复用误取消）。
func disarmCreateRunCancel(root string) {
	if st, ok := createRunRegistry.Load(createRunKey(root)); ok {
		state := st.(*createRunState)
		state.mu.Lock()
		state.cancelFn = nil
		state.mu.Unlock()
	}
}

// armCreateRunDone 登记在途创建的收尾信号并返回待关闭通道（emitSelectedWorks
// 起始调用、全部退出路径经 defer 关闭）。无运行态=直驱路径，返回 nil（关闭方
// 忽略）。
func armCreateRunDone(root string) chan struct{} {
	st, ok := createRunRegistry.Load(createRunKey(root))
	if !ok {
		return nil
	}
	state := st.(*createRunState)
	done := make(chan struct{})
	state.mu.Lock()
	state.done = done
	state.mu.Unlock()
	return done
}

// closeCreateRunDone 关闭收尾信号（幂等于登记表侧：信号只随本次发射生命周期
// 关闭一次，运行态条目此后由 endCreateRun 摘除）。
func closeCreateRunDone(root string, done chan struct{}) {
	if done == nil {
		return
	}
	close(done)
}

// createHaltEmissionWaitLimit 撤回后等待发射侧落定的时间上限：在途哈希单元按
// 4MB 分块检查取消、通道背压阻塞点即时解除，常态秒级落定；挂起读等不可中断
// 形态超时后照常发终态（发射 goroutine 自行收尾，不阻塞用户可见结局）。
const createHaltEmissionWaitLimit = 10 * time.Second

// haltCreateRunEmission 宿主创建流提前终结（空闲收流/传输中断/error 收流）后
// 撤回插件侧在途核对与发射：调用登记的 runCtx 取消函数（核对 worker 池供件/
// 分块处收流、发射通道背压阻塞点解除），并限时等待发射侧退出——终态事件发布
// 前进度事件停摆、发射进度槽定格（失败文案的已发射计数不再与在途批次竞态）。
// 与 cancelCreate 工作台动作共用取消函数但不置取消位：宿主流终结不是用户取消，
// 终态仍走失败文案；发射侧以取消形态收尾（末批 last 不发，宿主未收批统一回滚）。
func haltCreateRunEmission(root string) {
	st, ok := createRunRegistry.Load(createRunKey(root))
	if !ok {
		return
	}
	state := st.(*createRunState)
	state.mu.Lock()
	cancel, done := state.cancelFn, state.done
	state.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(createHaltEmissionWaitLimit):
	}
}

// noteCreateProgress 推送 createProgress 事件并登记发射进度：create 相（发射
// 循环计数）同时落运行态进度槽（abortCreateTasks 的在途清理量数据源），
// verify 相只推事件；bytesPerSec 为核对相当前窗口读盘字节/秒（甲1 速率字段，
// 爬坡控制器同一窗口统计——风险5 口径：只计真实读盘字节，缓存命中零字节，
// 阶段5 哈希缓存域命中路径不产生读 IO 不计入）。上下文不可用时静默（不影响
// 创建本身）。
func (m *SessionManager) noteCreateProgress(root, phase string, done, total int, bytesPerSec int64) {
	if phase == createPhaseCreate {
		recordCreateEmitProgress(root, done, total)
	}
	m.publishCreateProgress(root, phase, done, total, bytesPerSec)
}

// publishCreateProgress 单发 createProgress 事件（发射相节流发布面：进度槽落账
// 与事件发布解耦——落账逐批恒做，发布经时间基节流、终值恒发，风险7）。
func (m *SessionManager) publishCreateProgress(root, phase string, done, total int, bytesPerSec int64) {
	m.publishCreateEvent(&workbenchFrontendEvent{
		Kind: workbenchEventCreateProgress, Root: root,
		Phase: phase, Done: done, Total: total, BytesPerSec: bytesPerSec,
	})
}

// publishCreateEvent 创建事件经工作台事件通道推送前端（与识别事件同通道同载荷
// 结构，见 work_fetch.go workbenchFrontendEvent；序列化/发布失败仅告警）。
func (m *SessionManager) publishCreateEvent(evt *workbenchFrontendEvent) {
	if m.ctx == nil {
		return
	}
	data, err := json.Marshal(evt)
	if err != nil {
		m.warnf("创建事件序列化失败: %v", err)
		return
	}
	if err := m.ctx.PublishToFrontend(workbenchTopicEvent, data); err != nil {
		m.warnf("创建事件推送失败(kind=%s): %v", evt.Kind, err)
	}
}

// ApplyCreateTasks 创建编排动作（异步化，大载荷分页方案·设计 C）：守卫链照旧
// （选择集解析 → 冲突与裁决复核〔按最新快照冲突组与会话裁决重查所选——改选与
// 过期勾选的后端复核点；未裁决组回告提示数据面，取消=不再发起、跳过=仅可创建
// 子集产出〕→ 创建前对账〔仅目录级 mtime 游标——逐文件存在性核对已并入
// verify 哈希循环〕+ 档案指纹与会话赋值修订号对快照基准一致，另置同库根「创建
// 进行中」并发拒绝于链首）→ 置工作台发起标记并暂存任务名原文后立即返回
// started=true（工作台订阅循环不再被长创建阻塞；前端经 createProgress/createDone
// 事件感知进度与终态）→ 创建 RPC（含完整 Create 流消费）在独立 goroutine 执行
// （runCreateTasks）。taskName 为可选自定义任务名（空/全空白=默认名兜底）。
// skipConflicts=「跳过有冲突组」方向：true 时未裁决组所涉作品被跳过不产出
// （不写入裁决），余下为空即不产出任务。返回 (started, conflicts, err)：conflicts
// 非空=涉及未裁决组的提示数据面（started=false、零任务零标记零运行态残留）。
func (m *SessionManager) ApplyCreateTasks(root, taskName string, skipConflicts bool) (bool, *createConflictPrompt, error) {
	// 并发防护置首：同库根重复 createTasks 以「创建进行中」拒绝——先于其余守卫，
	// 保证创建在途时的重复发起必中此拒因
	if !beginCreateRun(root) {
		return false, nil, fmt.Errorf("创建进行中：该库根已有一次创建在途，请等待完成通知后再发起")
	}
	fail := func(err error) (bool, *createConflictPrompt, error) {
		endCreateRun(root)
		return false, nil, err
	}
	sess, err := m.cachedSession(root) // 只读守卫链前置读：共享只读实例
	if err != nil {
		return fail(err)
	}
	if sess.Snapshot == nil {
		return fail(fmt.Errorf("该会话尚未完成全量识别，无法创建任务"))
	}
	if len(sess.Selection) == 0 {
		return fail(fmt.Errorf("未选择任何作品：请在识别全景勾选要导入的作品后再创建"))
	}
	// 选择域求值接线缓存条目（守卫链与会话瘦身四刀之三）：全景载入时已推导过，
	// 此处经 workDomainOf 复用条目内驻留结果——守卫链零重推导（推导 O(全库)）。
	domain := m.workDomainOf(sess)
	works, missing := domain.ResolveAll(sess.Selection)
	if len(missing) > 0 {
		return fail(fmt.Errorf("选择集中 %d 项已不在当前识别全景内（识别结构可能已变化），请刷新后重选", len(missing)))
	}
	// 冲突与裁决复核（创建前重查，覆盖过期选择）：未裁决组→提示数据面（除非
	// 显式跳过）；跳过后与纯过期勾选覆盖后的可创建子集为空→不产出任务
	review := reviewSelectedConflicts(sess.Snapshot, sess.Arbitrations, works)
	if review.prompt != nil && !skipConflicts {
		endCreateRun(root)
		return false, review.prompt, nil
	}
	if len(review.creatable) == 0 {
		if review.prompt != nil {
			return fail(fmt.Errorf("跳过后无剩余可创建作品（所选作品全部落在未裁决冲突组内），本次未创建任务"))
		}
		return fail(fmt.Errorf("所选作品均已失去创建资格（裁决已改判或识别结构已变化），本次未创建任务，请重新识别并重选"))
	}
	if err := ReconcileSelectionDisk(root, sess.Snapshot, review.creatable); err != nil {
		return fail(err)
	}
	if current := m.currentProfileDigest(); current != "" && sess.Snapshot.ProfileDigest != "" && current != sess.Snapshot.ProfileDigest {
		return fail(fmt.Errorf("规则档案在识别后被变更，全景结论可能与最新规则不一致，请重新识别后再创建"))
	}
	if sess.AssignRevision != sess.Snapshot.AssignmentRevision {
		return fail(fmt.Errorf("会话赋值在识别后有变更，全景结论可能过期，请重新识别后再创建"))
	}
	if m.ctx == nil {
		return fail(fmt.Errorf("插件上下文不可用，无法发起创建"))
	}
	// 任务名裁决（空/全空白=默认名）：编排侧文案与过滤产出侧父行命名共用同一函数
	resolvedName := resolveCreateTaskName(taskName, root, len(review.creatable))
	if err := m.BeginWorkbenchCreate(root); err != nil {
		return fail(err)
	}
	// 暂存任务名原文并重置摘要槽：过滤产出分支经宿主 CreateTask RPC 同步递归消费
	// 暂存名、产出完成后回写批次摘要——RPC 返回时两侧均已就绪（时序契约不变，
	// 仅外移 goroutine，见 runCreateTasks）
	m.stageCreateTaskName(root, taskName)
	go m.runCreateTasks(root, resolvedName, len(review.creatable))
	return true, nil, nil
}

// runCreateTasks 创建编排主体（ApplyCreateTasks 启动的独立 goroutine）：宿主
// CreateTask RPC 同步覆盖完整产出流——返回时过滤产出侧的暂存名消费与批次摘要
// 回写均已就绪（selection.go「创建编排与过滤产出之间的进程内传值」注释的时序
// 契约在此保持）。宿主创建流提前终结（空闲收流/传输中断/error 收流）时 RPC 返回
// 失败：先撤回插件侧在途核对与发射（haltCreateRunEmission——进度事件停摆、发射
// 计数定格）再发终态。终态经 createDone 事件推送：成功=清空选择集（赋值与快照保留）
// +摘要文案；失败=abortCreateTasks（保留选择集+在途清理信息，决策4 统一回滚）；取消（甲3/决策3，
// 判读先于应答形态——取消位与取消意图块的应答形态不保证一致）=finishCancelledCreate
// （保留选择集+清理量文案；原子提交点已过的取消不成立，照常成功收尾，风险10）。
// 运行态由 defer 摘除。
func (m *SessionManager) runCreateTasks(root, taskName string, workCount int) {
	defer endCreateRun(root)
	started := time.Now() // 创建全程计时（含 verify+发射，帧6「用时 X 分钟」文案数据源）
	resp, err := m.ctx.CreateTask("local://" + root)
	// 取消终态优先：取消位置位且未过原子提交点（末批 last 已发的窄竞态下
	// committed=true，创建照常成功——已收批行不回滚，风险10）
	if isCreateCancelled(root) && !createRunCommitted(root) {
		m.finishCancelledCreate(root)
		return
	}
	if err != nil {
		haltCreateRunEmission(root)
		m.abortCreateTasks(root, fmt.Sprintf("主程序创建任务失败: %v", err))
		return
	}
	if resp == nil || !resp.Succeed {
		msg := "主程序未说明原因"
		if resp != nil {
			msg = resp.Msg
		}
		haltCreateRunEmission(root)
		m.abortCreateTasks(root, fmt.Sprintf("主程序创建任务失败: %s", msg))
		return
	}
	// 收批失效：作品入库令在库名单（作者/标签/集名五轨）已变，会话缓存挂靠
	// 的名单索引作废——下次弹窗预览重建。
	m.invalidateLibraryIndexCache()
	// 创建成功清理选择集（轻字段变异走信封级通路，四刀之二）：单键小读→变异
	//→轻保存，不触大载荷 gzip 分片（选择集是信封轻字段；赋值与快照保留）。
	if _, err := m.mutateSessionEnvelope(root, func(sess *WorkbenchSession) error {
		sess.Selection = nil
		return nil
	}); err != nil {
		m.warnf("创建完成后清理选择集失败（任务已产出）: %v", err)
	}
	summary := m.takeCreateBatchSummary(root)
	tasks := int(resp.AddedQuantity)
	m.publishCreateEvent(&workbenchFrontendEvent{
		Kind: workbenchEventCreateDone, Root: root, Success: true,
		Done: tasks, Total: tasks,
		Message: buildCreateTasksMessage(taskName, workCount, tasks, time.Since(started), summary),
	})
}

// abortCreateTasks 创建失败收尾（剧本帧5）：回收发起标记与暂存任务名（零残留）
// + createDone 终态事件——保留选择集供重试。发射已开始（进度槽 planned>0）时按
// 决策4 统一回滚语义告知「在途任务已清理」——主失败模式（宿主 60s 空闲窗收流、
// error 收流、流中断）均以未收批回滚收场，已发射子行随父行删除；协议违规类
// host 侧保留行属 localImport 自身不可达形态（悬空引用/收批后再到），不另设分支。
func (m *SessionManager) abortCreateTasks(root, reason string) {
	m.ConsumeWorkbenchCreateMarker(root)
	m.takeStagedCreateTaskName(root)
	emitted, planned := takeCreateEmitProgress(root)
	var message string
	done, total := 0, 0
	if planned > 0 {
		done, total = emitted, planned
		message = fmt.Sprintf("任务创建失败：%s；在途任务已清理（已创建 %d/%d 个子任务，已一并删除），选择集已保留，可重试", reason, emitted, planned)
	} else {
		message = fmt.Sprintf("任务创建失败（选择集已保留，可重试）：%s", reason)
	}
	m.publishCreateEvent(&workbenchFrontendEvent{
		Kind: workbenchEventCreateDone, Root: root, Success: false,
		Done: done, Total: total, Message: message,
	})
}

// finishCancelledCreate 取消终态（甲3/决策3）：显式取消后已落库子行由宿主
// 「未收批统一回滚」清理（阶段1——插件侧提前收流不发末批 last），插件侧只
// 发终态事件：选择集保留（可重新发起）、发起标记与暂存名回收（零残留）、
// 运行态摘除随 runCreateTasks 的 defer（闸门释放）。发射已开始（进度槽
// planned>0）时文案携带清理量（X=发射侧最近一批快照≈宿主已回滚行数）；零发射
// 阶段（verify 中取消）无开批父无行可删、直接终态。
func (m *SessionManager) finishCancelledCreate(root string) {
	m.ConsumeWorkbenchCreateMarker(root)
	m.takeStagedCreateTaskName(root)
	emitted, planned := takeCreateEmitProgress(root)
	var message string
	done, total := 0, 0
	if planned > 0 {
		done, total = emitted, planned
		message = fmt.Sprintf("已取消创建：在途任务已清理（已删 %d 个子任务），选择集已保留，可重新发起", emitted)
	} else {
		message = "已取消创建：尚未创建任何子任务（无在途任务需要清理），选择集已保留，可重新发起"
	}
	m.publishCreateEvent(&workbenchFrontendEvent{
		Kind: workbenchEventCreateDone, Root: root, Success: false,
		Done: done, Total: total, Message: message,
	})
}
