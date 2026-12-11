// 大选择集创建链（阶段4）单元测试：乙1 verify 并行化+爬坡控制器（决策1 三层：
// 会话内自适应/按盘记忆/偏好钉死）、乙3 发射流水线化与双计数进度、甲1 进度首
// 反馈与时间节流、甲3/决策3 取消通路、甲4 verify 期心跳、风险5/6/7/10 锚定与
// 阶段3 磁盘对账语义在并行/取消路径下的等价保持；决策5/契约 24（插件RPC超时与
// 取消贯通·阶段5）：宿主放弃本次调用（调用上下文取消）后核对哈希循环停止。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lvfeng-z/library-squirrel-sdk/contract"
	sdkdto "github.com/lvfeng-z/library-squirrel-sdk/dto"
)

// —— 合成直驱夹具（多目录多作品、空链含义=纯 local 批次）——

// stepClock 可步进时钟（进度节流与爬坡窗口的注入面）。
type stepClock struct {
	mu   sync.Mutex
	t    time.Time
	step time.Duration // 每次读取前进的步长（0=冻结）
}

func (c *stepClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(c.step)
	return c.t
}

func (c *stepClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// emitDirectCfg 直驱 emitSelectedWorks 的夹具配置（零值=生产默认行为面）。
type emitDirectCfg struct {
	pinned     int           // 偏好钉死并发（0=自动轨）
	batchCount int           // 单批条数界（0=生产 2 万；小值驱动多批流水线）
	clockStep  time.Duration // 进度时钟步长（缺省 0=冻结时钟——中间值全被节流）
	fileBytes  int           // 每文件内容字节数（缺省=小内容；心跳测试放大）
	reporter   sdkdto.HeartbeatReporter
}

// newParallelEmitFixture 合成多目录作品环境（dirs 目录 × 每目录 files 个文件，
// 域序=目录迭代序）：works 按入序即域序，会话快照空（无含义链——纯 local 批次，
// 归属走文件名形态裁决），返回直驱所需的全部句柄。
func newParallelEmitFixture(t *testing.T, dirs, files int, cfg emitDirectCfg) (string, *LocalImportWorkFetcher, *SessionManager, *workbenchTestCtx, *WorkbenchSession, []*SelectableWork) {
	t.Helper()
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	if cfg.pinned > 0 {
		ctx.prefs = map[string]*sdkdto.PreferenceValue{
			createHashConcurrencyPrefKey: {Data: strconv.Itoa(cfg.pinned)},
		}
	}
	m := NewSessionManagerWithStore(ctx, nil, store)
	// 内容基线：按目录+文件序号派生异内容（公式确定，跨夹具同式等值：串行/
	// 并行指纹比对不受影响）——路径型身份（lp1-）下内容不再参与相撞判据，
	// 保留派生仅为指纹公式确定。
	base := "parallel-fixture-content"
	if cfg.fileBytes > 0 {
		base = strings.Repeat("b", cfg.fileBytes)
	}
	var works []*SelectableWork
	for d := 0; d < dirs; d++ {
		dirKey := fmt.Sprintf("目录%02d", d)
		for f := 0; f < files; f++ {
			name := fmt.Sprintf("文件%02d.jpg", f)
			rel := dirKey + "/" + name
			writeTestFile(t, root+"/"+dirKey+"/"+name, fmt.Sprintf("%s-%02d-%02d", base, d, f))
			works = append(works, &SelectableWork{
				WorkID: "f:" + rel, DirRelKey: dirKey, Files: []string{rel},
			})
		}
	}
	clock := &stepClock{t: time.Now(), step: cfg.clockStep}
	h := &LocalImportWorkFetcher{
		sessions: m, ctx: ctx,
		hostContractFn: func() uint32 { return createChildrenBatchMinHostContract },
		progressNow:    clock.now,
	}
	if cfg.batchCount > 0 {
		h.childrenBatchCountLimit = cfg.batchCount
	}
	return root, h, m, ctx, &WorkbenchSession{Snapshot: &RecognitionSnapshot{}}, works
}

// runEmitDirect 直驱 emitSelectedWorks 并收卷全部发射条目（同步收尾；调用
// 上下文取 Background——既有用例无宿主取消面）。
func runEmitDirect(t *testing.T, h *LocalImportWorkFetcher, root string, sess *WorkbenchSession, works []*SelectableWork, reporter sdkdto.HeartbeatReporter) ([]*sdkdto.CreateStreamItem, string, bool) {
	return runEmitDirectCtx(t, context.Background(), h, root, sess, works, reporter)
}

// runEmitDirectCtx 直驱 emitSelectedWorks（调用上下文可注入——契约 24 宿主
// 放弃〔决策5〕用例）并收卷全部发射条目（同步收尾）。
func runEmitDirectCtx(t *testing.T, ctx context.Context, h *LocalImportWorkFetcher, root string, sess *WorkbenchSession, works []*SelectableWork, reporter sdkdto.HeartbeatReporter) ([]*sdkdto.CreateStreamItem, string, bool) {
	t.Helper()
	ch := make(chan *sdkdto.CreateStreamItem, 64)
	var items []*sdkdto.CreateStreamItem
	var reason string
	var cancelled bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		reason, cancelled = h.emitSelectedWorks(ctx, root, sess, works, "直驱批次", ch, reporter)
		close(ch)
	}()
	for item := range ch {
		items = append(items, item)
	}
	wg.Wait()
	return items, reason, cancelled
}

// workIdentityIDRe 指纹归一用的 lp1- 本地身份形态（64 位小写十六进制摘要）。
var workIdentityIDRe = regexp.MustCompile(`lp1-[0-9a-f]{64}`)

// itemFingerprint 发射条目序列的逐字节指纹（父块取内联子行 JSON——父身份含
// 毫秒时间戳跨运行必不同，不参与比对；批次块取子行 JSON+last 位；库根绝对路径
// 归一为 ROOT 占位、lp1- 本地身份按首见序归一为 lp1-#N——跨夹具仅根不同，而
// 身份摘要含根路径成分且不可逆，按两夹具一致的域序做首见映射后逐位等值，身份
// 等值关系〔同文件同 ID、异文件异 ID〕仍被逐位保留）。
func itemFingerprint(t *testing.T, root string, items []*sdkdto.CreateStreamItem) []string {
	t.Helper()
	normalize := func(s string) string {
		esc1 := strings.ReplaceAll(root, `\`, `\\`) // JSON 一层转义（url 字段）
		esc2 := strings.ReplaceAll(esc1, `\`, `\\`) // 二层转义（pluginData 内嵌 JSON 字段）
		s = strings.ReplaceAll(s, esc2, "ROOT")
		return strings.ReplaceAll(s, esc1, "ROOT")
	}
	// lp1- 本地身份按首见序编号归一（不可逆摘要不能按根替换，映射序=域序保证跨夹具对齐）
	idSeq := 0
	ids := map[string]string{}
	canon := func(s string) string {
		return workIdentityIDRe.ReplaceAllStringFunc(s, func(m string) string {
			if alias, ok := ids[m]; ok {
				return alias
			}
			alias := fmt.Sprintf("%s#%d", workIdentityPrefix, idSeq)
			idSeq++
			ids[m] = alias
			return alias
		})
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if task := it.Task(); task != nil {
			b, err := json.Marshal(task.Children)
			if err != nil {
				t.Fatalf("序列化父块子行失败: %v", err)
			}
			out = append(out, "T:"+canon(normalize(string(b))))
			continue
		}
		if batch := it.ChildrenBatch(); batch != nil {
			b, err := json.Marshal(struct {
				Items []*sdkdto.TaskCreateChildResponse `json:"i"`
				Last  bool                              `json:"l"`
			}{batch.Items, batch.Last})
			if err != nil {
				t.Fatalf("序列化批次块失败: %v", err)
			}
			out = append(out, "B:"+canon(normalize(string(b))))
		}
	}
	return out
}

// createProgressEvents 按发布序抽取 createProgress 事件。
func createProgressEvents(t *testing.T, ctx *workbenchTestCtx) []workbenchFrontendEvent {
	t.Helper()
	var out []workbenchFrontendEvent
	for _, evt := range collectWorkbenchEvents(t, ctx) {
		if evt.Kind == workbenchEventCreateProgress {
			out = append(out, evt)
		}
	}
	return out
}

// phaseEvents 按发布序抽取指定相的 createProgress 事件。
func phaseEvents(t *testing.T, ctx *workbenchTestCtx, phase string) []workbenchFrontendEvent {
	t.Helper()
	var out []workbenchFrontendEvent
	for _, evt := range createProgressEvents(t, ctx) {
		if evt.Phase == phase {
			out = append(out, evt)
		}
	}
	return out
}

// 退出标准①：并行输出=串行基准逐字节全等锚（乙1 保序不变量——重排缓冲按域序
// 逐件放行，并发度只影响速度不影响子行序；偏好钉死 1=串行基准、8=并行满档）。
func TestParallelEmitByteIdenticalToSerialBaseline(t *testing.T) {
	const dirs, files = 12, 2
	serialRoot, serialH, _, _, serialSess, works := newParallelEmitFixture(t, dirs, files, emitDirectCfg{pinned: 1, batchCount: 3})
	serialWorks := append([]*SelectableWork(nil), works...)
	parallelRoot, parallelH, _, _, parallelSess, parallelWorks := newParallelEmitFixture(t, dirs, files, emitDirectCfg{pinned: 8, batchCount: 3})

	serialItems, reason, cancelled := runEmitDirect(t, serialH, serialRoot, serialSess, serialWorks, sdkdto.NoopHeartbeat{})
	if reason != "" || cancelled {
		t.Fatalf("串行基准不应中止: reason=%s cancelled=%v", reason, cancelled)
	}
	parallelItems, reason, cancelled := runEmitDirect(t, parallelH, parallelRoot, parallelSess, parallelWorks, sdkdto.NoopHeartbeat{})
	if reason != "" || cancelled {
		t.Fatalf("并行满档不应中止: reason=%s cancelled=%v", reason, cancelled)
	}

	want, got := itemFingerprint(t, serialRoot, serialItems), itemFingerprint(t, parallelRoot, parallelItems)
	if len(want) != len(got) {
		t.Fatalf("并行与串行条目数应全等（%d vs %d）", len(want), len(got))
	}
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("第 %d 条目并行与串行逐字节不等:\n串行 %s\n并行 %s", i, want[i], got[i])
		}
	}
	// 确证批界真实生效（非单批全内联的平凡全等）：多批次且末批唯一 last
	batches := emittedBatches(parallelItems)
	if len(batches) < 2 {
		t.Fatalf("小批界注入应产生多批次（实得 %d 批），平凡单批形态不构成并行锚定", len(batches))
	}
	lastCount := 0
	for _, b := range batches {
		if b.Last {
			lastCount++
		}
	}
	if lastCount != 1 || !batches[len(batches)-1].Last {
		t.Fatalf("末批 last 应唯一且居末（last 计数 %d）", lastCount)
	}
}

// 退出标准②：爬坡控制器决策表（决策1 会话内自适应）——注入吞吐序列覆盖升
// （+2 上限 8）/降（跌超 20% 减半）/定格（降后不再升）/缓存命中零字节（风险5：
// 缓存命中不产生读 IO 不计入窗口，虚高吞吐不得误升档）与速率 seam（窗口字节/秒
// 与裁决同源）。
func TestHashThrottleDecisionTable(t *testing.T) {
	t.Run("升档+2 上限8、跌超20%减半定格、定格后不再升", func(t *testing.T) {
		clock := &stepClock{t: time.Now()}
		var adjusts []int
		var remembered []int
		th := newHashThrottle(hashThrottleConfig{initial: 4, now: clock.now,
			adjust:   func(n int) { adjusts = append(adjusts, n) },
			remember: func(n int) { remembered = append(remembered, n) }})
		// 每窗投喂一次真实读盘字节（时钟步进一个窗长——窗界即投喂边界；裁决在
		// 下一窗滚动时对该窗执行，即断言滞后一拍）
		feed := func(bytes int64) {
			clock.advance(hashRampWindow)
			th.noteReadBytes(bytes)
		}
		feed(100) // 首窗（无基准）
		feed(200) // 首窗裁决：无基准不动；本窗 200
		if th.limit() != 4 {
			t.Fatalf("首窗无基准不得动并发，实际 %d", th.limit())
		}
		feed(300) // 裁决 200>100 → 升 4→6
		if th.limit() != 6 {
			t.Fatalf("较前窗提升应 +2（4→6），实际 %d", th.limit())
		}
		feed(400) // 裁决 300>200 → 升 6→8
		if th.limit() != 8 {
			t.Fatalf("连续提升应到自适应上限 8，实际 %d", th.limit())
		}
		feed(500) // 裁决 400>300 → 已达上限不动
		feed(100) // 裁决 500>400 → 上限不动（仍在高位）
		if th.limit() != 8 {
			t.Fatalf("上限 8 不得再升，实际 %d", th.limit())
		}
		feed(50)   // 裁决 100<500×0.8 → 减半 8→4 并定格
		feed(2000) // 裁决 50<100×0.8：再跌——已定格不动
		feed(3000) // 裁决 2000>50：回升——已定格不动
		if th.limit() != 4 {
			t.Fatalf("定格后吞吐变化不得改并发，实际 %d", th.limit())
		}
		if len(remembered) != 1 || remembered[0] != 4 {
			t.Fatalf("定格值应恰回调一次按盘记忆（4），实际 %v", remembered)
		}
		if len(adjusts) != 3 || adjusts[0] != 6 || adjusts[1] != 8 || adjusts[2] != 4 {
			t.Fatalf("并发变化回调序列应为 [6 8 4]（升两档+减半定格；上限/定格维持不回调），实际 %v", adjusts)
		}
	})
	t.Run("偏好钉死轨：吞吐序列不改并发（升不升、跌不降不定格）", func(t *testing.T) {
		clock := &stepClock{t: time.Now()}
		var adjusts []int
		var remembered []int
		th := newHashThrottle(hashThrottleConfig{initial: 16, pinned: true, now: clock.now,
			adjust:   func(n int) { adjusts = append(adjusts, n) },
			remember: func(n int) { remembered = append(remembered, n) }})
		for _, b := range []int64{100, 1000, 1, 10000} { // 连升后骤跌
			clock.advance(hashRampWindow)
			th.noteReadBytes(b)
		}
		if th.limit() != 16 {
			t.Fatalf("钉死轨并发恒定 16，实际 %d", th.limit())
		}
		if len(adjusts) != 0 || len(remembered) != 0 {
			t.Fatalf("钉死轨不应有并发变化/定格记忆，实际 adjusts=%v remembered=%v", adjusts, remembered)
		}
	})
	t.Run("缓存命中零字节不误升档（风险5 seam）", func(t *testing.T) {
		clock := &stepClock{t: time.Now()}
		var adjusts []int
		th := newHashThrottle(hashThrottleConfig{initial: 4, now: clock.now,
			adjust: func(n int) { adjusts = append(adjusts, n) }})
		clock.advance(hashRampWindow)
		th.noteReadBytes(1000) // 前窗真实读盘 1000B
		clock.advance(hashRampWindow)
		// 本窗：真实读盘 1000B + 阶段5 哈希缓存命中 5000B（缓存命中零读盘字节——
		// noteReadBytes 是窗口唯一进数口，命中路径不产生调用）
		th.noteReadBytes(1000)
		if th.limit() != 4 {
			t.Fatalf("缓存命中字节不得计入窗口（计入则 6000>1000 误升 6），实际 %d", th.limit())
		}
		if len(adjusts) != 0 {
			t.Fatalf("本窗不应有并发变化回调，实际 %v", adjusts)
		}
	})
	t.Run("速率字段与裁决同窗口统计（seam）", func(t *testing.T) {
		clock := &stepClock{t: time.Now()}
		th := newHashThrottle(hashThrottleConfig{initial: 4, now: clock.now})
		clock.advance(hashRampWindow)
		th.noteReadBytes(100)
		clock.advance(time.Second)
		if rate := th.windowRate(); rate != 100 {
			t.Fatalf("窗口速率应=窗口字节/流逝秒（100B/1s=100），实际 %d", rate)
		}
	})
}

// 退出标准②补充：三层裁决（决策1）——偏好钉死（1-16）优先、按盘记忆（卷序列号
// 独立键）次之、缺省 4；非法偏好回退自动轨。
func TestHashThrottleThreeLayerResolution(t *testing.T) {
	t.Run("偏好钉死优先（初始并发=偏好值）", func(t *testing.T) {
		_, h, _, _, _, _ := newParallelEmitFixture(t, 1, 1, emitDirectCfg{pinned: 12})
		if got := h.resolveHashThrottle(`D:\whatever`).limit(); got != 12 {
			t.Fatalf("偏好 12 应钉死初始并发 12，实际 %d", got)
		}
	})
	t.Run("按盘记忆：定格值经卷序列号键冷启直起", func(t *testing.T) {
		root, h, _, ctx, _, _ := newParallelEmitFixture(t, 1, 1, emitDirectCfg{})
		serial := volumeSerialOfPath(root)
		if serial == "" {
			t.Skip("本环境取不到卷序列号（非 Windows 兜底），按盘记忆面缺席")
		}
		if err := ctx.store.SetValue(hashConcurrencyDiskKey(serial), "6"); err != nil {
			t.Fatalf("预置按盘记忆失败: %v", err)
		}
		if got := h.resolveHashThrottle(root).limit(); got != 6 {
			t.Fatalf("同盘冷启应直起记忆值 6，实际 %d", got)
		}
		// 定格回写面：remember 落 KV、下次解析读到（记忆值即定格值——含低于默认值）
		h.rememberHashConcurrency(serial, 2)
		if got := h.resolveHashThrottle(root).limit(); got != 2 {
			t.Fatalf("定格回写后应直起 2，实际 %d", got)
		}
	})
	t.Run("缺省自动轨=4", func(t *testing.T) {
		root, h, _, _, _, _ := newParallelEmitFixture(t, 1, 1, emitDirectCfg{})
		if got := h.resolveHashThrottle(root).limit(); got != hashConcurrencyDefault {
			t.Fatalf("无偏好无记忆应缺省 %d，实际 %d", hashConcurrencyDefault, got)
		}
	})
	t.Run("非法偏好回退自动轨", func(t *testing.T) {
		_, h, _, ctx, _, _ := newParallelEmitFixture(t, 1, 1, emitDirectCfg{})
		ctx.mu.Lock()
		ctx.prefs = map[string]*sdkdto.PreferenceValue{
			createHashConcurrencyPrefKey: {Data: "20"},
		}
		ctx.mu.Unlock()
		if got := h.resolveHashThrottle(`D:\whatever`).limit(); got != hashConcurrencyDefault {
			t.Fatalf("超域偏好（20>16）应回退默认 %d，实际 %d", hashConcurrencyDefault, got)
		}
	})
}

// 退出标准⑤：首事件 done=0/total=N 与时间节流时序锚（甲1/风险7——末发必须恒发
// 且晚于一切中间值；节流中间值按 ≥2s 时钟放行）。
func TestCreateProgressFirstFeedbackAndTimeThrottle(t *testing.T) {
	const dirs, files = 6, 2
	const worksTotal = dirs * files // 每文件一件单文件作品：核对相计数按作品=文件数
	t.Run("冻结时钟：中间值节流只剩首反馈与终值", func(t *testing.T) {
		root, h, _, ctx, sess, works := newParallelEmitFixture(t, dirs, files, emitDirectCfg{clockStep: 0})
		items, reason, cancelled := runEmitDirect(t, h, root, sess, works, sdkdto.NoopHeartbeat{})
		if reason != "" || cancelled {
			t.Fatalf("直驱不应中止: %s / %v", reason, cancelled)
		}
		if len(items) == 0 {
			t.Fatalf("应正常发射子行")
		}
		verify := phaseEvents(t, ctx, createPhaseVerify)
		// 冻结时钟：首反馈 (0,N) → 节流器首放一条中间值 (1,N) → 终值 (N,N) 恒发
		want := []int{0, 1, worksTotal}
		if len(verify) != len(want) {
			t.Fatalf("冻结时钟下核对相事件应为 %v，实际 %d 条", want, len(verify))
		}
		for i, evt := range verify {
			if evt.Done != want[i] || evt.Total != worksTotal {
				t.Fatalf("第 %d 条核对事件应为 (%d/%d)，实际 (%d/%d)", i, want[i], worksTotal, evt.Done, evt.Total)
			}
		}
		final := verify[len(verify)-1]
		if final.Done != worksTotal || final.Total != worksTotal {
			t.Fatalf("末发应为终值 %d/%d，实际 %+v", worksTotal, worksTotal, final)
		}
	})
	t.Run("步进时钟：逐值放行、单调递增、终值殿后", func(t *testing.T) {
		root, h, _, ctx, sess, works := newParallelEmitFixture(t, dirs, files, emitDirectCfg{clockStep: 3 * time.Second})
		if _, reason, cancelled := runEmitDirect(t, h, root, sess, works, sdkdto.NoopHeartbeat{}); reason != "" || cancelled {
			t.Fatalf("直驱不应中止: %s / %v", reason, cancelled)
		}
		verify := phaseEvents(t, ctx, createPhaseVerify)
		if len(verify) != worksTotal+1 {
			t.Fatalf("步进时钟（3s≥2s）下核对相事件应逐值放行共 %d 条，实际 %d", worksTotal+1, len(verify))
		}
		for i, evt := range verify {
			if evt.Done != i || evt.Total != worksTotal {
				t.Fatalf("核对事件应单调递增（第 %d 条 done=%d）", i, evt.Done)
			}
		}
		last := verify[len(verify)-1]
		if last.Done != last.Total {
			t.Fatalf("末发必须恒发且为终值（%d/%d）", last.Done, last.Total)
		}
	})
}

// 退出标准⑦：重叠期双计数进度事件序列锚（乙3——核对行〔X/N〕与发射行〔子行
// 数〕并存：首批发射起发射行出现、核对终值后发射行仍在推进直至终值；事件按
// phase 分道）。
func TestOverlappingDualCountProgress(t *testing.T) {
	const dirs, files = 5, 2
	const worksTotal = dirs * files // 每文件一件单文件作品：核对相计数按作品=文件数
	root, h, _, ctx, sess, works := newParallelEmitFixture(t, dirs, files,
		emitDirectCfg{batchCount: 1, clockStep: 3 * time.Second})
	items, reason, cancelled := runEmitDirect(t, h, root, sess, works, sdkdto.NoopHeartbeat{})
	if reason != "" || cancelled {
		t.Fatalf("直驱不应中止: %s / %v", reason, cancelled)
	}
	if len(emittedBatches(items)) < 2 {
		t.Fatalf("小批界应产生多批次驱动重叠期")
	}
	events := createProgressEvents(t, ctx)
	verifyAt, createAt := map[int]int{}, map[int]int{}
	var verifyDone, createDone []int
	for i, evt := range events {
		switch evt.Phase {
		case createPhaseVerify:
			verifyAt[len(verifyDone)] = i
			verifyDone = append(verifyDone, evt.Done)
		case createPhaseCreate:
			createAt[len(createDone)] = i
			createDone = append(createDone, evt.Done)
		}
	}
	// 核对相：首反馈 0 → 终值 N（逐值在场）
	if len(verifyDone) != worksTotal+1 || verifyDone[0] != 0 || verifyDone[len(verifyDone)-1] != worksTotal {
		t.Fatalf("核对行应为 0..%d 全序列，实际 %v", worksTotal, verifyDone)
	}
	// 发射行：自首批发射起出现、递增、终值=实际子行数（核对终值之后仍在场）
	if len(createDone) < 2 || createDone[0] == 0 {
		t.Fatalf("发射行应自首批发射起出现（首事件即非零计数），实际 %v", createDone)
	}
	for i := 1; i < len(createDone); i++ {
		if createDone[i] <= createDone[i-1] {
			t.Fatalf("发射行计数应递增，实际 %v", createDone)
		}
	}
	if want := dirs * files; createDone[len(createDone)-1] != want {
		t.Fatalf("发射行终值应=实际子行数 %d，实际 %v", want, createDone)
	}
	// 重叠锚定：首个发射行事件先于核对终值（核对完成前发射已在推进）；发射
	// 终值晚于核对终值（核对行消失后发射行存活至收尾）
	firstCreateIdx, verifyFinalIdx := createAt[0], verifyAt[len(verifyDone)-1]
	lastCreateIdx := createAt[len(createDone)-1]
	if firstCreateIdx >= verifyFinalIdx {
		t.Fatalf("重叠期锚定失败：首发射行事件（idx=%d）应先于核对终值（idx=%d）", firstCreateIdx, verifyFinalIdx)
	}
	if lastCreateIdx <= verifyFinalIdx {
		t.Fatalf("发射行终值（idx=%d）应晚于核对终值（idx=%d）", lastCreateIdx, verifyFinalIdx)
	}
	// 核对行消失锚：核对终值后不得再出现核对相事件
	for i := verifyFinalIdx + 1; i < len(events); i++ {
		if events[i].Phase == createPhaseVerify {
			t.Fatalf("核对完成后核对行应消失（idx=%d 又现核对事件）", i)
		}
	}
}

// 退出标准④：verify 期心跳在场（甲4——放行循环按节拍上报，注入短节拍 +
// 计数上报器锚定「verify 期有心跳块」；生产节拍=20s 恰配 SDK 限频与宿主 60s
// 空闲窗）。
func TestVerifyHeartbeatDuringEmit(t *testing.T) {
	if createVerifyHeartbeatTick != 20*time.Second {
		t.Fatalf("生产心跳节拍应为 20s（恰配 SDK 限频窗），实际 %v", createVerifyHeartbeatTick)
	}
	// 40 目录 × 256KB：拉长 verify 相确保多个节拍窗；注入 2ms 节拍
	root, h, _, _, sess, works := newParallelEmitFixture(t, 40, 1, emitDirectCfg{fileBytes: 256 << 10})
	h.verifyHeartbeatTick = 2 * time.Millisecond
	reporter := &countingStubReporter{}
	if _, reason, cancelled := runEmitDirect(t, h, root, sess, works, reporter); reason != "" || cancelled {
		t.Fatalf("直驱不应中止: %s / %v", reason, cancelled)
	}
	if got := reporter.count.Load(); got < 3 {
		t.Fatalf("verify 期应按节拍多次上报心跳（≥3），实际 %d 次", got)
	}
}

// —— 全链夹具（宿主桩驱动：ApplyCreateTasks → CreateTask RPC 桩 → 插件 Create
// 过滤产出分支，钩子注入取消时机）——

// hookedHostCtx 宿主桩：同步递归消费插件过滤产出流（与 recursiveCreateTaskCtx
// 同构），叠加三个注入钩子——preConsume（RPC 入口=零发射阶段取消面）、onItem
// （每收一个批次块=发射中取消面）、onDrained（流收完=已收批取消竞态面，风险10）。
type hookedHostCtx struct {
	workbenchTestCtx
	fetcher      *LocalImportWorkFetcher
	root         string
	preConsume   func()
	onItem       func(batchCount int)
	onDrained    func()
	mu           sync.Mutex
	items        []*sdkdto.CreateStreamItem
	cancelResps  []string
	intentKind   sdkdto.CreateIntentKind
	lastBatch    bool
	childrenSeen int
}

func (c *hookedHostCtx) CreateTask(url string) (*sdkdto.CreateTaskResult, error) {
	if c.preConsume != nil {
		c.preConsume()
	}
	result, err := c.fetcher.Create(context.Background(), url)
	if err != nil {
		return nil, err
	}
	if result.Items() == nil {
		return nil, fmt.Errorf("过滤产出应为条目形态流式结果")
	}
	added := 0
	batchCount := 0
	for item := range result.Items() {
		c.mu.Lock()
		c.items = append(c.items, item)
		c.mu.Unlock()
		if task := item.Task(); task != nil {
			added += len(task.Children)
		} else if batch := item.ChildrenBatch(); batch != nil {
			added += len(batch.Items)
			batchCount++
			if batch.Last {
				c.mu.Lock()
				c.lastBatch = true
				c.mu.Unlock()
			}
			if c.onItem != nil {
				c.onItem(batchCount)
			}
		}
	}
	if c.onDrained != nil {
		c.onDrained()
	}
	c.mu.Lock()
	c.childrenSeen = added
	c.mu.Unlock()
	if kind, _ := result.Intent(); kind != sdkdto.CreateIntentNone {
		c.mu.Lock()
		c.intentKind = kind
		c.mu.Unlock()
		return &sdkdto.CreateTaskResult{Succeed: true, AddedQuantity: 0}, nil
	}
	if reason := result.Reason(); reason != "" {
		return &sdkdto.CreateTaskResult{Succeed: false, Msg: reason}, nil
	}
	return &sdkdto.CreateTaskResult{Succeed: true, AddedQuantity: added}, nil
}

// cancelNow 记录一次取消请求的受理结论。
func (c *hookedHostCtx) cancelNow() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancelResps = append(c.cancelResps, requestCreateCancel(c.root))
}

// newCreateChainFixture 全链环境（样例树+全量识别+宿主桩）：selection=6 作品
// （多轨 2 件、已识别 1 件、f:序列三成员）→ 6 子行；fetcher 可注入面直改。
func newCreateChainFixture(t *testing.T, onItem func(int), preConsume func(), onDrained func()) (string, *SessionManager, *hookedHostCtx) {
	t.Helper()
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &hookedHostCtx{workbenchTestCtx: workbenchTestCtx{store: store}, root: root,
		preConsume: preConsume, onItem: onItem, onDrained: onDrained}
	ctx.library = libraryFixture{localAuthors: []string{"库内作者名"}}
	m := NewSessionManagerWithStore(ctx, nil, store)
	profile := &RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: selectionTestRules(t)}
	if err := SaveProfile(store, profile); err != nil {
		t.Fatalf("写入测试规则档案失败: %v", err)
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	selectionSampleTree(t, root)
	if err := m.runFullRecognition(root); err != nil {
		t.Fatalf("全量识别失败: %v", err)
	}
	ctx.fetcher = &LocalImportWorkFetcher{sessions: m, ctx: ctx,
		hostContractFn: func() uint32 { return createChildrenBatchMinHostContract }}
	return root, m, ctx
}

// selectAllFive 写入 6 作品选择集（6 子行）。
func selectAllFive(t *testing.T, m *SessionManager, root string) {
	t.Helper()
	if _, err := m.SetSelection(root, []string{
		"fs:多轨/【作者B】标题2.jpg", "fs:多轨/【作者C】标题3.jpg", "fs:已识别/【作者A】标题1.jpg",
		"fs:序列/前缀名_001.jpg", "fs:序列/前缀名_002.jpg", "fs:序列/前缀名_003.jpg",
	}); err != nil {
		t.Fatalf("写入选择集失败: %v", err)
	}
}

// waitForRunGateOpen 轮询等待创建闸门释放：重发起不再以「创建进行中」拒绝即视为
// 已释放（成功=新运行已启动；其他错误如「未选择」同样证明闸门不在拒绝位）。
func waitForRunGateOpen(t *testing.T, m *SessionManager, root string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, err := m.ApplyCreateTasks(root, "", false); err == nil || !strings.Contains(err.Error(), "创建进行中") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("终态后闸门应及时释放（创建进行中拒绝持续超 2s）")
}

// 退出标准③：取消单测（甲3/决策3）——置位后流无 last 收流（宿主未收批统一回滚
// 面）+取消意图块+闸门释放；零发射阶段（verify 中）取消直接终态。
func TestCancelCreateMidEmission(t *testing.T) {
	var ctx *hookedHostCtx
	root, m, ctx := newCreateChainFixture(t,
		func(batchCount int) {
			if batchCount == 2 { // 第 2 个批次块到达后置取消（发射相/重叠期）
				ctx.cancelNow()
			}
		}, nil, nil)
	ctx.fetcher.childrenBatchCountLimit = 1 // 单子行成批：首批尽早发射
	selectAllFive(t, m, root)

	started, _, err := m.ApplyCreateTasks(root, "取消批次", false)
	if err != nil || !started {
		t.Fatalf("创建编排应立即应答已开始: started=%v err=%v", started, err)
	}
	done := waitForWorkbenchEvent(t, ctx, workbenchEventCreateDone)
	if done.Success {
		t.Fatalf("取消后终态不应为成功，实际: %s", done.Message)
	}
	if !strings.Contains(done.Message, "已取消创建") || !strings.Contains(done.Message, "已删") {
		t.Fatalf("取消终态应携带清理量文案，实际 %q", done.Message)
	}
	if done.Done == 0 || done.Done >= done.Total {
		t.Fatalf("部分发射后取消应携带部分清理计数（0 < X < N），实际 %+v", done)
	}
	// 受理结论=已受理；流收尾形态=无 last 收流（宿主未收批回滚面）+取消意图块
	ctx.mu.Lock()
	resps := append([]string(nil), ctx.cancelResps...)
	items := append([]*sdkdto.CreateStreamItem(nil), ctx.items...)
	intent := ctx.intentKind
	lastBatch := ctx.lastBatch
	ctx.mu.Unlock()
	if len(resps) != 1 || resps[0] != createCancelAccepted {
		t.Fatalf("发射中取消应受理为 cancelling，实际 %v", resps)
	}
	if lastBatch {
		t.Fatalf("取消收流不得发射末批 last（宿主按未收批统一回滚），实得 last 已发")
	}
	if intent != sdkdto.CreateIntentCancelled {
		t.Fatalf("取消收尾应以意图块「已取消」收流，实际 %v", intent)
	}
	// 选择集保留 + 闸门释放（重发起不被「创建进行中」拒绝）
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(sess.Selection) == 0 {
		t.Fatalf("取消终态应保留选择集")
	}
	_ = items
	waitForRunGateOpen(t, m, root)
	// 重发起的创建应收尾（闸门释放后的净空验证），等待其终态避免泄漏干扰后续测试
	waitForWorkbenchEvent(t, ctx, workbenchEventCreateDone)
}

// 退出标准③（零发射阶段）：verify 中取消——无开批父无行可删、直接终态（部分
// 完成计数不出现）。
func TestCancelCreateZeroEmission(t *testing.T) {
	t.Run("全链：RPC 入口即取消（置位先于 arm 的窄窗）", func(t *testing.T) {
		var ctx *hookedHostCtx
		root, m, ctx := newCreateChainFixture(t, nil, func() { ctx.cancelNow() }, nil)
		selectAllFive(t, m, root)
		if started, _, err := m.ApplyCreateTasks(root, "", false); err != nil || !started {
			t.Fatalf("创建编排应立即应答已开始: %v / %v", started, err)
		}
		done := waitForWorkbenchEvent(t, ctx, workbenchEventCreateDone)
		if done.Success || !strings.Contains(done.Message, "已取消创建：尚未发射任何子任务") {
			t.Fatalf("零发射阶段取消应为直接取消终态，实际 %q", done.Message)
		}
		ctx.mu.Lock()
		resps := append([]string(nil), ctx.cancelResps...)
		items := append([]*sdkdto.CreateStreamItem(nil), ctx.items...)
		intent := ctx.intentKind
		ctx.mu.Unlock()
		if len(resps) != 1 || resps[0] != createCancelAccepted || len(items) != 0 || intent != sdkdto.CreateIntentCancelled {
			t.Fatalf("零发射取消应受理+零条目+取消意图，实际 resps=%v items=%d intent=%v", resps, len(items), intent)
		}
		if sess, err := m.SessionOf(root); err != nil || len(sess.Selection) == 0 {
			t.Fatalf("零发射取消应保留选择集")
		}
		waitForRunGateOpen(t, m, root)
		waitForWorkbenchEvent(t, ctx, workbenchEventCreateDone)
	})
	t.Run("直驱：verify 前置位即零发射取消收尾", func(t *testing.T) {
		root, h, _, _, sess, works := newParallelEmitFixture(t, 4, 2, emitDirectCfg{})
		beginCreateRun(root)
		defer endCreateRun(root)
		if resp := requestCreateCancel(root); resp != createCancelAccepted {
			t.Fatalf("在途取消应受理，实际 %q", resp)
		}
		items, reason, cancelled := runEmitDirect(t, h, root, sess, works, sdkdto.NoopHeartbeat{})
		if !cancelled || reason != "" || len(items) != 0 {
			t.Fatalf("前置取消应零发射取消收尾（cancelled=%v reason=%q items=%d）", cancelled, reason, len(items))
		}
	})
}

// 退出标准⑥：取消×完成竞态（风险10）——末批 last 已发（原子提交点）后收到的
// 取消请求应答「已完成」、不置取消位、不回滚，创建照常成功收尾（选择集清空、
// 成功终态文案）。
func TestCancelAfterCommitPointAnswerCompleted(t *testing.T) {
	var ctx *hookedHostCtx
	root, m, ctx := newCreateChainFixture(t, nil, nil, func() { ctx.cancelNow() }) // 流收完=末批 last 已发后
	selectAllFive(t, m, root)
	if started, _, err := m.ApplyCreateTasks(root, "竞态批次", false); err != nil || !started {
		t.Fatalf("创建编排应立即应答已开始: %v / %v", started, err)
	}
	done := waitForWorkbenchEvent(t, ctx, workbenchEventCreateDone)
	if !done.Success || !strings.Contains(done.Message, "已创建任务「竞态批次」") {
		t.Fatalf("提交点后的取消不应影响成功收尾，实际 %q", done.Message)
	}
	ctx.mu.Lock()
	resps := append([]string(nil), ctx.cancelResps...)
	childrenSeen := ctx.childrenSeen
	intent := ctx.intentKind
	ctx.mu.Unlock()
	if len(resps) != 1 || resps[0] != createCancelCompleted {
		t.Fatalf("末批已发后的取消请求应答 completed（已完成），实际 %v", resps)
	}
	if childrenSeen != 6 {
		t.Fatalf("原子提交点=全部子行已发射（单批全内联形态无批次块），实得 %d 子行", childrenSeen)
	}
	if intent != sdkdto.CreateIntentNone {
		t.Fatalf("成功收尾不应携带取消意图，实际 %v", intent)
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(sess.Selection) != 0 {
		t.Fatalf("成功收尾应清空选择集")
	}
	// 取消位未被置起：闸门随终态自然释放（选择集已清空，重发起以「未选择」拒绝
	//——非闸门拒绝即证明不在「创建进行中」位）
	waitForRunGateOpen(t, m, root)
}

// 退出标准（验收9·决策5/契约 24）：宿主放弃本次创建调用（调用上下文取消——
// 超时或主动取消，取消信号经 SDK 服务端透传到达插件）后核对哈希循环停止——
// 及时收尾、以 error 收流（文案携带 ctx.Err() 语义；主程序按既有异常收流统一
// 回滚未提交的任务，插件侧不回退已发射批次）、不再继续核对（进度定格）、
// 无末批 last。
func TestCreateCtxCancelStopsVerifyLoop(t *testing.T) {
	t.Run("前置取消：不进核对、零发射、error 收流", func(t *testing.T) {
		root, h, _, _, sess, works := newParallelEmitFixture(t, 6, 2, emitDirectCfg{})
		callCtx, cancel := context.WithCancel(context.Background())
		cancel()
		items, reason, cancelled := runEmitDirectCtx(t, callCtx, h, root, sess, works, sdkdto.NoopHeartbeat{})
		if cancelled {
			t.Fatalf("宿主放弃应为 error 收流而非取消意图收尾")
		}
		if reason == "" || !strings.Contains(reason, "context canceled") {
			t.Fatalf("中止原因应携带 ctx.Err() 语义，实际 %q", reason)
		}
		if len(items) != 0 {
			t.Fatalf("前置取消应零发射，实际 %d 条", len(items))
		}
	})
	t.Run("核对中途取消：停止核对、进度定格、及时收尾", func(t *testing.T) {
		// 100 目录 × 1MB、钉死并发 1：串行核对拉长相（取消信号落地时剩余量
		// 不应跑完）；步进时钟让逐件核对进度事件全量放行（取消时机观测面）；
		// 单子行成批让部分发射尽早出现（无 last 的部分批次形态）。
		const dirs, files = 100, 1
		const worksTotal = dirs * files
		root, h, _, evtCtx, sess, works := newParallelEmitFixture(t, dirs, files,
			emitDirectCfg{pinned: 1, batchCount: 1, fileBytes: 1 << 20, clockStep: 3 * time.Second})
		callCtx, cancel := context.WithCancel(context.Background())
		defer cancel()

		ch := make(chan *sdkdto.CreateStreamItem, 64)
		var items []*sdkdto.CreateStreamItem
		var reason string
		var cancelled bool
		done := make(chan struct{})
		go func() {
			defer close(done)
			reason, cancelled = h.emitSelectedWorks(callCtx, root, sess, works, "宿主放弃批次", ch, sdkdto.NoopHeartbeat{})
			close(ch)
		}()
		// 核对已在跑（进度事件 Done≥3）即取消——宿主放弃信号到达
		waitForVerifyProgress(t, evtCtx, 3)
		cancel()
		for item := range ch {
			items = append(items, item)
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("宿主放弃后核对循环应及时收尾（5s 超时）")
		}
		if cancelled {
			t.Fatalf("宿主放弃应为 error 收流而非取消意图收尾，实际 reason=%q", reason)
		}
		if reason == "" || !strings.Contains(reason, "context canceled") {
			t.Fatalf("中止原因应携带 ctx.Err() 语义，实际 %q", reason)
		}
		// 部分发射在场且无末批 last（主程序按未收批统一回滚）
		if len(items) == 0 {
			t.Fatalf("流水线下早放行单元应已有部分发射（非平凡路径）")
		}
		for _, batch := range emittedBatches(items) {
			if batch.Last {
				t.Fatalf("宿主放弃收流不得发射末批 last（主程序按未收批统一回滚），实得 last 已发")
			}
		}
		// 不再继续核对：收尾时核对相进度停在半途低位（钉死并发 1：观察位 3
		// +至多 1 件在途），且等待后事件数不再增长——核对已停不是暂停
		verify := phaseEvents(t, evtCtx, createPhaseVerify)
		doneCount := 0
		if len(verify) > 0 {
			doneCount = verify[len(verify)-1].Done
		}
		if doneCount >= worksTotal || doneCount > 8 {
			t.Fatalf("取消后核对应停在半途低位（≤8 且 <%d），实际 %d", worksTotal, doneCount)
		}
		time.Sleep(200 * time.Millisecond)
		if after := len(phaseEvents(t, evtCtx, createPhaseVerify)); after != len(verify) {
			t.Fatalf("收尾后不应再出现核对相事件（%d → %d）——核对仍在继续", len(verify), after)
		}
	})
}

// waitForVerifyProgress 轮询等待核对相进度达到指定位（Done≥want）——宿主放弃
// 用例的取消时机注入面（确认核对已在跑再取消）。
func waitForVerifyProgress(t *testing.T, ctx *workbenchTestCtx, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, evt := range phaseEvents(t, ctx, createPhaseVerify) {
			if evt.Done >= want {
				return
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待核对相进度达到 %d 超时（5s）", want)
}

// 退出标准⑧：磁盘对账等价保持（阶段3 语义在并行/取消路径下不回退）——多单元
// 并行下后位单元 Stat 失败：早放行单元已发射的批次无 last 末批（宿主未收批
// 统一回滚=用户可见结局与整次中断一致）、对账文案收流、零簿记。
func TestReconcileAbortUnderPipelineKeepsNoLastSemantics(t *testing.T) {
	root, h, m, _, sess, works := newParallelEmitFixture(t, 3, 2, emitDirectCfg{batchCount: 1})
	// 删除末目录一轨（其单元在域序末位）：在先单元照常放行发射、末单元 Stat 中断
	if err := removeFile(t, root+"/目录02/文件01.jpg"); err != nil {
		t.Fatalf("删除所选文件失败: %v", err)
	}
	items, reason, cancelled := runEmitDirect(t, h, root, sess, works, sdkdto.NoopHeartbeat{})
	if cancelled {
		t.Fatalf("对账中断是失败收尾而非取消收尾")
	}
	if reason == "" || !strings.Contains(reason, "已不存在") || !strings.Contains(reason, "目录02/文件01.jpg") {
		t.Fatalf("后位单元 Stat 失败应整次中断并对账文案收流，实际 %q", reason)
	}
	// 已发射批次存在但无 last（未收批回滚面）；父块在场的部分子行同被宿主回滚
	if len(items) == 0 {
		t.Fatalf("流水线下早放行单元应已有部分发射（非平凡路径）")
	}
	for _, batch := range emittedBatches(items) {
		if batch.Last {
			t.Fatalf("对账中断不得发射末批 last（宿主按未收批统一回滚），实得 last 已发")
		}
	}
	if summary := m.takeCreateBatchSummary(root); summary.total != 0 {
		t.Fatalf("对账中止不应记录批次摘要，实际 %+v", summary)
	}
}

// 风险6 锚定：并行哈希下「文件不可访问」告警聚合成批——哈希失败 N 件仅一次
// 聚合告警（含件数与样本），不逐件洪泛。失败注入面：Windows 上 Stat 成功但
// Read 失败的形态=名字即文件路径的目录（os.Open 目录句柄可开、读必败）。
func TestHashFailureWarningAggregated(t *testing.T) {
	root := t.TempDir()
	store := newFakeSessionStore()
	ctx := &warnCountingCtx{workbenchTestCtx: workbenchTestCtx{store: store}}
	m := NewSessionManagerWithStore(ctx, nil, store)
	var works []*SelectableWork
	for d := 0; d < 5; d++ {
		dirKey := fmt.Sprintf("散%02d", d)
		rel := dirKey + "/独.jpg"
		if d%2 == 0 { // 3 件作品：轨道路径是目录——Stat 通过、哈希读失败 → 整件放弃
			if err := os.MkdirAll(root+"/"+rel, 0o755); err != nil {
				t.Fatalf("构造不可读轨道失败: %v", err)
			}
		} else {
			// 异内容：路径型身份（lp1-）下内容不参与相撞判据，路径互异即身份
			// 互异——本测试锚定的是哈希失败聚合告警，不该撞护栏。
			writeTestFile(t, root+"/"+rel, fmt.Sprintf("ok-%02d", d))
		}
		works = append(works, &SelectableWork{
			WorkID: "f:" + rel, DirRelKey: dirKey, Files: []string{rel},
		})
	}
	h := &LocalImportWorkFetcher{sessions: m, ctx: ctx,
		hostContractFn: func() uint32 { return createChildrenBatchMinHostContract }}
	items, reason, cancelled := runEmitDirect(t, h, root, &WorkbenchSession{Snapshot: &RecognitionSnapshot{}}, works, sdkdto.NoopHeartbeat{})
	if reason != "" || cancelled {
		t.Fatalf("哈希失败为整件放弃不中止创建: %s / %v", reason, cancelled)
	}
	ctx.mu.Lock()
	warns := append([]string(nil), ctx.warns...)
	ctx.mu.Unlock()
	if len(warns) != 1 || !strings.Contains(warns[0], "3 件") {
		t.Fatalf("哈希失败应聚合成一次告警（含件数），实际 %d 条: %v", len(warns), warns)
	}
	var names []string
	for _, item := range items {
		if task := item.Task(); task != nil {
			names = append(names, responseChildNames(task)...)
		} else if batch := item.ChildrenBatch(); batch != nil {
			for _, c := range batch.Items {
				names = append(names, c.TaskName)
			}
		}
	}
	if len(names) != 2 {
		t.Fatalf("应只产出可读作品的子行（2），实际 %v", names)
	}
}

// warnCountingCtx 记录 Warnf 调用的桩（聚合告警断言面）。
type warnCountingCtx struct {
	workbenchTestCtx
	warnMu sync.Mutex
	warns  []string
}

func (c *warnCountingCtx) Warnf(format string, args ...any) {
	c.warnMu.Lock()
	defer c.warnMu.Unlock()
	c.warns = append(c.warns, fmt.Sprintf(format, args...))
}

// TestCreateAggregatedReconcileFailureAbortsBatch 规则作品成员对账失败（缺失，
// 主导文件完好）=严格对账中止。阶段7 重锚：方案对「缺成员时创建链行为」留白
// （技术方案与决策详述均无明文），现行实现=任一所选文件 Stat 失败即整次创建
// 中断（work_fetch.go hashWorkFilesAllOrNothing 的对账出口），对账文案点名缺失
// 文件——不再按「整件放弃」降级：在先好作品照常放行发射，坏作品处中止，中止
// 路径不落批次摘要（无簿记）。
func TestCreateAggregatedReconcileFailureAbortsBatch(t *testing.T) {
	healthyKey := "f:剧集甲/ep01.mp4"
	brokenKey := "f:剧集乙/ep02.mp4"
	root, h, m, sess, works := aggEmitFixture(t, &RecognitionSnapshot{
		// 阶段6 机械修复：成员与产出关系由作品清单承载（旧文件行聚合字段已删除）
		Works: []SnapStructWork{
			{Key: healthyKey, WorkType: sdkdto.ResourceTypeVideo, MainFile: "剧集甲/ep01.mp4", Tracks: []SnapStructTrack{
				{Role: sdkdto.StoreRoleVideoMain, Files: []string{"剧集甲/ep01.mp4"}},
				{Role: contract.StoreTypeSubtitle, Files: []string{"剧集甲/ep01.zh.srt"}},
			}},
			{Key: brokenKey, WorkType: sdkdto.ResourceTypeVideo, MainFile: "剧集乙/ep02.mp4", Tracks: []SnapStructTrack{
				{Role: sdkdto.StoreRoleVideoMain, Files: []string{"剧集乙/ep02.mp4"}},
				{Role: contract.StoreTypeSubtitle, Files: []string{"剧集乙/ep02.zh.srt"}},
			}},
		},
		Files: []SnapFile{
			{RelPath: "剧集甲/ep01.mp4", FileName: "ep01.mp4", DirRelKey: "剧集甲", State: snapStateIdentified},
			{RelPath: "剧集甲/ep01.zh.srt", FileName: "ep01.zh.srt", DirRelKey: "剧集甲", State: snapStatePlain},
			{RelPath: "剧集乙/ep02.mp4", FileName: "ep02.mp4", DirRelKey: "剧集乙", State: snapStateIdentified},
			{RelPath: "剧集乙/ep02.zh.srt", FileName: "ep02.zh.srt", DirRelKey: "剧集乙", State: snapStatePlain},
		},
	})
	// 创建前字幕被移走：坏作品的成员缺失（主导 mp4 完好）
	if err := removeFile(t, root+"/剧集乙/ep02.zh.srt"); err != nil {
		t.Fatalf("移除成员文件失败: %v", err)
	}

	_, reason, cancelled := runEmitDirect(t, h, root, sess, works, sdkdto.NoopHeartbeat{})
	if cancelled {
		t.Fatalf("对账中止是失败收尾而非取消收尾")
	}
	if reason == "" || !strings.Contains(reason, "已不存在") || !strings.Contains(reason, "剧集乙/ep02.zh.srt") {
		t.Fatalf("成员缺失应严格对账中止并点名缺失文件，实际 %q / cancelled=%v", reason, cancelled)
	}
	// 中止路径不落簿记（批次摘要是成功收尾专属）；已发射批次无 last 的回滚面
	// 由 TestReconcileAbortUnderPipelineKeepsNoLastSemantics 专项锚定
	if summary := m.takeCreateBatchSummary(root); summary.total != 0 {
		t.Fatalf("对账中止不应记录批次摘要，实际 %+v", summary)
	}
}

// TestCreateRejectsIdentityCollision 决策16 身份相撞拦截（创建前护栏的正向锚）：
// 同批两个创建单元指向同一实际文件（同一路径→同一 lp1- 本地身份——同 ID 即同
// 身份）时创建整体拒绝，对账式文案点名两件的主文件相对路径、聚焦作品身份相同、
// 非取消收尾、不落簿记——用户取消勾选其中一件后再创建（work_fetch.go
// rejectIdentityCollision 在各单元身份算完后的放行时点逐件进行）。路径型身份下
// 「同内容不同路径」不再相撞（两件同内容成员各有独立 ID、照常同批创建——验收1
// 由 work_identity_test.go 锚定）。
func TestCreateRejectsIdentityCollision(t *testing.T) {
	root, h, m, sess, _ := aggEmitFixture(t, &RecognitionSnapshot{
		Works: []SnapStructWork{
			{Key: "f:剧集甲/ep01.mp4", RuleID: "work-a", WorkType: sdkdto.ResourceTypeVideo, MainFile: "剧集甲/ep01.mp4", Tracks: []SnapStructTrack{
				{Role: sdkdto.StoreRoleVideoMain, Files: []string{"剧集甲/ep01.mp4"}},
			}},
		},
		Files: []SnapFile{
			{RelPath: "剧集甲/ep01.mp4", FileName: "ep01.mp4", DirRelKey: "剧集甲", State: snapStateIdentified},
		},
	})
	// 两个创建单元携带同一主文件条目（同一实际路径→同一本地身份）：确指同一
	// 作品 ID 的相撞形态（异常快照/重复选择的容忍面）
	works := []*SelectableWork{
		{WorkID: "f:剧集甲/ep01.mp4", DirRelKey: "剧集甲", Files: []string{"剧集甲/ep01.mp4"}},
		{WorkID: "f:剧集甲/ep01.mp4", DirRelKey: "剧集甲", Files: []string{"剧集甲/ep01.mp4"}},
	}

	_, reason, cancelled := runEmitDirect(t, h, root, sess, works, sdkdto.NoopHeartbeat{})
	if cancelled {
		t.Fatalf("身份相撞拒绝是失败收尾而非取消收尾")
	}
	for _, want := range []string{"同批存在身份相同的两件作品", "剧集甲/ep01.mp4", "指向同一作品 ID", "取消勾选其中一件"} {
		if !strings.Contains(reason, want) {
			t.Fatalf("拒绝文案应含 %q（点名两件主文件并聚焦身份相同），实际 %q", want, reason)
		}
	}
	// 拒绝路径不落簿记（批次摘要是成功收尾专属）
	if summary := m.takeCreateBatchSummary(root); summary.total != 0 {
		t.Fatalf("身份相撞拒绝不应记录批次摘要，实际 %+v", summary)
	}
}

// cancelCreate 工作台动作分派（甲3）：受理三态应答面。
func TestCancelCreateActionDispatch(t *testing.T) {
	store := newFakeSessionStore()
	ctx := &workbenchTestCtx{store: store}
	m := NewSessionManagerWithStore(ctx, nil, store)
	// 无在途创建：错误应答
	m.HandleFrontendRequest([]byte(`{"seq":1,"action":"cancelCreate","root":` + jsonQuote(`D:\无在途`) + `}`))
	if resp := ctx.lastResponse(t); resp.OK || resp.CancelState != "" {
		t.Fatalf("无在途取消应错误应答且无 cancelState，实际 %+v", resp)
	}
	// 在途：受理应答 cancelling（登记运行态后直取）
	root := `D:\在途`
	beginCreateRun(root)
	defer endCreateRun(root)
	m.HandleFrontendRequest([]byte(`{"seq":2,"action":"cancelCreate","root":` + jsonQuote(root) + `}`))
	if resp := ctx.lastResponse(t); !resp.OK || resp.CancelState != createCancelAccepted {
		t.Fatalf("在途取消应应答 cancelling，实际 %+v", resp)
	}
	// 已收批（原子提交点后）：应答 completed
	markCreateCommitted(root)
	m.HandleFrontendRequest([]byte(`{"seq":3,"action":"cancelCreate","root":` + jsonQuote(root) + `}`))
	if resp := ctx.lastResponse(t); !resp.OK || resp.CancelState != createCancelCompleted {
		t.Fatalf("提交点后的取消应应答 completed，实际 %+v", resp)
	}
}

// TestEmitHeartbeatSurvivesChannelBackpressure 心跳节拍与发射通道背压解耦的锚定：
// 发射通道无消费方、缓冲填满时释放环阻塞在通道发送处——独立心跳 goroutine 的
// 节拍仍按注入周期在场（随放行循环驱动的节拍在阻塞期全停）。停摆解除后发射
// 完整收尾（无死锁、产出齐全）。
func TestEmitHeartbeatSurvivesChannelBackpressure(t *testing.T) {
	// 25 单文件作品 × 单批条数界 1 = 25 批 > 通道缓冲 16：消费方停摆期释放环
	// 必然阻塞在通道发送处
	root, h, _, _, sess, works := newParallelEmitFixture(t, 25, 1, emitDirectCfg{batchCount: 1})
	h.verifyHeartbeatTick = 20 * time.Millisecond
	reporter := &countingStubReporter{}
	ch := make(chan *sdkdto.CreateStreamItem, 16)
	var reason string
	var cancelled bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		reason, cancelled = h.emitSelectedWorks(context.Background(), root, sess, works, "背压批次", ch, reporter)
		close(ch)
	}()
	<-ch // 首件（父块内联批）到达即停摆消费方，通道填满后释放环阻塞
	time.Sleep(200 * time.Millisecond)
	during := reporter.count.Load()
	items := 1 // 首件已预读，收卷计数自 1 起
	for range ch {
		items++
	}
	wg.Wait()
	if during < 5 {
		t.Fatalf("通道背压期心跳节拍应在场（200ms 停摆 × 20ms 节拍应 ≥5 次），实际 %d 次", during)
	}
	if items != 25 || reason != "" || cancelled {
		t.Fatalf("背压解除后发射应完整收尾：items=%d reason=%q cancelled=%v", items, reason, cancelled)
	}
}

// —— 冲突裁决与创建校验（一文件多作品归属方案·阶段2）——

// conflictSessionKeys 冲突裁决夹具的寻址键集（两规则候选共享同一主导文件 + 一件
// 独立单文件作品）。
type conflictSessionKeys struct {
	groupIdentity string
	keyA          string // rule-a 候选（共享主导文件）
	keyB          string // rule-b 候选（共享主导文件）
	lone          string // 独立单文件作品（无冲突）
	mainRel       string
}

// conflictSessionSnapshot 冲突裁决夹具的快照（expanded 真=组内含第三规则候选
// rule-c——组变化的「候选新增」形态）：候选各带本规则的标题提取声明（同维度
// 互异值——跨规则隔离面的快照侧数据）。
func conflictSessionSnapshot(root string, expanded bool) (*RecognitionSnapshot, conflictSessionKeys) {
	keys := conflictSessionKeys{
		groupIdentity: "identity-共享/main.mp4",
		keyA:          "f:rule-a:共享/main.mp4",
		keyB:          "f:rule-b:共享/main.mp4",
		lone:          "fs:独立/单件.jpg",
		mainRel:       "共享/main.mp4",
	}
	titleDecl := func(ruleID, value string) []SnapDecl {
		return []SnapDecl{{Dimension: string(DimTitle), Value: value, Source: string(SourceFilename), RuleID: ruleID}}
	}
	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion, GeneratedAtMs: 1000, RootPath: root,
		Works: []SnapStructWork{
			{Key: keys.keyA, RuleID: "rule-a", WorkType: sdkdto.ResourceTypeVideo, MainFile: keys.mainRel,
				Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleVideoMain, Files: []string{keys.mainRel}}},
				Decls:  titleDecl("rule-a", "甲规则标题")},
			{Key: keys.keyB, RuleID: "rule-b", WorkType: sdkdto.ResourceTypeVideo, MainFile: keys.mainRel,
				Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleVideoMain, Files: []string{keys.mainRel}}},
				Decls:  titleDecl("rule-b", "乙规则标题")},
			{Key: keys.lone, WorkType: sdkdto.ResourceTypeImage, MainFile: "独立/单件.jpg",
				Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleImage, Files: []string{"独立/单件.jpg"}}}},
		},
		Conflicts: []SnapStructConflict{{IdentityKey: keys.groupIdentity, CandidateKeys: []string{keys.keyA, keys.keyB}}},
		Files: []SnapFile{
			{RelPath: keys.mainRel, FileName: "main.mp4", DirRelKey: "共享", State: snapStateIdentified},
			{RelPath: "独立/单件.jpg", FileName: "单件.jpg", DirRelKey: "独立", State: snapStateIdentified},
		},
	}
	if expanded {
		keyC := "f:rule-c:共享/main.mp4"
		snap.Works = append(snap.Works, SnapStructWork{
			Key: keyC, RuleID: "rule-c", WorkType: sdkdto.ResourceTypeVideo, MainFile: keys.mainRel,
			Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleVideoMain, Files: []string{keys.mainRel}}},
			Decls:  titleDecl("rule-c", "丙规则标题"),
		})
		snap.Conflicts = []SnapStructConflict{{IdentityKey: keys.groupIdentity, CandidateKeys: []string{keys.keyA, keys.keyB, keyC}}}
	}
	return snap, keys
}

// conflictSessionFixture 冲突裁决与创建校验的真会话夹具：临时库根落盘实际文件，
// 快照经 CreateSession+CompleteRecognition 真会话落库（裁决与创建复核走同一
// 生产通路）。
func conflictSessionFixture(t *testing.T, expanded bool) (string, *SessionManager, *workbenchTestCtx, conflictSessionKeys) {
	t.Helper()
	root := t.TempDir()
	writeTestFile(t, root+"/共享/main.mp4", "v")
	writeTestFile(t, root+"/独立/单件.jpg", "i")
	ctx := &workbenchTestCtx{store: newFakeSessionStore()}
	m := NewSessionManagerWithStore(ctx, nil, ctx.store)
	snap, keys := conflictSessionSnapshot(root, expanded)
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	if _, err := m.CompleteRecognition(root, snap); err != nil {
		t.Fatalf("注入冲突快照失败: %v", err)
	}
	return root, m, ctx, keys
}

// TestCreateConflictArbitrationGateAndSkip 创建前的冲突与裁决复核（退出标准①②③）：
// 裁决未提交的候选选择写入即拒（该组两件均不可创建）；过期勾选（仲裁后重识别
// 使候选组变化、裁决失效）触发未裁决提示——「取消创建」=提示应答后不再发起，
// 零任务零标记零运行态残留；「跳过有冲突组」=仅以其余已选且可创建作品产出任务
// （发射面复核同一推导源）；跳过后余下为空=不产出任务（运行态不残留）。
func TestCreateConflictArbitrationGateAndSkip(t *testing.T) {
	t.Run("未裁决候选勾选即拒与过期勾选触发提示", func(t *testing.T) {
		root, m, ctx, keys := conflictSessionFixture(t, false)
		// 裁决未提交：两件候选均不可创建（选择写入即拒，不部分落库）
		if _, err := m.SetSelection(root, []string{keys.keyA}); err == nil || !strings.Contains(err.Error(), "冲突组") {
			t.Fatalf("未裁决候选的勾选应被拒，实际 %v", err)
		}
		// 裁决 A 后可勾选 A；重识别组内新增第三候选 → 裁决失效（重新待裁），
		// 已落库勾选成为过期勾选
		if _, err := m.ArbitrateConflict(root, keys.groupIdentity, keys.keyA); err != nil {
			t.Fatalf("裁决失败: %v", err)
		}
		if _, err := m.SetSelection(root, []string{keys.keyA, keys.lone}); err != nil {
			t.Fatalf("保留候选勾选应放行: %v", err)
		}
		snap, _ := conflictSessionSnapshot(root, true)
		snap.GeneratedAtMs = 2000
		if _, err := m.CompleteRecognition(root, snap); err != nil {
			t.Fatalf("重识别落库失败: %v", err)
		}
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		if len(sess.Arbitrations) != 0 {
			t.Fatalf("候选新增后裁决应失效（重新待裁），实际 %+v", sess.Arbitrations)
		}
		if strings.Join(sess.Selection, "|") != keys.keyA+"|"+keys.lone {
			t.Fatalf("过期勾选在会话内保持原样（复核发生在创建前），实际 %v", sess.Selection)
		}

		// ① 取消创建：createTasks 回告未裁决提示、不发起（零任务零标记），勾选不动
		started, prompt, err := m.ApplyCreateTasks(root, "", false)
		if err != nil || started || prompt == nil {
			t.Fatalf("未裁决组应回告提示且不发起: started=%v prompt=%+v err=%v", started, prompt, err)
		}
		if len(prompt.Groups) != 1 || prompt.Groups[0].IdentityKey != keys.groupIdentity ||
			len(prompt.Groups[0].Candidates) != 3 {
			t.Fatalf("提示应携带涉及冲突组（组内 3 候选），实际 %+v", prompt.Groups)
		}
		if prompt.Groups[0].Candidates[0].MainFile != keys.mainRel || prompt.Groups[0].Candidates[0].RuleID != "rule-a" {
			t.Fatalf("提示候选应携带主导文件与规则 ID 的呈现数据面，实际 %+v", prompt.Groups[0].Candidates[0])
		}
		if strings.Join(prompt.Skipped, "|") != keys.keyA {
			t.Fatalf("将跳过的作品应只含过期勾选的候选，实际 %v", prompt.Skipped)
		}
		if sess2, _ := m.SessionOf(root); strings.Join(sess2.Selection, "|") != keys.keyA+"|"+keys.lone {
			t.Fatalf("取消路径不动勾选，实际 %v", sess2.Selection)
		}
		if ctx.createTaskCalls() != 0 || m.ConsumeWorkbenchCreateMarker(root) {
			t.Fatalf("提示应答不得发起创建（零任务零标记），calls=%d", ctx.createTaskCalls())
		}
		// 分派面同语义：原始 JSON 请求回告 createConflicts 且 started 缺省假
		m.HandleFrontendRequest([]byte(`{"seq":71,"action":"createTasks","root":` + jsonQuote(root) + `}`))
		if resp := ctx.lastResponse(t); !resp.OK || resp.Started || resp.CreateConflicts == nil ||
			len(resp.CreateConflicts.Groups) != 1 {
			t.Fatalf("createTasks 应回告冲突提示数据面，实际 %+v", resp)
		}
	})
	t.Run("跳过有冲突组仅产出可创建作品", func(t *testing.T) {
		// 编排侧：跳过发起（仅可创建子集计数）
		root, m, ctx, keys := conflictSessionFixture(t, false)
		if _, err := m.ArbitrateConflict(root, keys.groupIdentity, keys.keyA); err != nil {
			t.Fatalf("裁决失败: %v", err)
		}
		if _, err := m.SetSelection(root, []string{keys.keyA, keys.lone}); err != nil {
			t.Fatalf("写入选择集失败: %v", err)
		}
		snap, _ := conflictSessionSnapshot(root, true)
		snap.GeneratedAtMs = 2000
		if _, err := m.CompleteRecognition(root, snap); err != nil {
			t.Fatalf("重识别落库失败: %v", err)
		}
		started, prompt, err := m.ApplyCreateTasks(root, "跳过批次", true)
		if err != nil || !started || prompt != nil {
			t.Fatalf("跳过应发起创建: started=%v prompt=%+v err=%v", started, prompt, err)
		}
		if done := waitForWorkbenchEvent(t, ctx, workbenchEventCreateDone); !done.Success ||
			!strings.Contains(done.Message, "1 件作品") {
			t.Fatalf("跳过后应只按可创建子集计数收尾，实际 %+v", done)
		}
		// 发射面（同一推导源，独立夹具——编排成功会清理选择集）：过滤产出分支
		// 只产出独立单件作品，过期勾选的候选被覆盖
		root2, m2, ctx2, keys2 := conflictSessionFixture(t, false)
		if _, err := m2.ArbitrateConflict(root2, keys2.groupIdentity, keys2.keyA); err != nil {
			t.Fatalf("裁决失败: %v", err)
		}
		if _, err := m2.SetSelection(root2, []string{keys2.keyA, keys2.lone}); err != nil {
			t.Fatalf("写入选择集失败: %v", err)
		}
		snap2, _ := conflictSessionSnapshot(root2, true)
		snap2.GeneratedAtMs = 2000
		if _, err := m2.CompleteRecognition(root2, snap2); err != nil {
			t.Fatalf("重识别落库失败: %v", err)
		}
		resps := collectWorkbenchCreate(t, m2, ctx2, root2, "")
		if len(resps) != 1 || strings.Join(responseChildNames(resps[0]), ",") != "单件.jpg" {
			t.Fatalf("跳过语义的发射面应只含可创建作品，实际 %v", responseChildNames(resps[0]))
		}
		if want := fmt.Sprintf("本地导入 · %s · 1 件作品", filepath.Base(root2)); resps[0].TaskName != want {
			t.Fatalf("发射面任务名应按可创建子集计数兜底 %q，实际 %q", want, resps[0].TaskName)
		}
	})
	t.Run("跳过后无剩余不产出任务", func(t *testing.T) {
		root, m, ctx, keys := conflictSessionFixture(t, false)
		if _, err := m.ArbitrateConflict(root, keys.groupIdentity, keys.keyA); err != nil {
			t.Fatalf("裁决失败: %v", err)
		}
		if _, err := m.SetSelection(root, []string{keys.keyA}); err != nil {
			t.Fatalf("写入选择集失败: %v", err)
		}
		snap, _ := conflictSessionSnapshot(root, true)
		snap.GeneratedAtMs = 2000
		if _, err := m.CompleteRecognition(root, snap); err != nil {
			t.Fatalf("重识别落库失败: %v", err)
		}
		// ③ 无剩余：跳过后余下为空 → 不生成任务（错误应答、零标记零调用）
		started, prompt, err := m.ApplyCreateTasks(root, "", true)
		if err == nil || started || prompt != nil || !strings.Contains(err.Error(), "无剩余") {
			t.Fatalf("跳过后无剩余应错误应答不发起: started=%v prompt=%+v err=%v", started, prompt, err)
		}
		if ctx.createTaskCalls() != 0 || m.ConsumeWorkbenchCreateMarker(root) {
			t.Fatalf("无剩余路径零任务零标记，calls=%d", ctx.createTaskCalls())
		}
		// 发起失败不残留运行态：随后不带跳过的发起应回到提示面（而非创建进行中拒绝）
		if _, prompt, err := m.ApplyCreateTasks(root, "", false); err != nil || prompt == nil {
			t.Fatalf("运行态应已释放（回到未裁决提示面）: prompt=%+v err=%v", prompt, err)
		}
	})
}

// TestCreateArbitrationSurvivalOnReRecognize 重识别的裁决沿用对账（退出标准④）：
// 组身份键与候选集均不变→沿用（保留候选照常可创建）；候选新增/删除→不沿用
// （重新待裁，过期勾选不可创建）；只剩一件候选→冲突自然解除（裁决随组消失）；
// 主导身份改变（组身份键换代）→旧裁决丢弃、新组重新待裁。
func TestCreateArbitrationSurvivalOnReRecognize(t *testing.T) {
	root, m, _, keys := conflictSessionFixture(t, false)
	arbitrate := func(kept string) {
		t.Helper()
		if _, err := m.ArbitrateConflict(root, keys.groupIdentity, kept); err != nil {
			t.Fatalf("裁决失败: %v", err)
		}
	}
	expectSurvived := func(want string) {
		t.Helper()
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		arb, ok := sess.Arbitrations[keys.groupIdentity]
		if !ok || arb.KeptWork != want {
			t.Fatalf("裁决应沿用（保留 %s），实际 %+v", want, arb)
		}
		if _, err := m.SetSelection(root, []string{arb.KeptWork, keys.lone}); err != nil {
			t.Fatalf("沿用的保留候选应可创建: %v", err)
		}
	}
	expectDropped := func(label string, stillGrouped string) {
		t.Helper()
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		if len(sess.Arbitrations) != 0 {
			t.Fatalf("%s：裁决应丢弃重新待裁，实际 %+v", label, sess.Arbitrations)
		}
		if stillGrouped == "" {
			return // 组已不在册（无未裁决组），无「仍属组」候选可断言
		}
		// 仍属未裁决组的候选过期勾选应经复核失效（被删候选已不在任何组，恢复可选）
		if _, err := m.SetSelection(root, []string{stillGrouped}); err == nil || !strings.Contains(err.Error(), "冲突组") {
			t.Fatalf("%s：过期勾选应经复核失效，实际 %v", label, err)
		}
	}
	reRecognize := func(mutate func(snap *RecognitionSnapshot)) {
		t.Helper()
		snap, _ := conflictSessionSnapshot(root, false)
		if mutate != nil {
			mutate(snap)
		}
		snap.GeneratedAtMs++
		if _, err := m.CompleteRecognition(root, snap); err != nil {
			t.Fatalf("重识别落库失败: %v", err)
		}
	}

	// 沿用：候选集不变（含组内序漂移——规则重排不改成员的等值形态）
	arbitrate(keys.keyA)
	reRecognize(func(snap *RecognitionSnapshot) {
		snap.Conflicts[0].CandidateKeys = []string{keys.keyB, keys.keyA}
	})
	expectSurvived(keys.keyA)

	// 候选新增 → 重新待裁（A 仍在组内未裁决，勾选应失效）
	reRecognize(func(snap *RecognitionSnapshot) {
		snap.Conflicts[0].CandidateKeys = append(snap.Conflicts[0].CandidateKeys, "f:rule-c:共享/main.mp4")
	})
	expectDropped("候选新增", keys.keyA)

	// 候选删除（A 被移出、仍剩两件）→ 重新待裁（组内候选 B 未裁决，勾选应失效）
	arbitrate(keys.keyA)
	reRecognize(func(snap *RecognitionSnapshot) {
		snap.Conflicts[0].CandidateKeys = []string{keys.keyB, "f:rule-c:共享/main.mp4"}
	})
	expectDropped("候选删除", keys.keyB)

	// 只剩一件候选 → 冲突自然解除（组不在册，裁决随之消失，候选恢复可选）
	arbitrate(keys.keyB)
	reRecognize(func(snap *RecognitionSnapshot) {
		snap.Conflicts = nil
	})
	expectDropped("冲突自然解除", "")
	if _, err := m.SetSelection(root, []string{keys.keyB}); err != nil {
		t.Fatalf("冲突自然解除后候选应恢复可选: %v", err)
	}

	// 主导身份改变（组身份键换代）→ 旧裁决丢弃、新组未裁决
	reRecognize(nil) // 恢复基础冲突组（上轮自然解除后组不在册）
	arbitrate(keys.keyA)
	reRecognize(func(snap *RecognitionSnapshot) {
		snap.Conflicts[0].IdentityKey = "identity-换代后的主导文件"
	})
	expectDropped("身份改变", keys.keyA)
}

// TestCreateArbitrationReselectInvalidatesStaleChecks 改选与勾选失效（退出标准⑤）：
// 确认改选→失去创建资格的原保留候选从当前勾选移除、新保留候选不代勾（由用户
// 勾选）；取消改选（不发起动作）→原裁决与勾选保持不变；非法寻址（组不在册/
// 保留候选不属组）拒绝零改动；决策态投影携带裁决表（已裁决项呈现与改选寻址
// 的数据面）。
func TestCreateArbitrationReselectInvalidatesStaleChecks(t *testing.T) {
	root, m, ctx, keys := conflictSessionFixture(t, false)
	if _, err := m.ArbitrateConflict(root, keys.groupIdentity, keys.keyA); err != nil {
		t.Fatalf("初裁失败: %v", err)
	}
	if _, err := m.SetSelection(root, []string{keys.keyA, keys.lone}); err != nil {
		t.Fatalf("保留候选勾选应放行: %v", err)
	}
	// 确认改选（分派面）：kept=B → A 失去创建资格被移出勾选，B 不代勾
	m.HandleFrontendRequest(mustJSON(t, workbenchFrontendRequest{
		Seq: 81, Action: workbenchActionArbitrateConflict, Root: root,
		Target: keys.groupIdentity, KeptWork: keys.keyB,
	}))
	resp := ctx.lastResponse(t)
	if !resp.OK || strings.Join(resp.Selection, "|") != keys.lone {
		t.Fatalf("改选确认应回告移除后的勾选（A 移除、B 不代勾），实际 %+v", resp)
	}
	if sess, _ := m.SessionOf(root); sess.Arbitrations[keys.groupIdentity].KeptWork != keys.keyB {
		t.Fatalf("改选后裁决应指向新保留候选，实际 %+v", sess.Arbitrations)
	}
	// 新保留候选由用户勾选（B 现可创建）
	if _, err := m.SetSelection(root, []string{keys.keyB, keys.lone}); err != nil {
		t.Fatalf("新保留候选应可勾选: %v", err)
	}
	// 再改选回 A：B 被移出勾选
	if _, err := m.ArbitrateConflict(root, keys.groupIdentity, keys.keyA); err != nil {
		t.Fatalf("改选失败: %v", err)
	}
	if sess, _ := m.SessionOf(root); strings.Join(sess.Selection, "|") != keys.lone {
		t.Fatalf("改选回 A 后 B 应移出勾选，实际 %v", sess.Selection)
	}
	// 非法寻址拒绝零改动
	if _, err := m.ArbitrateConflict(root, "无此冲突组", keys.keyA); err == nil {
		t.Fatalf("组不在册应拒绝")
	}
	if _, err := m.ArbitrateConflict(root, keys.groupIdentity, keys.lone); err == nil {
		t.Fatalf("保留候选不属组应拒绝")
	}
	// 取消改选=不发起动作：裁决与勾选保持原样
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if sess.Arbitrations[keys.groupIdentity].KeptWork != keys.keyA || strings.Join(sess.Selection, "|") != keys.lone {
		t.Fatalf("取消改选应保持原裁决与勾选，实际 arb=%+v sel=%v", sess.Arbitrations, sess.Selection)
	}
	// 决策态投影数据面：裁决表随 decisions 携带
	if dec := decisionsViewOf(sess); dec.Arbitrations[keys.groupIdentity].KeptWork != keys.keyA {
		t.Fatalf("决策态投影应携带裁决表（已裁决项数据面），实际 %+v", dec.Arbitrations)
	}
}

// TestCreateRuleWorkPayloadDeclIsolation 候选隔离与任务载荷元数据（退出标准⑥）：
// 两条规则对同一主导文件各成候选（冲突组），裁决保留 A 后创建——A 的子行载荷
// 只固化本规则的提取声明（执行期元数据各取本规则的值：覆盖重算结论同维度、
// 赋值来源声明优先、无载荷声明重算照常直用）。
func TestCreateRuleWorkPayloadDeclIsolation(t *testing.T) {
	conflictSnap, keys := conflictSessionSnapshot("C:/lib", false)
	root, h, _, sess, works := aggEmitFixture(t, conflictSnap)
	// 裁决 A（直驱会话记账——发射面只消费会话裁决字段；动作面由真会话用例锚定）
	sess.Arbitrations = map[string]WorkbenchArbitration{keys.groupIdentity: {
		KeptWork: keys.keyA, CandidateKeys: []string{keys.keyA, keys.keyB},
	}}
	var kept []*SelectableWork
	face := conflictArbitrationFaceOf(sess.Snapshot, sess.Arbitrations)
	for _, w := range works {
		if face.creatable(w.WorkID) {
			kept = append(kept, w)
		}
	}
	if len(kept) != 2 || kept[0].WorkID != keys.keyA {
		t.Fatalf("资格过滤应保留裁决候选与无组作品（A+独立单件），实际 %d 件: %+v", len(kept), kept)
	}
	items := collectEmitted(t, h, root, sess, kept, "隔离批次")
	tasks := emittedTasks(items)
	if len(tasks) != 1 || len(tasks[0].Children) != 2 {
		t.Fatalf("应单批两子行（裁决候选+独立单件），实际 %+v", tasks)
	}
	var emittedFp FilePluginData
	for _, child := range tasks[0].Children {
		if child.TaskName != "main.mp4" {
			continue // 只断言裁决候选（规则作品）的子行
		}
		if err := json.Unmarshal([]byte(child.PluginData), &emittedFp); err != nil {
			t.Fatalf("解析子行 PluginData 失败: %v", err)
		}
	}
	if emittedFp.RelPath == "" {
		t.Fatalf("缺少裁决候选子行（main.mp4）")
	}
	if emittedFp.SchemaVersion != currentPluginDataVersion || len(emittedFp.WorkDecls) != 1 ||
		emittedFp.WorkDecls[0].Value != "甲规则标题" || emittedFp.WorkDecls[0].RuleID != "rule-a" {
		t.Fatalf("子行载荷应只固化本规则候选的提取声明（v%d），实际 %+v", currentPluginDataVersion, emittedFp.WorkDecls)
	}

	// 执行期消费：重算结论含文件名标题（title-rule 对 main.mp4 命中「main」），
	// 载荷候选声明覆盖同维度 → 元数据取本规则值；赋值来源优先；无载荷声明零漂移
	rule := descWireFileRule(t, "title-rule", "{标题}",
		ExtractionAction{Dimension: DimTitle, From: FromCapture, CaptureName: condxVocab["标题"], Row: 1})
	profileData, err := json.Marshal(RuleProfile{SchemaVersion: CurrentSchemaVersion, Rules: []RuleEntry{rule}})
	if err != nil {
		t.Fatalf("构造测试档案失败: %v", err)
	}
	consumer := &LocalImportWorkFetcher{ctx: descWireCtx{
		stubPluginCtx: stubPluginCtx{kv: map[string]string{RuleProfileKVKey: string(profileData)}},
	}}
	create := func(workDecls []SnapDecl, assign *SessionAssignment) *sdkdto.WorkResponse {
		t.Helper()
		fp := FilePluginData{
			SchemaVersion: currentPluginDataVersion,
			FullPath:      root + "/" + emittedFp.RelPath, RelPath: emittedFp.RelPath,
			Hash: "h1", Size: 1, WorkDecls: workDecls, Assignment: assign,
			WorkID: emittedFp.WorkID,
		}
		data, err := json.Marshal(fp)
		if err != nil {
			t.Fatalf("构造 PluginData 失败: %v", err)
		}
		pd := string(data)
		resp, err := consumer.CreateWorkInfo(context.Background(), &sdkdto.TaskDTO{PluginData: &pd})
		if err != nil {
			t.Fatalf("CreateWorkInfo 不应报错: %v", err)
		}
		return resp
	}
	if resp := create(emittedFp.WorkDecls, nil); resp.Work.SiteWorkName == nil || *resp.Work.SiteWorkName != "甲规则标题" {
		t.Fatalf("候选声明应按维度覆盖重算结论（各取本规则的值），实得 %+v", resp.Work.SiteWorkName)
	}
	if resp := create(emittedFp.WorkDecls, &SessionAssignment{Title: "手工标题"}); resp.Work.SiteWorkName == nil || *resp.Work.SiteWorkName != "手工标题" {
		t.Fatalf("赋值来源声明应压过候选提取声明，实得 %+v", resp.Work.SiteWorkName)
	}
	if resp := create(nil, nil); resp.Work.SiteWorkName == nil || *resp.Work.SiteWorkName != "main" {
		t.Fatalf("无载荷声明时重算结论应照常直用（既有载荷零漂移），实得 %+v", resp.Work.SiteWorkName)
	}
}

// TestSelectionFollowsArbitration 同步勾选随裁决（R3 终审反馈修复·后端语义锚）：
// 同一主导文件的两候选轨清单互异（rule-a 配 001.srt、rule-b 配 001.ass），创建
// 资格域与逐作品轨清单投影随裁决指向被保留候选——未裁决时两候选勾选均拒（不代
// 勾任何候选，与前端勾选翻译「组未裁决行不可点」同语义）；保留 A→仅 A 可创建、
// 选择域 A 的成员=A 的轨清单（主导+001.srt）；改选 B→资格翻转（A 不可创建/B 可
// 创建）且失去资格的原保留候选被移出当前勾选、选择域 B 的成员=B 的轨清单（主导
// +001.ass）；组变化裁决失效→回到未裁决拒形态闭环。前端勾选翻译面（ParseView
// importWorkOf 按裁决寻址保留候选）消费的数据面即本资格域与选择域 Files 投影
// （方案73行「按当前作品取值」、41/43/92行创建资格随裁决）。
func TestSelectionFollowsArbitration(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root+"/共享/001.mp4", "v")
	writeTestFile(t, root+"/共享/001.srt", "s")
	writeTestFile(t, root+"/共享/001.ass", "a")
	ctx := &workbenchTestCtx{store: newFakeSessionStore()}
	m := NewSessionManagerWithStore(ctx, nil, ctx.store)
	identity := "identity-共享/001.mp4"
	keyA, keyB := "f:rule-a:共享/001.mp4", "f:rule-b:共享/001.mp4"
	mainRel, srtRel, assRel := "共享/001.mp4", "共享/001.srt", "共享/001.ass"
	snap := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion, GeneratedAtMs: 1000, RootPath: root,
		Works: []SnapStructWork{
			{Key: keyA, RuleID: "rule-a", WorkType: sdkdto.ResourceTypeVideo, MainFile: mainRel,
				Tracks: []SnapStructTrack{
					{Role: sdkdto.StoreRoleVideoMain, Files: []string{mainRel}},
					{Role: "subtitle", Files: []string{srtRel}},
				}},
			{Key: keyB, RuleID: "rule-b", WorkType: sdkdto.ResourceTypeVideo, MainFile: mainRel,
				Tracks: []SnapStructTrack{
					{Role: sdkdto.StoreRoleVideoMain, Files: []string{mainRel}},
					{Role: "subtitle", Files: []string{assRel}},
				}},
		},
		Conflicts: []SnapStructConflict{{IdentityKey: identity, CandidateKeys: []string{keyA, keyB}}},
		Files: []SnapFile{
			{RelPath: mainRel, FileName: "001.mp4", DirRelKey: "共享", State: snapStateIdentified},
			{RelPath: srtRel, FileName: "001.srt", DirRelKey: "共享", State: snapStateIdentified},
			{RelPath: assRel, FileName: "001.ass", DirRelKey: "共享", State: snapStateIdentified},
		},
	}
	if _, err := m.CreateSession(root); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	if _, err := m.CompleteRecognition(root, snap); err != nil {
		t.Fatalf("注入冲突快照失败: %v", err)
	}
	creatableOf := func(workID string) bool {
		t.Helper()
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		return conflictArbitrationFaceOf(sess.Snapshot, sess.Arbitrations).creatable(workID)
	}
	domainFilesOf := func(workID string) []string {
		t.Helper()
		sess, err := m.SessionOf(root)
		if err != nil {
			t.Fatalf("读取会话失败: %v", err)
		}
		w := DeriveWorkDomain(sess.Snapshot, ignoredSetOf(sess)).Work(workID)
		if w == nil {
			t.Fatalf("选择域缺作品 %s", workID)
		}
		return w.Files
	}
	// 未裁决：两候选勾选均拒（写入口径=创建资格域；不部分落库）
	if _, err := m.SetSelection(root, []string{keyA}); err == nil || !strings.Contains(err.Error(), "冲突组") {
		t.Fatalf("未裁决候选 A 勾选应被拒，实际 %v", err)
	}
	if _, err := m.SetSelection(root, []string{keyB}); err == nil || !strings.Contains(err.Error(), "冲突组") {
		t.Fatalf("未裁决候选 B 勾选应被拒，实际 %v", err)
	}
	// 保留 A：仅 A 可创建；选择域 A 的成员=A 的轨清单（主导+001.srt）
	if _, err := m.ArbitrateConflict(root, identity, keyA); err != nil {
		t.Fatalf("裁决 A 失败: %v", err)
	}
	if !creatableOf(keyA) || creatableOf(keyB) {
		t.Fatalf("保留 A 后资格应为 A 可创建/B 不可创建")
	}
	filesA := domainFilesOf(keyA)
	if strings.Join(filesA, "|") != mainRel+"|"+srtRel {
		t.Fatalf("选择域 A 应按 A 的轨清单投影（主导+001.srt），实际 %v", filesA)
	}
	if _, err := m.SetSelection(root, []string{keyA}); err != nil {
		t.Fatalf("保留候选 A 勾选应放行: %v", err)
	}
	// 改选 B：资格翻转；失去资格的原保留候选被移出当前勾选；选择域随新裁决指向 B 的轨清单
	if _, err := m.ArbitrateConflict(root, identity, keyB); err != nil {
		t.Fatalf("改选 B 失败: %v", err)
	}
	if creatableOf(keyA) || !creatableOf(keyB) {
		t.Fatalf("改选 B 后资格应翻转（A 不可创建/B 可创建）")
	}
	sess, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(sess.Selection) != 0 {
		t.Fatalf("改选后失去资格的原保留候选应被移出勾选，实际 %v", sess.Selection)
	}
	filesB := domainFilesOf(keyB)
	if strings.Join(filesB, "|") != mainRel+"|"+assRel {
		t.Fatalf("选择域 B 应按 B 的轨清单投影（主导+001.ass），实际 %v", filesB)
	}
	if _, err := m.SetSelection(root, []string{keyB}); err != nil {
		t.Fatalf("改选后的保留候选 B 勾选应放行: %v", err)
	}
	// 组变化裁决失效：候选新增（同键扩组第三候选）→裁决时点候选集与当前组不等值
	// →裁决丢弃→回到未裁决拒形态（勾选随裁决失效语义闭环）
	expanded := &RecognitionSnapshot{
		SchemaVersion: recognitionSnapshotSchemaVersion, GeneratedAtMs: 2000, RootPath: root,
		Works: append(append([]SnapStructWork(nil), snap.Works...), SnapStructWork{
			Key: "f:rule-c:共享/001.mp4", RuleID: "rule-c", WorkType: sdkdto.ResourceTypeVideo, MainFile: mainRel,
			Tracks: []SnapStructTrack{{Role: sdkdto.StoreRoleVideoMain, Files: []string{mainRel}}},
		}),
		Conflicts: []SnapStructConflict{{IdentityKey: identity, CandidateKeys: []string{keyA, keyB, "f:rule-c:共享/001.mp4"}}},
		Files:     append([]SnapFile(nil), snap.Files...),
	}
	if _, err := m.CompleteRecognition(root, expanded); err != nil {
		t.Fatalf("重识别落库失败: %v", err)
	}
	sess2, err := m.SessionOf(root)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(sess2.Arbitrations) != 0 {
		t.Fatalf("候选新增后裁决应失效，实际 %+v", sess2.Arbitrations)
	}
	if _, err := m.SetSelection(root, []string{keyB}); err == nil || !strings.Contains(err.Error(), "冲突组") {
		t.Fatalf("裁决失效后勾选应回到未裁决拒形态，实际 %v", err)
	}
}
