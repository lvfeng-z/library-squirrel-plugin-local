<template>
  <BaseView>
    <div class="li-ws">
    <!-- 头部：解析工作台 · 库根 · 识别于 · 重新识别 · 待裁决·决策态融合弹窗入口 · 子页链接 -->
    <header class="li-ws-header">
      <h2 class="li-ws-title">解析工作台</h2>
      <span v-if="session" class="li-ws-root">{{ session.rootPath }}</span>
      <span v-if="snapshot" class="li-ws-time">识别于 {{ formatTime(snapshot.generatedAtMs) }}</span>
      <span class="li-ws-header-actions">
        <!-- 创建任务/开始全量识别移页头（2026-10-27 裁决A：统计行并入卡头行，
             卡头动作钮让位；与重新识别同排，全部 el-button small 统一款式） -->
        <el-button
          v-if="snapshot"
          type="primary"
          size="small"
          :loading="creating"
          :disabled="selectedWorks.size === 0"
          @click="openCreateDialog"
        >创建任务</el-button>
        <el-button
          v-else-if="!sessionRestoring && !recognizing && !panoLoading && !panoLoadFailed"
          type="primary"
          size="small"
          :loading="starting"
          @click="startRecognition"
        >开始全量识别</el-button>
        <el-button
          v-if="snapshot"
          size="small"
          :loading="starting"
          @click="startRecognition"
        >重新识别</el-button>
        <!-- 待裁决·决策态融合弹窗入口：徽标计数=待裁决项数，弹窗承载只读总览与清单行跳转 -->
        <el-button
          v-if="snapshot"
          size="small"
          @click="fusionDialogVisible = true"
        >⚑ 待裁决 {{ pendingCount }}</el-button>
        <el-button size="small" @click="goSub('workbench-rules')">规则管理</el-button>
        <el-button size="small" @click="goSub('workbench-observation')">解析观测</el-button>
      </span>
    </header>

    <!-- 横幅区：加载失败 / 档案外变（仅异常态占位，常态不占行） -->
    <el-alert
      v-if="loadError"
      class="li-ws-banner"
      type="error"
      :closable="false"
      show-icon
      :title="loadError"
    >
      <a class="li-ws-back" :href="`${ROUTE_BASE}workbench`">返回本地导入工作台</a>
    </el-alert>
    <el-alert
      v-else-if="profileChanged && session"
      class="li-ws-banner"
      type="warning"
      :closable="false"
      show-icon
      title="规则档案在会话外被变更"
      description="既有识别结果可能与最新规则不一致，建议重新识别。"
    />
    <!-- 识别失败横幅（页头下方，常态不占行） -->
    <el-alert
      v-if="recognError"
      class="li-ws-banner"
      type="error"
      :closable="false"
      show-icon
      :title="recognError"
    />
    <el-alert
      v-if="candidateRuleSaved"
      class="li-ws-banner"
      type="success"
      show-icon
      title="规则已新建并入档案，可重新识别查看效果"
      @close="candidateRuleSaved = false"
    />
    <!-- 缺陷①修复（动作通知存活层）：解析面板动作通知在面板不在场期由此横幅呈现
         ——动作应答后 emit('refresh') 触发 loadPanorama 同步 snapshot=null，右栏
         v-if 同批卸载面板，通知随实例消亡曾永不进 DOM（帧D-2）；面板回场（快照
         就绪）后交还面板内 alert 呈现（noticeSeed 回填），本横幅即隐去不双呈 -->
    <el-alert
      v-if="session && panelNotice && !(snapshot && !rightCollapsed)"
      class="li-ws-banner"
      type="success"
      :closable="false"
      show-icon
      :title="panelNotice"
    />

    <!-- 空会话态 -->
    <el-empty
      v-if="!session && !loadError && !sessionRestoring"
      description="未找到进行中的解析会话：请从工作台新建或恢复会话"
    >
      <a class="li-ws-back" :href="`${ROUTE_BASE}workbench`">返回本地导入工作台</a>
    </el-empty>

    <template v-if="session || sessionRestoring">
      <!-- 重识别差异行（单行小字，验证轮提示语并入同行，不占独立卡片） -->
      <p v-if="snapshot && diff && diffTotal > 0" class="li-ws-diffline">
        重识别差异（保存规则后自动核对）：
        <span class="li-ws-diff-chip is-changed">变更 {{ diff.changed ? diff.changed.length : 0 }}</span>
        <span class="li-ws-diff-chip is-added">新增 {{ diff.added ? diff.added.length : 0 }}</span>
        <span class="li-ws-diff-chip is-removed">消失 {{ diff.removed ? diff.removed.length : 0 }}</span>
        <span>仍有该识别而没识别的文件＝规则偏窄；识别了不该识别的文件＝规则偏宽——请在清单核对标色行</span>
      </p>

      <!-- 双栏主从主体（视口锁定）：左=资源清单卡 flex 自适应（min-width:0），右=解析面板卡
           固定 400px；align-items:stretch 令双卡等高填满——各自卡内滚动，页面级滚动归零 -->
      <section class="li-ws-main">
        <div class="li-ws-left">
          <!-- 资源清单卡（唯一左卡）：卡头=已选计数+创建任务入口（原选择创建栏融入，无快照时
                为开始全量识别入口）；卡体在无快照时承载引导/识别进度/空态占位，有快照时=
                过滤器行+统计行+模式切换+三标签滚动体+卡底创建反馈条 -->
          <section class="li-ws-card">
            <!-- 卡头行（2026-10-27 裁决A）：标题+已选计数+统计行同排（flex-wrap 窄窗折行）；
                 创建任务/开始全量识别已移页头 -->
            <h3 class="li-ws-card-title">
              资源清单
              <!-- 已选计数按作品（聚合作品=一件）：未选=可选/共（帧1 形态；含说明
                   成员的作品件数附注「K 件含说明」恒显——0 件也显示，剧本C 帧1
                   「0 件含说明」锚；剧本2 帧1 同形），已选>0=已选作品
                   文件总数（帧3「已选 1 件作品（3 个文件，含说明 1）」形态，M 个文件=
                   选择集各作品 files 数求和〔含说明成员——清单行全量在场〕，
                   说明成员数另附「含说明 N」——剧本1 帧3/剧本3 帧2；0 省略为 BO 帧2
                   「（2 个文件）」既有锚口径） -->
              <template v-if="snapshot"><span class="li-ws-create-count">已选 {{ selectedWorks.size }} 件作品<span class="li-ws-create-sub">{{ selectedWorks.size > 0 ? `（${selectedFileCount} 个文件${selectedCompanionCount > 0 ? `，含说明 ${selectedCompanionCount}` : ''}）` : `（可选 ${selectableWorks.length} / 共 ${allWorks.length}，${worksCompanionCount} 件含说明）` }}</span></span></template>
              <span v-if="snapshot" class="li-ws-card-stats">文件 {{ snapshot.stats.totalFiles }} · 已识别 {{ snapshot.stats.identified }} · 有线索 {{ snapshot.stats.clueful }} · 无线索 {{ snapshot.stats.plain }} · 序列群 {{ snapshot.stats.groupCount }} · 待裁决 {{ snapshot.stats.pendingFiles }}<template v-if="snapshot.stats.skippedDirs > 0"> · 增量跳过目录 {{ snapshot.stats.skippedDirs }}</template></span>
            </h3>
            <!-- 识别中：流式进度（阶段跃迁 + 计数）；赋值变更后的自动增量重识别共用此状态条 -->
            <div v-if="recognizing" class="li-ws-progress">
              <div class="li-ws-progress-head">
                <span class="li-ws-progress-phase">{{ phaseLabel(progress.phase) }}</span>
                <span v-if="progress.total > 0" class="li-ws-progress-count">{{ progress.done }} / {{ progress.total }}</span>
              </div>
              <div class="li-ws-progress-track">
                <div class="li-ws-progress-bar" :style="{ width: progressPercent }"></div>
              </div>
            </div>
            <template v-if="snapshot">
              <!-- 资源视图标签；筛选与批量操作放在下一行。 -->
              <div class="li-ws-mode-toggle" role="group" aria-label="资源清单视图">
                <button
                  type="button"
                  class="li-ws-mode-btn"
                  :aria-pressed="listMode === 'tree'"
                  title="目录树模式：库根 → 目录 → 文件层级归属"
                  @click="listMode = 'tree'"
                >
                  <el-icon :size="14" aria-hidden="true"><FolderOpened /></el-icon>
                  目录树
                </button>
                <button
                  type="button"
                  class="li-ws-mode-btn"
                  :aria-pressed="listMode === 'flat'"
                  title="平铺清单模式：全量文件平铺"
                  @click="listMode = 'flat'"
                >
                  <el-icon :size="14" aria-hidden="true"><List /></el-icon>
                  清单
                </button>
                <button
                  type="button"
                  class="li-ws-mode-btn"
                  :aria-pressed="listMode === 'recognizedSets'"
                  @click="listMode = 'recognizedSets'"
                >
                  <el-icon :size="14" aria-hidden="true"><Collection /></el-icon>
                  作品集
                </button>
                <button
                  type="button"
                  class="li-ws-mode-btn"
                  :aria-pressed="listMode === 'sets'"
                  title="候选卡墙：目录候选 / 序列群 / 库内集比对（确认归集或忽略）"
                  @click="listMode = 'sets'"
                >
                  <el-icon :size="14" aria-hidden="true"><Search /></el-icon>
                  疑似作品集
                </button>
              </div>
              <!-- 筛选工具栏（目录树/清单）：文件过滤器与批量/组合操作合并单行
                   （flex-wrap，窄窗自然折行）；对疑似作品集卡墙无作用故在该标签页下隐藏 -->
              <div v-show="listMode === 'tree' || listMode === 'flat'" class="li-ws-combos">
                <button
                  v-for="f in fileFilters"
                  :key="f.key"
                  class="li-ws-filter-btn"
                  :class="{ 'is-active': fileFilter === f.key }"
                  @click="fileFilter = f.key"
                >{{ f.label }}</button>
                <button class="li-ws-filter-btn" @click="selectAllVisible">全选可见</button>
                <button class="li-ws-filter-btn" @click="invertVisible">反选可见</button>
                <select v-model="rulePick" class="li-ws-combo-select" @change="onRulePick">
                  <option value="">按规则命中选…</option>
                  <option v-for="r in ruleOptions" :key="r.id" :value="r.id">{{ ruleNameOf(r.id) }}（命中 {{ r.hitCount }}）</option>
                </select>
                <select v-model="authorPick" class="li-ws-combo-select" @change="onAuthorPick">
                  <option value="">按作者声明选…</option>
                  <option v-for="a in authorOptions" :key="a" :value="a">{{ a }}</option>
                </select>
                <button class="li-ws-filter-btn" @click="clearSelection">清空选择</button>
                <button
                  v-if="rightCollapsed"
                  class="li-ws-filter-btn li-ws-panel-reopen"
                  @click="rightCollapsed = false"
                >« 展开解析面板</button>
              </div>
              <!-- 筛选工具栏（疑似作品集·适配）：隐藏已识别上移自卡墙顶部过滤条
                   （口径=候选成员全部已带集维度最终结论=已被识别为作品集） -->
              <div v-show="listMode === 'sets'" class="li-ws-combos">
                <button
                  type="button"
                  class="li-ws-filter-btn"
                  :class="{ 'is-active': hideIdentifiedCandidates }"
                  :title="hideIdentifiedCandidates ? `已隐藏 ${identifiedCandidateCount} 条成员均已识别出作品集的候选` : '隐藏成员均已识别出作品集的候选'"
                  @click="hideIdentifiedCandidates = !hideIdentifiedCandidates"
                >隐藏已识别{{ identifiedCandidateCount ? ` ${identifiedCandidateCount}` : '' }}</button>
                <button
                  v-if="rightCollapsed"
                  class="li-ws-filter-btn li-ws-panel-reopen"
                  @click="rightCollapsed = false"
                >« 展开解析面板</button>
              </div>
              <div v-if="listMode === 'recognizedSets' && rightCollapsed" class="li-ws-combos">
                <button type="button" class="li-ws-filter-btn li-ws-panel-reopen" @click="rightCollapsed = false">
                  « 展开解析面板
                </button>
              </div>
              <!-- 平铺模式（虚拟滚动切片渲染；滚动承载=el-scrollbar 宿主样式条，高度由卡内
                    flex 链分配，切片窗口随 wrap 实测高度持续同步；模式切换时过滤与选择集保持）。
                    2026-10-27 滚轮缺陷修复：虚拟化改为「头/尾静态占位条夹切片行」，行回归常规流
                    （原绝对定位+translateY 会被 WebView2 合成器滚轮命中链切断，滚轮失效）。
                     三标签体（平铺/树/卡墙）v-if 惰性挂载：未打开标签零 DOM 零布局；
                     重挂=全新滚动体，切片基准 scrollTop 与卡墙渲染上限随重挂重置（见 script） -->
              <el-scrollbar
                v-if="listMode === 'flat'"
                ref="listViewport"
                class="li-ws-list"
                @scroll="onListScroll"
                @mouseleave="hoverRel = ''"
              >
                <div class="li-ws-list-spacer" :style="{ height: `${visibleRange.start * ROW_H}px` }"></div>
                <!-- 行 = 选择复选（作品级）+ 状态点 + 路径 + 自身轨道标（轨成员行，无轨
                     行无标）+ 结构注记标签组 + 声明/线索摘要 + 差异标 + 已赋值标；悬停行→共作品行整行高亮（互链判定见 aggHoverClass）
                     （聚合成员按行注记作品键集相交互链、扇出说明文件按共作品；独立行无联动）；行点击 =
                     选中联动右栏（选中键 = 文件相对路径），与复选不互斥 -->
                <div
                  v-for="row in visibleFiles"
                  :key="row.relPath"
                  class="li-ws-row"
                  :class="[row.relPath === selectedRelPath ? 'is-selected' : (diffMark(row.relPath) ? `is-diff-${diffMark(row.relPath)}` : ''), aggHoverClass(row, row.relPath)]"
                  @click="selectFile(row.relPath)"
                  @mouseenter="hoverRel = row.relPath"
                  @mouseleave="hoverRel = ''"
                >
                  <el-checkbox
                    class="li-ws-cb"
                    :model-value="isRelSelected(row.relPath)"
                    :disabled="!isRelSelectable(row.relPath)"
                    :title="workHintOf(row.relPath)"
                    @click.stop
                    @change="() => toggleWorkAt(row.relPath)"
                  />
                  <span class="li-ws-row-state" :class="`is-${row.state}`" :title="stateLabel(row.state)">{{ stateDot(row.state) }}</span>
                  <span class="li-ws-row-path" :title="row.relPath">{{ row.relPath }}</span>
                  <!-- 行自身轨道标（行注记 trackRole 映射；无轨成员行不渲染标） -->
                  <span v-if="row.structNote && row.structNote.trackRole" class="li-ws-row-track">{{ aggTrackLabel(row.structNote.trackRole) }}</span>
                  <!-- 说明徽章：按成员关系推导——文件在任一作品的说明文件位即
                       显示（带轨道角色的双身份成员在其被说明作品里也在场）；纯说
                       明成员即原伴随说明位 -->
                  <span v-if="isCompanionSomewhere(row.relPath)" class="li-ws-row-track is-companion">说明</span>
                  <span v-if="diffMark(row.relPath)" class="li-ws-row-diff" :class="`is-${diffMark(row.relPath)}`">{{ diffMark(row.relPath) === 'changed' ? 'Δ变更' : diffMark(row.relPath) === 'added' ? '＋新增' : '－消失' }}</span>
                  <span class="li-ws-row-meta">
                    <span v-for="tag in rowFileTags(row)" :key="tag.key" :class="tag.className" :title="tag.title">{{ tag.text }}</span>
                  </span>
                </div>
                <!-- 尾部占位条：与头部占位条相加=全列表高度（见 visibleRange 注释） -->
                <div class="li-ws-list-spacer" :style="{ height: `${Math.max(0, (filteredFiles.length - visibleRange.end) * ROW_H)}px` }"></div>
                <p v-if="filteredFiles.length === 0" class="li-ws-empty">当前过滤条件下无文件</p>
              </el-scrollbar>
              <!-- 树模式（库根 → 目录 → 文件全量渲染，行级数据量不虚拟化；滚动承载=el-scrollbar）；
                   目录行 = 展开箭头 + 复选框（子树递选，按作品聚合进现有选择集）+ 目录名（点 = 右栏目录解析面板）
                   + 文件数 + 含义覆盖标记；
                   文件行 = 行首作品级复选（勾选/禁用语义同平铺，目录行全选/半选态由选择集派生）+ 平铺同款元数据，点行 = 现有联动 -->
              <el-scrollbar v-if="listMode === 'tree'" ref="treeViewport" class="li-ws-tree" @mouseleave="hoverRel = ''">
                <DirectoryTreeRows :rows="treeRows" :expanded="treeExpanded" @after-expand="scrollToPendingTreeFile">
                  <template #default="{ row }">
                    <div v-if="row.kind === 'dir' && row.dir" class="li-ws-tree-dir" :style="{ paddingLeft: `${row.depth * TREE_INDENT + TREE_DIR_INSET}px` }">
                      <button
                        type="button"
                        class="li-ws-tree-arrow"
                        :class="{ 'is-open': treeExpanded.has(row.dir.relKey) }"
                        :title="treeExpanded.has(row.dir.relKey) ? '收起目录' : '展开目录'"
                        :aria-expanded="treeExpanded.has(row.dir.relKey)"
                        @click="toggleTreeDir(row.dir.relKey)"
                      >
                        <el-icon><CaretRight /></el-icon>
                      </button>
                      <el-checkbox
                        class="li-ws-dir-cb"
                        :model-value="dirTreeChecked(row.dir.relKey)"
                        :indeterminate="dirTreeIndeterminate(row.dir.relKey)"
                        :title="`勾选整个目录（连同子目录，按作品并入已选）· 已选 ${dirTreeSelectedText(row.dir.relKey)}`"
                        @change="(v) => setDirTreeSelected(row.dir.relKey, !!v)"
                      />
                      <span class="li-ws-tree-name" :title="`${row.dir.relKey || '（库根）'}（点开目录解析面板）`" @click="showDirCard(row.dir.relKey)">{{ row.dir.name }}</span>
                      <span class="li-ws-dir-files">{{ row.dir.fileCount }} 文件</span>
                      <template v-if="row.dir.meanings && row.dir.meanings.length">
                        <span v-for="(m, mi) in row.dir.meanings" :key="mi" class="li-ws-dir-meaning">{{ meaningLabel(m) }}</span>
                      </template>
                      <span v-else-if="row.depth > 0" class="li-ws-dir-uncovered">未覆盖</span>
                    </div>
                    <div
                      v-else-if="row.kind === 'file' && row.file"
                      class="li-ws-tree-file"
                      :class="[row.file.relPath === selectedRelPath ? 'is-selected' : (diffMark(row.file.relPath) ? `is-diff-${diffMark(row.file.relPath)}` : ''), aggHoverClass(row.file, row.file.relPath)]"
                      :style="{ paddingLeft: `${row.depth * TREE_INDENT + 30}px` }"
                      @click="selectFile(row.file.relPath)"
                      @mouseenter="hoverRel = row.file.relPath"
                      @mouseleave="hoverRel = ''"
                    >
                      <!-- H6：行首复选走作品级选择集通路（与平铺行同款），阻止冒泡以免触发行选中联动 -->
                      <el-checkbox
                        class="li-ws-cb"
                        :model-value="isRelSelected(row.file.relPath)"
                        :disabled="!isRelSelectable(row.file.relPath)"
                        :title="workHintOf(row.file.relPath)"
                        @click.stop
                        @change="() => toggleWorkAt(row.file.relPath)"
                      />
                      <span class="li-ws-row-state" :class="`is-${row.file.state}`" :title="stateLabel(row.file.state)">{{ stateDot(row.file.state) }}</span>
                      <span class="li-ws-tree-fname" :title="row.file.relPath">{{ row.file.fileName }}</span>
                      <span v-if="row.file.structNote && row.file.structNote.trackRole" class="li-ws-row-track">{{ aggTrackLabel(row.file.structNote.trackRole) }}</span>
                      <!-- 说明徽章：与平铺行同款（成员关系推导） -->
                      <span v-if="isCompanionSomewhere(row.file.relPath)" class="li-ws-row-track is-companion">说明</span>
                      <span v-if="diffMark(row.file.relPath)" class="li-ws-row-diff" :class="`is-${diffMark(row.file.relPath)}`">{{ diffMark(row.file.relPath) === 'changed' ? 'Δ变更' : diffMark(row.file.relPath) === 'added' ? '＋新增' : '－消失' }}</span>
                      <span class="li-ws-row-meta">
                        <span v-for="tag in rowFileTags(row.file)" :key="tag.key" :class="tag.className" :title="tag.title">{{ tag.text }}</span>
                      </span>
                    </div>
                  </template>
                </DirectoryTreeRows>
                <p v-if="treeRows.length === 0" class="li-ws-empty">当前过滤条件下无文件</p>
              </el-scrollbar>
              <el-scrollbar v-if="listMode === 'recognizedSets'" class="li-ws-recognized-tree">
                <el-empty v-if="!structWorksets.length" description="未识别到作品集" />
                <el-tree
                  v-else
                  :data="recognizedSetTree"
                  :props="recognizedTreeProps"
                  :indent="TREE_INDENT"
                  node-key="key"
                  :expand-on-click-node="false"
                  @node-click="onRecognizedNodeClick"
                >
                  <template #default="{ data }">
                    <span class="li-ws-recognized-label" :class="{ 'is-set': !data.workKey }" :title="data.label">
                      {{ data.label }}
                    </span>
                    <span v-if="data.memberCount !== undefined" class="li-ws-dir-files li-ws-recognized-count">
                      {{ data.memberCount }} 件
                    </span>
                    <span class="li-ws-row-meta">
                      <span v-for="tag in recognizedTreeTags(data)" :key="tag.key" :class="tag.className" :title="tag.title">{{ tag.text }}</span>
                    </span>
                  </template>
                </el-tree>
              </el-scrollbar>

              <!-- 疑似作品集候选卡墙（第三标签体；滚动承载=el-scrollbar）：三类候选合流出卡——
                   目录候选（整目录像一集）/序列群（结构/规则/页级）/库内集比对（集名互证徽标 +
                   作品号命中→归入既有集）；成员文件名序列块底色（区间=后端形态表单一事实源）；
                   两段式归集（预填可改）；已归集/已忽略收纳分组（会话内，忽略可恢复）；
                   确认走集维度批量赋值+既有建议卡通路 -->
              <el-scrollbar v-if="listMode === 'sets'" class="li-ws-sets">
                <div class="li-ws-sets-inner">
                <!-- 已识别候选过滤条已上移工具栏位（2026-10-27 重整：口径=候选成员
                     全部已带集维度最终结论〔规则识别或赋值存档〕=已被识别为作品集） -->
                <p
                  v-if="visibleCandidates.length === 0 && !(snapshot.ignoredCandidates || []).length && !(snapshot.confirmedCandidates || []).length"
                  class="li-ws-empty"
                >无疑似作品集候选{{ hideIdentifiedCandidates && identifiedCandidateCount ? `（已隐藏已识别 ${identifiedCandidateCount} 条）` : '' }}</p>
                <div
                  v-for="c in renderedCandidates"
                  :key="c.previewId || candKey(c)"
                  class="li-ws-cand"
                  :class="{ 'is-confirming': confirming === candTarget(c) }"
                >
                  <div class="li-ws-cand-head">
                    <span class="li-ws-cand-key">{{ c.key || '（空键）' }}</span>
                    <span class="li-ws-cand-dir">{{ c.dir || '根目录' }}</span>
                    <span class="li-ws-cand-size">{{ c.size }} 成员</span>
                    <span class="li-ws-cand-src">{{ candSourceLabel(c) }}</span>
                    <span v-if="c.crossMatch" class="li-ws-cand-cross" title="库内已有同名的作品集">库内同名集</span>
                  </div>
                  <p v-if="c.reason" class="li-ws-cand-reason">{{ c.reason }}</p>
                  <div class="li-ws-cand-members">
                    <span
                      v-for="mv in candMembers(c)"
                      :key="mv.m.relPath"
                      class="li-ws-cand-member"
                      :class="{ 'is-selected': mv.m.relPath === selectedRelPath }"
                      :title="mv.m.relPath"
                      @click="selectFile(mv.m.relPath)"
                    ><template v-if="mv.m.seqText"><span class="li-ws-seg-seq">#{{ mv.m.seqText }} </span></template><span
                        v-for="(s, si) in mv.parts.spans"
                        :key="si"
                        :class="s.kind ? `li-ws-seg-${s.kind}` : ''"
                      >{{ s.text }}</span><span class="li-ws-cand-ext">{{ mv.parts.ext }}</span></span>
                  </div>
                  <!-- 成员预览截断说明：后端投影层截前 panoramaMemberPreviewLimit=200 个成员
                       （size 恒为真总数），被截成员不可点击定位=可接受展示降级；
                       确认归集/忽略动作按目标键全量生效，不受截断影响 -->
                  <p v-if="c.size > (c.members || []).length" class="li-ws-cand-preview">仅预览前 {{ (c.members || []).length }} 个成员（共 {{ c.size }} 个）</p>
                  <div v-if="confirming === candTarget(c)" class="li-ws-cand-confirm">
                    <span class="li-ws-cand-namewrap">
                      <input v-model="confirmName" class="li-ws-cand-name" type="text" maxlength="200" placeholder="集名" :style="{ width: nameInputWidth }">
                      <button v-if="confirmName" type="button" class="li-ws-cand-clear" title="清空集名" :disabled="candBusy" @click="clearConfirmName">✕</button>
                      <span class="li-ws-cand-name-mirror" aria-hidden="true">{{ confirmName || '集名' }}</span>
                    </span>
                    <span v-if="c.existingSetId" class="li-ws-cand-existing">将归入既有集</span>
                    <button type="button" class="li-ws-filter-btn li-ws-cand-ok" :disabled="candBusy || !confirmName.trim()" @click="confirmCandidate(c)">确认归集</button>
                    <button type="button" class="li-ws-filter-btn" :disabled="candBusy" @click="confirming = ''">取消</button>
                    <div v-if="chipVariants(c).length" class="li-ws-cand-chips">
                      <button
                        v-for="(chip, chi) in chipVariants(c)"
                        :key="chi"
                        type="button"
                        class="li-ws-chip"
                        :class="{ 'is-shelled': chip.shelled }"
                        :title="chip.shelled ? '插入原文写法（含括号）' : '插入去掉括号的写法'"
                        :disabled="candBusy"
                        @click="insertChip(chip)"
                      >{{ chip.label }}</button>
                    </div>
                  </div>
                  <div v-else class="li-ws-cand-actions">
                    <button type="button" class="li-ws-filter-btn" :disabled="candBusy" @click="startConfirm(c)">归入一集</button>
                    <button type="button" class="li-ws-filter-btn" :disabled="candBusy || recognizing || starting" @click="openCandidateRule(c)">手写作品集规则</button>
                    <button type="button" class="li-ws-filter-btn" :disabled="candBusy" @click="ignoreCandidate(c)">忽略</button>
                  </div>
                </div>
                <!-- 增量渲染哨兵（性能修复）：候选卡墙 v-for 只渲染前缀切片
                     （renderedCandidates），本哨兵由 IntersectionObserver 盯守（含 400px
                     预取带），触底自动追加一批；清单见底即撤哨。空态判据仍用
                     visibleCandidates 全量清单，语义不变 -->
                <div
                  v-if="renderedCandidates.length < visibleCandidates.length"
                  ref="cardsSentinel"
                  class="li-ws-cands-more"
                >已显示 {{ renderedCandidates.length }}/{{ visibleCandidates.length }} 条候选，滚动载入更多…</div>
                <!-- 收纳分组：已归集（与待归集卡同构〔剧本1〕：键名=所在目录的目录解析
                     面板入口、成员文件名块联动右栏；右上「撤销归集」〔剧本2〕；确认集名随卡回带） -->
                <div v-if="(snapshot.confirmedCandidates || []).length" class="li-ws-cand-bin">
                  <button type="button" class="li-ws-fold-head" @click="binConfirmed = !binConfirmed">
                    <span class="li-ws-fold-arrow" :class="{ 'is-open': !binConfirmed }">▸</span>
                    <span class="li-ws-fold-title">已归集 {{ (snapshot.confirmedCandidates || []).length }}</span>
                  </button>
                  <div v-show="!binConfirmed" class="li-ws-cand-binbody">
                    <el-alert
                      v-if="candError"
                      class="li-ws-cand-error"
                      type="error"
                      :closable="false"
                      show-icon
                      :title="candError"
                    />
                    <div v-for="c in snapshot.confirmedCandidates || []" :key="`cf-${candKey(c)}`" class="li-ws-cand is-done">
                      <div class="li-ws-cand-head">
                        <span
                          class="li-ws-cand-key is-link"
                          title="打开所在目录的目录解析面板"
                          @click="showDirCard(c.dir)"
                        >{{ c.key || '（空键）' }}</span>
                        <span class="li-ws-cand-size">{{ c.size }} 成员</span>
                        <span class="li-ws-cand-src">{{ candSourceLabel(c) }}</span>
                        <span class="li-ws-cand-done">已归集「{{ c.confirmedSetName || c.key }}」</span>
                        <!-- 剧本C：已归集卡的集规则泛化入口——右栏切集规则面板（泛化主体=本集整体） -->
                        <button
                          type="button"
                          class="li-ws-filter-btn li-ws-cand-setrule"
                          :disabled="candBusy"
                          @click="openSetRule(c)"
                        >泛化集规则</button>
                        <button
                          type="button"
                          class="li-ws-filter-btn li-ws-cand-undo"
                          :disabled="candBusy"
                          @click="undoConfirm(c)"
                        >{{ undoing === candTarget(c) ? '撤销中…' : '撤销归集' }}</button>
                      </div>
                      <div class="li-ws-cand-members">
                        <span
                          v-for="mv in candMembers(c)"
                          :key="mv.m.relPath"
                          class="li-ws-cand-member"
                          :class="{ 'is-selected': mv.m.relPath === selectedRelPath }"
                          :title="mv.m.relPath"
                          @click="selectFile(mv.m.relPath)"
                        ><template v-if="mv.m.seqText"><span class="li-ws-seg-seq">#{{ mv.m.seqText }} </span></template><span
                          v-for="(s, si) in mv.parts.spans"
                          :key="si"
                          :class="s.kind ? `li-ws-seg-${s.kind}` : ''"
                        >{{ s.text }}</span><span class="li-ws-cand-ext">{{ mv.parts.ext }}</span></span>
                      </div>
                      <!-- 成员预览截断说明（已归集卡同待归集卡：size=真总数，动作全量生效） -->
                      <p v-if="c.size > (c.members || []).length" class="li-ws-cand-preview">仅预览前 {{ (c.members || []).length }} 个成员（共 {{ c.size }} 个）</p>
                    </div>
                  </div>
                </div>
                <!-- 收纳分组：已忽略（可恢复回候选区；会话内记忆不写档案） -->
                <div v-if="(snapshot.ignoredCandidates || []).length" class="li-ws-cand-bin">
                  <button type="button" class="li-ws-fold-head" @click="binIgnored = !binIgnored">
                    <span class="li-ws-fold-arrow" :class="{ 'is-open': !binIgnored }">▸</span>
                    <span class="li-ws-fold-title">已忽略 {{ (snapshot.ignoredCandidates || []).length }}</span>
                  </button>
                  <div v-show="!binIgnored" class="li-ws-cand-binbody">
                    <div v-for="c in snapshot.ignoredCandidates || []" :key="`ig-${candKey(c)}`" class="li-ws-cand is-done">
                      <div class="li-ws-cand-head">
                        <span class="li-ws-cand-key">{{ c.key || '（空键）' }}</span>
                        <span class="li-ws-cand-size">{{ c.size }} 成员</span>
                        <span class="li-ws-cand-src">{{ candSourceLabel(c) }}</span>
                        <button type="button" class="li-ws-filter-btn li-ws-cand-restore" :disabled="candBusy" @click="restoreCandidate(c)">恢复</button>
                      </div>
                    </div>
                  </div>
                </div>
                </div>
              </el-scrollbar>
              <!-- 创建反馈条落位区（卡底、常态不占行）：进度横幅（异步创建期，帧1/帧2
                   双行双计数+取消入口、帧3→帧4 清理中转场）、终态横幅（帧4 取消✔/
                   帧5 失败✖/帧6 完成✔）、黄字=悬空选择提示（重识别后选择集引用了
                   已不存在的作品） -->
              <!-- 创建异步进度横幅（剧本1·帧1/帧2）：createProgress 事件按 phase 分道
                   双计数（乙3 重叠期双行并存——核对行核对完成即消失、发射行自首批发射
                   起出现至终值）；核对行携带读盘速率与前端估算预计剩余（甲1）；取消
                   入口双行期恒在（甲3）。创建在插件侧独立 goroutine 执行，期间清单/
                   目录树可继续浏览（不阻塞） -->
              <div v-if="creating" class="li-ws-create-progress">
                <template v-if="createCancelling">
                  <!-- 帧3→帧4 转场：取消已受理，等待在途回滚清理与终态事件 -->
                  <p class="li-ws-progress-phase">正在删除已创建的任务…</p>
                </template>
                <template v-else>
                  <div v-if="createVerify && !createVerifyFinished" class="li-ws-progress-head">
                    <span class="li-ws-progress-phase">正在核对文件…{{ createVerifyCount }}</span>
                    <span class="li-ws-progress-count">{{ createVerifyPercent }}</span>
                  </div>
                  <p v-if="createVerifyMeta" class="li-ws-progress-meta">{{ createVerifyMeta }}</p>
                  <div v-if="createVerify && !createVerifyFinished && createVerify.total > 0" class="li-ws-progress-track">
                    <div class="li-ws-progress-bar" :style="{ width: createVerifyPercent }"></div>
                  </div>
                  <div v-if="createEmit" class="li-ws-progress-head">
                    <span class="li-ws-progress-phase">正在创建子任务… {{ fmtCount(createEmit.done) }} 个</span>
                  </div>
                  <p v-if="createCancelRaceNote" class="li-ws-progress-note">{{ createCancelRaceNote }}</p>
                  <el-button size="small" class="li-ws-cancel-create" @click="openCancelConfirm">取消创建</el-button>
                </template>
              </div>
              <!-- 创建终态横幅（剧本1·帧4/帧5/帧6）：文案优先消费后端 createDone Message
                   ——帧6 完成（✔）「已创建任务「名」：N 件作品，共 M 个子任务，用时
                   X 分钟」（含归属附注）、帧4 取消（✔）「已取消创建：已删除已创建
                   的 N 个子任务…」、帧5 失败（✖）「任务创建失败：…。已创建 X/Y 个
                   子任务…已勾选的作品仍保留…」；失败/取消后选择集保留（重试走帧1） -->
              <el-alert
                v-if="createDoneMessage"
                class="li-ws-banner"
                :type="createDoneKind === 'failed' ? 'error' : 'success'"
                :closable="false"
                show-icon
                :title="createDoneMessage"
              />
              <el-alert
                v-else-if="createError"
                class="li-ws-banner"
                type="error"
                :closable="false"
                show-icon
                :title="createError"
              />
              <p v-if="danglingSelection > 0" class="li-ws-stale-hint">
                选择集中 {{ danglingSelection }} 项已不在当前识别结果内（可能已重识别），创建前请刷新重选
              </p>
            </template>
            <!-- 载入态（大载荷分页方案·剧本1·帧1/帧2）：分节分页拉取进行中/中断——
                 专用载入态替换「尚未生成识别全景」误导空态（决策3=整体装载：全部
                 分节就绪前不呈现任何清单数据，解析面板等其余区域空置） -->
            <div v-else-if="panoLoading || panoLoadFailed" class="li-ws-pano-load">
              <template v-if="panoLoading">
                <p class="li-ws-pano-load-title">{{ panoRestarting ? '识别结果已更新，正在重新加载' : '正在载入识别结果…' }}</p>
                <div class="li-ws-progress-track">
                  <div class="li-ws-progress-bar" :style="{ width: panoProgressPercent }"></div>
                </div>
                <p class="li-ws-pano-load-count">
                  <span>{{ panoProgressPercent }}</span>
                  <span>已接收 {{ panoReceivedCount }}/{{ panoTotalCount }} 项</span>
                </p>
              </template>
              <template v-else>
                <template v-if="panoRestartExhausted">
                  <p class="li-ws-pano-load-title is-failed">请重新加载识别结果</p>
                  <p class="li-ws-pano-load-count">识别过程中识别结果已更新，自动重新加载没有完成</p>
                </template>
                <template v-else>
                  <p class="li-ws-pano-load-title is-failed">载入中断</p>
                  <p class="li-ws-pano-load-count">第 {{ panoFailedPage }}/{{ panoEstPages }} 页失败</p>
                </template>
                <el-button
                  size="small"
                  type="primary"
                  :loading="panoResuming"
                  @click="resumePanoLoad"
                >{{ panoRestartExhausted ? '重新载入识别结果' : '从断点继续' }}</el-button>
              </template>
            </div>
            <!-- 会话恢复中（2026-11-06 BA / 样式修订）：占位落在资源清单卡内——与随后
                 panoLoading 载入态同卡、同位置、同底色，恢复完成时只换文案与进度条，
                 不再从「无卡页面」跳到「白底卡」造成观感跳变 -->
            <div v-else-if="sessionRestoring" class="li-ws-pano-load">
              <p class="li-ws-pano-load-title">正在载入解析会话…</p>
              <p class="li-ws-pano-load-count">正在读取会话与识别快照</p>
            </div>
            <!-- 边界：未识别会话（无快照）→ 引导说明 + 空态占位（干跑 = 纯求值，零任务产出、零弹问） -->
            <div v-else-if="!recognizing" class="li-ws-nosnap">
              <p class="li-ws-desc">
                扫描整个目录并更新识别结果，包括已识别文件、有线索但未识别的文件和
                待裁决项。本操作不会创建导入任务。
              </p>
              <el-empty description="尚未生成识别结果" />
            </div>
          </section>
        </div>

          <!-- 右栏解析面板卡（固定 ~400px、可收起；高度由主体 stretch 链锁定，卡内滚动）：
               随选中联动显示文件路径与状态，赋值表单/泛化/裁决完整交互见 ParsePanel.vue；
               目录解析面板（点树中目录名进入）亦由 ParsePanel 目录模式承载 -->
          <aside v-if="snapshot && !rightCollapsed" class="li-ws-right">
            <div class="li-ws-panel-head">
              <span class="li-ws-panel-title">解析面板</span>
              <button type="button" class="li-ws-panel-btn" title="收起面板" @click="rightCollapsed = true">收起 »</button>
            </div>
            <!-- 未保存切换确认条：表单有未保存改动时切换选中目标先暂存，二选一后放行 -->
            <div v-if="pendingSwitch" class="li-ws-switch-confirm">
              <span>解析面板有未保存的改动，切换将丢弃</span>
              <span class="li-ws-switch-confirm-actions">
                <button type="button" class="li-ws-panel-btn is-primary" @click="applyPendingSwitch">丢弃并切换</button>
                <button type="button" class="li-ws-panel-btn" @click="pendingSwitch = null">留在当前去保存</button>
              </span>
            </div>
            <!-- 面板内容滚动体：卡内 flex 链分配高度，宿主样式条内滚 -->
            <el-scrollbar class="li-ws-panel-scroll">
              <div class="li-ws-panel-body">
              <!-- 剧本C 集规则面板（已归集卡「泛化集规则」进入）：泛化主体=集整体
                   （target 寻址 confirmed 分仓卡），推导/命中预览/泛化入档/调整面全由
                   SetRulePanel 承载；与文件/目录面板互斥——点文件行/目录名让出、点
                   成员行（面板内）切到该文件的表单 -->
              <template v-if="selectedRecognizedSet && !recognizedSelection?.workKey">
                <div class="li-ws-file-head">
                  <span class="li-ws-row-state is-identified" :title="stateLabel('identified')">{{ stateDot('identified') }}</span>
                  <span class="li-ws-panel-path" :title="selectedRecognizedSet.name">{{ selectedRecognizedSet.name }}</span>
                  <span class="li-ws-file-state">{{ stateLabel('identified') }}</span>
                </div>
                <div class="li-ws-sec">
                  <h4 class="li-ws-sec-title">识别结果</h4>
                  <div class="li-ws-decl">
                    <span class="li-ws-decl-main">作品集标识：{{ selectedRecognizedSet.identityValue }}</span>
                    <span v-if="selectedRecognizedSet.nameFromFallback" class="li-ws-row-incomplete li-ws-recognized-warning">集名取自作品集标识</span>
                  </div>
                  <div class="li-ws-decl">
                    <span class="li-ws-decl-main">成员作品：{{ selectedRecognizedSet.memberWorkKeys.length }} 件</span>
                  </div>
                  <div v-if="selectedRecognizedSet.coverWorkKey" class="li-ws-decl">
                    <span class="li-ws-decl-main">封面作品：{{ recognizedMemberLabel(selectedRecognizedSet.coverWorkKey) }}</span>
                    <span v-if="(selectedRecognizedSet.coverHitCount || 0) > 1" class="li-ws-row-incomplete li-ws-recognized-warning">封面命中多件，取成员序第一件</span>
                  </div>
                  <div v-if="selectedRecognizedSet.parentValue" class="li-ws-decl">
                    <span class="li-ws-decl-main">父集：{{ selectedRecognizedSet.parentValue }}</span>
                    <span v-if="selectedRecognizedSet.parentMissing" class="li-ws-row-incomplete li-ws-recognized-warning">父集未在本次识别中出现</span>
                  </div>
                  <div v-if="selectedRecognizedSet.noteFileCount" class="li-ws-decl">
                    <span class="li-ws-decl-main">说明文件：{{ selectedRecognizedSet.noteFileCount }} 份</span>
                  </div>
                  <div v-if="selectedRecognizedSet.setDescription" class="li-ws-decl">
                    <span class="li-ws-decl-main li-ws-recognized-description">简介：{{ selectedRecognizedSet.setDescription }}</span>
                    <span v-if="selectedRecognizedSet.setDescriptionFromNote" class="li-ws-decl-origin">（来源：说明文件）</span>
                  </div>
                </div>
                <div v-if="selectedRecognizedSet.ruleId" class="li-ws-sec">
                  <h4 class="li-ws-sec-title">命中规则（1）</h4>
                  <div class="li-ws-hit-rules">
                    <a
                      class="li-ws-hit-pill"
                      :href="ruleEditRoute(selectedRecognizedSet.ruleId)"
                      :title="`打开规则「${ruleNameOf(selectedRecognizedSet.ruleId)}」并编辑`"
                    >{{ ruleNameOf(selectedRecognizedSet.ruleId) }}</a>
                  </div>
                </div>
              </template>
              <SetRulePanel
                v-else-if="setPanelTarget"
                :key="setPanelTarget"
                ref="setPanelRef"
                :root="session ? session.rootPath : ''"
                :target="setPanelTarget"
                :set-name="setPanelName"
                :diff="diff"
                :recognizing="recognizing"
                :request="request"
                @refresh="onPanelRefresh"
                @select-member="onSetMemberSelected"
                @exit="exitSetPanel"
              />
              <!-- 剧本J 目录解析面板（卡+解析合一，保存作用子树）：目录头信息+线索胶囊+
                   五字段表单+目录保存/清除+建议卡，全部由 ParsePanel 目录模式承载
                  （dir 上下文由本组件组装传入）；与文件面板互斥——点树中文件行切回
                   文件面板、点目录名回来，不联动文件表单（J7） -->
              <ParsePanel
                v-else-if="dirPanelContext"
                ref="dirPanelRef"
                :root="session ? session.rootPath : ''"
                :dir="dirPanelContext"
                :assignments="assignmentList"
                :ignored="false"
                :rule-names="ruleNameMap"
                :pending-items="[]"
                :diff="diff"
                :recognizing="recognizing"
                :request="request"
                :notice-seed="panelNotice"
                :suggestion-seed="panelSuggestion"
                @notice="onPanelNotice"
                @suggestion="onPanelSuggestion"
                @refresh="onPanelRefresh"
                @exit-dir="exitDirPanel"
                @open-rule="openRuleEdit"
              />
              <!-- 边界：右栏空态引导 -->
              <div v-else-if="!selectedRelPath" v-show="listMode !== 'recognizedSets'" class="li-ws-panel-guide">
                <p class="li-ws-panel-guide-title">未选中文件</p>
                <p class="li-ws-panel-guide-text">
                  点击左栏清单中任意文件行，此处将呈现该文件的解析面板：
                  识别结果、线索、所属序列群与赋值表单。
                </p>
              </div>
              <!-- 边界：选中文件已从当前快照消失（重识别后） -->
              <div v-else-if="!selectedFile" class="li-ws-panel-missing">
                <p class="li-ws-panel-path">{{ selectedRelPath }}</p>
                <p class="li-ws-panel-missing-text">文件已不在当前全景（可能已被重识别移除），请重新选择。</p>
                <el-button size="small" @click="selectedRelPath = ''">清除选中</el-button>
              </div>
              <template v-else>
                <!-- 文件头：状态点 + 相对路径（选中键）+ 状态文案 -->
                <div class="li-ws-file-head">
                  <span class="li-ws-row-state" :class="`is-${selectedFile.state}`" :title="stateLabel(selectedFile.state)">{{ stateDot(selectedFile.state) }}</span>
                  <span class="li-ws-panel-path" :title="selectedFile.relPath">{{ selectedFile.relPath }}</span>
                  <span class="li-ws-file-state">{{ stateLabel(selectedFile.state) }}</span>
                </div>
                <div class="li-ws-sec">
                  <h4 class="li-ws-sec-title">识别结果</h4>
                  <!-- 跨文件并入冲突·待裁决（剧本2 帧3/帧4·剧本B 帧4）：主导文件
                       结论 × 伴随说明成员声明同维不同值——两来源各带一枚快裁键
                       （点=接既有裁决/会话赋值通路：按文件+维度写会话赋值、增量
                       重识别后终选更新，帧4「（裁决：采用说明文件）」附注随之
                       呈现）；识别期同维冲突仍由下方解析面板的既有待裁决区承载。
                       双形态：内容来源候选 ≥2（扇出形态——多份说明内容同维候选，
                       来源词同为「说明文件」不可辨，剧本B 帧4）＝清单形态
                       「维度（N 个候选，待裁决）：」+逐候选「· 来源文件名：值」；
                       其余（主导推导×说明并入，BO 剧本2 帧3）＝行内形态
                       「待裁决（A：vA ｜ B：vB）」逐字不变 -->
                  <div v-for="p in contentPendingItems" :key="`cp-${p.dimension}`" class="li-ws-decl is-content-pending" :class="{ 'is-content-pending-list': pendingListMode(p) }">
                    <span v-if="pendingListMode(p)" class="li-ws-decl-main">{{ dimLabel(p.dimension) }}（{{ (p.candidates || []).length }} 个候选，待裁决）：</span>
                    <span v-else class="li-ws-decl-main">{{ dimLabel(p.dimension) }}　待裁决（{{ pendingCandidatesText(p) }}）</span>
                    <div v-if="pendingListMode(p)" class="li-ws-pending-list">
                      <p v-for="(c, j) in p.candidates || []" :key="`cpl-${j}`" class="li-ws-pending-list-item">· {{ pendingCandidateListLabel(p, j) }}：{{ c ? c.value : '' }}</p>
                    </div>
                    <div class="li-ws-pending-actions">
                      <button
                        v-for="(c, j) in p.candidates || []"
                        :key="`cpk-${j}`"
                        type="button"
                        class="li-ws-pending-pick"
                        :disabled="adjudicatingQuick"
                        @click="adjudicateCandidate(p, j)"
                      >用{{ pendingPickWord(p, j) }}</button>
                    </div>
                  </div>
                  <!-- 快裁失败提示（错误路径可见：后端拒绝时不静默，卡面不动） -->
                  <el-alert
                    v-if="adjudicateError"
                    class="li-ws-quick-error"
                    type="error"
                    :closable="false"
                    show-icon
                    :title="adjudicateError"
                  />
                  <template v-if="selectedFile.final && selectedFile.final.length">
                    <div v-for="(d, i) in selectedFile.final" :key="i" class="li-ws-decl">
                      <span class="li-ws-decl-main">{{ declLabel(d) }}{{ adjudicationSuffix(d) }}</span>
                      <!-- 内容来源声明（剧本1 帧5/剧本2 帧2/剧本3 帧3）：来源标注
                           「（来源：说明文件 X / 正文轨 X）」——词按来源成员是否轨道成员
                           定（轨道成员=其轨道名，如正文轨；非轨道=说明文件）；
                           truncated=采集超限截断标注 -->
                      <span v-if="d.source === 'content'" class="li-ws-decl-origin">（来源：{{ contentOriginText(d) }}）</span>
                      <span v-else class="li-ws-decl-src">
                        <span class="li-ws-decl-src-text">{{ sourceLabel(d.source) }}<template v-if="d.ruleId"> · <a class="li-ws-rule-link" :href="ruleEditRoute(d.ruleId)" :title="`打开规则「${ruleNameOf(d.ruleId)}」并编辑`">{{ ruleNameOf(d.ruleId) }}</a></template></span>
                        <button
                          v-if="(d.alsoRuleIds || []).length"
                          type="button"
                          class="li-ws-same-toggle"
                          @click="toggleSameExpand(i)"
                        >{{ sameToggleLabel((d.alsoRuleIds || []).length, isSameExpanded(i)) }}</button>
                      </span>
                      <div v-if="(d.alsoRuleIds || []).length && isSameExpanded(i)" class="li-ws-same-list">
                        <p v-for="rid in d.alsoRuleIds" :key="rid" class="li-ws-same-item">· <a class="li-ws-rule-link" :href="ruleEditRoute(rid)" :title="`打开规则「${ruleNameOf(rid)}」并编辑`">{{ ruleNameOf(rid) }}</a></p>
                      </div>
                    </div>
                  </template>
                  <p v-else class="li-ws-empty">无识别结果</p>
                  <!-- 集归属行（交互剧本「识别结果补作品集行」帧2B=末行的两清单改读
                       版）：落在提取明细之后、「命中规则」区之上，只读两行——集名行
                       （数据取作品集清单 snapshot.worksets；✚15 集名来自兜底加琥珀
                       注明「集名取自作品集标识」）+ 来处行（产集规则）。无集归属不
                       渲染任何节点——不显示占位、不显示「未归集」 -->
                  <div v-if="selectedSetAttrib" class="li-ws-decl is-set-attrib">
                    <span class="li-ws-decl-main">作品集={{ selectedSetAttrib.name }}</span>
                    <span v-if="selectedSetAttrib.fallback" class="li-ws-row-incomplete">集名取自作品集标识</span>
                    <!-- CE 集级注明（CE 站点侧元数据·阶段4）：与文件行集标签同判据同文案，
                         琥珀小签形态照既有 ✚15/CF 先例 -->
                    <span v-if="selectedSetAttrib.coverHitCount > 1" class="li-ws-row-incomplete" title="封面条件命中的成员作品不止一件——按成员序取第一件作封面">封面命中多件，取成员序第一件</span>
                    <span v-if="selectedSetAttrib.parentMissing" class="li-ws-row-incomplete" title="父集标识取值在本次识别结果里对不上任何集——导入后不会建立父子关系">父集未在本次识别中出现</span>
                    <span v-if="selectedSetAttrib.noteFileCount > 1" class="li-ws-row-incomplete" title="有多份说明文件配到本集——集的简介按成员序取第一份">有多份说明文件配到本集</span>
                    <span class="li-ws-decl-src">
                      <span class="li-ws-decl-src-text">作品集规则 · <a v-if="selectedSetAttrib.ruleId" class="li-ws-rule-link" :href="ruleEditRoute(selectedSetAttrib.ruleId)" :title="`打开规则「${selectedSetAttrib.ruleText}」并编辑`">{{ selectedSetAttrib.ruleText }}</a><template v-else>{{ selectedSetAttrib.ruleText }}</template></span>
                    </span>
                  </div>
                </div>
                <div class="li-ws-sec">
                  <h4 class="li-ws-sec-title">{{ hitRuleCount ? `命中规则（${hitRuleCount}）` : '命中规则' }}</h4>
                  <!-- 胶囊清单=selectedFileHitRuleIds（提取段命中档案序在前＋结构规则命中殿后——
                       结构规则〔作品/作品集〕从不进 matchedRuleIds，只读旧清单则胶囊缺席） -->
                  <div v-if="hitRuleCount" class="li-ws-hit-rules">
                    <a
                      v-for="rid in selectedFileHitRuleIds"
                      :key="rid"
                      class="li-ws-hit-pill"
                      :href="ruleEditRoute(rid)"
                      :title="`打开规则「${ruleNameOf(rid)}」并编辑`"
                    >{{ ruleNameOf(rid) }}</a>
                  </div>
                  <p v-else class="li-ws-empty">无命中规则</p>
                </div>
                <div class="li-ws-sec">
                  <h4 class="li-ws-sec-title">所属序列群</h4>
                  <div v-if="selectedGroup" class="li-ws-sec-block">
                    <p class="li-ws-sec-line">集 {{ selectedGroup.key || '（空前缀）' }} · {{ selectedGroup.dirRelKey || '根目录' }} · {{ selectedGroup.size }} 成员 · {{ groupBadge(selectedGroup) }}</p>
                    <p class="li-ws-sec-note">本件序号：#{{ selectedGroupMember ? (selectedGroupMember.seqText || selectedGroupMember.seq) : '-' }}</p>
                  </div>
                  <p v-else class="li-ws-empty">不属于任何序列群</p>
                </div>
                <!-- 阶段3 · 剧本G：线索集胶囊陈列（结构分段+既有库名命中/pixiv，含旧「线索」区职能）+
                     选给五字段+出处小字 → 保存 → 规则建议卡（泛化成规则/仅保留本次赋值）+
                     待裁决就地双路裁决 / 忽略 / 清除赋值 / 生成规则与差异提示；请求走本组件唯一通道。
                     缺陷②第二周期修复：文件模式补绑 suggestion-seed/@suggestion（与目录面板同机制）——
                     doSave 的 summarizeRule 应答虽即时到达并被消费，但后端自动排定的增量识别完成事件
                     （recognitionDone → loadPanorama 置 snapshot=null）数毫秒后即卸载重挂本面板，
                     实例内建议随卸载消亡；不经种子回流则重挂后建议卡永不复现（目录模式靠同绑定免疫） -->
                <ParsePanel
                  ref="filePanelRef"
                  :root="session ? session.rootPath : ''"
                  :file="selectedFile"
                  :assignments="assignmentList"
                  :ignored="selectedIgnored"
                  :rule-names="ruleNameMap"
                  :pending-items="selectedPending"
                  :diff="diff"
                  :recognizing="recognizing"
                  :request="request"
                  :notice-seed="panelNotice"
                  :suggestion-seed="panelSuggestion"
                  @notice="onPanelNotice"
                  @suggestion="onPanelSuggestion"
                  @refresh="onPanelRefresh"
                  @open-rule="openRuleEdit"
                />
              </template>
              </div>
            </el-scrollbar>
          </aside>
        </section>
    </template>

    <!-- 创建任务名称确认对话框：任务名预填默认名（空=用默认，后端同规则兜底），
         确认「创建」才走既有创建链路（磁盘对账核验→创建→选择集清理）；
         「取消」= 关闭弹窗、无副作用 -->
    <el-dialog
      v-model="createDialogVisible"
      title="创建导入任务"
      width="420px"
      append-to-body
    >
      <el-input
        v-model="createTaskName"
        maxlength="200"
        clearable
        :placeholder="`默认：${defaultTaskName}`"
      />
      <p class="li-ws-create-dialog-note">
        <!-- 选择集含聚合作品（帧5 形态，聚合作品=一个子任务）：帧式首行 + 逐件明细；
             纯单文件选择集保持原说明文案（单文件作品行为零变化）。说明成员不导入
             ——首行文件数=导入作品在被选集内的文件数（纯说明成员不计、双身份成
             员计）、另附「另有说明文件 N」（剧本1 帧6/剧本2 帧5/剧本3 帧4）；无
             说明成员维持「N 个文件」现状形态（剧本2 帧2「2 个文件」无附注承诺） -->
        <template v-if="aggregatedSelectedWorks.length > 0">将创建 {{ selectedWorks.size }} 件作品（{{ createDialogFileText }}）为 {{ selectedWorks.size }} 个子任务：</template>
        <template v-else>一次创建为一个父任务，包含全部 {{ selectedWorks.size }} 件作品（{{ selectedImportedFileCount }} 个文件）；识别出站点归属的文件按站点分组为额外父行（罕见）。创建前会核对文件仍在上次识别时的状态；创建后任务为「已创建」状态，需在任务管理里手动开始</template>
      </p>
      <ul v-if="aggregatedSelectedWorks.length > 0" class="li-ws-create-dialog-tracks">
        <li v-for="w in aggregatedSelectedWorks" :key="w.workId">{{ aggregatedWorkLabel(w) }}（{{ aggregatedTrackSummary(w) }}）</li>
      </ul>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="createTasks">创建</el-button>
      </template>
    </el-dialog>

    <!-- 创建任务前确认（已过审交互图 ca-conflict-revised 帧3）：createTasks 应答回告
         未裁决冲突提示数据面（后端未发起创建、零任务零残留）；「取消创建」=关框不再
         发起；「跳过有冲突组」=以 skipConflicts 重发 createTasks，仅以其余已选且可
         创建作品生成任务（余下为空=后端错误应答、不生成任务；跳过不写入裁决） -->
    <el-dialog
      v-model="createConflictVisible"
      title="创建任务前确认"
      width="480px"
      append-to-body
    >
      <p class="li-ws-cc-text">所选作品中仍有 {{ createConflictPromptData && createConflictPromptData.groups ? createConflictPromptData.groups.length : 0 }} 组未裁决冲突。</p>
      <p v-for="g in (createConflictPromptData && createConflictPromptData.groups) || []" :key="g.identityKey" class="li-ws-cc-text">
        跳过：{{ promptGroupName(g) }}（{{ promptCandidatesText(g) }}）
      </p>
      <p class="li-ws-cc-text">其余可创建作品：{{ promptRemainCount }} 件</p>
      <template #footer>
        <el-button @click="cancelConflictCreate">取消创建</el-button>
        <el-button type="primary" :loading="creating" @click="confirmSkipConflicts">跳过有冲突组</el-button>
      </template>
    </el-dialog>

    <!-- 取消创建确认对话框（剧本1·帧3 逐字文案）：「继续创建」= 关窗回到进行中
         形态（无副作用）；「确定取消」= cancelCreate 请求 → cancelling（横幅转
         「正在删除已创建的任务…」帧3→帧4）/ completed（刚好已完成，未执行取消——
         风险10，照常收帧6 完成通知）/ idle（无在途创建，终态横幅已先行呈现） -->
    <el-dialog
      v-model="cancelDialogVisible"
      title="取消创建"
      width="420px"
      append-to-body
    >
      <p class="li-ws-cancel-dialog-text">将删除本次已创建、尚未完成的任务；已勾选的作品仍保留，可重新发起。确定取消？</p>
      <template #footer>
        <el-button @click="cancelDialogVisible = false">继续创建</el-button>
        <el-button type="danger" :loading="createCancelPending" @click="confirmCancelCreate">确定取消</el-button>
      </template>
    </el-dialog>

    <!-- 待裁决·决策态融合弹窗（只读总览）：决策计数三格 + 失效赋值提示 + 待裁决全量清单
         （长内容经 AutoHeightDialog 内置 el-scrollbar 弹窗内滚）；点文件名关弹窗并定位
         清单行、右栏走既有 selectFile 链路；裁决动作仍在右栏解析面板就地完成 -->
    <AutoHeightDialog v-model:state="fusionDialogVisible" width="min(720px, 94vw)">
      <template #header>
        <span class="li-ws-fusion-title">待裁决</span>
      </template>
      <div class="li-ws-fusion">
        <div class="li-ws-decisions">
          <div class="li-ws-decision">
            <span class="li-ws-decision-count">{{ decisions ? decisions.assignments ? decisions.assignments.length : 0 : 0 }}</span>
            <span class="li-ws-decision-label">已手动解析</span>
          </div>
          <div class="li-ws-decision">
            <span class="li-ws-decision-count">{{ decisions ? (decisions.ignored ? decisions.ignored.length : 0) : 0 }}</span>
            <span class="li-ws-decision-label">已忽略</span>
          </div>
          <div class="li-ws-decision">
            <span class="li-ws-decision-count">{{ selectedWorks.size }}</span>
            <span class="li-ws-decision-label">已选中，待创建任务</span>
          </div>
        </div>
        <div v-if="snapshot && snapshot.staleAssignments && snapshot.staleAssignments.length" class="li-ws-stale">
          <p class="li-ws-stale-title">手动填写值指向的文件已不存在 {{ snapshot.staleAssignments.length }} 条：</p>
          <span v-for="s in snapshot.staleAssignments" :key="s" class="li-ws-stale-item">{{ s }}</span>
        </div>
        <div v-if="snapshot && snapshot.unresolved && snapshot.unresolved.length" class="li-ws-stale">
          <p class="li-ws-stale-title">无法确定作品身份的文件 {{ snapshot.unresolved.length }} 个（按完整路径处理）：</p>
          <span v-for="u in snapshot.unresolved" :key="u.candidateKey" class="li-ws-stale-item">{{ u.mainFile }}：完整路径 {{ u.sourcePath }}（{{ u.reason }}）</span>
        </div>
        <h4 class="li-ws-fusion-sec">待裁决项（{{ pendingCount }}）</h4>
        <p v-if="pendingCount === 0" class="li-ws-empty">没有待裁决项</p>
        <div v-for="(p, i) in (snapshot && snapshot.pending) || []" :key="i" class="li-ws-pending">
          <div class="li-ws-pending-head">
            <span
              class="li-ws-pending-file"
              :class="{ 'is-selected': p.relPath === selectedRelPath }"
              title="定位清单行并联动右栏解析面板"
              @click="jumpToPendingFile(p.relPath)"
            >{{ p.relPath }}</span>
            <span class="li-ws-pending-dim">{{ dimLabel(p.dimension) }}</span>
          </div>
          <div class="li-ws-pending-cands">
            <span v-for="(c, j) in p.candidates || []" :key="j" class="li-ws-pending-cand">
              {{ dimLabel(c.dimension) }}={{ c.value }}（{{ sourceLabel(c.source) }}<template v-if="c.ruleId"> · <a class="li-ws-rule-link" :href="ruleEditRoute(c.ruleId)" :title="`打开规则「${ruleNameOf(c.ruleId)}」并编辑`">{{ ruleNameOf(c.ruleId) }}</a></template>）
            </span>
          </div>
          <p class="li-ws-pending-reason">{{ p.reason }}</p>
        </div>
        <!-- 主导文件冲突裁决区（已过审交互图 ca-conflict-revised 四帧）：并列标签页
             「待裁决项/已裁决项」带计数；待裁决项=逐组显示同一主导文件的候选（命中
             规则+各自资源轨+候选标签），用户选保留其一确认后该组仅保留者可创建；
             已裁决项=保留候选条目+改选（展开组内候选单选——●当前保留者，取消=不
             发动作原裁决与勾选不变，确认=创建资格按新裁决更新、失去资格的原保留
             候选被后端移出勾选、新保留候选由用户勾选） -->
        <div class="li-ws-ca">
          <nav class="li-ws-ca-tabs">
            <button class="li-ws-ca-tab" :class="{ 'is-active': conflictTab === 'pending' }" @click="conflictTab = 'pending'">待裁决项（{{ pendingConflictCount }}）</button>
            <button class="li-ws-ca-tab" :class="{ 'is-active': conflictTab === 'arbitrated' }" @click="conflictTab = 'arbitrated'">已裁决项（{{ arbitratedConflictCount }}）</button>
          </nav>
          <template v-if="conflictTab === 'pending'">
            <p v-if="pendingConflictCount === 0" class="li-ws-empty">无待裁决冲突组</p>
            <div v-for="g in pendingConflictGroups" :key="g.identityKey" class="li-ws-ca-group">
              <p class="li-ws-ca-group-title">多个作品共用了同一主文件 · {{ conflictGroupName(g) }}</p>
              <label v-for="(key, i) in g.candidateKeys" :key="key" class="li-ws-ca-cand">
                <input v-model="pendingPick[g.identityKey]" type="radio" :name="`ca-${g.identityKey}`" :value="key" />
                <span class="li-ws-ca-cand-label">
                  <span>{{ candidateTag(i) }} · {{ conflictRuleName(key) }}</span>
                  <span class="li-ws-ca-cand-tracks">{{ conflictTracksText(key) }}</span>
                </span>
              </label>
              <div class="li-ws-ca-actions">
                <el-button size="small" :disabled="!pendingPick[g.identityKey]" @click="confirmArbitrate(g)">保留所选作品</el-button>
              </div>
            </div>
          </template>
          <template v-else>
            <p v-if="arbitratedConflictCount === 0" class="li-ws-empty">无已裁决冲突组</p>
            <div v-for="g in arbitratedConflictGroups" :key="g.identityKey" class="li-ws-ca-group">
              <div class="li-ws-ca-arb-head">
                <span>{{ conflictGroupName(g) }} · 已保留{{ candidateTagOf(g, conflictArbKept(g.identityKey)) }}</span>
                <el-button v-if="reselectOpen !== g.identityKey" size="small" @click="openReselect(g)">改选</el-button>
              </div>
              <template v-if="reselectOpen === g.identityKey">
                <label v-for="(key, i) in g.candidateKeys" :key="key" class="li-ws-ca-cand">
                  <input v-model="reselectPick[g.identityKey]" type="radio" :name="`re-${g.identityKey}`" :value="key" />
                  <span class="li-ws-ca-cand-label">
                    <span>{{ candidateTag(i) }} · {{ conflictRuleName(key) }}</span>
                    <span class="li-ws-ca-cand-tracks">{{ conflictTracksText(key) }}</span>
                  </span>
                </label>
                <div class="li-ws-ca-actions">
                  <el-button size="small" @click="cancelReselect(g)">取消</el-button>
                  <el-button size="small" type="primary" :disabled="!reselectPick[g.identityKey] || reselectPick[g.identityKey] === conflictArbKept(g.identityKey)" @click="confirmReselect(g)">确认改选</el-button>
                </div>
              </template>
            </div>
          </template>
          <p v-if="conflictError" class="li-ws-ca-error">{{ conflictError }}</p>
        </div>
        <p class="li-ws-fusion-note">多个作品共用了同一主文件时，在本弹窗内逐组选择保留哪个作品；作者、作品名等元数据的裁决在右栏解析面板就地操作</p>
      </div>
    </AutoHeightDialog>
    <CandidateRuleEditor
      v-if="candidateRuleTarget"
      :root="candidateRuleTarget.root"
      :candidate-id="candidateRuleTarget.card.previewId || ''"
      :candidate="candidateRuleTarget.card"
      :members="candMembers(candidateRuleTarget.card)"
      :invalidated="candidateRuleInvalidated"
      :request="request"
      @closed="candidateRuleTarget = null"
      @saved="candidateRuleSaved = true"
    />
  </div>
  </BaseView>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted, onActivated, onDeactivated, nextTick } from 'vue'
import { Events } from '@wailsio/runtime'
import DirectoryTreeRows from './DirectoryTreeRows.vue'
import ParsePanel from './ParsePanel.vue'
import SetRulePanel from './SetRulePanel.vue'
import CandidateRuleEditor from './CandidateRuleEditor.vue'
import type { CandidateRuleEditorResponse } from './candidateRuleTypes'
import { requestTimeoutMs } from './requestTimeout'
// 规则编辑弹窗的轨名词表（AGG_ROLE_LABELS）：结构注记「不完整：××」的轨名与
// 编辑弹窗同源（自决节——用户是在那里写的规则）
import { AGG_ROLE_LABELS } from './ruleFormModel'

// 双栏主从解析工作区（识别全景 × 手动解析合一，视口锁定：双卡等高填满、各自卡内滚动）：
// 左卡 = 资源清单（过滤器 + 统计 + 目录树/平铺/疑似作品集三标签滚动体 + 卡头创建任务入口 +
// 卡底创建反馈条；无快照时卡体承载引导/识别进度/空态占位），
// 右卡 = 解析面板（文件/目录/集规则三模式互斥挂载，点清单行联动选中）。
// 待裁决项与会话决策态融合为头部入口弹窗（只读总览+清单行定位）；事件协议零改动
// （request/response/event 三通道原样）。

// 工作台事件协议通道（与插件 Go 侧 session.go 约定一致）
const TOPIC_REQUEST = 'plugin:local-import:workbench:request'
const TOPIC_RESPONSE = 'plugin:local-import:workbench:response'
const TOPIC_EVENT = 'plugin:local-import:workbench:event'

// 本插件 view 路由复合键前缀（publicId=插件 id）
const ROUTE_BASE = '#/com.lvfeng.localImport/'

interface SessionSummary {
  rootPath: string
  state: string
  createdAtMs: number
  updatedAtMs: number
}

interface SnapDecl {
  dimension: string
  value: string
  source: string
  roleName?: string
  ruleId?: string
  // 同值伴生来源：与本声明产出相同值的其他规则（终选合成同值去重的伴生记录，
  // 保序；缺省=无同值伴随）
  alsoRuleIds?: string[]
  // 伴随说明内容声明专属（阶段4 投影位）：truncated=声明值取自超采集上限被截断
  // 的内容片段（来源呈现标注「已截断」）；originName=作品级并入声明的来源成员
  // 文件名（「（来源：说明文件 X / 正文轨 X）」标注的数据位——文件自身产出的
  // 声明不带，值出自该文件本身）
  truncated?: boolean
  originName?: string
}

interface SnapFile {
  relPath: string
  fileName: string
  dirRelKey: string
  state: string
  final?: SnapDecl[]
  pendingDims?: string[]
  matchedRuleIds?: string[]
  groupKey?: string
  groupSeq?: number
  clues?: { kind: string; detail: string }[]
  // 剧本G：结构分段线索集（getPanorama 每文件投影；ParsePanel 线索胶囊区消费）
  structClues?: { ref: string; kind: string; label: string; value: string }[]
  // 结构匹配文件行注记（快照 v5 起，json 驼峰逐字对齐 recognition.go 同名字段）：
  // 属哪几件作品（workKeys）、轨名（trackRole）、是否在导入范围（inImportScope）、
  // 说明规则命中
  // 登记（noteRuleIds/noteTargets——CF 决策26/27「没有配到任何文件」注明的数据
  // 位；旧快照无此键=空）——识别结果展示用派生信息的唯一落档位；作品清单与作品
  // 集清单为唯一来源，旧的文件行归属字段（聚合作品键/轨道角色/说明成员标记/内容
  // 流向键集/集归属四字段）已删除、不保留双写（本前端同步停读）。
  structNote?: SnapStructFileNote
  // 内容采集状态（阶段4 投影位，呈现态数据）：伴随说明成员行的行详情可见原因
  //——rejected=采集过但未按文本产出声明（二进制嗅探拒读或内容全空白）、
  // uncollected=未采集（无内容游标的异常态）；已产内容来源声明的行不带（声明
  // 本体即产出事实）、非说明成员不带。
  contentState?: string
  assigned?: boolean
}

interface SnapGroup {
  dirRelKey: string
  key: string
  size: number
  ruleId: string
  // 结构形态群携带的命中形态名（如「括号序号」）；规则定群群为空
  formName?: string
  members: { relPath: string; seq: number; seqText: string }[]
}

// 剧本步1′：文件名元素（后端 splitFilenameElements 单一事实源；按序拼接 text
// 即还原去扩展名正文，无偏移量纲问题）。kind=author 作者括号块/workId 作品号
// 数字流/seq 序号/title 群公共元素/plain 非公共/sep 分隔 run（后两者无底色）；
// shelled=括号组双态——text 含括号原文、inner 剥壳内名
interface SnapEl {
  text: string
  kind: string
  shelled?: boolean
  inner?: string
}

// 剧本步1′：候选卡成员（群成员/目录直接子文件；elements 供元素级块底色渲染，
// 旧快照 v1 无该字段时退整段无底色）
interface SnapCandMember {
  relPath: string
  seqText?: string
  elements?: SnapEl[]
}

// 剧本v2 疑似作品集候选卡（三类合流）：source=dir 目录候选 / group 序列群（含页级）；
// crossMatch=库内同名集互证（批次二 set-name-match 同源）；existingSet*=A 档作品号唯一
// 命中的库内既有集；confirmedSetName=已归集分仓回带的确认集名
interface SnapCandidate {
  previewId?: string
  key: string
  dir: string
  source: string
  formName?: string
  size: number
  reason?: string
  crossMatch?: boolean
  existingSetId?: number
  existingSetName?: string
  confirmedSetName?: string
  members: SnapCandMember[]
  // 剧本步2′：键元素池（决策2 A——群来源=键前缀元素、目录来源=剥壳内名元素），
  // 确认区插入 chips 的数据源（括号组双态成对出 chip）
  keyElements?: SnapEl[]
}

interface SnapPending {
  relPath: string
  fileName: string
  dimension: string
  reason: string
  candidates: SnapDecl[]
}

// —— 结构匹配两清单与文件行注记（快照 v5 起，json 驼峰逐字对齐 recognition.go
// 同名类型）：识别结果以作品清单与作品集清单为唯一来源，行级注明从文件行注记
// 映射（图点 ✚9-✚12、✚15 的数据位） ——

// 作品的一张轨的成员（轨按类型规约序；只含有成员的轨）
interface SnapStructTrack {
  role: string
  files: string[]
}

// 作品的一份说明项的挂靠文件（content=内容去向，规则声明面原样复制）
interface SnapStructNoteMembers {
  name: string
  files: string[]
  content?: string[]
}

// 作品的完整性缺口（kind=missing/over；count/bound 为 over 时的成员数与规约上界）
interface SnapStructIncomplete {
  role: string
  kind: string
  count: number
  bound: number
}

// —— 冲突组分节与身份不可识别候选（快照 v7 起，json 驼峰逐字对齐 recognition.go
// 同名类型）：Conflicts=按规范化主导文件身份归组的候选集（同一实际文件经不同规则
// 成为多候选的主导，键下争用主导位）；Unresolved=身份解析失败的规则候选保留具体
// 源路径的数据面（呈现归本弹窗，供用户处理） ——

// 冲突组（组序=身份键首见序；裁决与创建校验按候选稳定键寻址）
interface SnapStructConflict {
  identityKey: string
  candidateKeys: string[]
}

// 身份不可识别的候选（产出序=作品清单序；sourcePath=主导文件的扫描完整路径）
interface SnapStructUnresolved {
  candidateKey: string
  mainFile: string
  sourcePath: string
  reason: string
}

// 作品清单条目（规则作品在前、单文件作品在后）
interface SnapStructWork {
  key: string
  ruleId?: string
  workType: string
  mainFile: string
  tracks?: SnapStructTrack[]
  notes?: SnapStructNoteMembers[]
  incomplete?: SnapStructIncomplete[]
  thumbnailHasMembers?: boolean
}

// 作品集清单条目（nameFromFallback=集名来自兜底——✚15「集名取自作品集标识」的数据位）
interface SnapStructWorkset {
  ruleId: string
  identityValue: string
  name: string
  nameFromFallback?: boolean
  memberWorkKeys: string[]
  // —— CE 站点侧元数据（识别期产出，本视图只读消费）——
  // setDescription=集的站点简介（先取配到本集的说明文件正文、没有再取集的元数据
  // 提取值；都没有不落键）；setDescriptionFromNote=简介来源是说明文件正文
  setDescription?: string
  setDescriptionFromNote?: boolean
  // coverWorkKey=封面成员作品键（空=未命中）；coverHitCount=封面条件命中的成员
  // 作品数（>1 供解析视图注明「封面命中多件，取成员序第一件」）
  coverWorkKey?: string
  coverHitCount?: number
  // noteFileCount=配到本集的说明文件份数（>1 供解析视图注明「有多份说明文件配到
  // 本集」）
  noteFileCount?: number
  // parentValue=父集标识取值（空=不送父集）；parentMissing=父集值在本批作品集清单
  // 里对不上任何集（真时注明「父集未在本次识别中出现」）
  parentValue?: string
  parentMissing?: boolean
}

// 文件行注记（属哪几件作品、轨名、是否在导入范围、说明规则命中登记）
interface SnapStructFileNote {
  workKeys?: string[]
  trackRole?: string
  inImportScope?: boolean
  // 说明规则命中登记（CF 决策26/27；旧快照无此键=空）：说明文件模式命中本文件
  // 的规则 ID 集；本集非空且 noteTargets 为 0 = 说明文件没配到任何主文件
  //（解析视图行注明「没有配到任何文件」的数据位）
  noteRuleIds?: string[]
  // 本文件作为说明文件配对成功的主文件数（旧快照零值）
  noteTargets?: number
  // 作品集规则「集的说明文件」模式命中本文的规则 ID 集（CE·决策1；档案序去重）：
  // 本集非空且 worksetNoteSets 为 0 = 说明文件没配到任何集（解析视图行注明
  // 「没有配到任何集」的数据位）
  worksetNoteRuleIds?: string[]
  // 本文件作为集的说明文件配到的集数（跨规则合计，按集去重；旧快照零值）
  worksetNoteSets?: number
}

interface PanoramaSnapshot {
  schemaVersion: number
  generatedAtMs: number
  rootPath: string
  dirs: {
    relKey: string
    name: string
    depth: number
    fileCount: number
    meanings?: { type: string; id?: string; name?: string }[]
    meaningRuleId?: string
    // 阶段4 剧本J：目录级结构分段线索集（库根名/各级目录名/剥壳变体，无文件名段；
    // getPanorama 投影时展开的呈现态数据）——目录面板赋值表单的出处引用数据源
    structClues?: { ref: string; kind: string; label: string; value: string }[]
  }[]
  files: SnapFile[]
  groups: SnapGroup[]
  // 作品清单与作品集清单（结构匹配产物，快照 v5 起；overview 分节第八/九段
  // 入预算装配分页——大库单文件作品海量形态两清单本体 ~100MB 级，随页整答
  // 撞 64MB 应答断路器，大库回归修复批拆为逐页装载）：行级注明与集归属的
  // 来源清单
  works?: SnapStructWork[]
  worksets?: SnapStructWorkset[]
  // 冲突组分节与身份不可识别候选（快照 v7 起；overview 投影每页随答，首页即带全量）
  conflicts?: SnapStructConflict[]
  unresolved?: SnapStructUnresolved[]
  // 剧本v2 疑似作品集候选三清单（主列表恒数组；两分仓 omitempty——动作应答先回、
  // 分仓数据随自动重识别的快照事件到达）
  candidates: SnapCandidate[]
  ignoredCandidates?: SnapCandidate[]
  confirmedCandidates?: SnapCandidate[]
  pending?: SnapPending[]
  ruleStats: { id: string; description: string; source: string; enabled: boolean; hitCount: number }[]
  staleAssignments?: string[]
  stats: {
    totalFiles: number
    identified: number
    clueful: number
    plain: number
    groupCount: number
    pendingFiles: number
    skippedDirs: number
    staleAssignments: number
  }
}

interface DecisionsView {
  // assignments 元素为后端 workbenchAssignmentView 全量投影（五字段供右栏表单预填；
  // 剧本G 各维度线索出处引用随赋值回透，供来源小字恢复——tagClueRefs 与 tags 逐位平行）
  assignments?: { relPath: string; author?: string; authorRole?: string; title?: string; tags?: string[]; collection?: string; generalized?: boolean; updatedAtMs?: number; authorClueRef?: string; titleClueRef?: string; collectionClueRef?: string; tagClueRefs?: string[] }[]
  ignored?: string[]
  selection?: string[]
  // 冲突组裁决表（组身份键 → 保留候选+裁决时点组内候选集）：已裁决项呈现与改选
  // 寻址的数据面；后端 decisionsViewOf 直出会话裁决表（重识别后的沿用对账在后端）
  arbitrations?: Record<string, { keptWork: string; candidateKeys: string[] }>
}

// 选择域（服务端从识别快照派生的唯一结构源，键 ≡ 创建基面）：
// 每件作品恰一文件，键形态 f:{relPath}；序列群成员另带 setKey 归集为集
//（集=默认聚合单元，集内可拆选）——作品的多文件归属属识别面结论，
// 识别面未提供前服务端不按目录虚构聚合
interface SelectableWorkView {
  workId: string
  dirRelKey: string
  files: string[]
  // 伴随说明成员数（伴随说明文件内容解析·阶段4 数据位）：清单内含说明成员的
  // 计数附注（「含说明 N」「另有说明文件 N」）与确认框轨别摘要尾缀（「说明×N」）
  // 由本位派生；说明成员不进创建链。零值省略。
  companionCount?: number
  setKey?: string
  selectable: boolean
  state: string
}

interface WorkDomainView {
  works: SelectableWorkView[]
  // 选择域集视图（大载荷分页方案·设计 A：domain 分节分页随答；作品序列在前、
  // 集序列在后共用一个下标空间，前端逐页拼接）
  sets?: WorkSetRowView[]
}

// 选择域集（序列群）的呈现视图（后端 WorkSetView：成员作品键按集内序）
interface WorkSetRowView {
  setKey: string
  dirRelKey: string
  key: string
  members: string[]
}

// getPanorama 分节分页回执（后端 workbenchPageReceipt，json 驼峰逐字对齐）：
// section=本页分节（overview/files/domain）、offset/count=分节序列起点与条数、
// total=序列总条数（overview=全景八段+决策态三清单+差异集三清单共用下标空间
// 合计）、nextCursor=续拉游标（末页空）、done=本页即末页、generation=快照世代
//（GeneratedAtMs）
interface PageReceipt {
  section: string
  offset: number
  count: number
  total: number
  nextCursor?: string
  done: boolean
  generation: number
}

// 重识别差异集（生成规则后的强制验证轮高亮载荷）
interface SnapDiff {
  changed: { relPath: string; before?: DiffConclusion; after?: DiffConclusion }[]
  added: { relPath: string; before?: DiffConclusion; after?: DiffConclusion }[]
  removed: { relPath: string; before?: DiffConclusion; after?: DiffConclusion }[]
}

interface DiffConclusion {
  state: string
  final?: SnapDecl[]
  pendingDims?: string[]
}

interface WorkbenchResponse extends CandidateRuleEditorResponse {
  seq: number
  ok: boolean
  error?: string
  sessions?: SessionSummary[]
  session?: SessionSummary
  profileChanged?: boolean
  started?: boolean
  running?: boolean
  panorama?: PanoramaSnapshot
  decisions?: DecisionsView
  diff?: SnapDiff
  // setSelection/createTasks 的选择集轻量回执（后端 decisions 全量投影已从
  // 变更类动作应答剥离——大载荷断路器收口；选择族以本回执回读选择态）
  selection?: string[]
  domain?: WorkDomainView
  // getPanorama 分节分页回执（与 panorama/domain 分节数据同答）
  page?: PageReceipt
  // createTasks 立即应答「已开始创建」（大载荷分页方案·设计 C：进度与终态经
  // createProgress/createDone 事件推送，应答不再携带 created/createMsg）
  started?: boolean
  // cancelCreate 受理结论（甲3/决策3）：cancelling=取消已受理（终态经 createDone
  // 事件）/ completed=恰好已完成（原子提交点已过、未执行取消，风险10）；idle 走
  // ok=false（无在途创建可取消）
  cancelState?: string
  // createTasks 的未裁决冲突提示数据面（ok=true 且 started=false 时携带——后端
  // 复核发现所选作品涉及未裁决组、未发起创建）：groups=涉及的组（组内候选带
  // 寻址键与呈现信息）、skipped=将跳过的已选作品键；呈现与「取消创建/跳过有
  // 冲突组」确认归本视图
  createConflicts?: { groups: { identityKey: string; candidates: { workKey: string; mainFile: string; ruleId?: string }[] }[]; skipped?: string[] }
  // summarizeRule 的总结器产物（建议卡载荷；未入档）——缺陷②文件模式补齐的
  // 通道层托管消费（hostSummarizeRuleResponse），面板侧 ParsePanel 亦以窄投影
  //（PanelResponse.ruleSuggestion）同字段消费
  ruleSuggestion?: PanelSuggestionSeed | null
}

interface WorkbenchEvent {
  kind: string
  root?: string
  phase?: string
  done?: number
  total?: number
  // 核对相当前窗口读盘字节/秒（甲1 速率字段：verify 相携带、发射相与首事件不带）
  bytesPerSec?: number
  success?: boolean
  message?: string
  // recognitionDone 携带的完成时点档案对账结论（真=识别期间档案又被变更，
  // 「档案在会话外被变更」横幅保持；假/缺席=一致，横幅随即撤销）
  profileChanged?: boolean
}

// Wails 将 []byte 载荷以 base64 或 JSON 文本送达，双路解码
function decodePayload<T>(raw: unknown): T | null {
  if (raw == null) return null
  if (typeof raw === 'object') return raw as T
  if (typeof raw === 'string') {
    try {
      return JSON.parse(raw) as T
    } catch {
      /* 尝试 base64 */
    }
    try {
      // base64 → 字节 → UTF-8 文本：atob 直出 Latin-1 串会使多字节中文乱码
      const bin = atob(raw)
      const bytes = new Uint8Array(bin.length)
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
      return JSON.parse(new TextDecoder().decode(bytes)) as T
    } catch {
      /* 放弃 */
    }
  }
  return null
}

const session = ref<SessionSummary | null>(null)
// 会话恢复中初态（2026-11-06 BA）：activateSession 对大会话做全载荷解码（session.go
// SessionOf「全会话解码、秒级」），此前页面无「恢复中」态——页头按 snapshot 为空
// 直显「开始全量识别」、主体直显「未找到进行中的解析会话」/「尚未生成识别全景」，
// 大库约 1s 的窗口会诱导用户点击全量识别。恢复完成（成功或失败）即置 false。
const sessionRestoring = ref(true)
const snapshot = ref<PanoramaSnapshot | null>(null)
const decisions = ref<DecisionsView | null>(null)
const diff = ref<SnapDiff | null>(null)
const loadError = ref('')
const profileChanged = ref(false)
const recognizing = ref(false)
const starting = ref(false)
const recognError = ref('')
const progress = ref({ phase: '', done: 0, total: 0 })

// —— 双栏布局态（会话内记忆，不持久化） ——
// 右栏收起态：默认展开；收起后左卡独占整行宽度
const rightCollapsed = ref(false)

// —— 缺陷①修复（动作通知跨刷新存活）——
// 解析面板动作通知的父组件托管态：动作应答后 emit('refresh') → loadPanorama
// 同步 snapshot=null → 右栏 v-if 同批卸载面板，通知随实例消亡（MutationObserver
// 全程旁录 0 命中已证）。改为 ParsePanel notice 每次变更上浮此处托管：面板不在
// 场（全景刷新载入期/右栏收起）由页头存活层横幅呈现，面板回场后经 noticeSeed
// 回填交还面板内呈现。切换面板目标（换文件/换目录/文件↔目录互斥切）即弃管旧
// 通知——新目标不该复活旧动作的反馈；刷新周期内的卸载-重挂不属切换（选中键
// 与目录键均不变、不触发本守卫，通知得以跨刷新续读）。
const panelNotice = ref('')

function onPanelNotice(text: string): void {
  panelNotice.value = text
}

// —— 缺陷②修复（建议卡跨刷新存活）——
// 解析面板规则建议的父组件托管态：目录保存（doSaveDir）在摘要应答后仍
// emit('refresh') → loadPanorama 置 snapshot=null → dirPanelContext 失值、
// 目录 ParsePanel 同批卸载，重挂后建议若只存实例内即随实例消亡（建议卡
// 永不渲染，实机 DOM 标记已证重挂）。改为 ParsePanel suggestion 每次变更
// 上浮此处托管，重挂后经 suggestionSeed 回填交还面板呈现。切换面板目标即
// 弃管旧建议（同 panelNotice 守卫）。类型与 ParsePanel 的
// PanelRuleSuggestion/PanelRule 同构（SFC 间类型不互导，先例 DirPanelContext）
interface PanelSuggestionRule {
  id: string
  description: string
  pattern?: string
  condition?: string
}
interface PanelSuggestionSeed {
  relPath: string
  summary: string
  mappings?: { dimension: string; from: string; clueRef?: string }[]
  manualDims?: string[]
  notes?: string[]
  rules?: PanelSuggestionRule[]
  hitCount: number
  hitTotal: number
  samples?: { fileName: string; dirRelKey?: string; result: string }[]
  dropsTailCode?: boolean
}
const panelSuggestion = ref<PanelSuggestionSeed | null>(null)

function onPanelSuggestion(s: PanelSuggestionSeed | null): void {
  panelSuggestion.value = s
}

// —— 待裁决·决策态融合弹窗（头部「重新识别」右侧入口；只读总览 + 待裁决文件定位清单行） ——
const fusionDialogVisible = ref(false)
const pendingCount = computed(() => ((snapshot.value && snapshot.value.pending) || []).length)

// —— 主导文件冲突裁决域（一文件多作品归属方案·阶段3）：数据面=快照 Conflicts
// 分节 ∩ 会话裁决表投影——「已裁决项」列表由前端拼装（组在册且保留候选仍属组
// 才算有效裁决，与后端 conflictArbitrationFaceOf 同口径）；组消失或候选漂移的
// 过期裁决两侧都不呈现（后端 reconcileArbitrations 重识别时已对账清理） ——
const conflictTab = ref<'pending' | 'arbitrated'>('pending')
// 待裁决组/改选展开的组内单选（组身份键 → 候选作品键）
const pendingPick = ref<Record<string, string>>({})
const reselectOpen = ref('')
const reselectPick = ref<Record<string, string>>({})
const conflictError = ref('')

const conflictWorks = computed<Map<string, SnapStructWork>>(() => {
  const m = new Map<string, SnapStructWork>()
  for (const w of (snapshot.value && snapshot.value.works) || []) m.set(w.key, w)
  return m
})

// 组的有效裁决保留候选（无效/缺裁决=空串）
function conflictArbKept(identityKey: string): string {
  const arb = decisions.value && decisions.value.arbitrations ? decisions.value.arbitrations[identityKey] : null
  if (!arb) return ''
  const g = ((snapshot.value && snapshot.value.conflicts) || []).find(c => c.identityKey === identityKey)
  return g && (g.candidateKeys || []).includes(arb.keptWork) ? arb.keptWork : ''
}

const pendingConflictGroups = computed(() => ((snapshot.value && snapshot.value.conflicts) || []).filter(c => !conflictArbKept(c.identityKey)))
const arbitratedConflictGroups = computed(() => ((snapshot.value && snapshot.value.conflicts) || []).filter(c => conflictArbKept(c.identityKey)))
const pendingConflictCount = computed(() => pendingConflictGroups.value.length)
const arbitratedConflictCount = computed(() => arbitratedConflictGroups.value.length)

// 候选标签（组内序 → 候选 A/B/C…；组内候选恒规则候选——单文件候选不入冲突组）
const CA_CAND_LETTERS = 'ABCDEFGHIJ'
function candidateTag(index: number): string {
  return `候选 ${CA_CAND_LETTERS[index] || index + 1}`
}
function candidateTagOf(g: SnapStructConflict, workKey: string): string {
  return candidateTag((g.candidateKeys || []).indexOf(workKey))
}

function relBaseName(p: string): string {
  const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'))
  return i >= 0 ? p.slice(i + 1) : p
}

// 组标题的主导文件名：组内首候选的主导文件名（路径别名候选各自主文件在各自轨
// 清单的视频位呈现，字面差异可见）
function conflictGroupName(g: SnapStructConflict): string {
  const w = conflictWorks.value.get((g.candidateKeys || [])[0])
  return w ? relBaseName(w.mainFile) : g.identityKey
}

function conflictRuleName(workKey: string): string {
  const w = conflictWorks.value.get(workKey)
  if (!w) return '规则已删除'
  return w.ruleId ? ruleNameOf(w.ruleId) : '单文件候选'
}

// 候选的资源轨清单（每轨「轨短名 文件名」全角空格分隔；无轨=仅主文件）
function conflictTracksText(workKey: string): string {
  const w = conflictWorks.value.get(workKey)
  if (!w) return ''
  const tracks = w.tracks || []
  if (tracks.length === 0) return relBaseName(w.mainFile)
  return tracks.map(t => `${AGG_TRACK_SHORTS[t.role] || t.role} ${(t.files || []).map(relBaseName).join('＋')}`).join('　')
}

// 裁决/改选共用通路（target=组身份键、keptWork=保留候选）；成功后本地镜像同步：
// 裁决表按快照组内序写入、选择集按轻量回执回读（改选联动——失去资格的原保留
// 候选已被后端移出勾选，新保留候选不由动作代勾）
async function doArbitrate(identityKey: string, keptWork: string): Promise<boolean> {
  if (!session.value) return false
  conflictError.value = ''
  const resp = await request('arbitrateConflict', { root: session.value.rootPath, target: identityKey, keptWork })
  if (!resp.ok) {
    conflictError.value = resp.error || '冲突裁决失败'
    return false
  }
  const g = ((snapshot.value && snapshot.value.conflicts) || []).find(c => c.identityKey === identityKey)
  if (decisions.value) {
    decisions.value.arbitrations = { ...(decisions.value.arbitrations || {}), [identityKey]: { keptWork: keptWork, candidateKeys: g ? [...g.candidateKeys] : [] } }
    if (resp.selection) decisions.value.selection = resp.selection
  }
  if (resp.selection) selectedWorks.value = new Set(resp.selection)
  return true
}

// 保留所选作品（待裁决组）：确认后该组仅保留者可创建；回显=切到已裁决项页
async function confirmArbitrate(g: SnapStructConflict): Promise<void> {
  const kept = pendingPick.value[g.identityKey]
  if (!kept) return
  if (await doArbitrate(g.identityKey, kept)) conflictTab.value = 'arbitrated'
}

// 打开改选：单选预置当前保留候选；取消改选=仅收起展开（不发动作，原裁决与勾选不变）
function openReselect(g: SnapStructConflict): void {
  reselectOpen.value = g.identityKey
  reselectPick.value[g.identityKey] = conflictArbKept(g.identityKey)
}
function cancelReselect(g: SnapStructConflict): void {
  if (reselectOpen.value === g.identityKey) reselectOpen.value = ''
}

// 确认改选：创建资格按新裁决更新；回显=已裁决项列表随本地裁决表镜像重渲
async function confirmReselect(g: SnapStructConflict): Promise<void> {
  const kept = reselectPick.value[g.identityKey]
  if (!kept || kept === conflictArbKept(g.identityKey)) return
  if (await doArbitrate(g.identityKey, kept)) reselectOpen.value = ''
}

// —— 清单浏览模式（剧本F：平铺 ↔ 目录树；默认=目录树〔决策2〕，会话内记忆不持久化。
// 剧本v2 增第三标签 sets=疑似作品集候选卡墙） ——
const listMode = ref<'tree' | 'flat' | 'sets' | 'recognizedSets'>('tree')

// —— 剧本v2 疑似作品集候选卡墙（第三标签体） ——
// 候选/两分仓清单来自快照（后端 buildSnapshotCandidates 三类合流）；动作走本组件唯一
// workbench 请求通道，应答先回、分仓随自动重识别的快照事件刷新（既有事件通路联动）
const candidates = computed<SnapCandidate[]>(() => (snapshot.value && snapshot.value.candidates) || [])
// 已识别候选过滤（2026-10-27 用户二拍板改口径，2026-11-21 并入产出四集归属）：
// 候选成员**全部**已带集维度结论（snapshot.files 的 final 含 dimension=collection
// ——规则识别与赋值存档同源计入，后端 applyAssignmentToConclusion 合并；产出四集
// 归属文件名非空同权计入——成员可能未在本文件复现集维度终选声明，集归属事实即
// 「已识别为作品集」）= 已被识别为作品集 → 默认隐藏可关；existingSetId（库内
// 作品号比对）/crossMatch（同名互证）不再作隐藏依据；部分成员未识别的候选保留
//（残员仍需人工处理）。已归集/已忽略收纳分组不受此过滤影响。
const hideIdentifiedCandidates = ref(true)
const fileHasCollection = computed(() => {
  const m = new Map<string, boolean>()
  for (const f of (snapshot.value && snapshot.value.files) || []) {
    const hasDecl = !!(f.final && f.final.some(d => d.dimension === 'collection'))
    m.set(f.relPath, hasDecl || worksetRelSet.value.has(f.relPath))
  }
  return m
})
function candidateIdentified(c: SnapCandidate): boolean {
  if (!c.members.length) return false
  return c.members.every(m => fileHasCollection.value.get(m.relPath) === true)
}
const identifiedCandidateCount = computed(() => candidates.value.filter(candidateIdentified).length)
const visibleCandidates = computed(() =>
  hideIdentifiedCandidates.value ? candidates.value.filter(c => !candidateIdentified(c)) : candidates.value)
// —— 卡墙增量分批渲染（性能修复）：真实库候选量 ~2.8 万卡，一次性 v-for 全量
// 渲染=百万级 DOM 节点（切标签 display 翻转整片 layout/paint ~10 秒；翻「隐藏
// 已识别」跳全量瞬间建卡曾致 WebView2 渲染进程 OOM 崩溃重启）。v-for 改遍历
// visibleCandidates 的前缀切片（renderedCandidates），卡墙尾部哨兵元素（模板
// ref cardsSentinel）由 IntersectionObserver 盯守触底自动追加一批；底层清单
// 变更（隐藏开关翻转/快照刷新）与离开卡墙标签时上限重置回首批，从 100 张
// 起步随滚动续批（接线见 bindCardsIO 一节） ——
const CARD_BATCH = 100
const cardRenderLimit = ref(CARD_BATCH)
const renderedCandidates = computed(() => visibleCandidates.value.slice(0, cardRenderLimit.value))
const confirming = ref('')
const confirmName = ref('')
const candBusy = ref(false)
const binConfirmed = ref(true)
const binIgnored = ref(true)
const candKey = (c: SnapCandidate): string => `${c.source}/${c.dir}/${c.key}`
const candidateRuleTarget = ref<{ root: string; card: SnapCandidate } | null>(null)
const candidateRuleSaved = ref(false)
const candidateRuleInvalidated = ref(false)

function openCandidateRule(card: SnapCandidate): void {
  if (!session.value) return
  candidateRuleInvalidated.value = false
  candidateRuleTarget.value = { root: session.value.rootPath, card }
}
// 动作寻址串（与后端 target() 同式：source+NUL+dir+NUL+key）
const candTarget = (c: SnapCandidate): string => `${c.source}\u0000${c.dir}\u0000${c.key}`
const candSourceLabel = (c: SnapCandidate): string =>
  c.source === 'dir' ? '目录候选' : (c.formName ? `序列·${c.formName}` : '序列群')
// 剧本步1′ 元素级块底色：元素数组按序拼接即去扩展名正文（后端单一事实源，
// 无偏移换算），扩展名尾巴以弱化样式缀尾；plain/sep 不加底色类。旧快照 v1
// （无 elements 字段）退整段无底色
const elSpans = (fileName: string, els?: SnapEl[]): { spans: { text: string; kind?: string }[]; ext: string } => {
  const dot = fileName.lastIndexOf('.')
  const ext = dot > 0 ? fileName.slice(dot) : ''
  const spans: { text: string; kind?: string }[] = []
  for (const el of els || []) {
    if (!el.text) continue
    spans.push({ text: el.text, kind: el.kind === 'author' || el.kind === 'workId' || el.kind === 'seq' || el.kind === 'title' ? el.kind : undefined })
  }
  if (!spans.length) {
    const base = dot > 0 ? fileName.slice(0, dot) : fileName
    if (base) spans.push({ text: base })
  }
  return { spans, ext }
}
// elSpans 单次计算（性能修复）：模板原先每成员两处绑定（.spans 与 .ext）各调
// 一次 elSpans（成员级 ×2 切分与数组分配放大）。改为按候选对象弱缓存整卡成员
// 预装配视图 { m, parts }——elSpans 每成员只算一次，同候选重复渲染（确认态
// 翻转/滚动续批重排）零重算；候选对象随快照整体更换，弱键条目自动回收不泄漏
// （快照成员数据不可变，缓存安全）。渲染输出与原模板逐字等价（#seqText 前缀、
// 形态块 class、扩展名尾巴全保持）
interface CandMemberView {
  m: SnapCandMember
  parts: { spans: { text: string; kind?: string }[]; ext: string }
}
const candMemberViews = new WeakMap<SnapCandidate, CandMemberView[]>()
const candMembers = (c: SnapCandidate): CandMemberView[] => {
  let views = candMemberViews.get(c)
  if (!views) {
    views = c.members.map(m => ({ m, parts: elSpans(fileNameOf(m.relPath), m.elements) }))
    candMemberViews.set(c, views)
  }
  return views
}
// 剧本步2′：确认区元素插入池（决策2 A=键元素+目录名元素，后端 keyElements）；
// 括号组元素双态成对出 chip（带壳 `[Isel]` / 剥壳 `Isel`），点击插入集名输入框
// 光标处
const chipVariants = (c: SnapCandidate): { label: string; insert: string; shelled: boolean }[] => {
  const out: { label: string; insert: string; shelled: boolean }[] = []
  for (const el of c.keyElements || []) {
    if (!el.text) continue
    if (el.shelled && el.inner) {
      out.push({ label: el.text, insert: el.text, shelled: true })
      out.push({ label: el.inner, insert: el.inner, shelled: false })
    } else {
      out.push({ label: el.text, insert: el.text, shelled: false })
    }
  }
  return out
}
// 剧本步2′ 光标追踪：确认区输入框的最近选区由事件流持续维护（点击 chip 时
// 输入框通常已失焦、且焦点/选区读取时序在后台窗口不可依赖——快照式维护不
// 依赖点击瞬间的读取）。selectionchange 覆盖程序化与拖选，click/keyup/select/
// input 事件委托覆盖用户键鼠置位（不依赖单一事件的浏览器覆盖面）。
let nameSelSnapshot = { start: 0, end: 0 }
const snapNameSel = (el: EventTarget | null) => {
  if (el instanceof HTMLInputElement && el.classList.contains('li-ws-cand-name')) {
    nameSelSnapshot = { start: el.selectionStart ?? 0, end: el.selectionEnd ?? 0 }
  }
}
// 后台/失焦窗口中 document.activeElement 不可靠（恒为 body），selectionchange
// 分支直接定位确认区输入框读选区（同时刻全页仅一个确认区输入框）
const onNameSelChange = () => {
  const el = document.querySelector<HTMLInputElement>('input.li-ws-cand-name')
  if (el) snapNameSel(el)
}
const onNameSelDelegate = (ev: Event) => snapNameSel(ev.target)
const insertChip = (chip: { insert: string }) => {
  const name = confirmName.value
  const start = Math.min(nameSelSnapshot.start, name.length)
  const end = Math.min(nameSelSnapshot.end, name.length)
  confirmName.value = name.slice(0, start) + chip.insert + name.slice(Math.max(start, end))
  void nextTick(() => {
    const input = [...document.querySelectorAll<HTMLInputElement>('input.li-ws-cand-name')].find(i => i.offsetParent !== null)
    if (input) {
      input.focus()
      const caret = start + chip.insert.length
      input.setSelectionRange(caret, caret)
    }
  })
}
// 两段式归集：预填=A 档既有集名（命中时）或候选键（剥壳段/群键），可改
const startConfirm = (c: SnapCandidate) => {
  confirming.value = candTarget(c)
  confirmName.value = c.existingSetName || c.key
  // 新确认区开启：预填后光标语义=键尾，快照重置防上一轮残留选区串位
  nameSelSnapshot = { start: confirmName.value.length, end: confirmName.value.length }
}
// 用户反馈优化①：集名输入框一键清空（顺带重置选区快照到键首）
const clearConfirmName = () => {
  confirmName.value = ''
  nameSelSnapshot = { start: 0, end: 0 }
  void nextTick(() => { document.querySelector<HTMLInputElement>('input.li-ws-cand-name')?.focus() })
}
// 用户反馈优化①：输入框宽度自适应内容（镜像 span 量宽——v-for 内不可用模板 ref，
// 与插入选区同因，DOM 直查；首帧 immediate 触发一次量宽）
const nameInputWidth = ref('160px')
const syncNameInputWidth = () => {
  void nextTick(() => {
    const mirror = document.querySelector<HTMLElement>('.li-ws-cand-name-mirror')
    if (!mirror) return
    const w = mirror.offsetWidth
    if (w > 0) nameInputWidth.value = Math.min(Math.max(w + 34, 96), 360) + 'px'
  })
}
watch(confirmName, syncNameInputWidth, { immediate: true })
const confirmCandidate = async (c: SnapCandidate) => {
  if (!session.value || !confirmName.value.trim()) return
  candBusy.value = true
  try {
    await request('confirmWorkSetCandidate', {
      root: session.value.rootPath,
      target: candTarget(c),
      setName: confirmName.value.trim(),
      existingSetId: c.existingSetId || 0
    })
    confirming.value = ''
  } finally {
    candBusy.value = false
  }
}
const ignoreCandidate = async (c: SnapCandidate) => {
  if (!session.value) return
  candBusy.value = true
  try {
    await request('ignoreCandidate', { root: session.value.rootPath, target: candTarget(c) })
  } finally {
    candBusy.value = false
  }
}
const restoreCandidate = async (c: SnapCandidate) => {
  if (!session.value) return
  candBusy.value = true
  try {
    await request('restoreCandidate', { root: session.value.rootPath, target: candTarget(c) })
  } finally {
    candBusy.value = false
  }
}
// 剧本2 撤销归集：在途态按钮「撤销中…」（undoing 寻址 + candBusy 全墙禁用）；
// 失败回错误提示、卡片不动；成功后卡随自动重识别的快照事件移回上方候选清单
// （成员集声明先保持旧值、刷新完成后消失——与忽略/恢复同通路）
const undoing = ref('')
const candError = ref('')
const undoConfirm = async (c: SnapCandidate) => {
  if (!session.value) return
  undoing.value = candTarget(c)
  candBusy.value = true
  candError.value = ''
  try {
    const resp = await request('undoWorkSetCandidate', { root: session.value.rootPath, target: candTarget(c) })
    if (!resp.ok) candError.value = resp.error || '撤销归集失败'
  } finally {
    undoing.value = ''
    candBusy.value = false
  }
}

// —— 剧本C 集规则面板（已归集卡的泛化集规则入口；与文件/目录面板互斥） ——
// target 寻址 confirmed 分仓卡（后端按集整体推导）；面板头集名用卡面确认集名
// 兜底（推导应答到达后以应答为准）。面板不随快照自动重推导（5c 面板不动），
// 重进由用户再点入口达成
const setPanelTarget = ref('')
const setPanelName = ref('')

const openSetRule = (c: SnapCandidate) => {
  const target = candTarget(c)
  const setName = c.confirmedSetName || c.key || ''
  // 面板有未保存改动时暂存切换目标待确认（含集面板间切换）
  if (panelDirty() && (target !== setPanelTarget.value || selectedDirKey.value !== null || selectedRelPath.value !== '')) {
    pendingSwitch.value = { kind: 'set', target: target, setName: setName }
    return
  }
  selectedDirKey.value = null
  selectedRelPath.value = ''
  recognizedSelection.value = null
  setPanelTarget.value = target
  setPanelName.value = setName
}

// 集面板「返回」：让出集面板会卸载调整面指派、未保存改动随之丢失，故同样先确认
const exitSetPanel = (): void => {
  if (panelDirty()) {
    pendingSwitch.value = { kind: 'exitSet' }
    return
  }
  setPanelTarget.value = ''
}

// 集面板成员点行：切到该文件的表单（集面板让出，与点清单文件行同语义——走
// 同一未保存确认通路）
const onSetMemberSelected = (relPath: string): void => {
  selectFile(relPath)
}

// —— 右栏选中态（主从联动） ——
// 选中键 = 文件相对路径：自动刷新（重识别）后快照重排，选中态凭键保持；
// 该路径从快照消失时右栏转「文件已不在当前全景」提示态
const selectedRelPath = ref('')
const selectedFile = computed<SnapFile | null>(() => {
  if (!selectedRelPath.value) return null
  return fileByRel.value.get(selectedRelPath.value) || null
})
const selectedGroup = computed<SnapGroup | null>(() => {
  const file = selectedFile.value
  if (!file) return null
  for (const g of (snapshot.value ? snapshot.value.groups : null) || []) {
    if (g.members.some((m) => m.relPath === file.relPath)) return g
  }
  return null
})
const selectedGroupMember = computed(() => {
  const file = selectedFile.value
  const group = selectedGroup.value
  if (!file || !group) return null
  return group.members.find((m) => m.relPath === file.relPath) || null
})

// 选中文件的命中规则数（「命中规则」区标题计数=胶囊清单长度）：提取段命中
//（matchedRuleIds 档案序）∪ 结构规则命中（行注记反查——selectedFileHitRuleIds，
// 定义在两清单索引段；定群规则不入提取段命中，结构规则也不进 matchedRuleIds）
const hitRuleCount = computed<number>(() => selectedFileHitRuleIds.value.length)

// 终选声明同值折叠展开态（键=声明行下标，仅所点行切换；换选中文件收起全部）
const sameExpandedIndexes = ref(new Set<number>())
const isSameExpanded = (i: number): boolean => sameExpandedIndexes.value.has(i)
function toggleSameExpand(i: number): void {
  const next = new Set(sameExpandedIndexes.value)
  if (next.has(i)) next.delete(i)
  else next.add(i)
  sameExpandedIndexes.value = next
}
watch(selectedRelPath, () => {
  sameExpandedIndexes.value = new Set()
})

// 同值折叠标签文案：[同值 +N]，展开态 [同值 +N ▴]
function sameToggleLabel(n: number, expanded: boolean): string {
  return `[同值 +${n}${expanded ? ' ▴' : ''}]`
}

// 群定群来源标注（右栏「所属序列群」区消费）：结构形态群=「结构·形态名」
// （形态表命中形态透出），规则定群群=定群规则名称（无名称/已删回退规则编码），
// 兜底「结构」
const groupBadge = (g: SnapGroup): string => {
  if (g.formName) return `结构·${g.formName}`
  return g.ruleId ? ruleNameOf(g.ruleId) : '结构'
}

// —— 右栏解析面板数据投影（ParsePanel 消费；请求仍走本组件唯一 workbench 通道） ——
// 已忽略判定与选中文件的待裁决项（左栏待裁决折叠区保留只读总览，双路裁决在右栏就地）
const assignmentList = computed(() => (decisions.value && decisions.value.assignments) || [])
const selectedIgnored = computed(() => {
  const list = (decisions.value && decisions.value.ignored) || []
  return list.indexOf(selectedRelPath.value) >= 0
})
const selectedPending = computed(() =>
  ((snapshot.value && snapshot.value.pending) || []).filter((p) => p.relPath === selectedRelPath.value)
)

// —— 跨文件并入冲突·就地快裁与来源标注（伴随说明文件内容解析·剧本2 帧2/帧3/帧4） ——

// 选中文件的跨文件并入冲突（阶段4 投影：overview Pending 追加段——主导文件
// 待裁决+候选两值两来源）。仅含内容来源候选的条目在识别结果区呈现（识别期
// 同维冲突维持解析面板既有待裁决区，双轨并存、同一 adjudicate 通路）。
const contentPendingItems = computed<SnapPending[]>(() =>
  selectedPending.value.filter((p) => (p.candidates || []).some((c) => c && c.source === 'content'))
)

// 内容声明来源成员的查找：按所选文件所在的作品对位（作品成员表按相对路径
// 携带成员——来源成员必与所选文件共作品；不再跨目录同名兜底）
function contentOriginFile(originName?: string): SnapFile | null {
  const name = originName || (selectedFile.value ? selectedFile.value.fileName : '')
  if (!name) return null
  const sel = selectedFile.value
  for (const w of worksByRel.value.get(sel ? sel.relPath : '') || []) {
    for (const rel of w.files || []) {
      const f = fileByRel.value.get(rel)
      if (f && f.fileName === name) return f
    }
  }
  return null
}

// 内容来源词（帧2 剧本2「（来源：正文轨 002.txt）」/帧5 剧本1「（来源：说明文件
// ep01.txt）」）：按所选文件所在的作品判定——来源成员在该作品里是导入成员位
// →其轨道名（正文轨/视频轨…）；是说明成员位（含双身份成员在被说明作品的
// 位形）→说明文件
function contentOriginWord(originName?: string): string {
  const member = contentOriginFile(originName)
  if (member) {
    const sel = selectedFile.value
    for (const w of worksByRel.value.get(sel ? sel.relPath : '') || []) {
      if ((w.files || []).indexOf(member.relPath) < 0) continue
      const role = member.structNote ? member.structNote.trackRole : ''
      if (workPlacementOf(member.relPath, w.workId) === 'member' && role) {
        const label = AGG_TRACK_LABELS[role]
        if (label) return label
      }
    }
  }
  return '说明文件'
}

// 内容来源声明的来源标注文本：「说明文件 ep01.txt」/「正文轨 002.txt」
//（truncated=采集超限截断，尾缀标注——内容不完整的事实随声明携带）
function contentOriginText(d: SnapDecl): string {
  const name = d.originName || (selectedFile.value ? selectedFile.value.fileName : '')
  return `${contentOriginWord(d.originName)} ${name}${d.truncated ? ' · 已截断' : ''}`
}

// 待裁决候选来源词（帧3 剧本2）：内容候选=说明文件（或按来源成员轨道取轨名）；
// 主导侧推导候选=文件名推导（帧文案词——推导侧统称，不按实际来源细分）
function pendingCandidateWord(p: SnapPending, idx: number): string {
  const c = (p.candidates || [])[idx]
  if (c && c.source === 'content') return contentOriginWord(c.originName)
  return '文件名推导'
}

// 待裁决行文本：「文件名推导：Isel ｜ 说明文件：いせる」（帧3 剧本2 逐字骨架）
function pendingCandidatesText(p: SnapPending): string {
  return (p.candidates || [])
    .map((c, j) => `${pendingCandidateWord(p, j)}：${c ? c.value : ''}`)
    .join(' ｜ ')
}

// 清单形态判定（剧本B 帧4 扇出形态）：内容来源候选 ≥2——多份说明内容同维候选
// 的来源词同为「说明文件」行内不可辨，改清单逐候选列来源文件名；主导推导×说明
// 并入（BO 剧本2 帧3 双候选）维持行内形态，BO 断言锚逐字不变
function pendingListMode(p: SnapPending): boolean {
  return (p.candidates || []).filter((c) => c && c.source === 'content').length >= 2
}

// 清单条目的来源标注（B 帧4「· 无题_01.txt：无题_01 的说明内容…」）：内容候选=
// 来源成员文件名（清单内以文件名辨源）；主导侧推导候选=推导统称（行内形态同词）
function pendingCandidateListLabel(p: SnapPending, idx: number): string {
  const c = (p.candidates || [])[idx]
  if (c && c.source === 'content') {
    return c.originName || (selectedFile.value ? selectedFile.value.fileName : '')
  }
  return '文件名推导'
}

// 快裁键取词：清单形态=来源文件名（同词辨源）；行内形态=来源词（帧3 剧本2
//「[用文件名推导] [用说明文件]」两键逐字）
function pendingPickWord(p: SnapPending, idx: number): string {
  return pendingListMode(p) ? pendingCandidateListLabel(p, idx) : pendingCandidateWord(p, idx)
}

// 快裁后的采用侧记忆（帧4「（裁决：采用说明文件）」附注的数据面——赋值声明本体
// 不区分赋值来路，取值+维度+侧词在前端随裁决动作记录；值失配=记忆失效不呈现）
const adjudicationMemo = new Map<string, { word: string; value: string }>()
const adjudicatingQuick = ref(false)
// 快裁失败可见（后端拒绝=待裁决项已被处置/规则已变化等）：后端错误句锚片段
// 命中时按同款句式呈现、其余直通；下一次点键发起时先行清空
const adjudicateError = ref('')

// 快裁键（帧3 你做=点「用说明文件」单次点）：接既有 adjudicate 通路——按文件+
// 维度写会话赋值（pickIndex=候选序），点了立即生效、可再改；增量重识别经既有
// recognitionDone 事件链刷新全景
async function adjudicateCandidate(p: SnapPending, idx: number): Promise<void> {
  if (!session.value || adjudicatingQuick.value) return
  const c = (p.candidates || [])[idx]
  if (!c) return
  adjudicatingQuick.value = true
  adjudicateError.value = ''
  const resp = await request('adjudicate', {
    root: session.value.rootPath,
    relPath: p.relPath,
    dimension: p.dimension,
    adjudicateMode: 'pick',
    pickIndex: idx
  })
  adjudicatingQuick.value = false
  if (!resp.ok) {
    const err = resp.error || ''
    adjudicateError.value = err.indexOf('可能已被处置或规则已变化') >= 0
      ? '该待裁决项可能已被处置或规则已变化，请刷新识别结果'
      : err || '这次选择没有保存成功，请重试'
    return
  }
  adjudicationMemo.set(`${p.relPath}|${p.dimension}`, {
    word: pendingCandidateWord(p, idx),
    value: c.value
  })
}

// 赋值声明的裁决附注（帧4「いせる（裁决：采用说明文件）」）：赋值来源+取值与
// 记忆对位才呈现；手工赋值/再改值后失配自动消隐
const adjudicationSuffix = (d: SnapDecl): string => {
  if (!selectedFile.value || d.source !== 'assignment') return ''
  const memo = adjudicationMemo.get(`${selectedFile.value.relPath}|${d.dimension}`)
  return memo && memo.value === d.value ? `（裁决：采用${memo.word}）` : ''
}

// 面板 refresh 事件（忽略动作应答后仅重取全景+决策态，不触发识别）
function onPanelRefresh(): void {
  if (session.value) void loadPanorama(session.value.rootPath)
}

// —— 资源选择与任务创建（作品级原子选择；域结构来自服务端 getPanorama 的 domain 投影） ——
const domain = ref<WorkDomainView | null>(null)
const selectedWorks = ref<Set<string>>(new Set())
const creating = ref(false)
const createError = ref('')
// —— 创建异步呈现态（大载荷分页方案·设计 C → 剧本1 六帧升级：双计数分道+取消）——
// 双计数模型（乙3 重叠期语义）：verify 道=核对行（done/total=作品数、bytesPerSec=
// 读盘速率；done 到达 total 即核对完成、核对行消失）、emit 道=发射行（done=已发射
// 子行数，自首批发射起出现至终值）；两道按 createProgress 事件 phase 维度各自
// 更新、可并存（null=该道未出现）。创建发起即预点亮 verify 道（计数待首事件 0/N）
const createVerify = ref<{ done: number; total: number; bytesPerSec: number } | null>(null)
const createEmit = ref<{ done: number } | null>(null)
// 取消受理态（甲3/剧本帧3→帧4）：cancelling=横幅转「正在删除已创建的任务…」待终态；
// raceNote=取消×完成竞态附注（应答 completed=风险10「刚好已完成，未执行取消」）
const createCancelling = ref(false)
const createCancelRaceNote = ref('')
const createCancelPending = ref(false)
const cancelDialogVisible = ref(false)
// 终态横幅（帧4/帧5/帧6）：文案优先消费后端 createDone Message（前端自建摘要与
// partial 结构化两行随帧5/帧6 收口退役）；kind 只决定横幅色（帧4 取消=✔、帧5
// 失败=✖、帧6 完成=✔）
const createDoneKind = ref<'cancelled' | 'failed' | 'success'>('success')
const createDoneMessage = ref('')
// 终态粘滞位：createDone 到达后置位，下一次创建发起时复位——终态后的迟到
// createProgress 事件（发射侧收流前的残余推送）不再把横幅拉回进行态
const createTerminalReached = ref(false)
// 本次创建的任务名（成功通知兜底名；事件文案携带名为准）
const createTaskLabel = ref('')
// verify 道 ETA 估算（速率=事件间 Δdone/Δt 的指数平滑；首个有效样本后可估）
const verifyEmaWorksPerSec = ref(0)
let verifySample: { done: number; at: number } | null = null
// 千分位计数（帧1/帧2「1,240 / 4,528」「41,200 个」形态）
function fmtCount(n: number): string {
  return n.toLocaleString('en-US')
}
// 读盘速率文案（帧1/帧2「读取 96 MB/s」形态）：≥10 MB/s 取整、以下保留 1 位小数
function formatRateMB(bytesPerSec: number): string {
  const mb = bytesPerSec / 1048576
  return `${mb >= 10 ? Math.round(mb) : mb.toFixed(1)} MB/s`
}
const createVerifyFinished = computed(() => {
  const v = createVerify.value
  return !!v && v.total > 0 && v.done >= v.total
})
// 核对行计数段（total 未到时不显示数字——不呈现误导性 0 / 0，真分母由首事件到达）
const createVerifyCount = computed(() => {
  const v = createVerify.value
  if (!v || v.total <= 0) return ''
  return ` ${fmtCount(v.done)} / ${fmtCount(v.total)}`
})
const createVerifyPercent = computed(() => {
  const v = createVerify.value
  if (!v || v.total <= 0) return '0%'
  return `${Math.min(100, Math.round((v.done / v.total) * 100))}%`
})
// 核对行速率/预计剩余行（帧1/帧2「读取 96 MB/s · 预计剩余 9 分钟」）：速率=事件
// bytesPerSec、ETA=平滑速率外推（不可估段隐藏；剩余不足 1 分钟按「预计剩余
// 不足 1 分钟」呈现）；核对完成后整行隐藏
const createVerifyMeta = computed(() => {
  const v = createVerify.value
  if (!v || createVerifyFinished.value) return ''
  const parts: string[] = []
  if (v.bytesPerSec > 0) parts.push(`读取 ${formatRateMB(v.bytesPerSec)}`)
  if (verifyEmaWorksPerSec.value > 0 && v.total > v.done) {
    const remainSec = (v.total - v.done) / verifyEmaWorksPerSec.value
    parts.push(remainSec < 60 ? '预计剩余不足 1 分钟' : `预计剩余 ${Math.max(1, Math.round(remainSec / 60))} 分钟`)
  }
  return parts.join(' · ')
})
// 剧本K 名称确认对话框：开窗态 + 任务名输入（每次打开预填默认名，清空=用默认）
const createDialogVisible = ref(false)
const createTaskName = ref('')
const rulePick = ref('')
const authorPick = ref('')

let seq = 0
let offResponse: (() => void) | null = null
let offEvent: (() => void) | null = null
const pending = new Map<number, (resp: WorkbenchResponse) => void>()

function onResponse(event: { data?: unknown }) {
  const resp = decodePayload<WorkbenchResponse>(event && event.data)
  if (!resp || !pending.has(resp.seq)) return
  pending.get(resp.seq)?.(resp)
  pending.delete(resp.seq)
}

// 带序号配对的请求（超时口径经 requestTimeoutMs：预览类动作 summarizeRule/
// summarizeWorkSetRule 全库求值 180 秒——大库线性增长分钟级；识别全景等其余动作 30 秒）
function request(action: string, payload: Record<string, unknown> = {}): Promise<WorkbenchResponse> {
  seq += 1
  const reqSeq = seq
  return new Promise((resolve) => {
    pending.set(reqSeq, (resp) => {
      hostSummarizeRuleResponse(action, resp)
      resolve(resp)
    })
    Events.Emit(TOPIC_REQUEST, JSON.stringify({ seq: reqSeq, action: action, ...payload }))
    setTimeout(() => {
      if (pending.has(reqSeq)) {
        pending.delete(reqSeq)
        resolve({ seq: reqSeq, ok: false, error: '插件响应超时（插件可能未运行，或已失去响应）' })
      }
    }, requestTimeoutMs(action))
  })
}

// —— 缺陷②修复（文件模式补齐）：summarizeRule 应答的通道层托管 ——
// doSave（文件模式）的 summarizeRule 应答与增量识别完成事件驱动的全景重载
//（recognitionDone → loadPanorama 首行置 snapshot=null → 右栏面板同批卸载）
// 存在竞态：应答落在已卸载实例上时，面板侧落值与上浮都随实例消亡（sync watch
// 随实例停止、emit 对已卸载实例直接丢弃），建议卡永不渲染、suggestionSeed 无
// 物可回填（目录模式 doSaveDir 自持「refresh 排在摘要应答之后」保护不受此
// 形态影响）。故在应答落地的通道层同步托管：summarizeRule 应答不依赖面板
// 实例存活直接写入 panelSuggestion；在场/重挂实例经 suggestionSeed 注入续现
//（ParsePanel 种子监听，目标匹配守卫与「切换即弃管」同语义）。成功（携带
// 建议）托管建议；失败/无建议清空托管（存活面板的失败分支通知由面板自呈，
// 不在此代拟文案）。
function hostSummarizeRuleResponse(action: string, resp: WorkbenchResponse): void {
  if (action !== 'summarizeRule') return
  panelSuggestion.value = resp.ruleSuggestion || null
}

// 从 hash 查询参数读取进入本页时携带的库根
function rootFromHash(): string {
  const hash = location.hash || ''
  const queryIndex = hash.indexOf('?')
  if (queryIndex < 0) return ''
  return new URLSearchParams(hash.slice(queryIndex + 1)).get('root') || ''
}

// 头部子页链接（规则管理/解析观测：parent 不变，携带库根免二次寻址）
function subRoute(key: string): string {
  const root = session.value ? session.value.rootPath : rootFromHash()
  if (!root) return `${ROUTE_BASE}${key}`
  return `${ROUTE_BASE}${key}?root=${encodeURIComponent(root)}`
}

// 头部子页跳转动作（2026-10-27 按钮统一：原文字链接改 el-button，hash 导航保留）
function goSub(key: string): void {
  location.hash = subRoute(key)
}

// 规则名称映射（快照 ruleStats 的 id→description）：工作台呈现面统一按规则名称
// 渲染；description 空（无名称规则）或映射未命中（规则已删）回退规则编码。
// ParsePanel 无快照数据，经 prop 注入该映射。
const ruleNameMap = computed<Record<string, string>>(() => {
  const map: Record<string, string> = {}
  for (const r of (snapshot.value ? snapshot.value.ruleStats : null) || []) {
    map[r.id] = r.description
  }
  return map
})
const ruleNameOf = (ruleId: string): string => ruleNameMap.value[ruleId] || ruleId

// 识别结果·集归属行（交互剧本「识别结果补作品集行」帧2B=末行的两清单改读版）：
// 数据只取作品集清单（snapshot.worksets）——选中文件所属作品的集（ruleId/集名/
// nameFromFallback），不读已退役的「提取元数据」集维度；无集归属时返回 null
// （不渲染任何节点，无占位、无「未归集」）。fallback=集名来自兜底（✚15 注明
// 「集名取自作品集标识」）；来处行的规则名走既有来源链接形态（ruleId 非空即可
// 点，跳规则管理子页并打开该规则编辑）。coverHitCount/parentMissing/noteFileCount
// =CE 集级注明位（阶段4：封面命中多件／父集未在本次识别中出现／多份说明文件配到
// 本集——与文件行集标签共用同一判据）。
const selectedSetAttrib = computed<{
  name: string
  fallback: boolean
  ruleText: string
  ruleId: string
  coverHitCount: number
  parentMissing: boolean
  noteFileCount: number
} | null>(() => {
  const file = selectedFile.value
  if (!file) return null
  const selected = selectedRecognizedSet.value
  const s = selected ? {
    name: selected.name,
    fallback: !!selected.nameFromFallback,
    ruleId: selected.ruleId,
    coverHitCount: selected.coverHitCount || 0,
    parentMissing: !!selected.parentMissing,
    noteFileCount: selected.noteFileCount || 0
  } : relSetsOf(file.relPath)[0]
  if (!s) return null
  return {
    name: s.name,
    fallback: s.fallback,
    ruleText: s.ruleId ? ruleNameOf(s.ruleId) : '',
    ruleId: s.ruleId,
    coverHitCount: s.coverHitCount,
    parentMissing: s.parentMissing,
    noteFileCount: s.noteFileCount
  }
})

// 声明来源规则名直达编辑：跳规则管理子页并携规则 ID——子页载入规则档案后按 ID
// 打开该规则编辑态。规则名出现在待裁决候选/终选声明的来源小字处（含泛化规则），
// 点击即达修改口，消除「泛化规则无修改口」的认知缺口
function ruleEditRoute(ruleId: string): string {
  const base = subRoute('workbench-rules')
  return `${base}${base.indexOf('?') >= 0 ? '&' : '?'}rule=${encodeURIComponent(ruleId)}`
}

// 面板声明来源规则名点击（待裁决候选内的规则 ID）：路由上下文在本组件，统一由此跳转
function openRuleEdit(ruleId: string): void {
  location.hash = ruleEditRoute(ruleId)
}

// 恢复会话：按 hash 库根激活（含档案对账）；库根缺席时若恰一个会话则直接恢复；
// 会话可能刚经入口确认建立（导航先于建会话落库到达），短暂重试
async function restoreSession(attempt = 0): Promise<string> {
  const root = rootFromHash()
  if (root) {
    const resp = await request('activateSession', { root: root })
    if (resp.ok && resp.session) {
      session.value = resp.session
      profileChanged.value = resp.profileChanged === true
      return resp.session.rootPath
    }
    if (resp.session === undefined && attempt < 3) {
      await new Promise((r) => setTimeout(r, 300))
      return restoreSession(attempt + 1)
    }
    loadError.value = resp.error || '恢复解析会话失败'
    return ''
  }
  const list = await request('listSessions')
  if (!list.ok) {
    loadError.value = list.error || '读取会话失败'
    return ''
  }
  const sessions = list.sessions || []
  if (sessions.length === 1) {
    const resp = await request('activateSession', { root: sessions[0].rootPath })
    if (resp.ok && resp.session) {
      session.value = resp.session
      profileChanged.value = resp.profileChanged === true
      return resp.session.rootPath
    }
  }
  return ''
}

// —— 全景分节分页装载（大载荷分页方案·设计 A/剧本1）—— //
// 拉取链：overview 逐页（重载荷清单共用下标空间——目录树/序列群/候选三仓/
// 待裁决明细/作品清单/作品集清单八段 + 决策态三清单（赋值/忽略/选择集）+
// 差异集三清单（变更/新增/消失）逐页拼接，统计与规则档案态等小字段及决策态/
// 差异集容器每页随答）→ files 逐页（cursor 串行续拉）→ domain 逐页 → 全部
// 就绪一次性进入现有呈现（决策3=整体装载，就绪前清单区只显示专用载入态）；
// 每页一请求，30s 超时按页适用。进度计数=各分节 Page 回执 total/累计 count
// 汇总（overview 清单条目计入——全景八段+决策态+差异集同口径）。页失败（含
// 超时）→ 暂停出「载入中断」+「第 X/Y 页失败」断点重试（已收页不重拉）；
// 「世代变更/游标无效」→ 整轮重拉（回到载入态从头，连续自动重拉至多 2 次
// 后转中断态人工重启）。

// 载入态呈现面（响应式小量；累积的大数组归 PanoLoadRun 普通对象承载，避免
// 数十万条的深层响应式开销）
const panoLoading = ref(false)
const panoLoadFailed = ref(false)
const panoResuming = ref(false)
const panoReceivedCount = ref(0)
const panoTotalCount = ref(0)
const panoFailedPage = ref(0)
const panoEstPages = ref(0)
// 世代失效自动重拉的呈现位：重拉中=载入标题转「识别结果已更新，正在重新加载」；
// 自动重拉额度用尽=中断态转「请重新加载识别结果」（仍走「重新载入识别结果」按钮
// 整轮拉取，后端报错原文不再直出）
const panoRestarting = ref(false)
const panoRestartExhausted = ref(false)

// 一轮装载的累积数据与簿记（非响应式；跨断点暂停保留，供「从断点继续」续拉）
interface PanoLoadRun {
  // overview 各页拼接的重载荷清单（首页另携小字段；files 明细恒不在场）
  overview: PanoramaSnapshot | null
  // decisions/diff：overview 各页拼接的决策态三清单/差异集三清单（与全景
  // 八段同一预算装配分页，容器每页随答、页片逐页追加——大载荷赋值档案与
  // 差异清单全量拼接可达）
  decisions: DecisionsView | null
  diff: SnapDiff | null
  files: SnapFile[]
  filesTotal: number
  filesFirstCount: number
  domainWorks: SelectableWorkView[]
  domainSets: WorkSetRowView[]
  domainTotal: number
  domainFirstCount: number
  overviewTotal: number
  overviewFirstCount: number
  // 全局页序计数（三分节统一逐页）：失败页号 = pagesDone + 1
  pagesDone: number
}
let panoRun: PanoLoadRun | null = null
// 断点续拉位（失败页的 section+cursor）；null=须整轮重拉（世代变更耗尽自动重拉额度）
const panoResumeFrom = ref<{ section: string; cursor: string } | null>(null)

// 世代失效/游标无效的整轮重拉错误锚（后端错误应答文案前缀，逐字对齐 session.go）
const PANO_RESTART_ERROR = '整轮重拉'

function freshPanoRun(): PanoLoadRun {
  return {
    overview: null,
    decisions: null,
    diff: null,
    files: [],
    filesTotal: 0,
    filesFirstCount: 0,
    domainWorks: [],
    domainSets: [],
    domainTotal: 0,
    domainFirstCount: 0,
    overviewTotal: 0,
    overviewFirstCount: 0,
    pagesDone: 0
  }
}

function resetPanoRun(run: PanoLoadRun): void {
  const fresh = freshPanoRun()
  Object.assign(run, fresh)
}

// overview 已收清单条目数（全景八段合计；进度计数用——后端 overview 的
// total 含作品/作品集两清单段，接收计数须同口径才能收敛到 100%）
function overviewListCount(o: PanoramaSnapshot | null): number {
  if (!o) return 0
  return (
    (o.dirs || []).length +
    (o.groups || []).length +
    (o.candidates || []).length +
    (o.ignoredCandidates || []).length +
    (o.confirmedCandidates || []).length +
    (o.pending || []).length +
    (o.works || []).length +
    (o.worksets || []).length
  )
}

// 决策态已收清单条目数（赋值/忽略/选择集三清单合计；进度计数用——后端
// overview 的 total 含这三段，接收计数须同口径才能收敛到 100%）
function decisionsListCount(d: DecisionsView | null): number {
  if (!d) return 0
  return ((d.assignments && d.assignments.length) || 0) + ((d.ignored && d.ignored.length) || 0) + ((d.selection && d.selection.length) || 0)
}

// 差异集已收清单条目数（变更/新增/消失三清单合计；进度计数用，口径同上）
function diffListCount(d: SnapDiff | null): number {
  if (!d) return 0
  return ((d.changed && d.changed.length) || 0) + ((d.added && d.added.length) || 0) + ((d.removed && d.removed.length) || 0)
}

// 载入进度同步：已接收=各分节累计条目数（overview 清单条目计入——全景八段+
// 决策态三清单+差异集三清单）；总量=已知分节 total 之和；估算总页数=各分节
// ceil(total/首页条数) 之和（overview 至少 1 页；未知分节不计），且不低于
// 失败页号（首页即败时保证「第 X/Y 页」分母可读）
function syncPanoProgress(run: PanoLoadRun): void {
  panoReceivedCount.value =
    overviewListCount(run.overview) +
    decisionsListCount(run.decisions) +
    diffListCount(run.diff) +
    run.files.length +
    run.domainWorks.length +
    run.domainSets.length
  panoTotalCount.value = run.overviewTotal + run.filesTotal + run.domainTotal
  const overviewEst =
    run.overviewTotal > 0 && run.overviewFirstCount > 0
      ? Math.max(1, Math.ceil(run.overviewTotal / run.overviewFirstCount))
      : 1
  const filesEst = run.filesTotal > 0 && run.filesFirstCount > 0 ? Math.ceil(run.filesTotal / run.filesFirstCount) : 0
  const domainEst = run.domainTotal > 0 && run.domainFirstCount > 0 ? Math.ceil(run.domainTotal / run.domainFirstCount) : 0
  panoEstPages.value = Math.max(overviewEst + filesEst + domainEst, run.pagesDone + 1)
}

const panoProgressPercent = computed(() => {
  if (panoTotalCount.value <= 0) return '0%'
  return `${Math.min(100, Math.round((panoReceivedCount.value / panoTotalCount.value) * 100))}%`
})

// 单页拉取结果：done=全部分节就绪；nosnap=会话未识别（保留空态呈现识别入口）；
// restart=世代失效/游标无效（整轮重拉）；failed=页失败（resume=失败页续拉位）
type PanoPagesOutcome =
  | { outcome: 'done' }
  | { outcome: 'nosnap' }
  | { outcome: 'restart' }
  | { outcome: 'failed'; resume: { section: string; cursor: string } }

// 分节序列游走：overview → files → domain；页成功则累积数据并按回执续拉/换节
async function runPanoPages(
  root: string,
  run: PanoLoadRun,
  from: { section: string; cursor: string }
): Promise<PanoPagesOutcome> {
  let section = from.section
  let cursor = from.cursor
  while (section) {
    const resp = await request('getPanorama', {
      root: root,
      section: section,
      cursor: cursor || undefined
    })
    if (!resp.ok || !resp.page) {
      const errorText = resp.error || ''
      // 未识别会话：非载入失败，退出呈现空态（识别入口）
      if (section === 'overview' && errorText.indexOf('尚未完成') >= 0) {
        return { outcome: 'nosnap' }
      }
      // 世代变更/游标无效：旧游标作废，整轮重拉
      if (errorText.indexOf(PANO_RESTART_ERROR) >= 0) {
        return { outcome: 'restart' }
      }
      return { outcome: 'failed', resume: { section: section, cursor: cursor } }
    }
    const page = resp.page
    if (section === 'overview') {
      // overview 逐页拼接：首页整体入账（含小字段），后续页只追加八段清单
      //（作品/作品集两清单自大库回归修复批起为第八/九段——随页整答撞 64MB
      // 断路器，拆为逐页装载）；决策态/差异集容器每页随答、三清单页片逐页
      // 追加（与全景八段同一预算装配分页——大载荷赋值档案/差异清单全量拼接
      // 可达）
      const pan = resp.panorama || null
      if (pan) {
        if (!run.overview) {
          run.overview = pan
        } else {
          const o = run.overview
          o.dirs = (o.dirs || []).concat(pan.dirs || [])
          o.groups = (o.groups || []).concat(pan.groups || [])
          o.candidates = (o.candidates || []).concat(pan.candidates || [])
          o.ignoredCandidates = (o.ignoredCandidates || []).concat(pan.ignoredCandidates || [])
          o.confirmedCandidates = (o.confirmedCandidates || []).concat(pan.confirmedCandidates || [])
          o.pending = (o.pending || []).concat(pan.pending || [])
          o.works = (o.works || []).concat(pan.works || [])
          o.worksets = (o.worksets || []).concat(pan.worksets || [])
        }
        run.overviewTotal = page.total
        if (run.overviewFirstCount === 0) run.overviewFirstCount = page.count
      }
      const dec = resp.decisions
      if (dec) {
        if (!run.decisions) {
          run.decisions = dec
        } else {
          const d = run.decisions
          d.assignments = (d.assignments || []).concat(dec.assignments || [])
          d.ignored = (d.ignored || []).concat(dec.ignored || [])
          d.selection = (d.selection || []).concat(dec.selection || [])
        }
      }
      const df = resp.diff
      if (df) {
        if (!run.diff) {
          run.diff = df
        } else {
          const d = run.diff
          d.changed = (d.changed || []).concat(df.changed || [])
          d.added = (d.added || []).concat(df.added || [])
          d.removed = (d.removed || []).concat(df.removed || [])
        }
      }
    } else if (section === 'files') {
      const pageFiles = (resp.panorama && resp.panorama.files) || []
      for (const f of pageFiles) run.files.push(f)
      run.filesTotal = page.total
      if (run.filesFirstCount === 0) run.filesFirstCount = page.count
    } else {
      const works = (resp.domain && resp.domain.works) || []
      const sets = (resp.domain && resp.domain.sets) || []
      for (const w of works) run.domainWorks.push(w)
      for (const s of sets) run.domainSets.push(s)
      run.domainTotal = page.total
      if (run.domainFirstCount === 0) run.domainFirstCount = page.count
    }
    run.pagesDone += 1
    syncPanoProgress(run)
    if (page.done) {
      section = section === 'overview' ? 'files' : section === 'files' ? 'domain' : ''
      cursor = ''
    } else {
      cursor = page.nextCursor || ''
    }
  }
  return { outcome: 'done' }
}

// 一轮装载的编排：驱动分页游走并收束三种终局（就绪呈现 / 整轮重拉循环 / 中断
// 暂停）。from=null 时重置累积数据从头拉（含世代变更的整轮重拉）。
async function drivePanoLoad(
  root: string,
  run: PanoLoadRun,
  from: { section: string; cursor: string } | null,
  restartsLeft: number
): Promise<void> {
  if (!from) {
    resetPanoRun(run)
    syncPanoProgress(run)
  }
  panoLoading.value = true
  panoLoadFailed.value = false
  let next = from
  for (;;) {
    const result = await runPanoPages(root, run, next || { section: 'overview', cursor: '' })
    // 并发守卫：期间新一轮 loadPanorama 已接管时，本轮静默废弃
    if (panoRun !== run) return
    if (result.outcome === 'done') {
      finishPanoLoad(run)
      await nextTick()
      scrollSelectedIntoView()
      return
    }
    if (result.outcome === 'nosnap') {
      // 未识别会话：清载入态走空态引导（与旧两段拉取的「保留空态」语义一致）
      panoLoading.value = false
      panoLoadFailed.value = false
      panoRun = null
      panoResumeFrom.value = null
      panoRestarting.value = false
      panoRestartExhausted.value = false
      return
    }
    if (result.outcome === 'restart') {
      if (restartsLeft > 0) {
        // 世代变更：整轮重拉（回到载入态从头）
        restartsLeft -= 1
        next = null
        resetPanoRun(run)
        syncPanoProgress(run)
        panoRestarting.value = true
        continue
      }
      panoResumeFrom.value = null
      panoRestarting.value = false
      panoRestartExhausted.value = true
    } else {
      panoResumeFrom.value = result.resume
    }
    panoFailedPage.value = run.pagesDone + 1
    syncPanoProgress(run)
    panoLoading.value = false
    panoLoadFailed.value = true
    return
  }
}

// 全部就绪：一次性进入现有呈现（快照合体 overview+files、选择域合体两分页、
// 选择集随决策态回读；选中键凭相对路径跨快照保持）
function finishPanoLoad(run: PanoLoadRun): void {
  if (run.overview) {
    snapshot.value = { ...run.overview, files: run.files }
  }
  decisions.value = run.decisions
  diff.value = run.diff
  domain.value = { works: run.domainWorks, sets: run.domainSets }
  selectedWorks.value = new Set((run.decisions && run.decisions.selection) || [])
  panoLoading.value = false
  panoLoadFailed.value = false
  panoRun = null
  panoResumeFrom.value = null
  panoRestarting.value = false
  panoRestartExhausted.value = false
}

// 装载全景（分节分页整轮：overview → files 逐页 → domain 逐页 → 一次性呈现）；
// 重装载后选中键不重置——selectedRelPath 凭相对路径跨快照保持
async function loadPanorama(root: string): Promise<void> {
  const run = freshPanoRun()
  panoRun = run
  panoRestarting.value = false
  panoRestartExhausted.value = false
  // 载入态先行：清旧呈现（决策3——就绪前不呈现部分数据，清单区转专用载入态）
  snapshot.value = null
  decisions.value = null
  diff.value = null
  domain.value = null
  await drivePanoLoad(root, run, null, 2)
}

// 断点继续：从失败页续拉（已收页不重拉）；世代变更耗尽自动重拉额度后的中断态
// 无有效游标（panoResumeFrom=null），按钮走整轮重拉
async function resumePanoLoad(): Promise<void> {
  const root = session.value ? session.value.rootPath : ''
  const run = panoRun
  if (!root || !run || panoResuming.value) return
  panoResuming.value = true
  panoRestarting.value = false
  panoRestartExhausted.value = false
  try {
    await drivePanoLoad(root, run, panoResumeFrom.value, 2)
  } finally {
    panoResuming.value = false
  }
}

async function startRecognition(): Promise<void> {
  if (!session.value) return
  candidateRuleSaved.value = false
  starting.value = true
  recognError.value = ''
  const resp = await request('startRecognition', { root: session.value.rootPath })
  starting.value = false
  if (!resp.ok) {
    recognError.value = resp.error || '启动全量识别失败'
    return
  }
  recognizing.value = true
  // 在途接续态（护栏三/AW）：后端在途去重应答携带 running=true——在途轮已持有
  // 进度，此处仅置「识别中」、不动 progress（下一拍进度事件自然接续刷新；若上一轮
  // 恰已收尾则进度保持空态「准备中」，待首拍）。started=true 维持原有「scan 相
  // 0/0 起步」行为，不因本次意图重来而把在途进度抹回扫描起点。
  if (resp.running) return
  progress.value = { phase: 'scan', done: 0, total: 0 }
}

// 进度与终态事件（识别事件外的其他工作台事件忽略）：
// recognitionDone → 重取全景与决策态（赋值变更后的自动增量重识别也经此通路刷新）；
// createProgress/createDone → 创建异步进度两相与终态（大载荷分页方案·设计 C，
// createTasks 立即应答 started 后全程经事件感知）
function onEvent(event: { data?: unknown }) {
  const evt = decodePayload<WorkbenchEvent>(event && event.data)
  if (!evt) return
  const root = session.value ? session.value.rootPath : ''
  if (evt.root && root && evt.root !== root) return
  if (evt.kind === 'recognitionProgress') {
    if (candidateRuleTarget.value) candidateRuleInvalidated.value = true
    recognizing.value = true
    progress.value = {
      phase: evt.phase || '',
      done: evt.done || 0,
      total: evt.total || 0,
    }
  } else if (evt.kind === 'recognitionDone') {
    if (candidateRuleTarget.value) candidateRuleInvalidated.value = true
    recognizing.value = false
    if (evt.success) {
      progress.value = { phase: '', done: 0, total: 0 }
      // 完成时点档案对账（缺陷②修复）：识别落库已将会话指纹重捕为本轮求值所用
      // 指纹——档案未在识别期间再变更时横幅语义过期，随本事件撤销（后端对账
      // 结论为准，避免再发 activateSession 全会话解码的大库秒级往返）
      profileChanged.value = evt.profileChanged === true
      if (session.value) void loadPanorama(session.value.rootPath)
    } else {
      recognError.value = evt.message || '全量识别失败'
    }
  } else if (evt.kind === 'candidateRuleInvalidated') {
    if (candidateRuleTarget.value) candidateRuleInvalidated.value = true
  } else if (evt.kind === 'createProgress') {
    // 终态粘滞：createDone 已到达后的迟到进度事件不回拉横幅（防御层——终态后
    // 插件侧核对/发射应收流停摆，残余推送不改变已定格的终态呈现）
    if (createTerminalReached.value) return
    // 双计数分道（乙3 重叠期语义，phase 词汇对齐 selection.go）：verify=核对行
    //（作品数+读盘速率，终值 done=total 即核对完成）、create=发射行（已发射子行数）
    creating.value = true
    if (evt.phase === 'verify') {
      createVerify.value = { done: evt.done || 0, total: evt.total || 0, bytesPerSec: evt.bytesPerSec || 0 }
      // ETA 样本：事件间 Δdone/Δt 指数平滑（首事件只记样本、第二样本起可估）
      const now = Date.now()
      if (verifySample && evt.done > verifySample.done) {
        const perSec = (evt.done - verifySample.done) / Math.max(1, (now - verifySample.at) / 1000)
        verifyEmaWorksPerSec.value = verifyEmaWorksPerSec.value > 0 ? verifyEmaWorksPerSec.value * 0.6 + perSec * 0.4 : perSec
      }
      verifySample = { done: evt.done || 0, at: now }
    } else if (evt.phase === 'create') {
      createEmit.value = { done: evt.done || 0 }
    }
  } else if (evt.kind === 'createDone') {
    // 终态（帧4 取消/帧5 失败/帧6 完成）：文案优先消费后端 Message；取消终态按
    // 「已取消创建」前缀归类（✔ 呈现，区别于 ✖ 失败）；成功时选择集已被插件侧
    // 清空，本地同步镜像（已选计数归零）。终态粘滞位置位——后续迟到进度事件
    // 不再把横幅拉回进行态（复位=下一次创建发起）
    createTerminalReached.value = true
    creating.value = false
    createCancelling.value = false
    createCancelRaceNote.value = ''
    cancelDialogVisible.value = false
    createVerify.value = null
    createEmit.value = null
    verifySample = null
    verifyEmaWorksPerSec.value = 0
    if (evt.success) {
      createDoneKind.value = 'success'
      const name = taskNameOfMessage(evt.message) || createTaskLabel.value
      createDoneMessage.value = evt.message || `已创建任务「${name}」`
      selectedWorks.value = new Set()
    } else if ((evt.message || '').startsWith('已取消创建')) {
      createDoneKind.value = 'cancelled'
      createDoneMessage.value = evt.message || '已取消创建：选择集已保留，可重新发起'
    } else {
      createDoneKind.value = 'failed'
      createDoneMessage.value = evt.message || '任务创建失败（选择集已保留，可重试）'
    }
  }
}

// 事件摘要文案中的任务名（「已创建任务「名」：…」首对引号内；缺省回退提交名）
function taskNameOfMessage(message?: string): string {
  if (!message) return ''
  const m = message.match(/「([^」]+)」/)
  return m ? m[1] : ''
}

const phaseLabel = (phase: string): string => {
  switch (phase) {
    case 'scan': return '扫描目录结构'
    case 'index': return '构造库内谓词索引'
    case 'evaluate': return '合并求值（档案 ∪ 会话赋值）'
    case 'match': return '匹配作品与作品集'
    case 'conflict': return '检查作品冲突'
    case 'save': return '写入识别快照'
    default: return '准备中'
  }
}

const progressPercent = computed(() => {
  if (progress.value.total <= 0) return '12%'
  return `${Math.min(100, Math.round((progress.value.done / progress.value.total) * 100))}%`
})

// —— 资源级清单（虚拟滚动，切片渲染，千级/万级行不卡顿） —— //

const ROW_H = 30
const listRowHeight = `${ROW_H}px`
const TREE_INDENT = 16
const TREE_DIR_INSET = 4
const recognizedTreeInset = `${TREE_INDENT + TREE_DIR_INSET}px`

// 过滤器行：状态 / 待裁决 / 已赋值 / 差异标
const fileFilters = [
  { key: 'all', label: '全部' },
  { key: 'identified', label: '已识别' },
  { key: 'clueful', label: '有线索，未识别' },
  { key: 'plain', label: '无线索' },
  { key: 'pending', label: '待裁决' },
  { key: 'assigned', label: '已赋值' },
  { key: 'diff', label: '有重识别差异' }
]
const fileFilter = ref('all')

// el-scrollbar 组件实例公开面（宿主全局组件，零 import）：wrapRef = 滚动承载元素
// （隐藏原生条的实际滚动容器），虚拟切片窗口与选中行回滚均经它读写
interface ScrollbarInst {
  wrapRef?: HTMLDivElement | null
}
const listViewport = ref<ScrollbarInst | null>(null)
const treeViewport = ref<ScrollbarInst | null>(null)
const scrollTop = ref(0)
// 虚拟切片窗口高度：初值 420 供首帧渲染，挂载后随 wrap 元素实测高度持续同步
const viewportH = ref(420)

const pendingRelSet = computed<Set<string>>(() => {
  const set = new Set<string>()
  for (const p of (snapshot.value ? snapshot.value.pending : null) || []) set.add(p.relPath)
  return set
})

const filteredFiles = computed<SnapFile[]>(() => {
  const files = (snapshot.value ? snapshot.value.files : null) || []
  const key = fileFilter.value
  if (key === 'all') return files
  if (key === 'pending') return files.filter((f) => (f.pendingDims || []).length > 0 || pendingRelSet.value.has(f.relPath))
  if (key === 'assigned') return files.filter((f) => f.assigned === true)
  if (key === 'diff') return files.filter((f) => !!diffMark(f.relPath))
  return files.filter((f) => f.state === key)
})

// 可见切片窗口（含上下过扫）：2026-10-27 滚轮缺陷修复——虚拟行由「绝对定位+
// translateY」改为「静态占位条+常规流行」，占位条高度由本窗口派生（头条=start*行高、
// 尾条=总行数-end*行高，两者夹住切片行即还原全列表高度）。
// 根因（live 实测定位）：WebView2 合成器滚轮命中链遇到「绝对定位元素垫在滚动容器
// 与命中目标之间」即断链——滚轮落在虚拟行上时不再滚 wrap（规则页/树页常规流行正常，
// 同一 canvas 仅改 position:absolute 即复现失效）。故弃绝对定位，全部回归常规流。
const visibleRange = computed(() => {
  const start = Math.max(0, Math.floor(scrollTop.value / ROW_H) - 8)
  const end = Math.min(filteredFiles.value.length, start + Math.ceil(viewportH.value / ROW_H) + 16)
  return { start, end }
})

const visibleFiles = computed(() => {
  const { start, end } = visibleRange.value
  return filteredFiles.value.slice(start, end).map((f, i) => ({ ...f, index: start + i }))
})

// el-scrollbar 的 @scroll 载荷为 { scrollTop, scrollLeft }（宿主组件转发的滚动承载元素位移）
function onListScroll(pos: { scrollTop: number }): void {
  scrollTop.value = pos.scrollTop
}

// —— 主从联动：点清单行 → 选中键落右栏（与复选不互斥：行选中不改选择集，
//    复选改选择集不改行选中） —— //

// 右栏解析面板实例引用（文件/目录/集规则三实例互斥挂载，活动实例非空）：切换选中
// 目标前读面板的未保存标志（面板表单改动标志，见 ParsePanel / SetRulePanel）
const filePanelRef = ref<{ isFormDirty: () => boolean } | null>(null)
const dirPanelRef = ref<{ isFormDirty: () => boolean } | null>(null)
const setPanelRef = ref<{ isFormDirty: () => boolean } | null>(null)

function panelDirty(): boolean {
  const filePanel = filePanelRef.value
  if (filePanel && filePanel.isFormDirty()) return true
  const dirPanel = dirPanelRef.value
  if (dirPanel && dirPanel.isFormDirty()) return true
  const setPanel = setPanelRef.value
  return setPanel ? setPanel.isFormDirty() : false
}

// 未保存切换确认：表单有未保存改动时切换选中目标先暂存于此——「丢弃并切换」
// 才落选中键（面板随选中变化的复位逻辑在此之后才触发），「留在当前去保存」丢弃
// 暂存、保持现选中，用户先保存再切换即无确认直通
type PendingSwitch =
  | { kind: 'file'; relPath: string }
  | { kind: 'recognizedSet'; selection: RecognizedSelection }
  | { kind: 'dir'; relKey: string }
  | { kind: 'exitDir' }
  | { kind: 'set'; target: string; setName: string }
  | { kind: 'exitSet' }
const pendingSwitch = ref<PendingSwitch | null>(null)

function applyPendingSwitch(): void {
  const pending = pendingSwitch.value
  pendingSwitch.value = null
  if (!pending) return
  if (pending.kind === 'recognizedSet') {
    applyRecognizedSelection(pending.selection)
    return
  }
  recognizedSelection.value = null
  if (pending.kind === 'file') {
    selectedDirKey.value = null
    setPanelTarget.value = ''
    selectedRelPath.value = pending.relPath
  } else if (pending.kind === 'dir') {
    setPanelTarget.value = ''
    selectedDirKey.value = pending.relKey
  } else if (pending.kind === 'set') {
    selectedDirKey.value = null
    selectedRelPath.value = ''
    setPanelTarget.value = pending.target
    setPanelName.value = pending.setName
  } else if (pending.kind === 'exitSet') {
    setPanelTarget.value = ''
  } else {
    selectedDirKey.value = null
  }
}

function selectFile(relPath: string): void {
  // 点文件行 = 现有联动（F5/J7）；同时让出目录/集规则面板（三面板互斥，文件优先）。
  // 面板有未保存改动时暂存切换目标待确认；点同一文件仅让出其他面板也属切换，同样确认
  if (panelDirty() && (relPath !== selectedRelPath.value || selectedDirKey.value !== null || setPanelTarget.value !== '')) {
    pendingSwitch.value = { kind: 'file', relPath: relPath }
    return
  }
  selectedDirKey.value = null
  setPanelTarget.value = ''
  recognizedSelection.value = null
  selectedRelPath.value = relPath
}

// 自动刷新（重识别）后清单虚拟滚动重排：选中行滚回可视区（平铺虚拟清单专用；
// 滚动承载=el-scrollbar 的 wrap 元素）
function scrollSelectedIntoView(): void {
  if (!selectedRelPath.value || listMode.value !== 'flat') return
  const view = listViewport.value ? listViewport.value.wrapRef : null
  if (!view) return
  const idx = filteredFiles.value.findIndex((f) => f.relPath === selectedRelPath.value)
  if (idx < 0) return
  const top = idx * ROW_H
  const bottomEdge = view.scrollTop + view.clientHeight
  if (top < view.scrollTop || top + ROW_H > bottomEdge) {
    view.scrollTop = Math.max(0, top - Math.floor(view.clientHeight / 2))
  }
}

// 融合弹窗点待裁决文件名：关弹窗 → 清单定位该行 → 既有 selectFile 链路联动右栏。
// 定位含三步兜底：文件被当前过滤器隐藏时回全量过滤；候选卡墙标签下切到平铺（行级
// 呈现面）；树模式下展开该文件目录链（库根 → 各级目录）后滚到选中行
let pendingTreeScroll = ''

function scrollToPendingTreeFile(): void {
  if (!pendingTreeScroll) return
  const relPath = pendingTreeScroll
  pendingTreeScroll = ''
  if (listMode.value !== 'tree' || selectedRelPath.value !== relPath) return
  treeViewport.value?.wrapRef?.querySelector('.li-ws-tree-file.is-selected')?.scrollIntoView({ block: 'center' })
}

function jumpToPendingFile(relPath: string): void {
  fusionDialogVisible.value = false
  if (!filteredFiles.value.some((f) => f.relPath === relPath)) fileFilter.value = 'all'
  if (listMode.value === 'sets' || listMode.value === 'recognizedSets') listMode.value = 'flat'
  if (listMode.value === 'tree') {
    let expanding = false
    const file = fileByRel.value.get(relPath)
    if (file && file.dirRelKey) {
      const next = new Set(treeExpanded.value)
      let key = file.dirRelKey
      while (key) {
        next.add(key)
        const cut = key.lastIndexOf('/')
        key = cut >= 0 ? key.slice(0, cut) : ''
      }
      expanding = next.size > treeExpanded.value.size
      treeExpanded.value = next
    }
    selectFile(relPath)
    pendingTreeScroll = relPath
    if (!expanding) void nextTick(scrollToPendingTreeFile)
  } else {
    selectFile(relPath)
    // v-if 惰性挂载：自卡墙切到平铺后 el-scrollbar 与其内部 wrapRef 需经挂载
    // 补齐（内部结构跨组件层级，双 nextTick 确保滚动 ref 就绪再定位；平铺本就
    // 打开时多等一拍无可感差异）
    void nextTick(() => void nextTick(() => scrollSelectedIntoView()))
  }
}

// —— 作品级选择集（清单行复选 = 该文件所属作品的原子选择） —— //

const allWorks = computed<SelectableWorkView[]>(() => (domain.value ? domain.value.works : null) || [])
const selectableWorks = computed<SelectableWorkView[]>(() => allWorks.value.filter((w) => w.selectable))

const workIndex = computed<Map<string, SelectableWorkView>>(() => {
  const index = new Map<string, SelectableWorkView>()
  for (const w of allWorks.value) index.set(w.workId, w)
  return index
})

// 文件相对路径 → 所属作品列表（多数文件恰属一件作品——单文件作品键=前缀+
// 相对路径、聚合成员属其聚合作品；扇出到多作品的元数据源文件与双身份成员
// 属多件——说明成员随各说明作品联动，按域序保序）
const worksByRel = computed<Map<string, SelectableWorkView[]>>(() => {
  const index = new Map<string, SelectableWorkView[]>()
  for (const w of allWorks.value) {
    for (const rel of w.files) {
      const list = index.get(rel)
      if (list) list.push(w)
      else index.set(rel, [w])
    }
  }
  return index
})

// 行的作品位形（说明成员按成员关系判定的单一实现，分两类）：'member'=导入
// 成员位；'companion'=说明成员位。判定改读作品清单（两清单唯一来源）：文件在
// 该作品的主文件或轨成员位=member；仅在该作品的说明文件位=说明成员位；双身
// 份成员（轨+说明同作品）在归属作品里按导入成员计。
const workPlacementOf = (rel: string, workId: string): 'member' | 'companion' => {
  const w = structWorkByKey.value.get(workId)
  if (!w) return 'member'
  if (w.mainFile === rel) return 'member'
  for (const t of w.tracks || []) {
    if ((t.files || []).indexOf(rel) >= 0) return 'member'
  }
  for (const n of w.notes || []) {
    if ((n.files || []).indexOf(rel) >= 0) return 'companion'
  }
  return 'member'
}

// 「说明」徽章判定：文件在任一作品的说明文件位（且不同作品里非轨成员）即显示
// ——按作品清单一次建集（行级虚拟滚动逐行查表）。
const isCompanionSomewhere = (rel: string): boolean => companionRelSet.value.has(rel)

// 行复选显示态：任一所属作品在选即亮——扇出说明文件勾选任一目标作品即随该
// 作品任务并入（每件各计说明×1）；双身份成员的所属作品或被说明作品在选也
// 亮；单属作品退化为所属作品在选与否，与单值寻址同值。
const isRelSelected = (rel: string): boolean => {
  for (const w of worksByRel.value.get(rel) || []) {
    if (selectedWorks.value.has(w.workId)) return true
  }
  return false
}
// 作品键 → 所在冲突组（候选键含该作品的组；不在任何组→null）
const conflictGroupOfWorkId = (workId: string): SnapStructConflict | null => {
  return (
    ((snapshot.value && snapshot.value.conflicts) || []).find(
      (c) => (c.candidateKeys || []).indexOf(workId) >= 0
    ) || null
  )
}

// 行的导入作品（导入成员位所在作品，至多一件；纯说明成员无导入位→undefined）。
// 冲突组文件行（≥2 件成员位作品同属一个冲突候选组——组候选争用同一主导文件，
// 或组内候选共用同一轨成员）按裁决寻址：指向保留候选作品，同步勾选随裁决指向
// 被保留候选的作品轨清单（方案73行「文件行若需展示所属轨，按当前作品取值」、
// 43行「确认改选后，创建资格按新裁决更新」）；组未裁决时不指向任何候选——行
// 不可点、不代勾任何候选（与创建链「裁决前创建被拒」同语义）。非冲突组多属行
// （跨组共用轨等）保持成员位首个的既有寻址不变。
const importWorkOf = (rel: string): SelectableWorkView | undefined => {
  let firstMember: SelectableWorkView | undefined
  let groupMember = 0
  let kept: SelectableWorkView | undefined
  for (const w of worksByRel.value.get(rel) || []) {
    if (workPlacementOf(rel, w.workId) !== 'member') continue
    if (!firstMember) firstMember = w
    const g = conflictGroupOfWorkId(w.workId)
    if (!g) continue
    groupMember++
    if (conflictArbKept(g.identityKey) === w.workId) kept = w
  }
  if (groupMember >= 2) return kept
  return firstMember
}
// 行复选可点态按导入作品处理：双身份成员勾选其所属作品（多属行不再整体不
// 可点）；无导入位的纯说明成员维持现状——单目标作品可点、多目标不可点（勾
// 选经目标作品行进行）。
const isRelSelectable = (rel: string): boolean => {
  const imported = importWorkOf(rel)
  if (imported) return imported.selectable
  const list = worksByRel.value.get(rel)
  return !!list && list.length === 1 && list[0].selectable
}
// 行复选悬停提示：双身份成员=轨名成员；同时是 N 件作品的说明文件（勾选所在
// 作品即随任务并入）——轨名取该文件行注记的轨道标签、件数取被说明的作品数；
// 纯说明成员=扇出形态既有文案；范围外行=✚9 提示「不在单文件作品范围，也未被
// 规则纳入——要导入请写规则」；其余=不可选原因或空
const workHintOf = (rel: string): string => {
  const list = worksByRel.value.get(rel)
  if (!list || list.length === 0) {
    const f = fileByRel.value.get(rel)
    const note = f && f.structNote
    if (note && !note.inImportScope) return '不在单文件作品范围，也未被规则纳入——要导入请写规则'
    return '不在可导入的作品范围内'
  }
  const companions = list.filter((w) => workPlacementOf(rel, w.workId) === 'companion').length
  if (companions > 0) {
    const f = fileByRel.value.get(rel)
    const role = f && f.structNote && f.structNote.trackRole ? AGG_TRACK_LABELS[f.structNote.trackRole] || f.structNote.trackRole : ''
    if (role) return `${role}成员；同时是 ${companions} 件作品的说明文件（勾选所在作品即随任务并入）`
    if (list.length > 1) return `这份说明文件关联 ${companions} 件作品。导入其中任意一件时，会一并导入这份说明文件`
  }
  const imported = importWorkOf(rel)
  if (imported) return imported.selectable ? '' : `${workStateLabel(imported.state)}（整体不可选）`
  return list[0].selectable ? '' : `${workStateLabel(list[0].state)}（整体不可选）`
}

const workStateLabel = (state: string): string => {
  switch (state) {
    case 'identified': return '已识别'
    case 'clueful': return '有线索，未识别'
    case 'plain': return '未识别'
    case 'pending': return '待裁决'
    case 'ignored': return '已忽略'
    default: return state
  }
}

const fileByRel = computed<Map<string, SnapFile>>(() => {
  const index = new Map<string, SnapFile>()
  for (const f of (snapshot.value ? snapshot.value.files : null) || []) index.set(f.relPath, f)
  return index
})

// —— 结构匹配两清单索引与行级注记映射（图点 ✚9-✚12、✚15 的实现落点）—— //

// 两清单（识别结果唯一来源；overview 分节第八/九段逐页装载拼接——大库回归
// 修复批拆出分页，行级注记消费面语义不变）
const structWorks = computed<SnapStructWork[]>(() => (snapshot.value ? snapshot.value.works : null) || [])
const structWorksets = computed<SnapStructWorkset[]>(() => (snapshot.value ? snapshot.value.worksets : null) || [])

// 作品键索引（行注记 workKeys → 作品清单条目的寻址表）
const structWorkByKey = computed<Map<string, SnapStructWork>>(() => {
  const index = new Map<string, SnapStructWork>()
  for (const w of structWorks.value) index.set(w.key, w)
  return index
})

interface RecognizedSelection {
  setKey: string
  workKey?: string
}

const recognizedSelection = ref<RecognizedSelection | null>(null)
const recognizedSetKey = (set: SnapStructWorkset): string => JSON.stringify([set.ruleId, set.identityValue])
const selectedRecognizedSet = computed(() =>
  structWorksets.value.find((set) => recognizedSetKey(set) === recognizedSelection.value?.setKey)
)
const selectedRecognizedWork = computed(() =>
  structWorkByKey.value.get(recognizedSelection.value?.workKey || '')
)

function recognizedMemberLabel(workKey: string): string {
  const path = structWorkByKey.value.get(workKey)?.mainFile
  return path ? path.slice(path.lastIndexOf('/') + 1) : workKey
}

interface RecognizedTreeNode extends RecognizedSelection {
  set: SnapStructWorkset
  key: string
  label: string
  memberCount?: number
  children?: RecognizedTreeNode[]
}

const recognizedNodeKey = ({ setKey, workKey }: RecognizedSelection): string => JSON.stringify([setKey, workKey])
const recognizedSelectionKey = computed(() =>
  recognizedSelection.value ? recognizedNodeKey(recognizedSelection.value) : ''
)
const recognizedTreeProps = {
  class: (node: RecognizedTreeNode) => node.key === recognizedSelectionKey.value ? 'li-ws-recognized-selected' : ''
}
const recognizedSetTree = computed<RecognizedTreeNode[]>(() =>
  structWorksets.value.map((set) => {
    const setKey = recognizedSetKey(set)
    return {
      key: recognizedNodeKey({ setKey }),
      setKey,
      set,
      label: set.name,
      memberCount: set.memberWorkKeys.length,
      children: set.memberWorkKeys.map((workKey) => ({
        key: recognizedNodeKey({ setKey, workKey }),
        setKey,
        set,
        workKey,
        label: recognizedMemberLabel(workKey)
      }))
    }
  })
)

function onRecognizedNodeClick({ setKey, workKey }: RecognizedTreeNode): void {
  if (workKey) {
    const work = structWorkByKey.value.get(workKey)
    if (!work || !fileByRel.value.has(work.mainFile)) return
  }
  const selection = { setKey, workKey }
  if (selection.setKey === recognizedSelection.value?.setKey && workKey === recognizedSelection.value?.workKey) return
  if (panelDirty()) {
    pendingSwitch.value = { kind: 'recognizedSet', selection }
    return
  }
  applyRecognizedSelection(selection)
}

function applyRecognizedSelection(selection: RecognizedSelection): void {
  selectedDirKey.value = null
  setPanelTarget.value = ''
  recognizedSelection.value = selection
  selectedRelPath.value = selectedRecognizedWork.value?.mainFile || ''
}

watch(snapshot, (current) => {
  if (!current || !recognizedSelection.value) return
  const set = selectedRecognizedSet.value
  const workKey = recognizedSelection.value.workKey
  const work = selectedRecognizedWork.value
  if (!set || (workKey && (!set.memberWorkKeys.includes(workKey) || !work || !fileByRel.value.has(work.mainFile)))) {
    recognizedSelection.value = null
    selectedRelPath.value = ''
    return
  }
  selectedRelPath.value = work?.mainFile || ''
})

// 「命中规则」区胶囊清单（提取段 ∪ 结构的单一实现）：matchedRuleIds 为档案序
// 在前；结构命中=行注记反查——workKeys 逐键反查作品清单的 ruleId（作品/作品集
// 两类规则的归属面），按注记序去重殿后。
// 结构规则从不进 matchedRuleIds（提取段按 Pattern 在场过滤），只读旧清单则结构
// 规则胶囊缺席——本位即同根因连带修复位（「按规则命中选」的映射见 structRuleWorkKeys）
const selectedFileHitRuleIds = computed<string[]>(() => {
  const file = selectedFile.value
  if (!file) return []
  const out: string[] = []
  const seen = new Set<string>()
  for (const rid of file.matchedRuleIds || []) {
    if (seen.has(rid)) continue
    seen.add(rid)
    out.push(rid)
  }
  const note = file.structNote
  if (note) {
    for (const key of note.workKeys || []) {
      const rid = structWorkByKey.value.get(key)?.ruleId
      if (!rid || seen.has(rid)) continue
      seen.add(rid)
      out.push(rid)
    }
  }
  return out
})

// 说明成员位文件集：仅在任一作品的说明文件位（该作品的轨成员位不同时在场）
// ——「说明」徽章判定集（含双身份成员在被说明作品的位形；轨+说明同作品按轨计）
const companionRelSet = computed<Set<string>>(() => {
  const set = new Set<string>()
  for (const w of structWorks.value) {
    const trackFiles = new Set<string>()
    for (const t of w.tracks || []) {
      for (const rel of t.files || []) trackFiles.add(rel)
    }
    for (const n of w.notes || []) {
      for (const rel of n.files || []) if (!trackFiles.has(rel)) set.add(rel)
    }
  }
  return set
})

// 作品键 → 所在作品集（归入后集归属以规则为准、先到先得——首个含它的集）
const worksetByWorkKey = computed<Map<string, SnapStructWorkset>>(() => {
  const index = new Map<string, SnapStructWorkset>()
  for (const ws of structWorksets.value) {
    for (const k of ws.memberWorkKeys || []) if (!index.has(k)) index.set(k, ws)
  }
  return index
})

// 已被作品集清单纳入的文件键集（候选卡墙「隐藏已识别」的集维度事实位——旧
// 集归属字段退役后由本集推导）
const worksetRelSet = computed<Set<string>>(() => {
  const set = new Set<string>()
  for (const ws of structWorksets.value) {
    for (const k of ws.memberWorkKeys || []) {
      const w = structWorkByKey.value.get(k)
      if (!w) continue
      set.add(w.mainFile)
      for (const t of w.tracks || []) {
        for (const rel of t.files || []) set.add(rel)
      }
      for (const n of w.notes || []) {
        for (const rel of n.files || []) set.add(rel)
      }
    }
  }
  return set
})

// 「缺少 ××」的轨名（✚11 缺口标签·自决节）：用规则编辑弹窗的轨名词表
//（AGG_ROLE_LABELS，ruleFormModel.ts）；未知角色值照原样呈现（与编辑弹窗同口径）
const structRoleLabel = (role: string): string => AGG_ROLE_LABELS[role] || role

// 文件的集归属标签位（✚15）：文件所属作品落入的作品集（去重保序）——集名 +
// 集名是否来自兜底（作品集清单为源）+ 集级站点侧元数据注明位（CE·阶段4：
// coverHitCount/parentMissing/noteFileCount——行标签与右栏集归属行共用同一判据）
interface RelSetTag {
  ruleId: string
  name: string
  fallback: boolean
  coverHitCount: number
  parentMissing: boolean
  noteFileCount: number
}
const relSetsOf = (rel: string): RelSetTag[] => {
  const f = fileByRel.value.get(rel)
  const note = f && f.structNote
  const out: RelSetTag[] = []
  const seen = new Set<string>()
  for (const k of (note && note.workKeys) || []) {
    const ws = worksetByWorkKey.value.get(k)
    if (!ws) continue
    const dedupe = ws.ruleId + '\u0000' + ws.name
    if (seen.has(dedupe)) continue
    seen.add(dedupe)
    out.push({
      ruleId: ws.ruleId,
      name: ws.name,
      fallback: !!ws.nameFromFallback,
      coverHitCount: ws.coverHitCount || 0,
      parentMissing: !!ws.parentMissing,
      noteFileCount: ws.noteFileCount || 0
    })
  }
  return out
}

// 行的不完整标签文案（✚11）：行所属作品的完整性缺口逐条映射（kind=missing/
// over；跨所属作品去重）——「不完整：缺少 ××」/「不完整：×× N 份（上界 M）」，
// 轨名用规则编辑弹窗轨名词表
const incompleteTagsOf = (rel: string, workKey?: string): string[] => {
  const f = fileByRel.value.get(rel)
  const note = f && f.structNote
  const out: string[] = []
  const seen = new Set<string>()
  for (const k of workKey ? [workKey] : (note?.workKeys || [])) {
    const w = structWorkByKey.value.get(k)
    for (const inc of (w && w.incomplete) || []) {
      const label = structRoleLabel(inc.role)
      const text = inc.kind === 'missing'
        ? `不完整：缺少 ${label}`
        : `不完整：${label} ${inc.count} 份（最多 ${inc.bound} 份）`
      if (!seen.has(text)) {
        seen.add(text)
        out.push(text)
      }
    }
  }
  return out
}

// 行级结构注记标签（平铺/目录树两处渲染器共用的单一实现，按图点序）：
// ✚15 集归属标签（+兜底注明）→ CE 集级注明（封面命中多件／父集未出现／多份说明
// 文件配到本集）→ ✚9 范围外标签 → ✚12 属 N 件作品 → ✚11 不完整琥珀标签 →
// CF 注明（说明文件没配到任何文件／声明落在非主文件上——CF 决策26/27·决策3）→
// CE 注明（说明文件没有配到任何集）
interface RowStructTag {
  key: string
  kind:
    | 'set'
    | 'set-fallback'
    | 'cover-multi'
    | 'parent-missing'
    | 'note-multi'
    | 'outofscope'
    | 'shared'
    | 'incomplete'
    | 'note-unmatched'
    | 'note-offmain'
    | 'workset-note-unmatched'
  text: string
  title: string
}
// 琥珀注明形态（既有先例：✚11 不完整／✚15 集名取自作品集标识／CF 两类注明）——
// 上述 kind 走 li-ws-row-incomplete 小签；其余 kind 走行级灰签 li-ws-row-decl
const ROW_ANNOT_KINDS: ReadonlySet<RowStructTag['kind']> = new Set<RowStructTag['kind']>([
  'incomplete',
  'set-fallback',
  'cover-multi',
  'parent-missing',
  'note-multi',
  'note-unmatched',
  'note-offmain',
  'workset-note-unmatched'
])
const isRowAnnotTag = (kind: RowStructTag['kind']): boolean => ROW_ANNOT_KINDS.has(kind)
function rowSetTags(s: RelSetTag, showName = true): RowStructTag[] {
  const out: RowStructTag[] = []
  if (showName) {
    // 集名 >24 字截断在行标，悬停显示全名。
    out.push({ key: `set:${s.ruleId}:${s.name}`, kind: 'set', text: `作品集=${setNameEllipsis(s.name)}`, title: `作品集=${s.name}` })
  }
  if (s.fallback) {
    out.push({ key: `setfb:${s.ruleId}:${s.name}`, kind: 'set-fallback', text: '集名取自作品集标识', title: '集名取自作品集标识' })
  }
  // CE·决策3：封面条件命中的成员作品不止一件——按成员序取第一件作封面
  if (s.coverHitCount > 1) {
    out.push({ key: `covermulti:${s.ruleId}:${s.name}`, kind: 'cover-multi', text: '封面命中多件，取成员序第一件', title: '封面条件命中的成员作品不止一件——按成员序取第一件作封面' })
  }
  // CE·决策4/风险2：父集标识取值在本批作品集清单里对不上任何集（父集是用户手建
  // 时即此形态）——父子关系不会在主程序成立
  if (s.parentMissing) {
    out.push({ key: `parentmissing:${s.ruleId}:${s.name}`, kind: 'parent-missing', text: '父集未在本次识别中出现', title: '父集标识取值在本次识别结果里对不上任何集——导入后不会建立父子关系' })
  }
  // CE·决策1：多份说明文件配到本集——集的简介按成员序取第一份
  if (s.noteFileCount > 1) {
    out.push({ key: `notemulti:${s.ruleId}:${s.name}`, kind: 'note-multi', text: '有多份说明文件配到本集', title: '有多份说明文件配到本集——集的简介按成员序取第一份' })
  }
  return out
}

function rowStructTags(f: SnapFile, workKey?: string): RowStructTag[] {
  const out = workKey ? [] : relSetsOf(f.relPath).flatMap((set) => rowSetTags(set))
  const note = f.structNote
  if (note) {
    if (!note.inImportScope && (note.workKeys || []).length === 0) {
      // ✚9 范围外：列出、不可勾选、注明原因
      out.push({ key: 'outofscope', kind: 'outofscope', text: '不在导入范围', title: '不在单文件作品范围，也未被规则纳入——要导入请写规则' })
    }
    const n = (note.workKeys || []).length
    if (n > 1) {
      // ✚12 共用文件：被几件作品共用
      out.push({ key: 'shared', kind: 'shared', text: `属 ${n} 件作品`, title: `属 ${n} 件作品` })
    }
    // CF 决策26/27：说明规则命中了本文件作说明文件，但配对成功的主文件为零
    //——照常不导入、不报错，行上注明「没有配到任何文件」
    if ((note.noteRuleIds || []).length > 0 && !note.noteTargets) {
      out.push({ key: 'note-unmatched', kind: 'note-unmatched', text: '没有配到任何文件', title: '说明规则把本文件认作说明文件，但没有配到任何主文件——说明文件照常不导入、不报错' })
    }
    // CE·决策1/风险4：作品集规则把本文件认作集的说明文件，但配到的集为零——照
    // 常不导入、不报错，行上注明「没有配到任何集」（形态照 CF 的「没有配到任何文件」）
    if ((note.worksetNoteRuleIds || []).length > 0 && !note.worksetNoteSets) {
      out.push({ key: 'workset-note-unmatched', kind: 'workset-note-unmatched', text: '没有配到任何集', title: '作品集规则把本文件认作集的说明文件，但没有配到任何集——说明文件照常不导入、不报错' })
    }
  }
  // CF 决策3：内容声明落在某件作品的非主文件成员上（主文件模式命中其他轨成员
  // 的形态）——主文件上的同类声明作终选，本文件上的只作候补，行上注明
  if ((f.final || []).some((d) => d.source === 'content')) {
    for (const key of (f.structNote && f.structNote.workKeys) || []) {
      const w = structWorkByKey.value.get(key)
      if (w && w.mainFile !== f.relPath) {
        out.push({ key: 'note-offmain', kind: 'note-offmain', text: '内容声明不在主文件上', title: '本文件带有内容声明，但不是这件作品的主文件——以主文件上的同类声明为准，本文件上的声明只作备选' })
        break
      }
    }
  }
  for (const text of incompleteTagsOf(f.relPath, workKey)) {
    out.push({ key: `inc:${text}`, kind: 'incomplete', text, title: text })
  }
  return out
}

interface ResourceRowTag {
  key: string
  className: string
  text: string
  title?: string
}

function structBadge(tag: RowStructTag): ResourceRowTag {
  return { ...tag, className: isRowAnnotTag(tag.kind) ? 'li-ws-row-incomplete' : 'li-ws-row-decl' }
}

function rowFileTags(file: SnapFile, workKey?: string): ResourceRowTag[] {
  const tags = rowStructTags(file, workKey).map(structBadge)
  for (const [index, decl] of (file.final || []).entries()) {
    tags.push({ key: `decl:${index}`, className: 'li-ws-row-decl', text: declLabel(decl) })
  }
  for (const [index, clue] of (file.clues || []).entries()) {
    tags.push({ key: `clue:${index}`, className: 'li-ws-row-clue', text: clueLabel(clue) })
  }
  if (file.pendingDims?.length) {
    tags.push({ key: 'pending', className: 'li-ws-row-pending', text: `待裁决:${file.pendingDims.join('/')}` })
  }
  if (file.contentState) {
    tags.push({ key: 'content', className: 'li-ws-row-contentstate', text: `详情：${companionContentStateText(file.contentState)}` })
  }
  if (file.assigned) {
    tags.push({ key: 'assigned', className: 'li-ws-row-assigned', text: '已赋值' })
  }
  return tags
}

function recognizedTreeTags({ set, workKey }: RecognizedTreeNode): ResourceRowTag[] {
  if (!workKey) {
    return [
      { key: 'rule', className: 'li-ws-dir-meaning', text: ruleNameOf(set.ruleId) },
      ...rowSetTags({
        ruleId: set.ruleId,
        name: set.name,
        fallback: !!set.nameFromFallback,
        coverHitCount: set.coverHitCount || 0,
        parentMissing: !!set.parentMissing,
        noteFileCount: set.noteFileCount || 0
      }, false).map(structBadge)
    ]
  }

  const work = structWorkByKey.value.get(workKey)
  if (!work) return []

  const file = fileByRel.value.get(work.mainFile)
  const tags: ResourceRowTag[] = []
  const track = work.tracks?.find((track) => track.files.includes(work.mainFile))
  if (track) {
    tags.push({ key: 'track', className: 'li-ws-row-track', text: aggTrackLabel(track.role) })
  }
  if (file) tags.push(...rowFileTags(file, workKey))
  return tags
}

// —— 多文件聚合呈现（剧本1/剧本2：行自身轨道标 + 悬停同作品联动 + 确认框子任务明细） —— //

// 轨道角色 → 行级轨道标中文名（行注记 trackRole 值=SDK StoreType 8 值封闭枚举）。
// 四主轨为剧本帧文案逐字（视频轨/字幕轨/图片轨/正文轨）；其余角色口径——
// 缩略图轨/视频原料轨/音频原料轨/音频主体轨（分离流「原料」与可播放「主体」
// 在行标上以名区分）；未知角色值照原样呈现（不虚构中文）
const AGG_TRACK_LABELS: Record<string, string> = {
  videoMain: '视频轨',
  subtitle: '字幕轨',
  image: '图片轨',
  document: '正文轨',
  thumbnail: '缩略图轨',
  videoTrack: '视频原料轨',
  audioTrack: '音频原料轨',
  audioMain: '音频主体轨'
}

// 轨道角色 → 确认框轨别摘要短名（行标去「轨」形态，供「主导 + 伴随×N」归并）
const AGG_TRACK_SHORTS: Record<string, string> = {
  videoMain: '视频',
  subtitle: '字幕',
  image: '图片',
  document: '正文',
  thumbnail: '缩略图',
  videoTrack: '视频原料',
  audioTrack: '音频原料',
  audioMain: '音频主体'
}

// 行级轨道标：无聚合归属行（角色空）返回空串、模板不渲染标记（非空串占位）
const aggTrackLabel = (role?: string): string => (role ? AGG_TRACK_LABELS[role] || role : '')

// 伴随说明成员行的内容采集状态呈现（剧本1 帧8 行详情）：rejected=采集过但未按
// 文本产出（二进制嗅探拒读非文本或内容全空白）；uncollected=未采集（无内容
// 游标的异常态——命中集缺席或 stat 失败；文案为最简同构词，剧本未单列帧）
const companionContentStateText = (state: string): string => {
  if (state === 'rejected') return '内容未按文本读取（非文本文件），描述未生成'
  return '内容未采集，描述未生成'
}

// 悬停联动（剧本1 帧2/帧4·剧本B 帧1/帧5）：指针悬停行时记录其相对路径，与它
// 「同属至少一件作品」的行整行高亮（含指针行，共同表达「这几行同进一件作品」）
// ——成员行按行注记的作品键集相交互链（快照键直达，大作品不依赖域投影成员表），
// 扇出说明文件与它的每件目标作品行按共作品互链（一 txt 多作品的随组联动：悬停
// txt 亮起全部目标作品行、悬停作品行亮起随它的说明行）；无互链对象的独立行
// 保持原生悬停底色。平铺/目录树两种模式共用。移开即恢复。
const hoverRel = ref('')
const hoverFile = computed(() => (hoverRel.value ? fileByRel.value.get(hoverRel.value) || null : null))
const hoverWorks = computed<SelectableWorkView[]>(() => {
  if (!hoverRel.value) return []
  return worksByRel.value.get(hoverRel.value) || []
})
// 作品清单条目的成员数（主文件+各轨+各说明并集——判定是否多成员作品）
const structWorkMemberCount = (w: SnapStructWork): number => {
  const members = new Set<string>()
  for (const t of w.tracks || []) {
    for (const rel of t.files || []) members.add(rel)
  }
  for (const n of w.notes || []) {
    for (const rel of n.files || []) members.add(rel)
  }
  members.add(w.mainFile)
  return members.size
}
// 指针行自身是否着色：仅当确有互链对象（同作品的多成员行或共作品行）
const hoverHasLink = computed(() => {
  const f = hoverFile.value
  const keys = f && f.structNote ? f.structNote.workKeys : null
  if (keys) {
    for (const k of keys) {
      const w = structWorkByKey.value.get(k)
      if (w && structWorkMemberCount(w) > 1) return true
    }
  }
  for (const w of hoverWorks.value) {
    if (w.files && w.files.length > 1) return true
  }
  return false
})
const aggHoverClass = (f: SnapFile | undefined, rel: string): string => {
  const x = hoverRel.value
  if (!x) return ''
  if (rel === x) return hoverHasLink.value ? 'is-agg-hover' : ''
  const hf = hoverFile.value
  if (!hf) return ''
  // 快照键直达：行注记的作品键集与悬停行的作品键集相交即互链
  const keys = f && f.structNote ? f.structNote.workKeys : null
  const xKeys = hf.structNote ? hf.structNote.workKeys : null
  if (keys && xKeys) {
    for (const k of keys) {
      if (xKeys.indexOf(k) >= 0) return 'is-agg-hover'
    }
  }
  const ws = worksByRel.value.get(rel)
  if (ws) {
    for (const w of hoverWorks.value) {
      if (ws.indexOf(w) >= 0) return 'is-agg-hover'
    }
  }
  return ''
}

// 选择集中的聚合作品（files 多成员；帧5 确认框逐件列明细——聚合作品=一个子任务）
const aggregatedSelectedWorks = computed<SelectableWorkView[]>(() => {
  const out: SelectableWorkView[] = []
  for (const id of selectedWorks.value) {
    const w = workIndex.value.get(id)
    if (w && w.files && w.files.length > 1) out.push(w)
  }
  return out
})

// 聚合作品显示名（帧5「inner world · ep01」形态）：主导文件目录键 + 去扩展名
// 主导文件名（库根直下文件无目录段，仅文件名）
const aggregatedWorkLabel = (w: SelectableWorkView): string => {
  const lead = w.files && w.files.length > 0 ? w.files[0] : ''
  const base = lead.includes('/') ? lead.slice(lead.lastIndexOf('/') + 1) : lead
  const cut = base.lastIndexOf('.')
  const stem = cut > 0 ? base.slice(0, cut) : base
  return w.dirRelKey ? `${w.dirRelKey} · ${stem}` : stem
}

// 确认框轨别摘要（按作品清单条目归并，轨按规约序）：article 形态=「图文」（帧
// 文案逐字）；其余形态=各轨角色短名 + 超一份轨的 ×N（video 形态据此自然产出
// 「视频 + 字幕×2」，无伴随=仅主轨短名如「视频」）；说明成员不占轨，尾缀
// 「说明×N」（companionCount 数据位）
const aggregatedTrackSummary = (w: SelectableWorkView): string => {
  const sw = structWorkByKey.value.get(w.workId)
  if (!sw) return ''
  if (sw.workType === 'article') {
    return (w.companionCount || 0) > 0 ? `图文 + 说明×${w.companionCount}` : '图文'
  }
  const shortOf = (role: string): string => AGG_TRACK_SHORTS[role] || role
  const parts: string[] = []
  for (const t of sw.tracks || []) {
    const n = (t.files || []).length
    if (n <= 0) continue
    const name = shortOf(t.role)
    parts.push(n > 1 ? `${name}×${n}` : name)
  }
  if ((w.companionCount || 0) > 0) parts.push(`说明×${w.companionCount}`)
  return parts.join(' + ')
}

// 作品级选中判定（行级显示态走 isRelSelected——多属行任一目标作品在选即亮）
function toggleWork(id: string): void {
  const work = workIndex.value.get(id)
  if (!work || !work.selectable) return
  const next = new Set(selectedWorks.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selectedWorks.value = next
}

function toggleWorkAt(rel: string): void {
  // 按导入作品切换（双身份成员勾选所属作品即随任务并入）；无导入位的纯说
  // 明成员兜底单目标作品——多目标不可点（见 isRelSelectable），此处 no-op
  const imported = importWorkOf(rel)
  if (imported) {
    toggleWork(imported.workId)
    return
  }
  const list = worksByRel.value.get(rel)
  if (list && list.length === 1) toggleWork(list[0].workId)
}

function addWorks(works: SelectableWorkView[], on: boolean): void {
  const next = new Set(selectedWorks.value)
  for (const w of works) {
    if (!w.selectable) continue
    if (on) next.add(w.workId)
    else next.delete(w.workId)
  }
  selectedWorks.value = next
}

// 当前过滤条件命中的作品集（清单行复选的可见域，去重保序——多属行的各目标
// 作品经同一行可达，均入可见域）
const filteredWorks = computed<SelectableWorkView[]>(() => {
  const seen = new Set<string>()
  const out: SelectableWorkView[] = []
  for (const f of filteredFiles.value) {
    for (const w of worksByRel.value.get(f.relPath) || []) {
      if (!seen.has(w.workId)) {
        seen.add(w.workId)
        out.push(w)
      }
    }
  }
  return out
})

// —— 组合选择：全选/反选可见 + 按规则/声明命中（命中集=任一文件带该命中痕迹的作品） —— //

function selectAllVisible(): void {
  addWorks(filteredWorks.value, true)
}

function invertVisible(): void {
  // 反选仅作用于当前可见集的可选项（选中→去、未选→进）
  const next = new Set(selectedWorks.value)
  for (const w of filteredWorks.value) {
    if (!w.selectable) continue
    if (next.has(w.workId)) next.delete(w.workId)
    else next.add(w.workId)
  }
  selectedWorks.value = next
}

function clearSelection(): void {
  selectedWorks.value = new Set()
}

const ruleOptions = computed(() =>
  ((snapshot.value ? snapshot.value.ruleStats : null) || []).filter((r) => r.hitCount > 0)
)

// 结构规则（作品/作品集）的「规则 ID → 命中作品键集」本地映射——「按规则命中
// 选」的事实源（口径与后端 structureRuleHitCounts 同构读两张清单与行注记）：
// 作品规则=其名下各作品键（主文件/轨成员/说明文件的归属面都指向同一件作品——
// 选择粒度是作品整件）；作品集规则=成员作品键（勾选落在成员作品上）。两清单
// 经分节装载完成后全量在内存，选择低频、O(成员引用数)重算无虞；后端投影方案
// 撞 8MB 分节软界/落档膨胀已否决。
const structRuleWorkKeys = computed<Map<string, Set<string>>>(() => {
  const map = new Map<string, Set<string>>()
  const add = (ruleId: string, workKey: string): void => {
    if (!ruleId || !workKey) return
    let set = map.get(ruleId)
    if (!set) {
      set = new Set<string>()
      map.set(ruleId, set)
    }
    set.add(workKey)
  }
  for (const w of structWorks.value) {
    if (w.ruleId) add(w.ruleId, w.key)
  }
  for (const ws of structWorksets.value) {
    for (const key of ws.memberWorkKeys || []) add(ws.ruleId, key)
  }
  return map
})

function onRulePick(): void {
  const ruleId = rulePick.value
  rulePick.value = ''
  if (!ruleId) return
  // 结构规则命中走本地映射（结构规则从不进 matchedRuleIds——提取段按 Pattern
  // 在场过滤，旧命中痕迹路径对其恒空集，下拉有项而选中恒空的断链即根因）；映射
  // 缺席=元数据规则，回归既有 matchedRuleIds 路径照旧
  const keys = structRuleWorkKeys.value.get(ruleId)
  let hit: SelectableWorkView[]
  if (keys) {
    hit = []
    for (const key of keys) {
      const w = workIndex.value.get(key)
      if (w) hit.push(w)
    }
  } else {
    hit = allWorks.value.filter((w) =>
      w.files.some((rel) => {
        const f = fileByRel.value.get(rel)
        return !!f && (f.matchedRuleIds || []).indexOf(ruleId) >= 0
      })
    )
  }
  addWorks(hit, true)
}

const authorOptions = computed<string[]>(() => {
  const authors = new Set<string>()
  for (const f of (snapshot.value ? snapshot.value.files : null) || []) {
    for (const d of f.final || []) {
      if (d.dimension === 'author' && d.value) authors.add(d.value)
    }
  }
  return [...authors].sort()
})

function onAuthorPick(): void {
  const author = authorPick.value
  authorPick.value = ''
  if (!author) return
  const hit = allWorks.value.filter((w) =>
    w.files.some((rel) => {
      const f = fileByRel.value.get(rel)
      return !!f && (f.final || []).some((d) => d.dimension === 'author' && d.value === author)
    })
  )
  addWorks(hit, true)
}

// —— 目录树递选（子树语义：前缀匹配，库根=全部；折叠区目录行复用） —— //

const worksUnderDirTree = (relKey: string): SelectableWorkView[] =>
  allWorks.value.filter((w) => relKey === '' || w.dirRelKey === relKey || w.dirRelKey.startsWith(relKey + '/'))

// 三态聚合映射：单遍遍历全部作品，把 {selected, selectable, total} 计数累加到各作品
// dirRelKey 及其全部祖先前缀键（含库根 ''）——前缀语义与 worksUnderDirTree 逐字等价
// （relKey==='' 匹配全部作品 / dirRelKey 等值 / startsWith(relKey+'/') 即祖先链逐级）。
// 仅依赖 allWorks 与 selectedWorks（写点全部为 Set 整体替换，无原地变异），载入完成
// 或选择集变更时重算一次。旧三函数每次渲染逐行各跑一遍全库 filter（可见目录行 ×3 次
// O(作品数) 扫描，真实库 4,528 作品展开一次 ≈ 2 亿次比对），现改 O(1) 查表
interface DirTreeAgg {
  selected: number
  selectable: number
  total: number
}

const dirTreeAgg = computed<Map<string, DirTreeAgg>>(() => {
  const agg = new Map<string, DirTreeAgg>()
  const bucketOf = (key: string): DirTreeAgg => {
    let b = agg.get(key)
    if (!b) {
      b = { selected: 0, selectable: 0, total: 0 }
      agg.set(key, b)
    }
    return b
  }
  for (const w of allWorks.value) {
    const selected = selectedWorks.value.has(w.workId)
    const selectable = w.selectable
    const count = (key: string): void => {
      const b = bucketOf(key)
      if (selected) b.selected++
      if (selectable) b.selectable++
      b.total++
    }
    let key = w.dirRelKey
    while (key) {
      count(key)
      const cut = key.lastIndexOf('/')
      key = cut >= 0 ? key.slice(0, cut) : ''
    }
    count('') // 库根聚合全部作品（worksUnderDirTree 的 relKey==='' 分支）
  }
  return agg
})

// 未命中键（空子树/防御）→ 全零三态：checked/indeterminate false、文案 0/0，与空子树现状一致
const dirTreeChecked = (relKey: string): boolean => {
  const b = dirTreeAgg.value.get(relKey)
  return !!b && b.selectable > 0 && b.selected === b.selectable
}

const dirTreeIndeterminate = (relKey: string): boolean => {
  const b = dirTreeAgg.value.get(relKey)
  return !!b && b.selected > 0 && b.selected < b.selectable
}

const dirTreeSelectedText = (relKey: string): string => {
  const b = dirTreeAgg.value.get(relKey)
  return `${b ? b.selected : 0}/${b ? b.total : 0}`
}

function setDirTreeSelected(relKey: string, on: boolean): void {
  addWorks(worksUnderDirTree(relKey), on)
}

// —— 清单树模式（剧本F：库根 → 目录 → 文件；骨架复用 snapshot.dirs，递选复用上方子树语义） —— //

interface TreeDirNode {
  relKey: string
  name: string
  depth: number
  fileCount: number
  meanings: { type: string; id?: string; name?: string }[]
  meaningRuleId?: string
  // 剧本J2：目录级结构分段线索集（snapshot.dirs 投影携带；防御性补全节点无值→空集）
  structClues: { ref: string; kind: string; label: string; value: string }[]
  files: SnapFile[]
  children: TreeDirNode[]
}

// 目录行带独立的子树，展开时整块过渡。
interface TreeRow {
  kind: 'dir' | 'file'
  key: string
  depth: number
  dir?: TreeDirNode
  file?: SnapFile
  expansionKey?: string
  children?: TreeRow[]
}

// 目录树骨架：snapshot.dirs（旧「目录结构」折叠区同一数据源）按 relKey 前缀挂接父子；
// 文件按当前过滤条件分桶进各目录（模式切换时过滤保持）；快照目录清单缺位的路径防御性补全
const dirRoots = computed<TreeDirNode[]>(() => {
  const filesByDir = new Map<string, SnapFile[]>()
  for (const f of filteredFiles.value) {
    const list = filesByDir.get(f.dirRelKey)
    if (list) list.push(f)
    else filesByDir.set(f.dirRelKey, [f])
  }
  type DirRow = PanoramaSnapshot['dirs'][number]
  const nodeByRel = new Map<string, TreeDirNode>()
  const ensure = (relKey: string, row?: DirRow): TreeDirNode => {
    const found = nodeByRel.get(relKey)
    if (found) {
      if (row) {
        found.name = row.name
        found.depth = row.depth
        found.fileCount = row.fileCount
        found.meanings = row.meanings || []
        found.meaningRuleId = row.meaningRuleId
        found.structClues = row.structClues || []
      }
      return found
    }
    const segs = relKey.split('/')
    const node: TreeDirNode = {
      relKey: relKey,
      name: row ? row.name : segs[segs.length - 1],
      depth: row ? row.depth : segs.length,
      fileCount: row ? row.fileCount : 0,
      meanings: (row && row.meanings) || [],
      meaningRuleId: row ? row.meaningRuleId : undefined,
      structClues: (row && row.structClues) || [],
      files: [],
      children: []
    }
    nodeByRel.set(relKey, node)
    return node
  }
  for (const d of (snapshot.value ? snapshot.value.dirs : null) || []) ensure(d.relKey, d)
  for (const key of filesByDir.keys()) {
    let cur = key
    while (cur) {
      ensure(cur)
      const cut = cur.lastIndexOf('/')
      cur = cut >= 0 ? cur.slice(0, cut) : ''
    }
  }
  const roots: TreeDirNode[] = []
  for (const node of nodeByRel.values()) {
    node.files = filesByDir.get(node.relKey) || []
    // 一级目录（键不含 '/'）的父节点=库根（relKey 空串行，快照目录清单恒含）；
    // 库根自身无父、挂树根
    const cut = node.relKey.lastIndexOf('/')
    const parent = node.relKey === '' ? undefined : nodeByRel.get(cut >= 0 ? node.relKey.slice(0, cut) : '')
    if (parent) parent.children.push(node)
    else roots.push(node)
  }
  return roots
})

const dirByKey = computed<Map<string, TreeDirNode>>(() => {
  const index = new Map<string, TreeDirNode>()
  const walk = (nodes: TreeDirNode[]): void => {
    for (const n of nodes) {
      index.set(n.relKey, n)
      walk(n.children)
    }
  }
  walk(dirRoots.value)
  return index
})

// 展开态（会话内记忆不持久化；默认全收起，进入只见一级目录行）
const treeExpanded = ref<Set<string>>(new Set())

function toggleTreeDir(relKey: string): void {
  const next = new Set(treeExpanded.value)
  if (next.has(relKey)) next.delete(relKey)
  else next.add(relKey)
  treeExpanded.value = next
}

// 库根直挂文件（dirRelKey 为空）：置顶平铺，避免树外丢失
const rootLevelFiles = computed<SnapFile[]>(() => filteredFiles.value.filter((f) => !f.dirRelKey))

// 库根为隐式容器，直挂文件置顶，目录内按子目录、文件的顺序呈现。
const treeRows = computed<TreeRow[]>(() => {
  const fileRow = (file: SnapFile, depth: number): TreeRow =>
    ({ kind: 'file', key: `f:${file.relPath}`, depth, file })
  const dirRow = (dir: TreeDirNode): TreeRow => ({
    kind: 'dir',
    key: `d:${dir.relKey}`,
    depth: dir.depth,
    dir,
    expansionKey: dir.relKey,
    children: [
      ...dir.children.map(dirRow),
      ...dir.files.map((file) => fileRow(file, dir.depth + 1))
    ]
  })
  return [
    ...rootLevelFiles.value.map((file) => fileRow(file, 0)),
    ...dirRoots.value.flatMap((root) => root.relKey === '' ? root.children.map(dirRow) : [dirRow(root)])
  ]
})

// —— 右栏目录解析面板（剧本J：卡+解析合一，保存作用子树） —— //
// 选中键三态：null=文件面板；''=库根目录（assignDir/clearDirAssignments 的
// 全树寻址）；非空=子目录键。点目录名进入、点文件行/「返回文件面板」让出（J7）
const selectedDirKey = ref<string | null>(null)
const selectedDirNode = computed<TreeDirNode | null>(() =>
  selectedDirKey.value === null ? null : dirByKey.value.get(selectedDirKey.value) || null
)

function showDirCard(relKey: string): void {
  // 点目录名进入目录面板（同时让出集规则面板）；面板有未保存改动时暂存切换
  // 目标待确认（含目录间切换）
  if (panelDirty() && (relKey !== selectedDirKey.value || setPanelTarget.value !== '')) {
    pendingSwitch.value = { kind: 'dir', relKey: relKey }
    return
  }
  setPanelTarget.value = ''
  recognizedSelection.value = null
  selectedDirKey.value = relKey
}

// 目录面板「返回文件面板」：让出目录面板会卸载目录表单实例、未保存改动随之
// 丢失，故同样先确认
function exitDirPanel(): void {
  if (panelDirty()) {
    pendingSwitch.value = { kind: 'exitDir' }
    return
  }
  selectedDirKey.value = null
}

// 缺陷①②修复配套守卫：切换面板目标（换文件/换目录/文件↔目录互斥切）即弃管
// 托管的动作通知与规则建议——新目标不该复活旧动作的反馈；全景刷新周期内的
// 卸载-重挂不属切换（选中文件键与目录键均不变、不触发本守卫），通知/建议
// 得以跨刷新续读。
watch(
  [() => selectedRelPath.value, () => selectedDirKey.value],
  () => {
    panelNotice.value = ''
    panelSuggestion.value = null
  }
)

// 剧本J 目录模式上下文（与 ParsePanel PanelDirContext 同构；ParsePanel 目录模式消费）
interface DirPanelContext {
  relKey: string
  name: string
  depth: number
  meanings: { type: string; id?: string; name?: string }[]
  meaningRuleId?: string
  structClues: { ref: string; kind: string; label: string; value: string }[]
  subtreeFileCount: number
  subdirCount: number
}

// 剧本J1/J3：子树文件数从 snapshot.files 按 dirRelKey 前缀统计（''=全库）——
// 树节点的文件聚合受清单过滤影响，不可作计数源
function subtreeFileCountOf(relKey: string): number {
  const files = (snapshot.value ? snapshot.value.files : null) || []
  if (!relKey) return files.length
  const prefix = relKey + '/'
  let count = 0
  for (const f of files) {
    if (f.dirRelKey === relKey || f.dirRelKey.startsWith(prefix)) count += 1
  }
  return count
}

// 子目录数从 snapshot.dirs 前缀统计（不含自身；库根=全部目录减根条目）
function subdirCountOf(relKey: string): number {
  const dirs = (snapshot.value ? snapshot.value.dirs : null) || []
  if (!relKey) return dirs.filter((d) => d.relKey !== '').length
  const prefix = relKey + '/'
  return dirs.filter((d) => d.relKey.startsWith(prefix)).length
}

// 目录面板上下文组装：随快照/选中目录重算；对象每次重建但 relKey 稳定，
// ParsePanel 侧仅凭 relKey 变化复位（刷新不清目录表单）
const dirPanelContext = computed<DirPanelContext | null>(() => {
  const node = selectedDirNode.value
  if (!node) return null
  return {
    relKey: node.relKey,
    name: node.name,
    depth: node.depth,
    meanings: node.meanings || [],
    meaningRuleId: node.meaningRuleId,
    structClues: node.structClues || [],
    subtreeFileCount: subtreeFileCountOf(node.relKey),
    subdirCount: subdirCountOf(node.relKey)
  }
})

// 悬空选择键（重识别后选择集引用了已不存在的作品）提示
const danglingSelection = computed<number>(() => {
  let count = 0
  for (const id of selectedWorks.value) {
    if (!workIndex.value.has(id)) count += 1
  }
  return count
})

// —— 剧本K 创建任务名称确认：预填默认名 → 确认后走既有创建链路 —— //

// 库根名 = rootPath 末段（兼容 / 与 \ 分隔、吞尾部分隔符，对齐后端 filepath.Base）
const libraryRootName = computed<string>(() => {
  const root = (session.value && session.value.rootPath) || ''
  const parts = root.split(/[\\/]+/).filter(Boolean)
  return parts.length > 0 ? parts[parts.length - 1] : root
})

// 默认任务名「本地导入 · <库根名> · N 件作品」——与后端空名兜底同规则（方案 §3.2），
// 前端仅作输入框预填，最终裁决以后端 resolveCreateTaskName 为准
const defaultTaskName = computed<string>(
  () => `本地导入 · ${libraryRootName.value} · ${selectedWorks.value.size} 件作品`
)

// 框下小字的 M：选择集作品文件数（按作品成员并集去重——扇出说明文件物理
// 一份、并入 N 件目标作品时按一份计；悬空选择键不在 workIndex 内、无文件数
// 可计按 0——悬空本身另有创建栏提示拦阻）
const selectedFileCount = computed<number>(() => {
  const rels = new Set<string>()
  for (const id of selectedWorks.value) {
    const work = workIndex.value.get(id)
    if (work) for (const rel of work.files || []) rels.add(rel)
  }
  return rels.size
})

// —— 伴随说明计数附注（伴随说明文件内容解析·剧本1 帧3/剧本2 帧1/剧本3 帧2） ——

// 选择集说明成员合计（已选>0 形态：「（M 个文件，含说明 N）」——按物理说明
// 文件去重：说明成员按成员关系判定——文件在任一已选作品里是说明成员位即计
// 一份（双身份文件在归属作品与被说明作品同时被选也只计一份）；各作品的
// 「说明×N」明细行仍按作品各自的 companionCount 计）
const selectedCompanionCount = computed<number>(() => {
  const companions = new Set<string>()
  for (const id of selectedWorks.value) {
    const work = workIndex.value.get(id)
    if (!work) continue
    for (const rel of work.files || []) {
      if (workPlacementOf(rel, id) === 'companion') companions.add(rel)
    }
  }
  return companions.size
})

// 选择集导入文件合计（创建确认首行文件数的数据面）：导入作品在被选集内的文
// 件数——纯说明成员不计（不进创建链）、双身份成员按其所属作品计一次（在被
// 说明作品里是说明、文件本体不随其导入）
const selectedImportedFileCount = computed<number>(() => {
  const rels = new Set<string>()
  for (const id of selectedWorks.value) {
    const work = workIndex.value.get(id)
    if (!work) continue
    for (const rel of work.files || []) {
      if (workPlacementOf(rel, id) === 'member') rels.add(rel)
    }
  }
  return rels.size
})

// 含说明成员的作品件数（未选形态：「（可选 X / 共 Y，K 件含说明）」）
const worksCompanionCount = computed<number>(() =>
  allWorks.value.filter((w) => (w.companionCount || 0) > 0).length
)

// 创建确认首行文件计数（剧本1 帧6/剧本2 帧5/剧本3 帧4）：说明成员不导入——
// 文件数=导入作品在被选集内的文件数（纯说明成员不计、双身份成员计）、另附
// 「另有说明文件 N」；无说明成员维持「N 个文件」现状形态（剧本2 帧2
// 「2 个文件」无附注承诺）
const createDialogFileText = computed<string>(() => {
  const companions = selectedCompanionCount.value
  if (companions > 0) return `${selectedImportedFileCount.value} 个文件，另有说明文件 ${companions}`
  return `${selectedFileCount.value} 个文件`
})

// 剧本K1：点「创建任务」→ 弹名称确认对话框（预填默认名，可编辑，空=用默认）；
// 空选择守卫与原直驱路径一致（按钮 disabled 之外的二道防线）
function openCreateDialog(): void {
  if (!session.value) return
  if (selectedWorks.value.size === 0) {
    createError.value = '未选择任何作品：请在清单勾选要导入的作品后再创建'
    return
  }
  createTaskName.value = defaultTaskName.value
  createDialogVisible.value = true
}

// —— 创建任务：选择集整集落库 → 创建编排（立即应答→插件侧 goroutine 创建→事件终态） —— //

// 创建发起预备（名称确认与跳过重发两条入口共用）：横幅先行亮起（立即应答与首条
// createProgress 之间的空窗也有呈现）+ 终态粘滞解除 + 通知名预备
function prepareCreateRun(): void {
  creating.value = true
  createError.value = ''
  createDoneMessage.value = ''
  createDoneKind.value = 'success'
  // 新一次创建发起：解除终态粘滞（上一轮终态后的迟到事件防线随新轮重置）
  createTerminalReached.value = false
  createCancelling.value = false
  createCancelRaceNote.value = ''
  // 通知名预备：成功事件文案携带名为准，空输入回退前端同规则默认名
  createTaskLabel.value = createTaskName.value.trim() || defaultTaskName.value
  // verify 道无计数形态待首事件 0/N 到达真分母（甲1），发射道待首批发射事件出现（帧2 起）
  createVerify.value = { done: 0, total: 0, bytesPerSec: 0 }
  createEmit.value = null
  verifySample = null
  verifyEmaWorksPerSec.value = 0
}

// 剧本K2/剧本2·帧1（大载荷分页方案·设计 C）：确认「创建」→ 弹窗立即关闭（不等
// 创建完成）；taskName 随输入原样上送（清空/全空白由后端默认名兜底）。createTasks
// 立即应答 started（守卫链失败=红横幅+选择集保留，语义与现状一致）；已开始则两相
// 进度横幅亮起，进度与终态经 createProgress/createDone 事件推送（卡底横幅呈现，
// 清单/目录树浏览不阻塞），成功转绿色通知、失败转中断横幅（选择集保留可重试）。
// 未裁决冲突两路呈现：选择集写入即拒（错误句锚「冲突组」=所选作品含不可创建
// 候选）时，若本地勾选集与会话已落库选择集一致（勾选自决策态回读、未做新勾选
// ——过期勾选形态），继续 createTasks 交后端复核回告未裁决提示（弹「创建任务前
// 确认」）；否则按写入即拒呈现拒因。复核回告（createConflicts）=后端未发起创建，
// 横幅随 finally 收起、弹确认框走取消/跳过两路
async function createTasks(): Promise<void> {
  createDialogVisible.value = false
  if (!session.value) return
  if (selectedWorks.value.size === 0) {
    createError.value = '未选择任何作品：请在清单勾选要导入的作品后再创建'
    return
  }
  prepareCreateRun()
  let started = false
  try {
    const sel = await request('setSelection', { root: session.value.rootPath, works: [...selectedWorks.value] })
    if (!sel.ok) {
      const errorText = sel.error || '选择集写入失败'
      const persisted = (decisions.value && decisions.value.selection) || []
      const sameAsPersisted = persisted.length === selectedWorks.value.size && [...selectedWorks.value].every(id => persisted.includes(id))
      if (errorText.indexOf('冲突组') < 0 || !sameAsPersisted) {
        createError.value = errorText
        return
      }
    } else if (sel.selection && decisions.value) {
      // 选择集轻量回执：本地决策态镜像只同步 selection 子集（全量 decisions 不
      // 随动作应答整答——大载荷断路器收口）
      decisions.value.selection = sel.selection
    }
    const resp = await request('createTasks', { root: session.value.rootPath, taskName: createTaskName.value })
    if (!resp.ok) {
      createError.value = resp.error || '任务创建失败'
      return
    }
    if (resp.createConflicts && (resp.createConflicts.groups || []).length > 0) {
      // 未裁决回告：后端未发起创建（零任务零标记零运行态）——弹确认框
      //（「取消创建」不再发起；「跳过有冲突组」以 skipConflicts 重发）
      createConflictPromptData.value = resp.createConflicts
      createConflictVisible.value = true
      return
    }
    started = resp.started === true
    if (!started) {
      createError.value = resp.error || '任务创建未能开始'
      return
    }
    // 已开始创建：立即应答携选择集轻量回执（此刻选择集尚未被清空）——回读
    // 选择态；清空随 createDone 成功态发生
    if (resp.selection && decisions.value) decisions.value.selection = resp.selection
    selectedWorks.value = new Set(resp.selection || [])
  } finally {
    if (!started) {
      // 未进入异步创建（守卫失败/超时）：横幅即刻收起
      creating.value = false
      createVerify.value = null
      createEmit.value = null
    }
    // started=true 保持进度横幅，收尾归 createDone 事件
  }
}

// —— 创建任务前确认（未裁决冲突回告的取消/跳过两路）—— //

const createConflictVisible = ref(false)
const createConflictPromptData = ref<NonNullable<WorkbenchResponse['createConflicts']> | null>(null)

// 其余可创建作品数=本次所选作品数−将跳过数（回告按会话已落库选择集复核，与本地
// 勾选集同值——过期勾选形态由创建链判据保证、窄竞态路径由 setSelection 回执同步）
const promptRemainCount = computed(() => {
  const prompt = createConflictPromptData.value
  if (!prompt) return 0
  return Math.max(0, selectedWorks.value.size - ((prompt.skipped || []).length))
})

// 确认框的组标题与候选清单文本（主导文件名+组内候选标签序，与待裁决项页同一套
// 标签映射——groups[].candidates 与快照组内候选键同序）
function promptGroupName(g: { identityKey: string; candidates: { workKey: string; mainFile: string; ruleId?: string }[] }): string {
  const first = (g.candidates || [])[0]
  return first ? relBaseName(first.mainFile) : g.identityKey
}
function promptCandidatesText(g: { identityKey: string; candidates: { workKey: string; mainFile: string; ruleId?: string }[] }): string {
  return (g.candidates || []).map((_, i) => candidateTag(i)).join('、')
}

// 「取消创建」：关框不再发起（提示应答时后端未置发起标记，零任务零残留）
function cancelConflictCreate(): void {
  createConflictVisible.value = false
  createConflictPromptData.value = null
}

// 「跳过有冲突组」：以 skipConflicts 重发 createTasks——选择集已在首轮落库（或为
// 既有过期勾选形态），复核按同一选择集重走，仅可创建子集产出任务（跳过不写入
// 裁决）；余下为空=后端错误应答（横幅呈现、零任务）
async function confirmSkipConflicts(): Promise<void> {
  createConflictVisible.value = false
  createConflictPromptData.value = null
  if (!session.value) return
  prepareCreateRun()
  let started = false
  try {
    const resp = await request('createTasks', { root: session.value.rootPath, taskName: createTaskName.value, skipConflicts: true })
    if (!resp.ok) {
      createError.value = resp.error || '任务创建失败'
      return
    }
    started = resp.started === true
    if (!started) {
      createError.value = resp.error || '任务创建未能开始'
      return
    }
    if (resp.selection && decisions.value) decisions.value.selection = resp.selection
    selectedWorks.value = new Set(resp.selection || [])
  } finally {
    if (!started) {
      // 未进入异步创建（守卫失败/超时）：横幅即刻收起
      creating.value = false
      createVerify.value = null
      createEmit.value = null
    }
    // started=true 保持进度横幅，收尾归 createDone 事件
  }
}

// —— 取消通路（甲3/决策3，剧本1·帧3→帧4）—— //

// 帧3：取消确认对话框（逐字文案过审）——「继续创建」= 关窗回到进行中形态（无副作用）
function openCancelConfirm(): void {
  createCancelRaceNote.value = ''
  cancelDialogVisible.value = true
}

// 帧3「确定取消」：cancelCreate 三态应答——cancelling=已受理（横幅转「正在删除
// 已创建的任务…」，帧4 终态经 createDone 事件）；completed=恰好已完成（原子提交点
// 已过、未执行取消——风险10，附注呈现并照常收帧6 完成通知）；idle（ok=false 无
// 在途创建）=终态已先行到达，界面随终态横幅呈现
async function confirmCancelCreate(): Promise<void> {
  if (!session.value || createCancelPending.value) return
  createCancelPending.value = true
  try {
    const resp = await request('cancelCreate', { root: session.value.rootPath })
    if (resp.cancelState === 'cancelling') {
      createCancelling.value = true
    } else if (resp.cancelState === 'completed') {
      createCancelRaceNote.value = '刚好已完成，未执行取消'
    }
  } finally {
    createCancelPending.value = false
    cancelDialogVisible.value = false
  }
}

// —— 呈现辅助 —— //

const stateLabel = (state: string): string => {
  switch (state) {
    case 'identified': return '已识别'
    case 'clueful': return '有线索，未识别'
    case 'pending': return '待裁决'
    case 'ignored': return '已忽略'
    default: return '未识别'
  }
}
const stateDot = (state: string): string => {
  switch (state) {
    case 'identified': return '●'
    case 'clueful': return '◐'
    default: return '○'
  }
}
const dimLabel = (dim: string): string => {
  switch (dim) {
    case 'author': return '作者'
    case 'title': return '作品名'
    case 'tag': return '标签'
    case 'collection': return '作品集'
    case 'description': return '描述'
    default: return dim
  }
}
const sourceLabel = (source: string): string => {
  switch (source) {
    case 'dir': return '目录'
    case 'filename': return '文件名'
    case 'constant': return '常量'
    case 'group': return '序列群前缀'
    case 'predicate': return '库内匹配'
    case 'assignment': return '手动填写'
    case 'adjudication': return '裁决'
    case 'content': return '伴随说明'
    case 'qna': return '泛化'
    case 'builtin': return '内置'
    case 'manual': return '手写'
    default: return source
  }
}
const clueLabel = (clue: { kind: string; detail: string }): string => {
  switch (clue.kind) {
    case 'predicate-author': return `库内作者：${clue.detail}`
    case 'predicate-tag': return `库内标签：${clue.detail}`
    case 'pixiv-id': return `pixiv 形态：${clue.detail}`
    case 'group-prefix': return `集名候选：${clue.detail}`
    case 'set-name-match': return `与库内作品集同名：${clue.detail}`
    default: return clue.detail
  }
}
const meaningLabel = (m: { type: string; name?: string }): string => {
  const labels: Record<string, string> = {
    localAuthor: '作者',
    siteAuthor: '站点作者',
    localTag: '标签',
    siteTag: '站点标签',
    workName: '作品名',
    workSet: '作品集',
    site: '站点',
    unknown: '未知'
  }
  const label = labels[m.type] || m.type
  return m.name ? `${label}:${m.name}` : label
}
const declLabel = (d: SnapDecl): string => {
  let text = `${dimLabel(d.dimension)}=${d.value}`
  if (d.roleName) text += `（${d.roleName}）`
  return text
}
// 资源列表「作品集=…」标签的集名截断（帧4）：>24 字截前 24 字加省略号，全名走 title
const SET_NAME_ELLIPSIS_MAX = 24
const setNameEllipsis = (name: string): string =>
  name.length > SET_NAME_ELLIPSIS_MAX ? `${name.slice(0, SET_NAME_ELLIPSIS_MAX)}…` : name
const fileNameOf = (relPath: string): string => {
  const idx = relPath.lastIndexOf('/')
  return idx >= 0 ? relPath.slice(idx + 1) : relPath
}

// —— 重识别差异高亮（生成规则后的强制验证轮：过窄=仍有未覆盖、过泛=错套） —— //

const diffIndex = computed<Map<string, string>>(() => {
  const index = new Map<string, string>()
  const d = diff.value
  if (!d) return index
  for (const entry of d.changed || []) index.set(entry.relPath, 'changed')
  for (const entry of d.added || []) index.set(entry.relPath, 'added')
  for (const entry of d.removed || []) if (!index.has(entry.relPath)) index.set(entry.relPath, 'removed')
  return index
})

const diffMark = (relPath: string): string => diffIndex.value.get(relPath) || ''

const diffTotal = computed(() => {
  const d = diff.value
  if (!d) return 0
  return (d.changed ? d.changed.length : 0) + (d.added ? d.added.length : 0) + (d.removed ? d.removed.length : 0)
})

const formatTime = (ms: number): string => {
  const date = new Date(ms)
  const pad = (n: number) => `${n}`.padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// —— 清单滚动体与切片窗口持续同步（清单高度由卡内 flex 链分配，无需 JS 注入） —— //

let viewportRO: ResizeObserver | null = null

// 滚动承载元素尺寸变化 → viewportH 同步（窗口缩放/右栏收起/模式切换后切片窗口正确）
// 保活切回（activated）亦直接调用做一次即时补测——保活期窗口尺寸变化观察器断线
// 不回传，重挂后立即重测防切片窗口陈旧
function syncViewportH(): void {
  const el = listViewport.value ? listViewport.value.wrapRef : null
  if (el) viewportH.value = el.clientHeight || 420
}

function bindViewportRO(): void {
  const wrap = listViewport.value ? listViewport.value.wrapRef : null
  if (!wrap) return
  if (viewportRO) viewportRO.disconnect()
  viewportRO = new ResizeObserver(syncViewportH)
  viewportRO.observe(wrap)
}

// 快照晚到（挂载后才识别）/ 标签体 v-if 惰性挂载时清单滚动体才出现，经模板
// ref 变化接入观察。v-if 重挂=全新滚动体（实际滚动位归零），切片窗口基准
// scrollTop 同步归零，防残留值与新 DOM 滚动位错位（切走再切回见空白墙）
watch(listViewport, (inst) => {
  if (!inst) return
  scrollTop.value = 0
  void nextTick(bindViewportRO)
})

// —— 卡墙增量渲染哨兵接线（IntersectionObserver；哨兵随卡墙标签 v-if 挂载/卸载，
//    组件失活/卸载由 deactivated/onUnmounted 统一断线） —— //

let cardsIO: IntersectionObserver | null = null
const cardsSentinel = ref<HTMLElement | null>(null)

// 重新挂起观察=按当前相交状态重发回调：用于①触底追加一批后哨兵仍在视口内
// （一批不足以填屏）时继续追加，②底层清单重置上限后哨兵本就可见时立即续批
// （IntersectionObserver 只在相交态变化时回调，静默 re-observe 迫使其重估）
function rearmCardsIO(): void {
  const node = cardsSentinel.value
  if (!node || !cardsIO) return
  cardsIO.unobserve(node)
  cardsIO.observe(node)
}

function bindCardsIO(): void {
  const el = cardsSentinel.value
  if (!el) return
  if (cardsIO) cardsIO.disconnect()
  // 默认根（视口）+400px 预取带：哨兵接近可视区即续批，滚动衔接无停顿
  cardsIO = new IntersectionObserver((entries) => {
    if (!entries.some((e) => e.isIntersecting)) return
    if (cardRenderLimit.value >= visibleCandidates.value.length) return
    cardRenderLimit.value += CARD_BATCH
    rearmCardsIO()
  }, { rootMargin: '400px' })
  cardsIO.observe(el)
}

// 哨兵挂载（卡墙标签打开且候选未渲染完）→ 接线；卸载（见底撤哨/离开卡墙）→ 断线
watch(cardsSentinel, (el) => {
  if (el) {
    void nextTick(bindCardsIO)
  } else if (cardsIO) {
    cardsIO.disconnect()
    cardsIO = null
  }
})

// 底层清单变更（「隐藏已识别」翻转/快照刷新重灌候选）：上限重置回首批，防翻
// 全量瞬间再炸；哨兵若仍在视口（或重置后被推回可视区）经 rearm 立即续批
watch(visibleCandidates, () => {
  cardRenderLimit.value = CARD_BATCH
  rearmCardsIO()
})

// 离开卡墙标签：v-if 卸载整墙 DOM（滚动位随之丢失），上限同步重置回首批，
// 重进从 100 张起步（与滚动归零一致，防重进瞬间重建巨量卡片）
watch(listMode, (mode) => {
  if (mode !== 'sets') cardRenderLimit.value = CARD_BATCH
})

// —— 保活生命周期迁移（本页声明 keepAlive；契约见「视图切换保活方案·插件侧生命
//    周期契约」）—— //
// document 级监听与观察器随 deactivated 断开、activated 重挂（契约1/2：保活态不在
// 其他页面的事件链上运行；切回重挂并立即重测，防保活期窗口/右栏尺寸变化陈旧）；
// Events.On 保持长活（契约3）：仅 mounted 注册、unmounted 断开、失活不断——保活
// 期后台继续收识别进度/完成/创建链事件（recognitionDone 自动重载全景在后台完成，
// 切回即最新，创建链两相横幅进度连续）。

const NAME_SEL_EVENTS = ['click', 'keyup', 'select', 'input'] as const

// 光标追踪（集名输入框 chips 插入用）：事件流维护选区快照
function bindDocumentListeners(): void {
  document.addEventListener('selectionchange', onNameSelChange)
  for (const t of NAME_SEL_EVENTS) {
    document.addEventListener(t, onNameSelDelegate, true)
  }
}

function unbindDocumentListeners(): void {
  document.removeEventListener('selectionchange', onNameSelChange)
  for (const t of NAME_SEL_EVENTS) {
    document.removeEventListener(t, onNameSelDelegate, true)
  }
}

// activated 对账并发簿记：快速往返切换时仅最新一轮生效，迟到应答静默废弃
let reconcileSeq = 0
// 挂载路径恢复是否已落定（成功或失败）——区分「首挂恢复在途」（activated 紧随
// mounted 触发，由挂载路径接管）与「此前恢复失败/无会话」（重试整条恢复路径）
let initialRestoreSettled = false

// activated 轻对账（契约4，幂等——首挂后的 activated 也要过）：比对地址库根与当前
// 会话——不同（会话切换）重走等价挂载路径（restoreSession + 按态装载全景）；相同
// 只发一次 activateSession 轻请求做档案对账（刷新 session 状态与 profileChanged
// 横幅），不重载全景（快照未变时重载零收益，保活目的所在）
async function reconcileOnActivated(): Promise<void> {
  const seq = ++reconcileSeq
  const hashRoot = rootFromHash()
  if (!session.value && !initialRestoreSettled) return
  if (session.value && (!hashRoot || hashRoot === session.value.rootPath)) {
    const resp = await request('activateSession', { root: session.value.rootPath })
    if (seq !== reconcileSeq) return
    if (resp.ok && resp.session) {
      session.value = resp.session
      profileChanged.value = resp.profileChanged === true
      loadError.value = ''
    } else {
      loadError.value = resp.error || '恢复解析会话失败'
    }
    return
  }
  const root = await restoreSession()
  if (seq !== reconcileSeq) return
  if (root && session.value) {
    if (session.value.state === 'recognized') {
      await loadPanorama(root)
    } else {
      // 新会话未识别：清旧会话呈现，回到引导/识别进度面（等价首挂载的空态）
      snapshot.value = null
      decisions.value = null
      diff.value = null
      domain.value = null
    }
    await nextTick()
    bindViewportRO()
  }
}

onMounted(async () => {
  offResponse = Events.On(TOPIC_RESPONSE, onResponse)
  offEvent = Events.On(TOPIC_EVENT, onEvent)
  bindDocumentListeners()
  try {
    const root = await restoreSession()
    // 恢复落定即撤「恢复中」初态（成功→按态装载全景/空态；失败→loadError 横幅），
    // 避免占位与后续 panoLoading 载入态重叠
    sessionRestoring.value = false
    if (root && session.value) {
      if (session.value.state === 'recognized') {
        await loadPanorama(root)
      }
      await nextTick()
      bindViewportRO()
    }
  } finally {
    sessionRestoring.value = false
    initialRestoreSettled = true
  }
})

onActivated(() => {
  // document 监听重挂（契约1；首挂与 mounted 的重复注册由浏览器同引用去重吸收）+
  // 观察器重挂并立即重测一次（契约2：viewportH 即时补测，哨兵 re-observe 重估）+
  // 会话/档案轻对账（契约4）
  bindDocumentListeners()
  syncViewportH()
  bindViewportRO()
  if (cardsSentinel.value) bindCardsIO()
  void reconcileOnActivated()
})

onDeactivated(() => {
  candidateRuleTarget.value = null
  // 契约1/2：document 级监听与观察器全部断开（Events.On 不断，见上方契约3注记）
  unbindDocumentListeners()
  viewportRO?.disconnect()
  viewportRO = null
  cardsIO?.disconnect()
  cardsIO = null
})

// 契约5：onUnmounted 清理保留——缓存修剪/应用卸载（include 变化或整页 reload 触
// 达）时的最终清理，保活期不触达
onUnmounted(() => {
  if (offResponse) offResponse()
  if (offEvent) offEvent()
  // 断开观察与监听，防卸载后回调触达已失效节点
  viewportRO?.disconnect()
  cardsIO?.disconnect()
  unbindDocumentListeners()
})
</script>

<style scoped>
/* 工作台式骨架：宿主推荐边距惯例（10px），高度链自 BaseView 闭合——页级滚动归零，
   各分区卡内部滚动 */
.li-ws {
  width: calc(100% - 20px);
  height: calc(100% - 20px);
  margin: 10px;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

/* —— 头部 —— */

.li-ws-header {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.li-ws-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-ws-root {
  font-size: 13px;
  color: var(--app-text-secondary);
  word-break: break-all;
}

.li-ws-time {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-ws-header-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 12px;
}



/* 声明来源规则名直达编辑链接（待裁决候选/终选声明的来源小字内） */
.li-ws-rule-link {
  color: var(--app-color-primary);
  text-decoration: underline dotted;
}

.li-ws-banner {
  border-radius: var(--app-radius);
  /* 缺陷①修复（保活重插高度残影）：el-alert 自带 overflow:hidden，flex 项默认
     min-height:auto 因此退化为 0、可被列负空间按比例压缩——保活切回时首帧布局
     以未夹紧的滚动内容（目录树全量渲染）为基数解析，横幅被压至远低于内容高。
     横幅为信息行恒取自然高，禁参与收缩 */
  flex-shrink: 0;
}

.li-ws-back {
  font-size: 13px;
  color: var(--app-color-primary);
}

/* 资源清单卡（唯一左卡）：flex 填满主体高度，卡内分区各自伸缩 */
.li-ws-card {
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius);
  background: var(--app-bg-surface);
  padding: 12px 14px;
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.li-ws-card-title {
  margin: 0;
  font-size: 15px;
  color: var(--app-text-primary);
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
}

/* 卡头右簇：创建任务/开始全量识别入口（已选计数在左、动作按钮在右） */


/* H2：识别统计并入卡片标题行的小字串 */
.li-ws-card-stats {
  font-size: 12px;
  font-weight: normal;
  color: var(--app-text-secondary);
}

.li-ws-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--app-text-regular);
}

.li-ws-empty {
  margin: 0;
  font-size: 13px;
  color: var(--app-text-secondary);
}

/* 未识别会话（无快照）卡体：引导说明 + 空态占位 */
.li-ws-nosnap {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

/* —— 分页载入态（剧本1·帧1/帧2）：清单卡体专用载入/中断占位 —— */

.li-ws-pano-load {
  flex: 1 1 auto;
  min-height: 180px;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 12px;
  padding: 0 10px;
}

.li-ws-pano-load-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text-primary);
  /* 2026-11-07 用户反馈：载入态文案在卡内水平居中（垂直居中由容器 justify-content 承担） */
  text-align: center;
}

.li-ws-pano-load-title.is-failed {
  color: var(--app-color-danger, #f56c6c);
}

.li-ws-pano-load-count {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
  display: flex;
  align-items: baseline;
  gap: 14px;
  flex-wrap: wrap;
  justify-content: center;
}

/* —— 创建异步横幅（剧本1·帧1/帧2/帧3→帧4）：卡底双行双计数+速率/ETA+取消入口 —— */

.li-ws-create-progress {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

/* 转场行（「正在删除已创建的任务…」在 progress-head 之外，自带字号与配色） */
.li-ws-create-progress .li-ws-progress-phase {
  margin: 0;
  font-size: 13px;
  color: var(--app-text-regular);
}

/* 核对行速率/ETA 行与取消×完成竞态附注（小字次级色） */
.li-ws-progress-meta,
.li-ws-progress-note {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-ws-cancel-create {
  align-self: flex-start;
}

/* 帧3 取消确认对话框正文 */
.li-ws-cancel-dialog-text {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--app-text-regular);
}

/* —— 识别中状态条（清单卡体内，无快照/增量重识别共用） —— */

.li-ws-progress {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.li-ws-progress-head {
  display: flex;
  justify-content: space-between;
  font-size: 13px;
  color: var(--app-text-regular);
}

.li-ws-progress-count {
  color: var(--app-text-secondary);
}

.li-ws-progress-track {
  height: 6px;
  border-radius: 3px;
  background: var(--app-border-color-light);
  overflow: hidden;
}

.li-ws-progress-bar {
  height: 100%;
  border-radius: 3px;
  background: var(--app-color-primary);
  transition: width 0.2s ease;
}

/* —— 区3 重识别差异行（H5：单行小字，无卡片外壳） —— */

.li-ws-diffline {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.li-ws-diff-chip {
  font-size: 12px;
  padding: 1px 8px;
  border-radius: var(--app-radius-sm);
}

.li-ws-diff-chip.is-changed {
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
}

.li-ws-diff-chip.is-added {
  background: var(--app-tag-success-bg);
  color: var(--app-tag-success-text);
}

.li-ws-diff-chip.is-removed {
  background: var(--app-tag-danger-bg);
  color: var(--app-tag-danger-text);
}

/* —— 双栏主从主体（视口锁定）：左卡 flex 自适应（min-width:0），右卡固定 400px；
      stretch 令双卡等高填满，各自卡内滚动 —— */

.li-ws-main {
  /* 缺陷①修复（保活重插高度残影）治根：基数 auto 时保活切回的首帧布局以
     未夹紧的滚动内容高度（目录树全量渲染、卡墙增量批次）为 main 基数解析列
     负空间，把同列可缩项（overflow:hidden 的横幅）压扁后不再复算；基数归零
     （flex:1 = 1 1 0%）令 main 恒吃剩余空间、列内不再出现内容驱动的负空间。
     与视口锁定设计语义一致（双卡高=容器高-头横幅，非内容高） */
  flex: 1;
  min-height: 0;
  display: flex;
  gap: 10px;
  align-items: stretch;
}

.li-ws-left {
  flex: 1 1 auto;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

/* —— 过滤与组合选择（H3：合并单行，窄窗自然折行） —— */

.li-ws-combos {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
}

.li-ws-filter-btn {
  font-size: 12px;
  padding: 3px 12px;
  border-radius: var(--app-radius-sm);
  border: 1px solid var(--app-border-color-light);
  background: var(--app-bg-surface);
  color: var(--app-text-regular);
  cursor: pointer;
}

.li-ws-filter-btn.is-active {
  border-color: var(--app-color-primary);
  color: var(--app-color-primary);
}

.li-ws-combo-select {
  font-size: 12px;
  padding: 3px 8px;
  border-radius: var(--app-radius-sm);
  border: 1px solid var(--app-border-color-light);
  background: var(--app-bg-surface);
  color: var(--app-text-regular);
  max-width: 240px;
}

/* —— 平铺虚拟清单（滚动承载=el-scrollbar 宿主样式条；高度由卡内 flex 链分配） —— */

.li-ws-list {
  flex: 1 1 auto;
  min-height: 0;
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius-sm);
}

/* 虚拟滚动画布：总高=行数×行高撑起滚动区，行绝对定位在画布内按序号平移 */
/* 虚拟化占位条（头/尾各一）：高度内联由 visibleRange 派生，仅撑高度不承载内容 */
.li-ws-list-spacer {
  width: 100%;
}

.li-ws-row,
.li-ws-tree-dir,
.li-ws-tree-file,
.li-ws-recognized-tree :deep(.el-tree-node__content) {
  box-sizing: border-box;
  height: v-bind(listRowHeight);
  gap: 8px;
  font-size: 12px;
}

.li-ws-row {
  display: flex;
  align-items: center;
  padding: 0 8px;
  white-space: nowrap;
  overflow: hidden;
  cursor: pointer;
}

.li-ws-row:hover,
.li-ws-recognized-tree :deep(.el-tree-node__content:hover) {
  background: rgba(128, 128, 128, 0.08);
}

/* 选中态（主从联动的可视反馈：左侧主色描边；差异底色优先级更高，选中行靠描边区分） */
.li-ws-row.is-selected,
.li-ws-recognized-tree :deep(.li-ws-recognized-selected > .el-tree-node__content) {
  box-shadow: inset 2px 0 0 var(--app-color-primary);
  background: var(--app-fill-color);
}

.li-ws-cb {
  flex: none;
  height: auto;
  margin-right: 0;
}

.li-ws-row-state {
  flex: none;
  width: 14px;
  text-align: center;
}

.li-ws-row-state.is-identified {
  color: var(--app-color-success);
}

.li-ws-row-state.is-clueful {
  color: var(--app-color-warning);
}

.li-ws-row-state.is-plain {
  color: var(--app-text-secondary);
}

.li-ws-row-path {
  flex: none;
  max-width: 34%;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--app-text-primary);
}

/* 自身轨道标（多文件聚合成员行，帧1/帧4：每文件行标自己的轨道；无聚合归属行不渲染） */
.li-ws-row-track {
  flex: none;
  font-size: 11px;
  padding: 0 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
  color: var(--app-text-regular);
}

/* 说明徽章（说明成员行·剧本1 帧3/剧本3 帧2）：按成员关系判定的说明成员位——
   归进作品或被说明作品、不计轨、不导入（纯说明成员不独立成作品）；警示色与
   轨道标分野 */
.li-ws-row-track.is-companion {
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
}

/* 行详情·内容采集状态（剧本1 帧8：被指派行命中非文本文件等场景的可见原因，
   行内以摘要胶囊呈现——平铺清单行高固定 30px 虚拟化切片的既有约束） */
.li-ws-row-contentstate {
  flex: none;
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-danger-bg);
  color: var(--app-tag-danger-text);
}

/* 重识别差异高亮：变更/新增行底色标记（消失行不在当前清单，经差异条计数呈现） */
.li-ws-row.is-diff-changed {
  background: var(--app-tag-warning-bg);
}

.li-ws-row.is-diff-added {
  background: var(--app-tag-success-bg);
}

.li-ws-row.is-diff-removed {
  background: var(--app-tag-danger-bg);
}

.li-ws-row-diff {
  flex: none;
  font-size: 11px;
  padding: 0 6px;
  border-radius: var(--app-radius-sm);
}

.li-ws-row-diff.is-changed {
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
}

.li-ws-row-diff.is-added {
  background: var(--app-tag-success-bg);
  color: var(--app-tag-success-text);
}

.li-ws-row-diff.is-removed {
  background: var(--app-tag-danger-bg);
  color: var(--app-tag-danger-text);
}

.li-ws-row-meta {
  display: flex;
  gap: 6px;
  overflow: hidden;
}

.li-ws-row-decl {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
  color: var(--app-text-regular);
}

/* 结构注记·琥珀标签（图点 ✚11 不完整／✚15 集名取自作品集标识）：警示色小签，
   与行级灰签（li-ws-row-decl）分野 */
.li-ws-row-incomplete {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
}

.li-ws-row-clue {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
}

.li-ws-row-pending {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-danger-bg);
  color: var(--app-tag-danger-text);
}

.li-ws-row-assigned {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-success-bg);
  color: var(--app-tag-success-text);
}

/* —— 收纳分组折叠头（候选卡墙已归集/已忽略分仓） —— */

.li-ws-fold-head {
  width: 100%;
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 8px 12px;
  border: none;
  background: transparent;
  font-size: 13px;
  color: var(--app-text-primary);
  cursor: pointer;
  text-align: left;
}

.li-ws-fold-arrow {
  display: inline-block;
  font-size: 11px;
  color: var(--app-text-secondary);
  transition: transform 0.15s ease;
}

.li-ws-fold-arrow.is-open {
  transform: rotate(90deg);
}

.li-ws-fold-title {
  font-weight: 600;
}

/* —— 资源清单视图标签 —— */

.li-ws-mode-toggle {
  display: flex;
  flex: 0 0 auto;
  gap: 4px;
  overflow-x: auto;
  border-bottom: 1px solid var(--app-border-color-light);
}

.li-ws-mode-btn {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 4px;
  padding: 6px 10px 5px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--app-text-regular);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
}

.li-ws-mode-btn:hover,
.li-ws-mode-btn[aria-pressed="true"] {
  color: var(--app-color-primary);
}

.li-ws-mode-btn[aria-pressed="true"] {
  border-bottom-color: var(--app-color-primary);
}

.li-ws-mode-btn:focus-visible {
  outline: 1px solid var(--app-color-primary);
  outline-offset: -2px;
}

/* —— 区5 目录树模式（剧本F：全量渲染）；目录行复用旧目录结构区的含义覆盖标记样式 —— */

/* H4：体高与平铺清单同享卡内 flex 链 */
.li-ws-tree,
.li-ws-recognized-tree {
  flex: 1 1 auto;
  min-height: 0;
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius-sm);
}

.li-ws-tree :deep(.el-scrollbar__view),
.li-ws-recognized-tree :deep(.el-scrollbar__view) {
  padding-block: 4px;
}

.li-ws-tree :deep(.el-scrollbar__view) {
  /* 行宽随最宽行展开：超宽行由横向滚动承载查看；窄内容时行背景仍铺满可视宽 */
  width: max-content;
  min-width: 100%;
  box-sizing: border-box;
}

.li-ws-tree-dir,
.li-ws-tree-file {
  display: flex;
  align-items: center;
  padding: 0 8px;
  white-space: nowrap;
  overflow: hidden;
}

.li-ws-tree-arrow {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--app-text-secondary);
  cursor: pointer;
  text-align: center;
  transition: transform 0.15s ease;
}

.li-ws-tree-arrow.is-open {
  transform: rotate(90deg);
}

.li-ws-tree-name {
  color: var(--app-text-primary);
  font-weight: 600;
  cursor: pointer;
}

.li-ws-tree-name:hover {
  color: var(--app-color-primary);
}

.li-ws-tree-file {
  cursor: pointer;
}

.li-ws-tree-file:hover {
  background: rgba(128, 128, 128, 0.08);
}

/* 悬停联动（剧本1 帧2/帧4·剧本B 帧1/帧5）：指针悬停行→共作品行整行高亮
   （聚合成员按行注记作品键集相交互链、扇出说明文件与各目标作品行互链；含指针行，
   主色淡底；置于原生 :hover 之后同特异性覆盖灰底）；独立行无联动 */
.li-ws-row.is-agg-hover,
.li-ws-tree-file.is-agg-hover {
  background: color-mix(in srgb, var(--app-color-primary) 12%, transparent);
}

.li-ws-tree-file.is-selected {
  box-shadow: inset 2px 0 0 var(--app-color-primary);
  background: var(--app-fill-color);
}

.li-ws-tree-file.is-diff-changed {
  background: var(--app-tag-warning-bg);
}

.li-ws-tree-file.is-diff-added {
  background: var(--app-tag-success-bg);
}

.li-ws-tree-file.is-diff-removed {
  background: var(--app-tag-danger-bg);
}

.li-ws-tree-fname {
  flex: none;
  max-width: 30%;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--app-text-primary);
}

/* —— 右栏目录解析面板（剧本J：呈现主体在 ParsePanel 目录模式） —— */

.li-ws-dir-cb {
  margin-right: 0;
  height: auto;
}

.li-ws-dir-files {
  color: var(--app-text-secondary);
}

/* 含义胶囊与文件行声明胶囊同款（同为识别元数据提示，统一中性形）；
   未覆盖=该层无结论的缺席态，降为次要文字、不占胶囊形 */
.li-ws-dir-meaning {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
  color: var(--app-text-regular);
}

.li-ws-dir-uncovered {
  color: var(--app-text-secondary);
}

/* 区6 序列群样式已退役（剧本v2：折叠区并入「疑似作品集」第三标签候选卡墙，见下节） */

.li-ws-recognized-tree :deep(.el-tree) {
  --el-tree-node-content-height: v-bind(listRowHeight);
  --el-tree-node-hover-bg-color: rgba(128, 128, 128, 0.08);
  background: transparent;
}
.li-ws-recognized-tree :deep(.el-tree-node__content) {
  padding-right: 8px;
}
.li-ws-tree-arrow :deep(.el-icon),
.li-ws-recognized-tree :deep(.el-tree-node__expand-icon) {
  flex: none;
  font-size: 12px;
}
.li-ws-recognized-tree :deep(.el-tree-node__expand-icon) {
  /* 对齐目录树一级节点的起点与 18px 展开按钮。 */
  margin-inline-start: v-bind(recognizedTreeInset);
  padding-inline: 3px;
}

.li-ws-recognized-tree .li-ws-row-meta {
  align-items: center;
  min-width: 0;
  white-space: nowrap;
}

.li-ws-recognized-tree .li-ws-row-meta > span {
  flex: none;
}

.li-ws-recognized-label {
  max-width: 34%;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--app-text-primary);
}
.li-ws-recognized-label.is-set {
  font-weight: 600;
}
.li-ws-recognized-count {
  flex: none;
  white-space: nowrap;
}
.li-ws-recognized-warning { align-self: flex-start; }
.li-ws-recognized-description { white-space: pre-wrap; overflow-wrap: anywhere; }

/* —— 剧本v2 疑似作品集候选卡墙（第三标签；区6 序列群折叠区能力并入） —— */

.li-ws-sets {
  flex: 1 1 auto;
  min-height: 0;
}

.li-ws-sets-inner {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 8px 10px;
}

/* 增量渲染哨兵（触底续批提示行；见底撤哨不占位） */
.li-ws-cands-more {
  padding: 2px 0;
  text-align: center;
  font-size: 12px;
  color: var(--app-text-secondary);
}



.li-ws-cand {
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius-sm);
  padding: 8px 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  background: var(--app-bg-color, transparent);
}

.li-ws-cand.is-confirming {
  border-color: var(--app-color-primary);
}

.li-ws-cand.is-done {
  opacity: 0.72;
}

.li-ws-cand-head {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  flex-wrap: wrap;
}

.li-ws-cand-key {
  font-weight: 600;
  color: var(--app-text-primary);
}

/* 剧本1：已归集卡键名=所在目录的目录解析面板入口（showDirCard(c.dir)，空目录键
   =库根目录的既有处理） */
.li-ws-cand-key.is-link {
  cursor: pointer;
}

.li-ws-cand-key.is-link:hover {
  color: var(--app-color-primary);
}

.li-ws-cand-dir {
  color: var(--app-text-secondary);
}

.li-ws-cand-size {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
  color: var(--app-text-regular);
}

.li-ws-cand-src {
  color: var(--app-text-secondary);
  font-size: 11px;
}

.li-ws-cand-cross {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: rgba(29, 122, 69, 0.14);
  color: #1d7a45;
  font-size: 11px;
}

.li-ws-cand-reason {
  margin: 0;
  color: var(--app-text-secondary);
  font-size: 12px;
}

.li-ws-cand-members {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

/* 成员预览截断说明（size > len(members) 时呈现：投影层截前 200 个成员，size=真总数） */
.li-ws-cand-preview {
  margin: 0;
  color: var(--app-text-secondary);
  font-size: 11px;
}

.li-ws-cand-member {
  font-size: 12px;
  padding: 1px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--app-fill-color);
  color: var(--app-text-regular);
  cursor: pointer;
  word-break: break-all;
}

.li-ws-cand-member.is-selected {
  box-shadow: inset 2px 0 0 var(--app-color-primary);
}

/* 元素级块底色（剧本步1′：作者括号=琥珀 / 作品号=蓝 / 序号=绿 / 群公共元素=
   浅灰；plain/sep 无底色；半透明覆盖面兼容明暗主题） */
.li-ws-seg-author {
  background: rgba(255, 193, 7, 0.35);
  border-radius: 3px;
}

.li-ws-seg-workId {
  background: rgba(64, 148, 250, 0.32);
  border-radius: 3px;
}

.li-ws-seg-seq {
  background: rgba(102, 187, 106, 0.36);
  border-radius: 3px;
}

.li-ws-seg-title {
  background: rgba(130, 130, 130, 0.22);
  border-radius: 3px;
}

.li-ws-cand-ext {
  opacity: 0.55;
}

.li-ws-cand-actions,
.li-ws-cand-confirm {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.li-ws-cand-name {
  /* 宽度由镜像量宽自适应（:style 绑定），此处兜底 */
  min-width: 96px;
  max-width: 360px;
  padding: 2px 24px 2px 8px;
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg-color, transparent);
  color: var(--app-text-primary);
  font-size: 12px;
  font-family: inherit;
}

/* 用户反馈优化①：集名输入框包裹层（一键清除按钮定位 + 镜像量宽载体） */
.li-ws-cand-namewrap {
  position: relative;
  display: inline-flex;
  align-items: center;
}

.li-ws-cand-clear {
  position: absolute;
  right: 4px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--app-text-secondary, #888);
  font-size: 10px;
  line-height: 1;
  cursor: pointer;
}

.li-ws-cand-clear:hover {
  color: var(--app-text-primary, #333);
  background: rgba(128, 128, 128, 0.15);
}

/* 镜像 span：与输入框同字体量宽，绝对定位移出视口不占位 */
.li-ws-cand-name-mirror {
  position: absolute;
  left: -9999px;
  top: 0;
  visibility: hidden;
  white-space: pre;
  font-size: 12px;
  font-family: inherit;
  padding: 2px 8px;
}


.li-ws-cand-name:focus {
  outline: none;
  border-color: var(--app-color-primary);
}

.li-ws-cand-existing {
  color: #1d7a45;
  font-size: 12px;
}

/* 剧本步2′：确认区元素插入 chips（决策2 A 池——键元素+目录名元素；括号组
   双态成对：带壳 chip 加壳色描边，点击插入集名输入框光标处） */
.li-ws-cand-chips {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  flex-basis: 100%;
}

.li-ws-chip {
  padding: 1px 8px;
  border: 1px solid var(--app-border-color-light);
  border-radius: 10px;
  background: var(--app-bg-color, transparent);
  color: var(--app-text-primary);
  font-size: 11px;
  cursor: pointer;
}

.li-ws-chip:hover:not(:disabled) {
  border-color: var(--app-color-primary);
}

.li-ws-chip.is-shelled {
  border-color: rgba(255, 193, 7, 0.6);
}

.li-ws-cand-bin {
  border-top: 1px dashed var(--app-border-color-light);
  padding-top: 6px;
  margin-top: 2px;
}

.li-ws-cand-binbody {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 6px;
}

.li-ws-cand-done {
  color: #1d7a45;
  font-size: 12px;
  margin-left: auto;
}

/* 剧本2：已归集卡右上「撤销归集」按钮（已归集徽标 margin-left:auto 已推至行尾，
   按钮紧随其后即右上位；在途态文案切换见 undoConfirm） */
.li-ws-cand-undo {
  flex: none;
}

/* 剧本2：撤销归集失败提示（错误路径：卡片不动） */
.li-ws-cand-error {
  margin-bottom: 2px;
}

.li-ws-cand-restore {
  margin-left: auto;
}

/* 剧本C：已归集卡「泛化集规则」入口（撤销归集左侧；进入右栏集规则面板） */
.li-ws-cand-setrule {
  flex: none;
}

/* —— 待裁决项卡（融合弹窗内；文件名点按定位清单行，候选含规则直达链接） —— */

.li-ws-pending {
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius-sm);
  padding: 8px 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.li-ws-pending-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}

.li-ws-pending-file {
  color: var(--app-text-primary);
  font-weight: 600;
  cursor: pointer;
  word-break: break-all;
}

.li-ws-pending-file.is-selected {
  color: var(--app-color-primary);
}

.li-ws-pending-dim {
  padding: 1px 6px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-danger-bg);
  color: var(--app-tag-danger-text);
}

.li-ws-pending-cands {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.li-ws-pending-cand {
  font-size: 12px;
  padding: 1px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--app-fill-color);
  color: var(--app-text-regular);
}

.li-ws-pending-reason {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* —— 待裁决·决策态融合弹窗（决策计数 + 失效赋值 + 待裁决全量清单，弹窗内滚动） —— */

.li-ws-fusion {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.li-ws-fusion-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-ws-fusion-sec {
  margin: 0;
  padding-top: 10px;
  border-top: 1px dashed var(--app-border-color-light);
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-ws-fusion-note {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* —— 主导文件冲突裁决区（并列标签页 + 逐组卡 + 已裁决条目改选展开） —— */

.li-ws-ca {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.li-ws-ca-tabs {
  display: flex;
  gap: 16px;
  border-bottom: 1px solid var(--app-border-color-light);
}

.li-ws-ca-tab {
  font: inherit;
  font-size: 13px;
  color: var(--app-text-regular);
  background: none;
  border: none;
  border-bottom: 2px solid transparent;
  padding: 4px 2px 6px;
  cursor: pointer;
}

.li-ws-ca-tab.is-active {
  color: var(--app-color-primary);
  border-bottom-color: var(--app-color-primary);
  font-weight: 600;
}

.li-ws-ca-group {
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius-sm);
  padding: 8px 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.li-ws-ca-group-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-ws-ca-cand {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  font-size: 12px;
  color: var(--app-text-regular);
  cursor: pointer;
}

.li-ws-ca-cand-label {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.li-ws-ca-cand-tracks {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-ws-ca-arb-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  color: var(--app-text-regular);
}

.li-ws-ca-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.li-ws-ca-error {
  margin: 0;
  font-size: 12px;
  color: var(--app-status-fail-text);
}

/* —— 创建任务前确认框（未裁决冲突回告：冲突组/跳过清单/其余可创建数） —— */

.li-ws-cc-text {
  margin: 6px 0;
  font-size: 13px;
  color: var(--app-text-regular);
}

/* —— 决策计数三格（融合弹窗内：已手动解析/已忽略/已选定为任务） —— */

.li-ws-decisions {
  display: flex;
  gap: 12px;
}

.li-ws-decision {
  flex: 1;
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius-sm);
  padding: 10px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}

.li-ws-decision-count {
  font-size: 20px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-ws-decision-label {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-ws-stale {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.li-ws-stale-title {
  margin: 0;
  font-size: 12px;
  color: var(--app-color-warning);
}

.li-ws-stale-item {
  font-size: 12px;
  padding: 1px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
  word-break: break-all;
}

/* —— 已选计数（清单卡头，随选择集同步）与悬空选择提示（卡底反馈条） —— */

.li-ws-create-count {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-ws-create-sub {
  font-size: 12px;
  font-weight: normal;
  color: var(--app-text-secondary);
}

.li-ws-stale-hint {
  margin: 0;
  font-size: 12px;
  color: var(--app-color-warning);
}

/* 剧本K 名称确认对话框：输入框下说明小字（append-to-body 后 scoped 属性仍随模板元素携带） */
.li-ws-create-dialog-note {
  margin: 8px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--app-text-secondary);
}

/* 创建确认框·聚合作品子任务明细（帧5「inner world · ep01（视频 + 字幕×2）」逐件
   清单；长选择集弹窗内滚动，不撑破 420px 对话框） */
.li-ws-create-dialog-tracks {
  margin: 6px 0 0;
  padding-left: 20px;
  max-height: 180px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-text-regular);
}

/* —— 右栏解析面板卡（高度由主体 stretch 链锁定，卡内滚动） —— */

.li-ws-right {
  flex: 0 0 400px;
  width: 400px;
  min-height: 0;
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius);
  background: var(--app-bg-surface);
  display: flex;
  flex-direction: column;
}

/* 面板内容滚动体：宿主样式条内滚 */
.li-ws-panel-scroll {
  flex: 1 1 auto;
  min-height: 0;
}

.li-ws-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 12px;
  border-bottom: 1px solid var(--app-border-color-light);
}

.li-ws-panel-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-ws-panel-btn {
  font-size: 12px;
  padding: 2px 10px;
  border-radius: var(--app-radius-sm);
  border: 1px solid var(--app-border-color-light);
  background: var(--app-bg-surface);
  color: var(--app-text-regular);
  cursor: pointer;
}

/* 未保存切换确认条（解析面板表单有未保存改动时切换文件/目录目标的轻量确认） */
.li-ws-switch-confirm {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding: 8px 12px;
  border-bottom: 1px solid var(--app-border-color-light);
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
  font-size: 12px;
}

.li-ws-switch-confirm-actions {
  display: flex;
  gap: 6px;
}

.li-ws-switch-confirm .li-ws-panel-btn.is-primary {
  border-color: var(--app-color-primary);
  color: var(--app-color-primary);
}

.li-ws-panel-body {
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.li-ws-panel-guide {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 24px 8px;
}

.li-ws-panel-guide-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-secondary);
  text-align: center;
}

.li-ws-panel-guide-text {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-text-secondary);
  text-align: center;
}

.li-ws-panel-missing {
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: flex-start;
}

.li-ws-panel-missing-text {
  margin: 0;
  font-size: 12px;
  color: var(--app-color-warning);
}

.li-ws-panel-path {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-primary);
  font-weight: 600;
  word-break: break-all;
}

.li-ws-file-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.li-ws-file-state {
  flex: none;
  font-size: 12px;
  color: var(--app-text-secondary);
  margin-left: auto;
}

.li-ws-sec {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.li-ws-sec-title {
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text-secondary);
}

.li-ws-sec-block {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.li-ws-sec-line {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-primary);
  word-break: break-all;
}

.li-ws-sec-note {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-regular);
}

.li-ws-decl {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 4px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
}

.li-ws-decl-main {
  font-size: 12px;
  color: var(--app-text-primary);
  word-break: break-all;
}

.li-ws-decl-src {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--app-text-secondary);
}

.li-ws-decl-src-text {
  word-break: break-all;
}

/* 内容来源声明的来源标注（剧本1 帧5/剧本2 帧2：「（来源：说明文件 ep01.txt）」
   「（来源：正文轨 002.txt）」——值行下的独立一行，截断声明尾缀同位） */
.li-ws-decl-origin {
  font-size: 11px;
  color: var(--app-text-secondary);
  word-break: break-all;
}

/* 跨文件并入冲突待裁决行（剧本2 帧3「作者　待裁决（文件名推导：Isel ｜ 说明文件：いせる）」）：
   与终选声明行同容器形态、警示色分野 */
.li-ws-decl.is-content-pending .li-ws-decl-main {
  color: var(--app-color-warning, var(--app-text-primary));
}

/* 待裁决候选清单（剧本B 帧4「描述（4 个候选，待裁决）：」+「· 文件名：值」
   逐行——扇出形态多候选列源） */
.li-ws-pending-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.li-ws-pending-list-item {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-regular);
  word-break: break-all;
}

/* 快裁键（帧3「[用文件名推导] [用说明文件]」两键：接既有裁决/会话赋值通路） */
.li-ws-pending-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.li-ws-pending-pick {
  font-size: 11px;
  line-height: 1.6;
  padding: 0 8px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
  color: var(--app-color-primary);
  cursor: pointer;
}

.li-ws-pending-pick:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

/* 快裁失败提示（快裁键行下的错误横幅，间距与声明区同拍） */
.li-ws-quick-error {
  margin: 2px 0 6px;
}

/* 同值折叠标签：终选声明来源行尾 [同值 +N]（展开态 [同值 +N ▴]），点击展开/收起 */
.li-ws-same-toggle {
  margin-left: auto;
  flex: none;
  font-size: 11px;
  line-height: 1.5;
  padding: 0 6px;
  border: none;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
  color: var(--app-color-primary);
  cursor: pointer;
}

/* 同值展开列表：所属声明行下的同值规则名链接（逐条直达规则编辑） */
.li-ws-same-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-left: 12px;
}

.li-ws-same-item {
  margin: 0;
  font-size: 11px;
  color: var(--app-text-secondary);
  word-break: break-all;
}

/* 命中规则区：提取段命中规则的名称胶囊（逐条直达规则编辑） */
.li-ws-hit-rules {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.li-ws-hit-pill {
  font-size: 11px;
  line-height: 1.5;
  padding: 1px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-neutral-bg);
  color: var(--app-color-primary);
  text-decoration: none;
  word-break: break-all;
}

.li-ws-hit-pill:hover {
  text-decoration: underline dotted;
}

.li-ws-clue {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--app-tag-warning-bg);
  color: var(--app-tag-warning-text);
  word-break: break-all;
}
</style>
