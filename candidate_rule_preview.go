package main

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

var errCandidateRuleStale = errors.New("识别结果或规则档案已变化，请重新识别后打开候选卡片")
var errCandidateRuleIncomplete = errors.New("候选成员或识别上下文不完整，请重新识别后试算")

type candidateRuleContext struct {
	GroupKeys     libraryGroupKeyIndex `json:"groupKeys"`
	LibraryDigest string               `json:"libraryDigest"`
}

type candidateRuleSample struct {
	Candidate SnapCandidate `json:"candidate"`
	Version   string        `json:"version"`
}

type candidateRulePreview struct {
	Version     string             `json:"version"`
	MemberTotal int                `json:"memberTotal"`
	Rows        []candidateRuleRow `json:"rows"`
	Sets        []candidateRuleSet `json:"sets"`
}

type candidateRuleRow struct {
	RelPath string              `json:"relPath"`
	Works   []candidateRuleWork `json:"works"`
}

type candidateRuleWork struct {
	WorkKey  string `json:"workKey"`
	MainFile string `json:"mainFile"`
	Status   string `json:"status"`
	SetID    string `json:"setId,omitempty"`
	RuleID   string `json:"ruleId,omitempty"`
}

type candidateRuleSet struct {
	ID            string `json:"id"`
	IdentityValue string `json:"identityValue"`
	Name          string `json:"name"`
	WorkCount     int    `json:"workCount"`
	MemberCount   int    `json:"memberCount"`
}

// candidateRuleIndex 是会话快照的只读求值面。按卡片试算时只枚举卡内路径及关联作品。
type candidateRuleIndex struct {
	files      []ScanFile
	fileByRel  map[string]int
	surface    *evalSurface
	works      []SnapStructWork
	worksByRel map[string][]int
	taken      map[string]string
	candidates map[string]SnapCandidate
	context    *candidateRuleContext

	libMu     sync.Mutex
	lib       *LibraryIndex
	libDigest string
}

func newCandidateRuleIndex(snap *RecognitionSnapshot) *candidateRuleIndex {
	index := &candidateRuleIndex{
		files: make([]ScanFile, len(snap.Files)), fileByRel: make(map[string]int, len(snap.Files)),
		works: snap.Works, worksByRel: make(map[string][]int), taken: make(map[string]string),
		candidates: make(map[string]SnapCandidate, len(snap.Candidates)), context: snap.CandidateRuleContext,
	}
	for i, file := range snap.Files {
		index.files[i] = ScanFile{FileName: file.FileName, RelPath: file.RelPath, DirNames: ExtractDirLevels(file.RelPath)}
		index.fileByRel[file.RelPath] = i
	}
	index.surface = newEvalSurface(index.files, index.files)
	for i, work := range index.works {
		index.worksByRel[work.MainFile] = append(index.worksByRel[work.MainFile], i)
		for _, track := range work.Tracks {
			for _, rel := range track.Files {
				indices := index.worksByRel[rel]
				if len(indices) == 0 || indices[len(indices)-1] != i {
					index.worksByRel[rel] = append(indices, i)
				}
			}
		}
	}
	for _, set := range snap.Worksets {
		for _, key := range set.MemberWorkKeys {
			index.taken[key] = set.RuleID
		}
	}
	for i, candidate := range snap.Candidates {
		candidate.PreviewID = candidateRuleID(snap, i)
		index.candidates[candidate.PreviewID] = candidate
	}
	return index
}

func candidateRuleID(snap *RecognitionSnapshot, position int) string {
	return fmt.Sprintf("%d/%d", snap.GeneratedAtMs, position)
}

func (index *candidateRuleIndex) libraryMatches(lib *LibraryIndex) bool {
	index.libMu.Lock()
	defer index.libMu.Unlock()
	if lib != index.lib {
		index.lib, index.libDigest = lib, libraryIndexDigest(lib)
	}
	return index.context.LibraryDigest == index.libDigest
}

func (index *candidateRuleIndex) candidate(id string) (SnapCandidate, error) {
	if index.context == nil || index.context.GroupKeys == nil || id == "" {
		return SnapCandidate{}, errCandidateRuleIncomplete
	}
	candidate, ok := index.candidates[id]
	if !ok {
		return SnapCandidate{}, errCandidateRuleStale
	}
	if candidate.Size == 0 || len(candidate.Members) != candidate.Size {
		return SnapCandidate{}, errCandidateRuleIncomplete
	}
	return candidate, nil
}

func candidateRuleVersion(sess *WorkbenchSession, digest string) string {
	snap := sess.Snapshot
	return fmt.Sprintf("%d/%d/%s", sess.CreatedAtMs, snap.GeneratedAtMs, digest)
}

type candidateRuleState struct {
	session *WorkbenchSession
	profile *RuleProfile
	version string
	added   []RuleEntry
}

func (m *SessionManager) candidateRuleState(root string) (candidateRuleState, error) {
	sess, err := m.cachedSession(root)
	if err != nil {
		return candidateRuleState{}, err
	}
	if sess.Snapshot == nil {
		return candidateRuleState{}, ErrPreviewRuleNoSnapshot
	}
	m.recogMu.Lock()
	running := m.recogRunning[root] || m.recogRunning[sess.RootPath]
	m.recogMu.Unlock()
	if running || sess.Snapshot.AssignmentRevision != sess.AssignRevision {
		return candidateRuleState{}, errCandidateRuleStale
	}
	profile, loadErrors := LoadProfile(m.store)
	if profile == nil {
		return candidateRuleState{}, fmt.Errorf("规则档案不可载入，无法试算: %w", errors.Join(loadErrors...))
	}
	digest, err := profileDigestOf(profile)
	if err != nil {
		return candidateRuleState{}, err
	}
	state := candidateRuleState{session: sess, profile: profile, version: candidateRuleVersion(sess, digest)}
	// 仅追加作品集规则时，快照仍提供原有成员与归集依据。档案前缀指纹校验规则内容与顺序。
	prefix := *profile
	for digest != sess.Snapshot.ProfileDigest {
		last := len(prefix.Rules) - 1
		if last < 0 || prefix.Rules[last].Category != RuleCategoryWorkset {
			return candidateRuleState{}, errCandidateRuleStale
		}
		prefix.Rules = prefix.Rules[:last]
		digest, err = profileDigestOf(&prefix)
		if err != nil {
			return candidateRuleState{}, err
		}
	}
	state.added = profile.Rules[len(prefix.Rules):]
	return state, nil
}

func (m *SessionManager) candidateRuleIndexOf(sess *WorkbenchSession) *candidateRuleIndex {
	if entry := m.cachedEntryOf(sess); entry != nil {
		entry.candidateRulesOnce.Do(func() { entry.candidateRules = newCandidateRuleIndex(sess.Snapshot) })
		return entry.candidateRules
	}
	return newCandidateRuleIndex(sess.Snapshot)
}

// CandidateRuleSample 取得单张待处理卡片的展示数据和试算版本。
func (m *SessionManager) CandidateRuleSample(root, candidateID string) (*candidateRuleSample, error) {
	state, err := m.candidateRuleState(root)
	if err != nil {
		return nil, err
	}
	sess := state.session
	index := m.candidateRuleIndexOf(sess)
	candidate, err := index.candidate(candidateID)
	if err != nil {
		return nil, err
	}
	if slices.Contains(sess.IgnoredCandidates, candidate.target()) || slices.Contains(sess.ConfirmedCandidates, candidate.target()) {
		return nil, errCandidateRuleStale
	}
	if !index.libraryMatches(m.libraryIndexOf(sess)) {
		return nil, errCandidateRuleStale
	}
	candidate = previewSnapCandidates([]SnapCandidate{candidate})[0]
	return &candidateRuleSample{Candidate: candidate, Version: state.version}, nil
}

// PreviewCandidateRule 按档案末尾新增作品集规则的顺序，在候选卡内试算成员去向。
func (m *SessionManager) PreviewCandidateRule(root, candidateID, version string, ruleJSON []byte) (*candidateRulePreview, error) {
	state, err := m.candidateRuleState(root)
	if err != nil {
		return nil, err
	}
	if version != state.version {
		return nil, errCandidateRuleStale
	}
	sess := state.session
	index := m.candidateRuleIndexOf(sess)
	candidate, err := index.candidate(candidateID)
	if err != nil {
		return nil, err
	}
	if slices.Contains(sess.IgnoredCandidates, candidate.target()) || slices.Contains(sess.ConfirmedCandidates, candidate.target()) {
		return nil, errCandidateRuleStale
	}
	rule, err := previewDraftEntry(ruleJSON)
	if err != nil {
		return nil, err
	}
	if rule.Category != RuleCategoryWorkset || rule.Structure == nil {
		return nil, errors.New("试算需要作品集规则")
	}
	for _, saved := range state.profile.Rules {
		if saved.ID == rule.ID {
			return nil, errors.New("试算需要新建的作品集规则")
		}
	}
	lib := m.libraryIndexOf(sess)
	if !index.libraryMatches(lib) {
		return nil, errCandidateRuleStale
	}
	result, err := index.preview(candidate, rule, lib, state.added...)
	if err != nil {
		return nil, err
	}
	current, err := m.candidateRuleState(root)
	if err != nil {
		return nil, err
	}
	if version != current.version || slices.Contains(current.session.IgnoredCandidates, candidate.target()) || slices.Contains(current.session.ConfirmedCandidates, candidate.target()) {
		return nil, errCandidateRuleStale
	}
	result.Version = version
	return result, nil
}

func (index *candidateRuleIndex) preview(candidate SnapCandidate, rule *RuleEntry, lib *LibraryIndex, added ...RuleEntry) (*candidateRulePreview, error) {
	related := make(map[int]bool)
	for _, member := range candidate.Members {
		if fi, ok := index.fileByRel[member.RelPath]; !ok || index.files[fi].FileName == "" {
			return nil, errCandidateRuleIncomplete
		}
		for _, wi := range index.worksByRel[member.RelPath] {
			related[wi] = true
		}
	}
	order := make([]int, 0, len(related))
	for wi := range related {
		order = append(order, wi)
	}
	slices.Sort(order)

	matcher := &structureMatcher{
		files: index.files, fileIdx: index.fileByRel, surface: index.surface,
		lib: lib, groupKeys: index.context.GroupKeys, res: &structureMatchResult{},
	}
	outcomes := make(map[string]candidateRuleWork, len(order))
	noteSources := worksetNoteSourcePatterns(rule.Structure.SetNotes)
	var savedNoteSources []Pattern
	for i := range added {
		if added[i].Enabled && added[i].Structure != nil {
			savedNoteSources = append(savedNoteSources, worksetNoteSourcePatterns(added[i].Structure.SetNotes)...)
		}
	}
	for _, wi := range order {
		work := index.works[wi]
		fi, ok := index.fileByRel[work.MainFile]
		if !ok || index.files[fi].FileName == "" {
			return nil, errCandidateRuleIncomplete
		}
		outcome := candidateRuleWork{WorkKey: work.Key, MainFile: work.MainFile, Status: "notMatched"}
		switch {
		case work.RuleID == "" && matcher.matchesWorksetNoteSource(fi, savedNoteSources):
			continue
		case rule.Enabled && work.RuleID == "" && matcher.matchesWorksetNoteSource(fi, noteSources):
			outcome.Status = "excludedByDraftNote"
		case index.taken[work.Key] != "":
			outcome.Status, outcome.RuleID = "taken", index.taken[work.Key]
		default:
			matcher.res.Works = append(matcher.res.Works, structureWork{Key: work.Key, MainFile: work.MainFile})
		}
		outcomes[work.Key] = outcome
	}

	taken := make(map[string]bool)
	for i := range added {
		saved := &added[i]
		if !saved.Enabled || saved.Structure == nil {
			continue
		}
		for _, group := range matcher.worksetGroups(saved, taken, nil) {
			for _, member := range group.members {
				key := matcher.res.Works[member.workIdx].Key
				outcome := outcomes[key]
				outcome.Status, outcome.RuleID = "taken", saved.ID
				outcomes[key] = outcome
				taken[key] = true
			}
		}
	}

	result := &candidateRulePreview{MemberTotal: len(candidate.Members), Sets: []candidateRuleSet{}, Rows: []candidateRuleRow{}}
	setIndexes := make(map[string]int)
	if rule.Enabled {
		for _, group := range matcher.worksetGroups(rule, taken, nil) {
			name, _ := group.nameOf(rule.Structure.Name)
			setIndexes[group.key] = len(result.Sets)
			result.Sets = append(result.Sets, candidateRuleSet{ID: group.key, IdentityValue: group.value, Name: name, WorkCount: len(group.members)})
			for _, member := range group.members {
				key := matcher.res.Works[member.workIdx].Key
				outcome := outcomes[key]
				outcome.Status, outcome.SetID = "assigned", group.key
				outcomes[key] = outcome
			}
		}
	}
	display := previewSnapCandidates([]SnapCandidate{candidate})[0]
	counted := make(map[string]int)
	for i, member := range candidate.Members {
		row := candidateRuleRow{RelPath: member.RelPath, Works: []candidateRuleWork{}}
		for _, wi := range index.worksByRel[row.RelPath] {
			work, exists := outcomes[index.works[wi].Key]
			if !exists {
				continue
			}
			if work.Status == "assigned" && counted[work.SetID] != i+1 {
				counted[work.SetID] = i + 1
				result.Sets[setIndexes[work.SetID]].MemberCount++
			}
			if i < len(display.Members) {
				row.Works = append(row.Works, work)
			}
		}
		if i < len(display.Members) {
			result.Rows = append(result.Rows, row)
		}
	}
	return result, nil
}
