// 父子关系记录与作答端：批次创建期从快照作品集清单为每个父集值非空的集落 KV
// 记录（键=独立前缀 + 子集名，父集条目=父集业务键 + 父集名 + 子集在该父集下
// 的原站序）；作品拉取器实现可选能力接口 WorkSetRelationQuerier，按传入的子集
// 业务键读记录作答——宿主在每件作品落库后立刻拉取该集的父子关系，按父集业务
// 键 upsert 父集实体并建立父子关系（父集值在库里不存在时主程序按 (site_id,
// site_work_set_id) 新建一条只有标识与名字的父集行——占位父集，成环跳过），故
// 「父集值对不上本批任何集」的情形仍作答父集值本身。
package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// worksetRelationSchemaVersion 父集关系记录 JSON 的格式版本（与集序记录同口径：
// 版本字段在记录载荷内，存储层 StorageValue 的 schema_version 戳是插件配置结构
// 版本，两者互不相干）。
const worksetRelationSchemaVersion = 1

// worksetRelationKeyPrefix 父集关系记录的存储键前缀：workSetRel:{子集名}——独立
// 前缀与集序记录（workSet:{集名} 原文为键）分域，两域键空间不交叠，避免同集
// 的两类记录互相覆写。
const worksetRelationKeyPrefix = "workSetRel:"

// worksetRelationRecordKey 子集名 → 父集关系记录的存储键。
func worksetRelationRecordKey(setName string) string {
	return worksetRelationKeyPrefix + setName
}

// workSetNameOf 集业务键 → 集名（去掉 workSet: 前缀）：宿主传入的 siteWorkSetId
// 恒为集业务键，作答端据此还原记录键所用的子集名。非该前缀形态原样返回，只作
// 异常入参的防御兜底。
func workSetNameOf(bizKey string) string {
	return strings.TrimPrefix(bizKey, "workSet:")
}

// worksetRelationParentEntry 子集的一个父集条目：ParentSiteWorkSetId 为父集业务
// 键（宿主按「站点 + 业务键」upsert 父集实体并建关系）；ParentWorkSetName 为父
// 集名（父集首次入库时落库，宿主据此带回系列标题）；SortOrder 为子集在该父集
// 下的原站序——原站序本地无来源，恒 0（宿主侧初始本地序由此起算，后续拖拽
// 不再被重复拉取覆盖）。
type worksetRelationParentEntry struct {
	ParentSiteWorkSetId string `json:"parentSiteWorkSetId"`
	ParentWorkSetName   string `json:"parentWorkSetName"`
	SortOrder           int64  `json:"sortOrder"`
}

// worksetRelationRecord 一个子集的父集关系记录（按子集名一条）：Parents 按快照
// 作品集清单序存放；记录是覆写式（同一子集每次创建批按最新清单整体覆写），故
// 不设合并字段。
type worksetRelationRecord struct {
	SchemaVersion int                          `json:"schemaVersion"`
	Parents       []worksetRelationParentEntry `json:"parents,omitempty"`
}

// collectWorksetRelationUpdates 从快照作品集清单归集本批父集关系（子集名 → 父集
// 条目列表）：父集值非空的集各出一条。父集值在本批清单里按清单序找首个
// IdentityValue 等于它的集——父集名取该集的集名、父集业务键取该集名的业务键
// （集归属在宿主侧按集名成行，不按标识值）；找不到 → 父集名取父集值本身、父集
// 业务键取父集值的业务键，主程序 applyWorkSetRelations 对父集值按 (site_id,
// site_work_set_id) upsert，库里没有该父集时新建一条只有标识与名字的父集行
// （占位父集），关系照常成立（方案技术要点五「对不上则用父集值本身」）。命中集
// 的集名缺席时不作父集名（宿主按集业务键寻址，空集名不可寻址），同样落到父集
// 值本身。同一子集名在清单里出现多次（异常数据）时父集条目按业务键去重、条按
// 清单序；子集自身的集名缺席则不成记录（空集名不可寻址）。
func collectWorksetRelationUpdates(snap *RecognitionSnapshot) map[string][]worksetRelationParentEntry {
	updates := make(map[string][]worksetRelationParentEntry)
	if snap == nil {
		return updates
	}
	for i := range snap.Worksets {
		ws := &snap.Worksets[i]
		if ws.ParentValue == "" || ws.Name == "" {
			continue
		}
		parentName := ws.ParentValue
		for j := range snap.Worksets {
			cand := &snap.Worksets[j]
			if cand.IdentityValue == ws.ParentValue && cand.Name != "" {
				parentName = cand.Name
				break
			}
		}
		entry := worksetRelationParentEntry{
			ParentSiteWorkSetId: workSetBizKey(parentName),
			ParentWorkSetName:   parentName,
			SortOrder:           0,
		}
		if hasWorkSetRelationParent(updates[ws.Name], entry.ParentSiteWorkSetId) {
			continue
		}
		updates[ws.Name] = append(updates[ws.Name], entry)
	}
	return updates
}

// hasWorkSetRelationParent 父集条目是否已按父集业务键登记（同批重复子集名的
// 去重判定）。
func hasWorkSetRelationParent(entries []worksetRelationParentEntry, parentKey string) bool {
	for _, e := range entries {
		if e.ParentSiteWorkSetId == parentKey {
			return true
		}
	}
	return false
}

// worksetRelationStore 父集关系记录读写所需的最小存储方法集；签名与 SDK 的
// dto.KVStore 同名方法一致，按需收窄依赖（与集序记录的同一最小 KV 面）。
type worksetRelationStore interface {
	GetValue(key string) (*sdkdto.StorageValue, error)
	SetValue(key string, value string) error
}

// worksetRelationMu 父集关系记录写入串行锁：同批多集是覆写式落库（按最新清单
// 整体覆写、不做读改写合并），互斥只为保证同批多集与并发批次之间不交错写坏同
// 一条记录。
var worksetRelationMu sync.Mutex

// recordWorkSetRelations 批次父集关系记录写入入口：从快照作品集清单归集本批
// 父集条目，逐子集覆写落库。上下文不可用（无法持久化）或本批无父集条目时零
// 动作；写入失败仅告警不阻断批次产出——记录缺席时作答为空，宿主侧该集保持
// 无父。调用点须在子行发射之前：宿主在每件作品落库后立刻拉取父子关系，关系
// 记录迟到会让该件所属集在拉取时读不到父集（与集序记录的「末批之后」不同位）。
func (h *LocalImportWorkFetcher) recordWorkSetRelations(snap *RecognitionSnapshot) {
	if h.ctx == nil {
		return
	}
	updates := collectWorksetRelationUpdates(snap)
	if len(updates) == 0 {
		return
	}
	store := worksetRelationStore(h.ctx)
	worksetRelationMu.Lock()
	defer worksetRelationMu.Unlock()
	for _, setName := range sortedKeys(updates) {
		key := worksetRelationRecordKey(setName)
		if _, writable := loadWorksetRelationRecord(store, key); !writable {
			continue
		}
		rec := &worksetRelationRecord{
			SchemaVersion: worksetRelationSchemaVersion,
			Parents:       updates[setName],
		}
		if err := saveWorksetRelationRecord(store, key, rec); err != nil {
			h.ctx.Warnf("写入父集关系记录失败（键 %q）: %v", key, err)
		}
	}
}

// loadWorksetRelationRecord 读取一个子集的父集关系记录：键缺席、空值或载荷损坏
// 返回（nil, true）——按缺席自愈（作答为空，宿主保持无父）；载荷版本高于当前
// 支持返回（nil, false）——由更高版本插件写入，不识别不覆写、保留原值。
func loadWorksetRelationRecord(store worksetRelationStore, key string) (*worksetRelationRecord, bool) {
	sv, err := store.GetValue(key)
	if err != nil || sv == nil || sv.Value == "" {
		return nil, true
	}
	var rec worksetRelationRecord
	if err := json.Unmarshal([]byte(sv.Value), &rec); err != nil {
		return nil, true
	}
	if rec.SchemaVersion > worksetRelationSchemaVersion {
		return nil, false
	}
	return &rec, true
}

// saveWorksetRelationRecord 序列化覆写一个子集的父集关系记录。
func saveWorksetRelationRecord(store worksetRelationStore, key string, rec *worksetRelationRecord) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("序列化父集关系记录失败: %w", err)
	}
	return store.SetValue(key, string(data))
}

// 编译期锚定：作品拉取器实现可选能力接口——SDK 服务端按类型断言发现本实现并
// 转发 RPC；未实现该接口的拉取器同名 RPC 返回空响应。
var _ sdkdto.WorkSetRelationQuerier = (*LocalImportWorkFetcher)(nil)

// QueryWorkSetRelations 父子关系作答：按传入的子集业务键（workSet:{集名}）读
// 父集关系记录，按记录内顺序作答；记录缺席、空业务键或记录无父集条目时返回
// 空切片——宿主保持该集无父（扁平作品集照常工作）。siteId 不参与寻址：记录按
// 子集名全局一份（与集序记录同口径），同名集在宿主按「站点 + 业务键」各自成
// 行、各自拉取，父集实体由宿主在自己站点下按父集业务键 upsert。
func (h *LocalImportWorkFetcher) QueryWorkSetRelations(siteId int64, siteWorkSetId string) ([]*sdkdto.WorkSetRelationEntry, error) {
	if h.ctx == nil || siteWorkSetId == "" {
		return []*sdkdto.WorkSetRelationEntry{}, nil
	}
	rec, _ := loadWorksetRelationRecord(worksetRelationStore(h.ctx), worksetRelationRecordKey(workSetNameOf(siteWorkSetId)))
	return answerWorkSetRelationEntries(rec), nil
}

// answerWorkSetRelationEntries 父集关系记录 → 作答条目（记录内顺序不动）；记录
// 缺席（含更高版本记录不识别）作答空切片。
func answerWorkSetRelationEntries(rec *worksetRelationRecord) []*sdkdto.WorkSetRelationEntry {
	if rec == nil {
		return []*sdkdto.WorkSetRelationEntry{}
	}
	entries := make([]*sdkdto.WorkSetRelationEntry, 0, len(rec.Parents))
	for _, p := range rec.Parents {
		entries = append(entries, &sdkdto.WorkSetRelationEntry{
			ParentSiteWorkSetId: p.ParentSiteWorkSetId,
			ParentWorkSetName:   p.ParentWorkSetName,
			SortOrder:           p.SortOrder,
		})
	}
	return entries
}
