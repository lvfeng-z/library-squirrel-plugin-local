<template>
  <AutoHeightDialog
    v-model:state="visible"
    :width="$slots['candidate-card'] ? 'min(1240px, 94vw)' : 'min(880px, 94vw)'"
    :close-on-click-modal="false"
  >
    <template #header>
      <div class="li-red-header">
        <span class="li-red-title">{{ headerTitle }}</span>
        <span class="li-red-header-note">{{ headerNote }}</span>
      </div>
    </template>

    <!-- 结果卡在场时表单区同步收窄（配套 footer 结果卡封顶）：弹窗总高压回视口内，
         见样式 .li-red-body--preview 注释 -->
    <div :class="{ 'li-red-candidate-layout': $slots['candidate-card'] }">
    <div class="li-red-body" :class="{ 'li-red-body--preview': mode === 'rule' && previewResult }">
      <!-- ================= 入口①：档案规则编辑（SubpageRules「编辑/新建」） ================= -->
      <template v-if="mode === 'rule'">
        <!-- 规则元信息：描述 + 启停 -->
        <div class="li-red-meta">
          <el-input v-model="descInput" placeholder="规则描述（显示在规则列表里）" clearable />
          <el-switch v-model="enabledInput" active-text="启用" inactive-text="停用" />
        </div>

        <!-- ✚1 类别行（多文件结构性匹配独立成层方案·阶段8/9；✚21）：类别
             决定下方的编辑面——元数据=条件行面、作品=结构编辑面（✚2~✚6）、作品集=
             成员/标识/集名面（✚7/✚19，阶段9）、说明=说明文件面（✚24，CF 决策26/27） -->
        <div class="li-red-category">
          <span class="li-red-label">类别：</span>
          <!-- 空串承载元数据规则缺省档（落档 category 键省略）：el-select 对空值
               不渲染选项标签而回落占位词——placeholder 补缺省档显示词使缺省档
               语义可见（画法同成套范围行） -->
          <el-select v-model="categoryInput" class="li-wstruct-category" placeholder="元数据规则" :disabled="!!$slots['candidate-card']">
            <el-option v-for="c in RULE_CATEGORY_OPTIONS" :key="c.value" :label="c.label" :value="c.value" />
          </el-select>
          <span class="li-red-hint">元数据规则｜作品规则｜作品集规则｜说明规则</span>
        </div>

        <!-- 三子句形态收口（多文件结构性匹配独立成层方案·阶段9）：分组区随旧聚合
             模型退役（✚16——三类规则页都不再有分组区；聚合成作品/元数据文件/
             作品集聚合三产出与三张配套弹窗一并退役，决策1/7）；条件行服务一切
             产出、「轨行」词汇退役；元数据规则=条件行+提取元数据+合成策略 -->
        <!-- 匹配区（元数据规则页）：卡片总览——条件卡（CondxRowsEditor，序号/目标/
              模板摘要/复杂度徽标/接词，恒定高度）；谓词行布尔自由恒开；逐条件编辑
              经条件编辑弹窗（三步漏斗=目标三卡〔文件名/目录名/序列〕→格式模板→
              附加条件+值校验）；括号子组页内直显（组框缩进承载成员卡，嵌套封顶
              3 层）；结构规则（作品/作品集）无匹配区——匹配模式写在各轨卡/成员
              作品区 -->
        <section v-if="isMetaFace" class="li-red-sec">
          <!-- ✚17：区块标题与计数合并为一行（决策15） -->
          <div class="li-red-sec-head">
            <h4 class="li-red-sec-title">匹配（{{ condxCardCount }}）<span class="li-red-sec-note">匹配条件 · 决定规则命中哪些文件</span></h4>
            <el-button size="small" text @click="toggleCondxJson">
              {{ condxJsonMode ? '切回结构化编辑' : '高级（JSON）' }}
            </el-button>
          </div>
          <p class="li-red-summary">{{ condxSummary }}</p>

          <template v-if="!condxJsonMode">
            <p v-if="condxError" class="li-red-error">{{ condxError }}</p>
            <!-- 条件卡片区（总览）：条件卡列表（CondxRowsEditor，括号子组=组框页内
                 直显、成员卡与顶层同款）；位次漂移结果经 occurDrift 下传（快照与
                 刷新留本组件，提取行漂移提示与卡片⚠徽标共用）、行换位经 moved 上抛
                 （onCondxRowsMoved 改写三类行号引用；组框内换位逐层上浮同一消费）、
                 逐条件编辑经条件编辑弹窗（editRow 开窗，组内成员卡同一链路）、
                 提取区 JSON 模式经 extractionsJsonMode 下传（移动按钮禁用） -->
            <CondxRowsEditor
              v-model:rows="condxRows"
              :occur-drift="occurDrift"
              :extractions-json-mode="extractionsJsonMode"
              add-label="+ 加条件"
              :agg-mode="false"
              :ref-label-of="refRuleLabel"
              @edit-row="openCondxRowEdit"
              @moved="onCondxRowsMoved"
            />
            <!-- 占位词捕获清单（行号+词）：提取段引用的唯一来源 -->
            <div v-if="captureList.length" class="li-red-caps">
              <span class="li-red-label">占位词捕获清单</span>
              <div v-for="(c, i) in captureList" :key="`${c.row}/${c.word}/${i}`" class="li-red-cap-row">
                <span class="li-red-cap-name">第 {{ c.row }} 行 · {{ '{' + c.word + '}' }}</span>
                <span v-if="c.repeat" class="li-red-cap-multi" title="重复段（一次取多个值）：仅提取段可引用，暂不能用于生效条件、值检查、条件表达式引用">多值</span>
              </div>
              <p class="li-red-hint">
                {占位词}＝模板里的捕获组：只负责在匹配时捕获文本，本身不识别也不产生元数据——占位词与维度同名只是习惯叫法，无绑定
              </p>
            </div>
            <p v-else class="li-red-hint">
              尚无可引用的占位词——在行模板中写入 {作者}/{标题} 等词条后，提取与分组才能引用其捕获值
            </p>
          </template>

          <template v-else>
            <el-input
              v-model="condxText"
              type="textarea"
              :autosize="{ minRows: 6, maxRows: 16 }"
              class="li-red-json-area"
              spellcheck="false"
            />
            <p v-if="condxError" class="li-red-error">条件行 conditions JSON：{{ condxError }}</p>
            <p class="li-red-hint">
              JSON 数组（行对象：connector/negated/condition 或 group 条件组递归）；切回结构化编辑前须通过解析，
              解析错不丢输入
            </p>
          </template>
        </section>

        <!-- ✚7 成员作品区（作品集规则·阶段9）：按成员作品的主文件写匹配模式——行卡
             复用 CondxRowsEditor（成员行沿用行级限制：不得带作用域附件，保存闸镜像
             内核 validateStructureMemberRows）；编辑面单一成员条件组，档案多组行
             装载时并入一张清单（内核 Members 多组为求值面 OR 备选形态，编辑面不
             产出） -->
        <section v-if="isWorksetFace" class="li-red-sec">
          <div class="li-red-zone-head">
            <span class="li-red-zone-title li-wstruct-zone-title">成员作品</span>
            <span class="li-wstruct-zonenote">哪些作品归入同一个作品集：按作品的主文件写匹配模式</span>
          </div>
          <CondxRowsEditor
            v-model:rows="worksetForm.memberRows"
            :occur-drift="worksetMemberDriftSlice()"
            :extractions-json-mode="extractionsJsonMode"
            add-label="+ 加条件"
            :agg-mode="true"
            :ref-label-of="refRuleLabel"
            @edit-row="(r, no) => openWorkRowEdit(r, no, 'member', 0)"
            @moved="(m) => onWorkRowsMoved('member', 0, m)"
          />
        </section>

        <!-- ✚19 作品集标识卡（决策20 三选一）：「按什么归成一集」下拉三选一，选
             「手动拼接」时出现拼接行——复用 ✚18 同一拼接行控件（占位项=下拉、
             字面项=框上标「字面」的纯输入框、相邻占位项行下提示、字面含花括号
             保存拦截同阶段8）；占位项候选只列成员条件里出现过的占位词、不列
             {所在目录}（作品集标识的目录取值由「所属目录」选法承担——决策20）；
             前两种选法不受「占位词须已声明」约束。✚20（决策24）：选「序列群键」
             时另出「成套范围」二选一〔同目录内成套=缺省／跨目录成套〕，其余选法
             不出现（scope 不落档） -->
        <section v-if="isWorksetFace" class="li-red-sec">
          <div class="li-red-zone-head">
            <span class="li-red-zone-title li-wstruct-zone-title">作品集标识</span>
            <span class="li-wstruct-zonenote">哪些作品归成同一个作品集</span>
          </div>
          <div class="li-wstruct-typerow">
            <span class="li-red-label">按什么归为同一作品集：</span>
            <el-select v-model="worksetForm.grouping.mode" class="li-wstruct-type">
              <el-option v-for="g in WORKSET_GROUPING_OPTIONS" :key="g.value" :label="g.label" :value="g.value" />
            </el-select>
            <!-- ✚29 本集的值：归集依据取值长什么样（序列群键档＝成员序列行的必选
                 非序号占位词按模板序拼接，如 {作者}{作品标识}{标题}）——「说明文件」
                 的对上条件要拼出同一个串，所以先把值摆出来给作者照抄 -->
            <span class="li-wstruct-value-note">当前作品集的标识：{{ worksetGroupingValue.text }}</span>
          </div>
          <!-- ✚20 成套范围行（✚20 图：灰字行首＋下拉「同目录内成套」，几何同选法行）。
               placeholder=缺省档显示词：scope 以空串承载「同目录内成套」（落档键省略，
               与内核往返字节等价），el-select 对空值不渲染选项标签而回落默认占位——
               不补 placeholder 时折叠态显示英文 "Select"，缺省档语义不可见（实机
               断言57 首采缺陷，2026-11-29 修复） -->
          <div v-if="worksetForm.grouping.mode === 'seqKey'" class="li-wstruct-typerow">
            <span class="li-wstruct-id-label">成套范围：</span>
            <el-select v-model="worksetForm.grouping.scope" class="li-wstruct-type" placeholder="同目录内成套">
              <el-option v-for="s in WORKSET_SCOPE_OPTIONS" :key="s.value" :label="s.label" :value="s.value" />
            </el-select>
          </div>
          <template v-if="worksetForm.grouping.mode === 'manual'">
            <div class="li-wstruct-idrow">
              <span class="li-wstruct-id-label">拼接：</span>
              <template v-for="(part, pi) in worksetForm.grouping.parts" :key="`gpart-${pi}`">
                <span v-if="pi > 0" class="li-wstruct-id-plus">+</span>
                <el-select
                  v-if="part.capture"
                  :model-value="part.capture"
                  size="small"
                  class="li-wstruct-id-select"
                  placeholder="选占位词"
                  @update:model-value="setWorkIdentityPartKind(worksetForm.grouping.parts, pi, $event)"
                >
                  <el-option v-for="c in worksetMemberCandidatesOf(worksetForm.memberRows)" :key="c" :label="`{${structureIdentityWordOf(c)}}`" :value="c" />
                  <el-option label="固定文字" value="__literal__" />
                </el-select>
                <span v-else class="li-wstruct-id-lit">
                  <span class="li-wstruct-id-lit-label">固定文字</span>
                  <el-input v-model="part.literal" size="small" class="li-wstruct-id-literal" />
                </span>
                <el-button size="small" text type="danger" @click="removeWorkIdentityPart(worksetForm.grouping.parts, pi)">删</el-button>
              </template>
              <el-button size="small" text class="li-wstruct-id-add" @click="addWorkIdentityPart(worksetForm.grouping.parts, worksetMemberCandidatesOf(worksetForm.memberRows))">+ 加一项</el-button>
            </div>
            <p v-if="structureIdentityAdjacentHint(worksetForm.grouping.parts)" class="li-red-hint">{{ structureIdentityAdjacentHint(worksetForm.grouping.parts) }}</p>
            <p class="li-red-hint li-wstruct-note-end">（自定义拼接时出现；候选项＝成员条件里的占位词）</p>
          </template>
        </section>

        <!-- ✚7 集名卡：占位词组合选择器（候选=成员条件里的占位词，可含字面分隔；
             留空=空走兜底——取不到或不一致时用归集依据取值代替；不设手打名输入——
             自决细化：想用目录名就在成员条件里加一行目录名并留占位词） -->
        <section v-if="isWorksetFace" class="li-red-sec">
          <div class="li-wstruct-idrow">
            <span class="li-wstruct-id-label">集名：</span>
            <template v-for="(part, pi) in worksetForm.name" :key="`nmpart-${pi}`">
              <span v-if="pi > 0" class="li-wstruct-id-plus">+</span>
              <el-select
                v-if="part.capture"
                :model-value="part.capture"
                size="small"
                class="li-wstruct-id-select"
                placeholder="选占位词"
                @update:model-value="setWorkIdentityPartKind(worksetForm.name, pi, $event)"
              >
                <el-option v-for="c in worksetMemberCandidatesOf(worksetForm.memberRows)" :key="c" :label="`{${structureIdentityWordOf(c)}}`" :value="c" />
                <el-option label="固定文字" value="__literal__" />
              </el-select>
              <span v-else class="li-wstruct-id-lit">
                <span class="li-wstruct-id-lit-label">固定文字</span>
                <el-input v-model="part.literal" size="small" class="li-wstruct-id-literal" />
              </span>
              <el-button size="small" text type="danger" @click="removeWorkIdentityPart(worksetForm.name, pi)">删</el-button>
            </template>
            <el-button size="small" text class="li-wstruct-id-add" @click="addWorkIdentityPart(worksetForm.name, worksetMemberCandidatesOf(worksetForm.memberRows))">+ 加一项</el-button>
          </div>
          <p class="li-red-hint">可任选条件里的占位词组合；取不到或不一致时，用上面分组方式的取值代替</p>
          <p class="li-red-hint">{{ worksetPreviewLine }}</p>
        </section>

        <!-- ✚26 说明文件区（CE 阶段4，照已审图 structure-match-target-workset 第
             87–116 行实施）：「说明文件（N）」＋灰注「正文进所选的维度；可加多份」；
             卡内三段＝①说明文件（正文从哪个文件读——条件行编辑器与成员作品区同款）
             ②对上条件（说明文件侧拼出一条值＝本集的值，另一边不写）③内容去向
             （本批只有「作品集简介」）；区块右下灰注逐字。可加多份=多条 setNotes
             各一张卡（图口径只示一张） -->
        <section v-if="isWorksetFace" class="li-red-sec">
          <div class="li-red-zone-head">
            <span class="li-red-zone-title li-wstruct-zone-title">说明文件（{{ worksetForm.setNotes.length }}）</span>
            <span class="li-wstruct-zonenote">正文进所选的维度；可加多份</span>
          </div>
          <div v-for="(setNote, si) in worksetForm.setNotes" :key="`wsnote-${si}`" class="li-wstruct-track">
            <!-- ① 说明文件：正文从哪个文件读（行卡＋「+ 加条件」，画法同成员作品区） -->
            <div class="li-wstruct-subzone-head">
              <span class="li-wstruct-subzone-title">说明文件</span>
              <span class="li-wstruct-zonenote">正文从哪个文件读：</span>
            </div>
            <CondxRowsEditor
              v-model:rows="setNote.sourceRows"
              :occur-drift="noDrift"
              :extractions-json-mode="extractionsJsonMode"
              add-label="+ 加条件"
              :agg-mode="true"
              :ref-label-of="refRuleLabel"
              @edit-row="(r, no) => openWorkRowEdit(r, no, 'setnote', si)"
              @moved="(m) => onWorkRowsMoved('setnote', si, m)"
            />
            <!-- ② 对上条件：说明文件的（拼接行）＝ 本集的值；同行右侧「还要求与集的
                 成员在同一目录」（未勾勾选框——图口径）。拼接行控件复用 ✚18/✚24 同款
                 （占位项下拉带位次、字面项框上标「字面」、每项后「删」、行尾
                 「+ 加一项」）；候选项＝本卡说明文件模式声明过的占位词 -->
            <div class="li-wstruct-subzone-head">
              <span class="li-wstruct-subzone-title">对上条件</span>
              <span class="li-wstruct-zonenote">说明文件怎样算属于这个集：</span>
            </div>
            <div v-for="(equalRow, ei) in setNote.link.equal" :key="`wsnote-eq-${si}-${ei}`" class="li-wstruct-linkpair">
              <div class="li-wstruct-idrow">
                <span class="li-wstruct-id-label">说明文件的</span>
                <template v-for="(part, pi) in equalRow" :key="`wsnote-eqp-${si}-${ei}-${pi}`">
                  <span v-if="pi > 0" class="li-wstruct-id-plus">+</span>
                  <el-select
                    v-if="part.capture"
                    :model-value="noteLinkPartValue(part)"
                    size="small"
                    class="li-wstruct-id-select"
                    placeholder="选占位词"
                    @update:model-value="setNoteLinkPartKind(equalRow, pi, $event)"
                  >
                    <el-option v-for="o in noteLinkSideOptions(setNote.sourceRows)" :key="o.value" :label="o.label" :value="o.value" />
                    <el-option label="固定文字" value="__literal__" />
                  </el-select>
                  <span v-else class="li-wstruct-id-lit">
                    <span class="li-wstruct-id-lit-label">固定文字</span>
                    <el-input v-model="part.literal" size="small" class="li-wstruct-id-literal" />
                  </span>
                  <el-button size="small" text type="danger" @click="removeNoteLinkPart(equalRow, pi)">删</el-button>
                </template>
                <el-button size="small" text class="li-wstruct-id-add" @click="addNoteLinkPart(equalRow, setNote.sourceRows)">+ 加一项</el-button>
                <!-- ✚30 等号右侧：能写成占位词拼法时直接显示本集的值（如
                     {作者}{作品标识}{标题}），写不出来时保留抽象措辞并注明原因 -->
                <span class="li-wstruct-id-label">＝ {{ worksetGroupingLinkText }}</span>
                <span class="li-wstruct-spacer"></span>
                <el-checkbox v-if="ei === 0" v-model="setNote.link.sameDirectory">还要求与集的成员在同一目录</el-checkbox>
              </div>
              <p v-if="structureIdentityAdjacentHint(equalRow)" class="li-red-hint">{{ structureIdentityAdjacentHint(equalRow) }}</p>
            </div>
            <!-- ③ 内容去向：本批只有一项（标签画法同规则管理页类别标） -->
            <div class="li-wstruct-subzone-head">
              <span class="li-wstruct-subzone-title">内容用途：</span>
              <span class="li-wstruct-content-tag">作品集简介</span>
            </div>
          </div>
          <p class="li-red-hint li-wstruct-note-end">说明文件的文件名里取出「无题」，与当前作品集的标识相等，就属于这个集。标识由上面「作品集标识」的分组方式决定，不用在这里写。</p>
          <!-- 「可加多份」入口（图只画了一张卡，加多份的入口沿用说明规则同款文案） -->
          <div class="li-wstruct-addrow">
            <span class="li-wstruct-spacer"></span>
            <el-button size="small" text @click="addWorksetSetNote">+ 加说明文件</el-button>
          </div>
          <p v-for="(e, ei) in worksetSetNoteGateErrors" :key="`wsng-${ei}`" class="li-red-row-hint">{{ e }}</p>
        </section>

        <!-- ✚27 封面区（CE 阶段4，照已审图第 118–128 行）：一个条件卡（画法同成员
             作品区）——匹配集里哪件作品当封面；用户已设的封面不覆盖；命中多件时取
             成员顺序的第一件（区块右下灰注逐字） -->
        <section v-if="isWorksetFace" class="li-red-sec">
          <div class="li-red-zone-head">
            <span class="li-red-zone-title li-wstruct-zone-title">封面</span>
            <span class="li-wstruct-zonenote">匹配集里哪件作品当封面；已手动设置的封面不会被覆盖</span>
          </div>
          <CondxRowsEditor
            v-model:rows="worksetForm.coverRows"
            :occur-drift="noDrift"
            :extractions-json-mode="extractionsJsonMode"
            add-label="+ 加条件"
            :agg-mode="true"
            :ref-label-of="refRuleLabel"
            @edit-row="(r, no) => openWorkRowEdit(r, no, 'cover', 0)"
            @moved="(m) => onWorkRowsMoved('cover', 0, m)"
          />
          <p class="li-red-hint li-wstruct-note-end">命中多件时取集内成员顺序的第一件。</p>
          <p v-for="(e, ei) in worksetCoverGateErrors" :key="`wscg-${ei}`" class="li-red-row-hint">{{ e }}</p>
        </section>

        <!-- ✚28 父集标识区（CE 阶段4，照已审图第 130–150 行）：拼接行控件与「作品集
             标识」的手动拼接行完全一致（占位项下拉·删·浅色加号·字面输入〔框上标
             「字面」〕·删·「+ 加一项」）；拼出的值等于另一个集的值即成父子（区块右下
             灰注逐字） -->
        <section v-if="isWorksetFace" class="li-red-sec">
          <div class="li-red-zone-head">
            <span class="li-red-zone-title li-wstruct-zone-title">父集标识</span>
            <span class="li-wstruct-zonenote">这个集属于哪个集：拼出一个值，等于另一个集的值即成父子</span>
          </div>
          <div class="li-wstruct-idrow">
            <span class="li-wstruct-id-label">拼接：</span>
            <template v-for="(part, pi) in worksetForm.parent" :key="`wsparent-${pi}`">
              <span v-if="pi > 0" class="li-wstruct-id-plus">+</span>
              <el-select
                v-if="part.capture"
                :model-value="part.capture"
                size="small"
                class="li-wstruct-id-select"
                placeholder="选占位词"
                @update:model-value="setWorkIdentityPartKind(worksetForm.parent, pi, $event)"
              >
                <el-option v-for="c in worksetMemberCandidatesOf(worksetForm.memberRows)" :key="c" :label="`{${structureIdentityWordOf(c)}}`" :value="c" />
                <el-option label="固定文字" value="__literal__" />
              </el-select>
              <span v-else class="li-wstruct-id-lit">
                <span class="li-wstruct-id-lit-label">固定文字</span>
                <el-input v-model="part.literal" size="small" class="li-wstruct-id-literal" />
              </span>
              <el-button size="small" text type="danger" @click="removeWorkIdentityPart(worksetForm.parent, pi)">删</el-button>
            </template>
            <el-button size="small" text class="li-wstruct-id-add" @click="addWorkIdentityPart(worksetForm.parent, worksetMemberCandidatesOf(worksetForm.memberRows))">+ 加一项</el-button>
          </div>
          <p v-if="structureIdentityAdjacentHint(worksetForm.parent)" class="li-red-hint">{{ structureIdentityAdjacentHint(worksetForm.parent) }}</p>
          <p class="li-red-hint li-wstruct-note-end">只能匹配由规则创建的作品集，无法匹配手动创建的作品集</p>
          <p v-for="(e, ei) in worksetParentGateErrors" :key="`wspg-${ei}`" class="li-red-row-hint">{{ e }}</p>
        </section>

        <!-- ✚2 作品类型区（多文件结构性匹配独立成层方案·阶段8）：先选作品类型，
             按该类型的轨清单逐轨成卡（✚3）；类型清单不可用时给既有文案提示 -->
        <section v-if="isWorkFace" class="li-red-sec">
          <div class="li-wstruct-typerow">
            <span class="li-red-label">作品类型</span>
            <el-select
              v-model="workForm.workType"
              class="li-wstruct-type"
              placeholder="选择作品类型"
              @change="onWorkTypeChange"
            >
              <el-option
                v-for="t in workTypeOptions"
                :key="t.value"
                :label="`${t.label}（${t.value}）`"
                :value="t.value"
              />
            </el-select>
          </div>
          <p v-if="workSpec" class="li-red-hint">{{ aggAvailableTracksText(workSpec) }}</p>
          <p v-else class="li-red-error">作品类型清单不可用（查询失败或清单为空）——无法分配各类文件；可关闭弹窗稍后重试</p>
        </section>

        <!-- ✚3 资源轨区（✚17：区块标题与计数合并为一行）：该类型的轨逐轨成卡——
             留空轨=细条卡（「填匹配模式」展开）；已填轨=轨头（轨名+只读出现约束
             徽标）+ 行编辑器（CondxRowsEditor 既有行卡与「+ 加条件」）+ 标识拼接行
             （✚18）。行卡行号为轨内行号（图口径）；提取段行号引用按全规则先序展平
             （阶段1 行号口径延续） -->
        <section v-if="isWorkFace" class="li-red-sec">
          <div class="li-red-zone-head">
            <span class="li-red-zone-title li-wstruct-zone-title">作品包含的文件（{{ workForm.tracks.length }}）</span>
            <span class="li-wstruct-zonenote">每类文件填匹配条件；可选与否和能有几份由所选作品类型决定，留空的不参与这件作品</span>
          </div>
          <template v-for="(track, ti) in workForm.tracks" :key="track.role">
            <div v-if="!track.rows.length && !workTrackExpanded(track.role)" class="li-out-card li-wstruct-thin">
              <div class="li-condx-card-line">
                <span class="li-wstruct-track-name">{{ aggRoleLabel(track.role) }}</span>
                <span class="li-wstruct-bound">{{ workTrackBoundText(track) }}</span>
                <span class="li-red-hint">（留空——不参与这件作品）</span>
                <span class="li-wstruct-spacer"></span>
                <el-button size="small" text @click="expandWorkTrack(track.role)">填匹配条件</el-button>
              </div>
            </div>
            <div v-else class="li-wstruct-track">
              <div class="li-wstruct-track-head">
                <span class="li-wstruct-track-name">{{ aggRoleLabel(track.role) }}</span>
                <span class="li-wstruct-bound">{{ workTrackBoundText(track) }}</span>
                <span class="li-wstruct-spacer"></span>
              </div>
              <CondxRowsEditor
                v-model:rows="track.rows"
                :occur-drift="workTrackDriftSlice(ti)"
                :extractions-json-mode="extractionsJsonMode"
                add-label="+ 加条件"
                :agg-mode="true"
                :ref-label-of="refRuleLabel"
                @edit-row="(r, no) => openWorkRowEdit(r, no, 'track', ti)"
                @moved="(m) => onWorkRowsMoved('track', ti, m)"
              />
              <!-- ✚18 标识拼接行（决策17/19/21；按图改——占位项=下拉、字面项=框上
                   标「字面」的纯输入框）：占位项下拉候选=本卡匹配模式声明过的占位词
                   +{所在目录}，选「字面分隔」该项转纯字面输入框（HTML 行为注「选
                   「字面分隔」可填 _」）；图未画「已加项改类型」机制——字面项改回
                   占位=删后重加（最贴图最小机制）。项间加号、每项后「删」、行尾
                   「+ 加一项」；相邻占位项行下提示、不拦截 -->
              <div class="li-wstruct-idrow">
                <span class="li-wstruct-id-label">标识：</span>
                <template v-for="(part, pi) in track.identity" :key="`tpart-${ti}-${pi}`">
                  <span v-if="pi > 0" class="li-wstruct-id-plus">+</span>
                  <el-select
                    v-if="part.capture"
                    :model-value="part.capture"
                    size="small"
                    class="li-wstruct-id-select"
                    placeholder="选占位词"
                    @update:model-value="setWorkIdentityPartKind(track.identity, pi, $event)"
                  >
                    <el-option v-for="c in workIdentityCandidatesOf(track.rows)" :key="c" :label="`{${structureIdentityWordOf(c)}}`" :value="c" />
                    <el-option label="固定文字" value="__literal__" />
                  </el-select>
                  <span v-else class="li-wstruct-id-lit">
                    <span class="li-wstruct-id-lit-label">固定文字</span>
                    <el-input v-model="part.literal" size="small" class="li-wstruct-id-literal" />
                  </span>
                  <el-button size="small" text type="danger" @click="removeWorkIdentityPart(track.identity, pi)">删</el-button>
                </template>
                <el-button size="small" text class="li-wstruct-id-add" @click="addWorkIdentityPart(track.identity, workIdentityCandidatesOf(track.rows))">+ 加一项</el-button>
              </div>
              <p v-if="structureIdentityAdjacentHint(track.identity)" class="li-red-hint">{{ structureIdentityAdjacentHint(track.identity) }}</p>
            </div>
          </template>
          <!-- 图两行口径小字（逐字）：主文件轨名随所选类型动态代入括注 -->
          <p v-if="workSpec" class="li-red-hint">标识取自本类文件模板里的占位词，可加固定文字，也可写 {所在目录}；各类文件拼出的标识相等才归为同一件作品，{{ workMainRoleWord }}的标识值决定是哪件作品。拼不出标识的文件挂不上，保存时会提示。</p>
          <p v-if="workSpec" class="li-red-hint">下拉里是本类文件模板里出现过的占位词和 {所在目录}；点「+ 加一项」在末尾加一项，选「固定文字」可填 _ 这类字符。</p>
        </section>

        <!-- ✚24 说明文件区（说明规则页·CF 决策26/27，照已审图 structure-match-target-note
             实施）：说明文件只写在说明规则里——不占轨、不导入，正文作为主文件的一条
             声明；卡内三段=主文件/说明文件/对上条件（每段与「+ 加说明文件」的逐字文案
             以图源 SVG 坐标+DOM 文本核对）；说明项标识随决策26 整体退役（卡上没有
             标识拼接行）。说明规则没有「产出」区与「合成策略」区，保存闸错误清单落在
             本区尾部 -->
        <section v-if="isNoteFace" class="li-red-sec">
          <div class="li-red-zone-head">
            <span class="li-red-zone-title li-wstruct-zone-title">说明文件（{{ noteForm.notes.length }}）</span>
            <span class="li-wstruct-zonenote">不占用作品包含文件的名额、不导入；正文作为主文件的一条声明，送进所选的维度；可加多份</span>
          </div>
          <div v-for="(note, ni) in noteForm.notes" :key="`nnote-${ni}`" class="li-wstruct-track">
            <!-- 第一段：主文件（说明内容要落到哪个文件上） -->
            <div class="li-wstruct-subzone-head">
              <span class="li-wstruct-subzone-title">主文件</span>
              <span class="li-wstruct-zonenote">说明内容要落到哪个文件上：</span>
            </div>
            <CondxRowsEditor
              v-model:rows="note.targetRows"
              :occur-drift="workNoteDriftSlice(ni, 'target')"
              :extractions-json-mode="extractionsJsonMode"
              add-label="+ 加条件"
              :agg-mode="true"
              :ref-label-of="refRuleLabel"
              @edit-row="(r, no) => openWorkRowEdit(r, no, 'note', ni, 'target')"
              @moved="(m) => onWorkRowsMoved('note', ni, m, 'target')"
            />
            <!-- 第二段：说明文件（正文来源）＋内容去向 -->
            <div class="li-wstruct-subzone-head">
              <span class="li-wstruct-subzone-title">说明文件</span>
              <span class="li-wstruct-cell-label">内容用途：</span>
              <el-select v-model="note.content" multiple collapse-tags class="li-wstruct-dims">
                <el-option v-for="d in CONTENT_BINDING_DIMENSIONS" :key="d.value" :label="d.label" :value="d.value" />
              </el-select>
            </div>
            <CondxRowsEditor
              v-model:rows="note.sourceRows"
              :occur-drift="workNoteDriftSlice(ni, 'source')"
              :extractions-json-mode="extractionsJsonMode"
              add-label="+ 加条件"
              :agg-mode="true"
              :ref-label-of="refRuleLabel"
              @edit-row="(r, no) => openWorkRowEdit(r, no, 'note', ni, 'source')"
              @moved="(m) => onWorkRowsMoved('note', ni, m, 'source')"
            />
            <!-- 第三段：对上条件（两个文件怎样算配成一对）——每对两边各是一条拼接行
                 （✚18 同款控件复用：占位项下拉带位次、字面项框上标「字面」；多对之间
                 「且」，另「同一目录」可选项——CF 决策5） -->
            <div class="li-wstruct-subzone-head">
              <span class="li-wstruct-subzone-title">对上条件</span>
              <span class="li-wstruct-zonenote">两个文件怎样算配成一对；每对两边各拼出一个值，相等即对上：</span>
            </div>
            <div v-for="(pair, pi) in note.link.pairs" :key="`npair-${ni}-${pi}`" class="li-wstruct-linkpair">
              <div class="li-wstruct-idrow">
                <span class="li-wstruct-id-label">主文件的</span>
                <template v-for="(part, ti) in pair.target" :key="`nlt-${ni}-${pi}-${ti}`">
                  <span v-if="ti > 0" class="li-wstruct-id-plus">+</span>
                  <el-select
                    v-if="part.capture"
                    :model-value="noteLinkPartValue(part)"
                    size="small"
                    class="li-wstruct-id-select"
                    placeholder="选占位词"
                    @update:model-value="setNoteLinkPartKind(pair.target, ti, $event)"
                  >
                    <el-option v-for="o in noteLinkSideOptions(note.targetRows)" :key="o.value" :label="o.label" :value="o.value" />
                    <el-option label="固定文字" value="__literal__" />
                  </el-select>
                  <span v-else class="li-wstruct-id-lit">
                    <span class="li-wstruct-id-lit-label">固定文字</span>
                    <el-input v-model="part.literal" size="small" class="li-wstruct-id-literal" />
                  </span>
                  <el-button size="small" text type="danger" @click="removeNoteLinkPart(pair.target, ti)">删</el-button>
                </template>
                <el-button size="small" text class="li-wstruct-id-add" @click="addNoteLinkPart(pair.target, note.targetRows)">+ 加一项</el-button>
                <span class="li-wstruct-eq">等于</span>
                <span class="li-wstruct-id-label">说明文件的</span>
                <template v-for="(part, si) in pair.source" :key="`nls-${ni}-${pi}-${si}`">
                  <span v-if="si > 0" class="li-wstruct-id-plus">+</span>
                  <el-select
                    v-if="part.capture"
                    :model-value="noteLinkPartValue(part)"
                    size="small"
                    class="li-wstruct-id-select"
                    placeholder="选占位词"
                    @update:model-value="setNoteLinkPartKind(pair.source, si, $event)"
                  >
                    <el-option v-for="o in noteLinkSideOptions(note.sourceRows)" :key="o.value" :label="o.label" :value="o.value" />
                    <el-option label="固定文字" value="__literal__" />
                  </el-select>
                  <span v-else class="li-wstruct-id-lit">
                    <span class="li-wstruct-id-lit-label">固定文字</span>
                    <el-input v-model="part.literal" size="small" class="li-wstruct-id-literal" />
                  </span>
                  <el-button size="small" text type="danger" @click="removeNoteLinkPart(pair.source, si)">删</el-button>
                </template>
                <el-button size="small" text class="li-wstruct-id-add" @click="addNoteLinkPart(pair.source, note.sourceRows)">+ 加一项</el-button>
                <el-button v-if="note.link.pairs.length > 1" size="small" text type="danger" class="li-wstruct-pair-del" @click="removeNoteLinkPair(note, pi)">删对</el-button>
              </div>
              <p v-if="structureIdentityAdjacentHint(pair.target) || structureIdentityAdjacentHint(pair.source)" class="li-red-hint">{{ structureIdentityAdjacentHint(pair.target) || structureIdentityAdjacentHint(pair.source) }}</p>
              <p v-if="noteLinkPairLiteralOnlyHint(pair)" class="li-red-hint">{{ noteLinkPairLiteralOnlyHint(pair) }}</p>
            </div>
            <div class="li-wstruct-addrow">
              <el-checkbox v-model="note.link.sameDirectory">还要求两个文件在同一目录</el-checkbox>
              <span class="li-wstruct-spacer"></span>
              <el-button size="small" text @click="addNoteLinkPair(note)">+ 加一对</el-button>
            </div>
          </div>
          <div class="li-wstruct-addrow">
            <!-- 图两行口径小字（逐字）＋加按钮同行 -->
            <span class="li-red-hint">主文件是任何一个文件，不限于作品规则认出的作品；一个文件就是一件作品的资源也配得上。</span>
            <span class="li-wstruct-spacer"></span>
            <el-button size="small" text @click="addWorkNote">+ 加说明文件</el-button>
          </div>
          <!-- 保存闸门错误清单（CF 阶段3 前端第一道闸：镜像内核
               validateNoteStructure/validateNoteLink/validateNoteLinkSide 与收窄面——
               提取动作/合成策略/作品类型/轨/成员携带着即拒） -->
          <p v-for="(e, ei) in noteGateErrors" :key="`ng-${ei}`" class="li-red-row-hint">{{ e }}</p>
        </section>

        <!-- 产出区：提取元数据一产出（决策1/7——聚合成作品/元数据文件/作品集聚合
             三产出随旧聚合模型退役）；条目符号前缀已全数去除（BT 决策5）；结构
             规则页（✚6/✚17）产出区只剩提取元数据——区块标题与计数合并为一行，
             作品规则标注「成员文件的元数据（可选）」、作品集规则标注「成员作品的
             元数据（可选）」（决策12）；说明规则没有本区（决策25 收窄⑤——说明
             文件不从文件名提取元数据） -->
        <section v-if="!isNoteFace" class="li-red-sec">
          <!-- ✚17：结构规则页（work/workset）=合并单行标题；作品集页按 ✚17 图审只写
               「产出」、计数下沉到两张子卡片各卡自计（✚25）；元数据页同步合并
               「产出（N）」（决策15 三类规则页一致），保留提取段 JSON 高级模式开关 -->
          <div v-if="isWorkFace || isWorksetFace" class="li-red-zone-head">
            <span class="li-red-zone-title">产出<span v-if="!isWorksetFace">（{{ extractionRows.length }}）</span></span>
          </div>
          <div v-else class="li-red-sec-head">
            <h4 class="li-red-sec-title">产出（{{ extractionRows.length }}）</h4>
            <el-button size="small" text @click="toggleExtractionsJson">
              {{ extractionsJsonMode ? '切回结构化编辑' : '高级（JSON）' }}
            </el-button>
          </div>
          <p v-if="isMetaFace" class="li-red-hint">
            元数据只在这里产生：把匹配条件里某个占位词捕获的值「赋给维度」才是识别——匹配命中而产出没有赋值行时，不产出任何元数据
          </p>

          <template v-if="isWorkFace || isWorksetFace || !extractionsJsonMode">
            <!-- 子卡①（✚17 既有产出内容原样）：作品集页＝「成员作品的元数据（N）」
                 （给集里的每件作品、从成员条件行的占位词取值）——与子卡②各卡自计，
                 卡头带计数与「+ 提取元数据」；其余面（work/meta）无子卡外形、按钮与
                 小字仍在清单尾部（既有行为不变） -->
            <div class="li-out-list" :class="{ 'li-wstruct-subcard': isWorksetFace }">
              <div v-if="isWorksetFace" class="li-wstruct-subcard-head">
                <span class="li-wstruct-subcard-title">成员作品的元数据（{{ extractionRows.length }}）</span>
                <span class="li-wstruct-zonenote">给集里的每件作品；从成员条件行的占位词取值</span>
                <span class="li-wstruct-spacer"></span>
                <el-button size="small" text @click="addExtractionRow">+ 提取元数据</el-button>
              </div>
            <!-- 提取元数据汇总卡（D 帧3「提取元数据（2）：作者←{作者} 标题←{标题}」） -->
            <div v-if="extractionRows.length" class="li-out-card li-red-metadata-card">
              <div class="li-condx-card-line">
                <span class="li-condx-card-tpl" :title="extractionSummaryText">提取元数据（{{ extractionRows.length }}）：{{ extractionSummaryText }}</span>
              </div>
            </div>
            <template v-for="(row, i) in extractionRows" :key="i">
              <!-- 「来自供给方规则」分组头：置于首个供给方捕获行之前，转写提示
                   小字常驻（与镜像缺失 ⚠ 联动） -->
              <div v-if="isFirstRefCaptureRow(i)" class="li-red-ref-group">
                <div class="li-red-ref-group-title">── 来自被引用的目录规则 ──</div>
                <p class="li-red-ref-group-hint">每条「被引用规则的捕获值」提取行，取一条被引用目录规则（本规则目录行「引用目录规则」条件所引）一行声明的捕获值；被引用规则有多行形态时须逐行各接一条，未接的形态取不到值</p>
              </div>
              <!-- 产出卡（总览）：摘要行恒定一行高（维度 ← 来源摘要+角色/仅序列
                   成员小缀，纯函数派生）；〔编辑〕展开本行完整编辑器——行级校验
                   不过的行恒展开（保存闸门呈现不因收起而不可见） -->
              <div class="li-out-card" :class="{ 'is-invalid': !!extractionRowHint(row) }">
                <div class="li-condx-card-line">
                  <span class="li-condx-card-tpl" :title="outCardText(row)">{{ outCardText(row) }}</span>
                  <span
                    v-if="extractionDriftWarn(row) || refCaptureMirrorWarn(row, i)"
                    class="li-condx-card-flag is-warn"
                    :title="extractionDriftWarn(row) || refCaptureMirrorWarn(row, i)"
                  >⚠</span>
                  <el-button size="small" text @click="toggleOutOpen(i)">[编辑]</el-button>
                </div>
                <div v-if="outIsOpen(i)" class="li-out-editor">
                <div class="li-red-ex-main">
                <el-select v-model="row.dimension" size="small" placeholder="维度" class="li-red-ex-dim">
                  <el-option v-for="d in dimOptionsOf(row)" :key="d.value" :label="d.label" :value="d.value" />
                </el-select>
                <span class="li-red-arrow">←</span>
                <!-- 结构规则面（决策22·第九版）：选卡再选占位词——来源恒占位词
                    （无来源下拉、不列占位词以外的来源、无 when/仅序列勾选）；
                     卡=轨卡（角色值）/说明卡（名称）/成员条件卡（组序），占位词
                     候选=所选卡匹配模式声明面内的 {词} -->
                <template v-if="isWorkFace || isWorksetFace">
                  <el-select
                    :model-value="structureCardKeyOf(row)"
                    size="small"
                    placeholder="取值来源"
                    class="li-red-ex-from"
                    @update:model-value="setRowStructureCard(row, $event)"
                  >
                    <el-option v-for="c in structureExtractionCards" :key="c.value" :label="c.label" :value="c.value" />
                  </el-select>
                  <el-select
                    :model-value="row.captureName"
                    size="small"
                    :disabled="!row.cardKind"
                    placeholder="占位词（只列所选区域声明过的 {词}）"
                    class="li-red-ex-capture"
                    @update:model-value="row.captureName = $event"
                  >
                    <el-option v-for="c in cardCaptureOptions(row)" :key="c.value" :label="c.label" :value="c.value" />
                  </el-select>
                </template>
                <template v-else>
                  <el-select v-model="row.from" size="small" placeholder="来源" class="li-red-ex-from">
                    <el-option v-for="f in FROM_OPTIONS" :key="f.value" :label="f.label" :value="f.value" />
                  </el-select>
                  <el-select
                    v-if="row.from === 'scan'"
                    v-model="row.scanScope"
                    size="small"
                    placeholder="扫描范围"
                    class="li-red-ex-scan"
                  >
                    <el-option v-for="s in SCAN_SCOPE_OPTIONS" :key="s.value" :label="s.label" :value="s.value" />
                  </el-select>
                  <el-select
                    v-if="row.from === 'capture'"
                    :model-value="`${row.captureRow}/${row.captureName}`"
                    size="small"
                    placeholder="占位词（只列匹配条件声明过的 行N·{词}）"
                    class="li-red-ex-capture"
                    @update:model-value="setRowCapture(row, $event)"
                  >
                    <el-option
                      v-for="c in captureList"
                      :key="`${c.row}/${c.group}`"
                      :label="`第 ${c.row} 行 · {${c.word}}`"
                      :value="`${c.row}/${c.group}`"
                    />
                  </el-select>
                  <el-select
                    v-else-if="row.from === 'refCapture'"
                    :model-value="`${row.refRule}/${row.captureRow}/${row.captureName}`"
                    size="small"
                    placeholder="被引用规则·占位词"
                    class="li-red-ex-capture"
                    @update:model-value="setRowRefCapture(row, $event)"
                  >
                    <el-option-group
                      v-for="g in refCaptureGroups"
                      :key="`${g.ruleId}/${g.index}`"
                      :label="`${g.label}（被引用规则 ${g.index}）`"
                    >
                      <el-option
                        v-for="c in g.captures"
                        :key="`${g.ruleId}/${c.row}/${c.group}`"
                        :label="`${g.label} · 第 ${c.row} 行 · {${c.word}}`"
                        :value="`${g.ruleId}/${c.row}/${c.group}`"
                      />
                    </el-option-group>
                    <!-- 失效占位词残影选项（剧本三·帧1）：仅供行上呈现，不可重选 -->
                    <el-option
                      v-for="o in refCaptureStaleOptions"
                      :key="`stale-${o.value}`"
                      :label="o.label"
                      :value="o.value"
                      disabled
                    />
                  </el-select>
                  <el-input
                    v-else-if="row.from === 'constant' || row.from === 'adjudication'"
                    v-model="row.constant"
                    size="small"
                    placeholder="固定文本"
                    class="li-red-ex-const"
                  />
                </template>
                <el-button size="small" text type="danger" @click="removeExtractionRow(i)">删行</el-button>
              </div>
              <div class="li-red-ex-sub">
                <template v-if="!isWorkFace && !isWorksetFace && row.from === 'scan'">
                  <span class="li-red-scan-note">
                    库内比对=扫描候选片段（括号内/分隔符切分/整段），与库内{{ scanDimLabel(row.dimension) }}已有值精确比对，查不到不填；
                    标签全收，作者歧义不填
                  </span>
                </template>
                <span v-if="!isWorkFace && !isWorksetFace && row.from !== 'scan' && row.from !== 'constant' && row.from !== 'adjudication'" class="li-red-strip-note">
                  剥壳由固定文字的括号模板承载：首组内名（[{标签}]{任意}）即目录名带多组括号时取第一组括号内的名、其余吞掉
                </span>
                <el-input v-model="row.roleName" size="small" placeholder="角色名（可空）" class="li-red-ex-role" />
                <label v-if="!isWorkFace && !isWorksetFace && row.from !== 'scan'" class="li-red-cond">
                  <input v-model="row.seqOnly" type="checkbox">
                  <span>仅序列成员产出</span>
                </label>
                <span v-if="!isWorkFace && !isWorksetFace && extractionRowHasOtherConds(row) && row.from !== 'scan'" class="li-red-other">含其他手写条件（高级 JSON 模式可编辑）</span>
              </div>
              <p v-if="extractionRowHint(row)" class="li-red-row-hint">{{ extractionRowHint(row) }}</p>
              <!-- 位次漂移提示（提取面）：capture 引用受影响组名、或 when 条件
                   （含组合接线限定名）文本命中受影响组名时报出 -->
              <p v-if="extractionDriftWarn(row)" class="li-red-mirror-warn">{{ extractionDriftWarn(row) }}</p>
              <!-- 镜像缺失提示（D）：成员多行声明同组词而本行只接线部分行 -->
              <p v-if="refCaptureMirrorWarn(row, i)" class="li-red-mirror-warn">{{ refCaptureMirrorWarn(row, i) }}</p>
                </div>
              </div>
            </template>
              <el-button v-if="!isWorksetFace" size="small" text @click="addExtractionRow">+ 提取元数据</el-button>
              <span v-if="isWorkFace" class="li-red-hint">成员文件的元数据（可选）</span>
            </div>

            <!-- 子卡②「集的元数据（N）」（✚25，作品集页专属）：给这个集自己——本批
                 只有简介一项；维度固定「简介」（description，表单不承载），下拉只列
                 占位词（来源只允许占位词），候选项＝成员条件里声明过的占位词 -->
            <div v-if="isWorksetFace" class="li-wstruct-subcard">
              <div class="li-wstruct-subcard-head">
                <span class="li-wstruct-subcard-title">集的元数据（{{ worksetForm.setMetadata.length }}）</span>
                <span class="li-wstruct-zonenote">作品集的元数据</span>
                <span class="li-wstruct-spacer"></span>
                <el-button size="small" text @click="addWorksetSetMetadata">+ 提取元数据</el-button>
              </div>
              <div v-for="(item, mi) in worksetForm.setMetadata" :key="`wsmeta-${mi}`" class="li-wstruct-setmeta-row">
                <span class="li-wstruct-setmeta-dim">{{ WORKSET_SET_METADATA_DIMENSION_LABEL }}</span>
                <span class="li-red-arrow">←</span>
                <el-select
                  :model-value="item.capture"
                  size="small"
                  class="li-wstruct-id-select"
                  placeholder="选占位词"
                  @update:model-value="item.capture = $event"
                >
                  <el-option v-for="c in worksetMemberCandidatesOf(worksetForm.memberRows)" :key="c" :label="`{${structureIdentityWordOf(c)}}`" :value="c" />
                </el-select>
                <el-button size="small" text type="danger" @click="removeWorksetSetMetadata(mi)">删行</el-button>
              </div>
              <p v-for="(e, ei) in worksetSetMetadataGateErrors" :key="`wsmg-${ei}`" class="li-red-row-hint">{{ e }}</p>
            </div>
          </template>

          <template v-else-if="isMetaFace">
            <el-input
              v-model="extractionsText"
              type="textarea"
              :autosize="{ minRows: 6, maxRows: 16 }"
              class="li-red-json-area"
              spellcheck="false"
            />
            <p v-if="extractionsError" class="li-red-error">提取动作 extractions JSON：{{ extractionsError }}</p>
            <p class="li-red-hint">JSON 数组（dimension / from / captureName / constant / roleName / when 条件表达式）</p>
          </template>

          <!-- 结构保存闸门错误清单（阶段8/9 前端第一道闸：作品=必含轨留空/参与的轨
               标识为空等；作品集=成员条件非空/归集依据三选一/占位词声明面等——
               保存与预览共用同一清单，不过闸门不保存） -->
          <template v-if="isWorkFace">
            <p v-for="(e, ei) in workGateErrors" :key="`wg-${ei}`" class="li-red-row-hint">{{ e }}</p>
          </template>
          <template v-if="isWorksetFace">
            <p v-for="(e, ei) in worksetBaseGateErrors" :key="`wsg-${ei}`" class="li-red-row-hint">{{ e }}</p>
          </template>
        </section>

        <!-- 合成策略（随旧表单随迁）：角色绑定 + 维度策略（提取元数据产出在场即相关，
             聚合并存已放开——决策10）；说明规则没有本区（决策25 收窄⑤——正文整段
             进一个维度，没有多来源需要合成） -->
        <section v-if="!isNoteFace" class="li-red-sec">
          <div class="li-red-sec-head">
            <h4 class="li-red-sec-title">合成策略<span class="li-red-sec-note">该规则产出声明的合成方式</span></h4>
          </div>
          <div class="li-red-synth-head">
            <span>角色绑定（来自该来源的声明一律附加角色）</span>
            <el-button size="small" text @click="roleRows.push({ source: 'filename', roleName: '' })">加一行</el-button>
          </div>
          <div v-for="(role, i) in roleRows" :key="`role${i}`" class="li-red-inline-row">
            <el-select v-model="role.source" size="small" placeholder="来源" class="li-red-inline-select">
              <el-option v-for="s in SOURCE_KIND_OPTIONS" :key="s.value" :label="s.label" :value="s.value" />
            </el-select>
            <el-input v-model="role.roleName" size="small" placeholder="角色名（如 原画）" class="li-red-inline-input" />
            <el-button size="small" text type="danger" @click="roleRows.splice(i, 1)">删</el-button>
          </div>
          <div class="li-red-synth-head">
            <span>维度策略（同维度多来源候选的合成方式）</span>
            <el-button size="small" text @click="dimRows.push({ dimension: 'title', strategy: 'union' })">加一行</el-button>
          </div>
          <div v-for="(dim, i) in dimRows" :key="`dim${i}`" class="li-red-inline-row">
            <el-select v-model="dim.dimension" size="small" placeholder="维度" class="li-red-inline-select">
              <el-option v-for="d in DIMENSION_OPTIONS" :key="d.value" :label="d.label" :value="d.value" />
            </el-select>
            <el-select v-model="dim.strategy" size="small" placeholder="策略" class="li-red-inline-select">
              <el-option v-for="s in STRATEGY_OPTIONS" :key="s.value" :label="s.label" :value="s.value" />
            </el-select>
            <el-button size="small" text type="danger" @click="dimRows.splice(i, 1)">删</el-button>
          </div>
        </section>

        <!-- 条件编辑弹窗（卡片总览的逐条件编辑入口）：常驻挂载、开关纯由 state
             控制（先挂载后开窗，保证壳组件 @open 高度测量正常触发）；草稿〔确定〕
             经 confirm 就地回写行对象（negated/condition——行对象身份不变，行号
             引用与换位链不受影响；行级校验红字在场时弹窗内拦住不回写）、〔取消〕
             新增态移除开窗时追加的空行；occurDrift 下传供相等值校验的对方行漂移
             提示（本行模板漂移在弹窗内就地 diff）；refScopeCandidates 下传作用域
             附件的供给方候选（纯目录规则清单，剧本2 帧2/帧3） -->
        <CondxRowEditDialog
          v-model:state="condxRowDialogState"
          :row="condxRowEditTarget"
          :no="condxRowEditNo"
          :mode="condxRowEditMode"
          :root-rows="condxRowEditRootRows ?? condxRows"
          :occur-drift="condxRowEditOccurDrift"
          :ref-scope-candidates="refScopeCandidates"
          :track-draft="editingCandidateMember"
          @confirm="onCondxRowEditConfirm"
          @cancel="onCondxRowEditCancel"
          @draft-change="candidateConditionDraft = $event"
        >
          <template v-if="editingCandidateMember" #candidate-card>
            <slot name="candidate-card" :nested="true" />
          </template>
        </CondxRowEditDialog>

        <!-- ✚13「改标识」弹窗、「各轨从哪里取」来源表与三张旧配套弹窗已废（第八版：
             决策19——标识挪到每轨/每说明项，✚18 拼接行直接在卡上编辑；决策1/7——
             聚合成作品、分组声明、元数据文件三张弹窗随旧聚合模型与分组区退役，
             元数据文件弹窗文件删除） -->
      </template>

      <!-- ================= 入口②：集规则调整（SetRulePanel「调整规则」，剧本E 语义随迁） ================= -->
      <template v-else-if="suggestion">
        <!-- 上半「识别规则」：草稿识别形态（只读呈现——保存走 saveWorkSetRuleAdjust，形态由指派重推导） -->
        <section class="li-red-sec">
          <div class="li-red-sec-head">
            <h4 class="li-red-sec-title">识别规则<span class="li-red-sec-note">草稿识别形态（只读）</span></h4>
          </div>
          <p class="li-red-summary">{{ suggestion.shape || '（推导未成，无共同形态）' }}</p>
          <p v-if="suggestion.failed" class="li-red-error">{{ suggestion.failReason }}</p>
          <p v-if="suggestion.summary" class="li-red-hint">{{ suggestion.summary }}</p>
          <div v-if="suggestion.mappings && suggestion.mappings.length" class="li-red-maps">
            <div v-for="(m, i) in suggestion.mappings" :key="i" class="li-red-map">
              <span class="li-red-map-dim">{{ dimLabel(m.dimension) }}</span>
              <span class="li-red-arrow">←</span>
              <span class="li-red-map-from">{{ m.from }}</span>
            </div>
          </div>
          <div v-if="suggestion.rules && suggestion.rules.length" class="li-red-drafts">
            <p v-for="r in suggestion.rules" :key="r.id" class="li-red-draft">
              <span class="li-red-draft-id">{{ r.id }}</span>
              <span class="li-red-draft-desc">{{ r.description }}</span>
            </p>
          </div>
        </section>

        <!-- 下半「提取规则」：线索逐项指派行（剧本E 全部语义：三族来源 / 默认跟随 /
             目录段多段连续组合 / 互斥行级提示） -->
        <section class="li-red-sec">
          <div class="li-red-sec-head">
            <h4 class="li-red-sec-title">提取规则<span class="li-red-sec-note">线索逐项指派 · 保存即生效</span></h4>
          </div>
          <p class="li-red-hint">
            每条线索指派到维度/作品集名/逐件可变/限定目录名/不用之一；作品集名默认跟随识别形态（序列形态识别=「序列」行的公共部分、
            目录名形态识别=目录标题段）；作品集名可勾选连续多段组合——文件名段与目录段同语义
            （目录段组合同样须连续、段间原文保留）；末段序号默认已指派。
          </p>
          <div class="li-red-clue-table">
            <div v-for="c in suggestion.clues || []" :key="c.ref" class="li-red-clue-row">
              <span class="li-red-clue-label" :title="c.ref">{{ c.label }}</span>
              <span class="li-red-clue-value" :title="c.value">{{ clueValueText(c) }}</span>
              <select v-model="assignMap[c.ref]" class="li-red-clue-select" @change="onAssignChange(c.ref)">
                <option v-for="opt in destOptionsOf(c)" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
              </select>
              <span v-if="clueRowHint(c)" class="li-red-clue-hint">{{ clueRowHint(c) }}</span>
            </div>
          </div>
          <label class="li-red-cond">
            <input v-model="memberOnly" type="checkbox">
            <span>仅序列成员产出</span>
          </label>
        </section>
      </template>
    </div>

      <slot v-if="!editingCandidateMember" name="candidate-card" :nested="false" />
    </div>

    <template #footer>
      <div class="li-red-footer">
        <!-- 命中预览结果卡（E 件·剧本三帧2）：命中数/样例至多 3 条/口径小字；
             [×] 关闭后可改表单重试，呈现与表单互不干扰 -->
        <div v-if="mode === 'rule' && previewResult" class="li-red-preview-card">
          <div class="li-red-preview-head">
            <span class="li-red-preview-title">预览结果</span>
            <el-button size="small" text class="li-red-preview-close" @click="closePreview">×</el-button>
          </div>
          <p class="li-red-preview-stat">命中 {{ previewResult.hitCount }} / 全库 {{ previewResult.hitTotal }} 个文件</p>
          <div class="li-red-preview-samples">
            <p class="li-red-preview-samples-label">样例：</p>
            <p v-for="(s, i) in previewResult.samples" :key="i" class="li-red-preview-sample">{{ previewSampleLine(s) }}</p>
          </div>
          <p class="li-red-preview-note">按最近一次识别的文件清单与现行规则档案（含本条草稿）计算；保存后全量识别结果与此一致</p>
        </div>
        <span v-if="saveError" class="li-red-save-error" :title="saveError">{{ saveError }}</span>
        <span class="li-red-footer-actions">
          <!-- 预览命中（E 件·剧本三帧1/帧3）：置于保存/取消旁、按钮触发不随表单
               实时联动；等待态「预览中…」不可再点；无会话/无识别快照禁用态+下方小字 -->
          <el-button
            v-if="mode === 'rule'"
            size="small"
            :disabled="!previewEnabled || previewing"
            @click="preview"
          >
            {{ previewButtonLabel }}
          </el-button>
          <el-button v-if="mode === 'setAdjust'" size="small" @click="resetAssignDefaults">还原默认指派</el-button>
          <el-button :disabled="saving" @click="cancel">取消</el-button>
          <el-button type="primary" :loading="saving" @click="save">
            保存规则
          </el-button>
        </span>
        <span v-if="mode === 'rule' && previewError" class="li-red-preview-error" :title="previewError">{{ previewError }}</span>
        <p v-if="mode === 'rule' && !previewEnabled" class="li-red-preview-unavailable">
          预览需要最近一次识别的文件清单——请先在解析视图执行识别
        </p>
      </div>
    </template>
  </AutoHeightDialog>
</template>

<script setup lang="ts">
// 两段式规则编辑弹窗（剧本F）：主程序全局注册的 AutoHeightDialog 壳（内容随窗口
// 高度封顶内滚，EntryConfirmDialog 先例——无需 import）。所有规则编辑处共用本
// 组件，两入口挂载、按 mode 分形：
//   ① rule（SubpageRules「编辑/新建」）——四类别一面（多文件结构性匹配独立成
//      层方案·阶段9；✚21 决策25）：顶部类别选择（✚1：元数据/作品/作品集/说明
//      四选一）决定下方编辑面。元数据规则=匹配区（条件行，✚17 合并计数标题）+
//      提取元数据产出+合成策略；作品规则=结构编辑面（阶段8：类型区/资源轨卡
//      〔逐轨标识拼接行 ✚18〕；说明文件区随决策25 迁出作品面）；作品集规则=
//      成员作品区（主文件条件行）+作品集标识卡（✚19 按什么归成一集三选一：序
//      列群键/所属目录/手动拼接——手动拼接复用 ✚18 同一拼接行控件；✚20 选序
//      列群键时另出「成套范围」二选一〔同目录内成套=缺省／跨目录成套——决策
//      24〕）+集名卡（占位词组合选择器，可空走兜底）+ CE 四区（方案「作品集规则
//      产出站点侧元数据」阶段4，图 structure-match-target-workset 第 87–174 行：
//      说明文件区 ✚26 可多份、封面 ✚27、父集标识 ✚28；产出卡内两张子卡片各卡
//      自计——成员作品的元数据〔✚17 既有〕与集的元数据〔✚25，维度固定简介〕）；
//      说明规则=说明文件区（✚24，
//      CF 决策26/27——卡内三段=主文件/说明文件/对上条件，没有「产出」区与「合成
//      策略」区，也没有标识拼接行〔决策26〕）。
//      旧聚合模型随决策1/7 退役：分组区（✚16）与聚合成作品/元数据文件/作品集
//      聚合三产出卡、三张配套弹窗（聚合成作品/分组声明/元数据文件）全部移除、
//      零引用。保存校验=ruleFormModel 纯函数闸门（work/workset/note 结构闸门
//      镜像内核校验，note 面另镜像收窄的提取动作/合成策略拒收；元数据=
//      条件行/提取行校验），载入校验在插件 Go 侧。
//   ② setAdjust（SetRulePanel「调整规则」）：上半=草稿识别形态（只读呈现），
//      下半=指派行——剧本E 全部语义随迁：线索三族（序列 seqKey/目录段/文件名段）
//      作为来源选项、默认指派预填、目录段多段连续勾选、互斥校验「一个维度只能有
//      一个来源」「目录段组合须为连续段」行级提示、单选目的地互斥挤占、还原默认
//      指派。保存载荷经 emit 交父组件走既有 saveWorkSetRuleAdjust RPC。
// 校验不过（组引用/维度来源唯一/JSON 解析）行级就地标红、弹窗不关；JSON 高级
// 模式解析错就地显示位置不丢输入；取消不保存（destroy-on-close，再开回上次保
// 存态——打开时从 props 重新取值）。
// 目录层级表达与作用域附件（BK·剧本1/剧本2）：条件行目标三分（文件名/目录名/
// 序列）；目录行模板可多段（段间「/」=下一级、「//」=之下任意层、「/{N}」=隔 N
// 级——层级表达属目录行，file/seq 模板含「/」拒绝）；目录行附加条件可挂作用域
// 附件（refScope）：供给方规则选择（只列纯目录规则）+层距三选（0=任意深度、
// 1=紧邻、N≥2 显式隔 N 级）；提取来源「供给方捕获」＝供给方规则·占位词（候选
// =本规则目录行 refScope 供给方，按供给方序分组）。规则级 refs 已退役——引用
// 行卡与组合类别随之消亡，编辑面回三分。
import { ref, computed, watch } from 'vue'
import CondxRowEditDialog from './CondxRowEditDialog.vue'
import CondxRowsEditor from './CondxRowsEditor.vue'
import {
  DIMENSION_OPTIONS,
  FROM_OPTIONS,
  REFSCOPE_LIBRARY_ROOT,
  SCAN_DIMENSIONS,
  SCAN_SCOPE_OPTIONS,
  SOURCE_KIND_OPTIONS,
  STRATEGY_OPTIONS,
  NEW_EXTRACTIONS_SAMPLE,
  cloneJSON,
  checkRequiredConjunct,
  buildWhenWithSeqAtom,
  buildWhenWithoutSeqAtom,
  hasOtherConds,
  condxFlatRows,
  condxRowsSummary,
  condxRowAllPlaceholders,
  condxOccurDrift,
  condxRowsError,
  condxFileRowInlineExtError,
  condxRefScopeProviders,
  condxRowsAllDirTarget,
  condxCaptures,
  structureExtractionCaptureOptions,
  condxNormalizeRows,
  condxRemoveRow,
  condxFindRowList,
  condxGroupWordOf,
  condxMoveRemapRefs,
  extractionCardView,
  aggTypeOptions,
  aggTypeSpecOf,
  aggAvailableTracksText,
  aggRoleLabel,
  aggIdentityWordOf,
  RULE_CATEGORY_OPTIONS,
  STRUCTURE_IDENTITY_DIRECTORY_CAPTURE,
  CONTENT_BINDING_DIMENSIONS,
  structureTrackBoundText,
  structureIdentityWordOf,
  structureIdentityAdjacentHint,
  WORKSET_GROUPING_OPTIONS,
  WORKSET_SCOPE_OPTIONS,
  WORKSET_SET_METADATA_DIMENSION_LABEL,
  workStructureFormOf,
  workStructureSkeletonOf,
  workStructureToSave,
  workStructureFormErrors,
  worksetStructureFormOf,
  worksetStructureToSave,
  worksetStructureFormErrors,
  worksetSetNoteBlank,
  worksetGroupingValueOf,
  noteStructureFormOf,
  noteStructureToSave,
  noteStructureFormErrors,
  structureRowCaptureCountsOf,
  noteLinkPairLiteralOnlyHint,
  type CondxRowForm,
  type CondxRowNoMap,
  type CondxCaptureDecl,
  type CondxOccEntry,
  type ExtractionActionJSON,
  type ExtractionCardRefJSON,
  type AggTypeSpec,
  type WorkStructureForm,
  type WorkStructureInput,
  type WorkStructureSave,
  type WorksetStructureForm,
  type WorksetStructureInput,
  type WorksetStructureSave,
  type NoteStructureForm,
  type NoteStructureInput,
  type NoteStructureSave,
  type NoteLinkPartForm,
  type StructureIdentityPartForm,
  type StructureTrackForm
} from './ruleFormModel'

// —— 入口载荷形态（父组件组装的普通对象） ——

// 档案规则条目最小投影（作用域附件通路：供给方候选过滤与供给方占位词声明取值
// 用——SubpageRules 把完整规则列表经 allRules prop 传入）。
interface RuleArchiveItem {
  id: string
  description: string
  enabled?: boolean
  category?: string
  conditions?: unknown
  extractions?: unknown
}

// rule 模式初始档案条目（SubpageRules 的 RuleEntryView 投影；conditions 为
// v4 条件行列表——元数据档案条目唯一条件载体；category/structure 为四类别与
// 结构声明（work/workset/note——阶段9 起透传装载；决策25 增 note）。旧聚合模型
// 键（identity / aggregate / metadataFile / workSetAggregation）已随决策7 退役：
// 内核载入读到即整条跳过（列入「载入失败」），本弹窗不再读取这些键。

interface RuleInput {
  id: string
  description: string
  source: string
  enabled: boolean
  isNew: boolean
  category?: string
  // structure 为作品/作品集规则的结构声明（v6 档案键；阶段9 起 SubpageRules 透传
  // 本键——work=workType/tracks/notes、workset=members/grouping/name 与 CE 四区
  // setMetadata/setNotes/cover/parent 两形态按 category 分流装载）
  structure?: WorkStructureInput | WorksetStructureInput | null
  conditions?: unknown
  extractions: unknown
  synthesis?: { dimPolicies?: { dimension: string; strategy: string }[] | null; roles?: { source: string; roleName: string }[] | null }
}

// setAdjust 模式的集规则草稿（SetRulePanel 的 SetRuleSuggestion 结构投影）。
interface ClueView {
  ref: string
  kind: string
  label: string
  value: string
  ordinal?: number
}

interface SuggestionInput {
  setName?: string
  shape?: string
  summary?: string
  mappings?: { dimension: string; from: string }[]
  rules?: { id: string; description: string; pattern?: string }[]
  failed?: boolean
  failReason?: string
  clues?: ClueView[]
  defaultCollectionSegRefs?: string[]
  defaultVariableSegRefs?: string[]
  defaultSeqSegRef?: string
  defaultMemberOnly?: boolean
  defaultAuthorClueRef?: string
}

const props = defineProps<{
  state: boolean
  mode: 'rule' | 'setAdjust'
  rule?: RuleInput | null
  suggestion?: SuggestionInput | null
  initialAssigns?: Record<string, string>
  initialMemberOnly?: boolean
  // 档案全量规则列表（作用域附件通路：供给方候选与供给方占位词声明的数据源，
  // SubpageRules 传入）
  allRules?: RuleArchiveItem[] | null
  // 资源类型注册表投影（✚2 作品类型的类型清单：内置类型+插件自定义类型，
  // SubpageRules 自规则管理视图透传；缺席=类型步不可用）
  aggTypes?: AggTypeSpec[] | null
  // 父组件回填的保存失败文案（后端构造期校验拒绝等）：弹窗内呈现、不关窗
  saveError?: string
  saving?: boolean
  // —— 命中预览（E 件·剧本三）：父组件持有的预览通路状态 ——
  // previewAvailable 预览可用性（父组件按库根会话在场性与识别快照态判定，
  // false＝按钮禁用态+按钮行下方说明小字；打开弹窗时即已可判定帧3）；
  // previewing 等待态（按钮文案转「预览中…」不可再点）；previewResult 预览
  // 应答（null＝不显示结果卡）；previewError 失败文案（后端同源降级文案等）。
  previewAvailable?: boolean
  previewing?: boolean
  previewResult?: RulePreviewView | null
  previewError?: string
  candidateMode?: boolean
}>()

// rule 模式保存载荷（完整规则条目 JSON——父组件原样进 saveRule；conditions
// 为元数据类别的 v4 条件行；category/structure 为三类别与结构声明——结构规则
// 不落 conditions（内核 prepareRuleEntryJSON 拒收），旧聚合产出键
//（identity/aggregate/metadataFile/workSetAggregation）随决策7 退役、保存载荷
// 恒不产出这些键（内核读到即整条拒收）。
interface RuleSavePayload {
  id: string
  description: string
  source: string
  enabled: boolean
  category?: string
  // structure 为结构声明落档位（work=workType/tracks/notes；workset=members/
  // grouping/name 与 CE 四区 setMetadata/setNotes/cover/parent——键序与内核
  // ruleEntryJSON 同序）；元数据规则不落本键
  structure?: WorkStructureSave | WorksetStructureSave
  // conditions 为元数据类别的 v4 条件行（结构规则=结构声明取代，不落本键）
  conditions?: unknown
  extractions: unknown
  synthesis: { dimPolicies: { dimension: string; strategy: string }[]; roles: { source: string; roleName: string }[] }
}

// setAdjust 模式保存载荷（指派结果——父组件换算为 saveWorkSetRuleAdjust 载荷）。
interface SetAdjustSavePayload {
  assigns: Record<string, string>
  memberOnly: boolean
}

// previewRule 应答的命中样例（rulesPreviewSample 形态）：文件名+所在目录+该草稿
// 规则产出的声明；result 缺省＝纯门组合退化形态——仅文件名+目录。
interface RulePreviewSampleView {
  fileName: string
  dirRelKey?: string
  result?: string
}

// previewRule 应答的命中预览（rulesPreviewResult 形态）：命中数/求值面文件总数/
// 样例（至多 3 条，父组件回填、结果卡呈现）。
interface RulePreviewView {
  hitCount: number
  hitTotal: number
  samples: RulePreviewSampleView[]
}

const emit = defineEmits<{
  (e: 'update:state', value: boolean): void
  (e: 'save', payload: RuleSavePayload | SetAdjustSavePayload): void
  // 命中预览请求（payload 由与保存同一条草稿构造路径产出）与结果卡 [×] 关闭
  (e: 'preview', payload: RuleSavePayload): void
  (e: 'preview-close'): void
  (e: 'dirty-change', dirty: boolean): void
  (e: 'candidate-draft', payload: string | null, nested: boolean, started: boolean): void
}>()

const visible = computed({
  get: (): boolean => props.state,
  set: (value: boolean) => emit('update:state', value)
})

const sourceLabels: Record<string, string> = {
  builtin: '内置',
  manual: '手写',
  qna: '泛化',
  adjudication: '裁决'
}

const headerTitle = computed((): string => {
  if (props.mode === 'rule') {
    if (props.rule && props.rule.isNew) return '新建规则'
    return '编辑规则'
  }
  return '调整规则'
})

const headerNote = computed((): string => {
  if (props.mode === 'rule') {
    if (!props.rule || props.rule.isNew) return '来源：手写 · 保存时自动生成规则 ID'
    return `${props.rule.id} · 来源：${sourceLabels[props.rule.source] || props.rule.source}（不可改）`
  }
  return `线索逐项指派 · 保存即入档${props.suggestion && props.suggestion.setName ? ` · ${props.suggestion.setName}` : ''}`
})

// —— rule 模式编辑态 ——

// 提取段行模型：when 为原样透传的条件树，seqOnly 为「仅序列成员产出」勾选
//（保存时并入/移除「群组序号 ≥ 1」原子，其余手写条件原样保留）；row 为
// capture 来源行号（v4：占位词捕获按「行N·{词}」寻址，1 起）；refRule 为
// refCapture 来源的供给方规则 ID（本规则目录行作用域附件所引供给方；
// refRule/row/captureName 三元寻址）。结构规则面（work/workset）走按卡引用
//（决策22·第九版——行号寻址退役）：cardKind/cardTrack/cardGroup 为所引用卡
// 的编辑态（轨卡按角色值、成员条件卡按组序；说明卡随决策25 退役——作品规则
// 不再有说明文件、说明规则没有提取动作），此时 from 恒为 capture、无
// when/seqOnly（后端同口径拒收）。
interface ExtractionRow {
  dimension: string
  from: string
  captureName: string
  captureRow: number
  refRule: string
  constant: string
  scanScope: string
  roleName: string
  seqOnly: boolean
  when: unknown
  cardKind: '' | 'track' | 'member'
  cardTrack: string
  cardGroup: number
}

const descInput = ref('')
const enabledInput = ref(true)
const roleRows = ref<{ source: string; roleName: string }[]>([])
const dimRows = ref<{ dimension: string; strategy: string }[]>([])
// 识别段结构化编辑模型（v4 条件行）：行列表为编辑态（行前接词+行级非+Condx
// 或括号子组占位），保存时整表直落 conditions（内核按行序编译为模式树）。
const condxRows = ref<CondxRowForm[]>([])
// 条件编辑弹窗态：目标行（行树内引用）、全局先序行号、edit/add（空行=新增态——
// 首步条件种类选择）
const condxRowDialogState = ref(false)
const condxRowEditTarget = ref<CondxRowForm | null>(null)
const condxRowEditNo = ref(1)
const condxRowEditMode = ref<'edit' | 'add'>('edit')

// —— 类别与结构编辑态（多文件结构性匹配独立成层方案·第八版 阶段8/9；决策25
// 第四类）——

// ✚1/✚21 类别：''=元数据规则（缺省类别，落档 category 键省略）；work=作品规则
//（结构编辑面）；workset=作品集规则（✚7 编辑面）；note=说明规则（✚21/✚24 编辑
// 面——只有说明文件区，CF 决策26/27）
const categoryInput = ref<'' | 'work' | 'workset' | 'note'>('')

// ✚2~✚3 结构编辑面（workForm）：workType / tracks 的表单态；标识为每轨各自一份
//（✚18 拼接行在卡上就地编辑——决策17；说明文件区随决策25 迁出作品面）。
const workForm = ref<WorkStructureForm>({ workType: '', tracks: [] })

// ✚24 说明规则结构编辑面（noteForm）：notes=说明文件卡列表（CF 决策26/27——说明
// 文件只写在说明规则里，卡内三段=主文件/说明文件/对上条件）。
const noteForm = ref<NoteStructureForm>(noteStructureFormOf(null))

// ✚7/✚19 作品集结构编辑面（worksetForm）：memberRows=成员作品区条件行（单一
// 成员条件组）；grouping=归集依据（✚19 三选一 + 手动拼接的拼接项）；name=集名
// 占位词组合（空=留空走兜底——决策13）。
const worksetForm = ref<WorksetStructureForm>(worksetStructureFormOf(null))

// ✚29 本集的值（2026-12-01 用户实测反馈）：归集依据取值的呈现——序列群键档＝
// 成员序列行里全部必选非序号占位词按模板序直接拼接（如 {作者}{作品标识}{标题}），
// 所属目录档＝成员主文件所在目录，手动拼接档＝上方拼接结果。成员条件或归集选法
// 一变即重算（纯函数在 ruleFormModel，口径与内核 KeyParts 一致）。
const worksetGroupingValue = computed(() => worksetGroupingValueOf(worksetForm.value))
// ✚30 对上条件右侧的等号文案：本集的值能写成占位词拼法时直接给拼法（作者照抄即
// 可对上），写不出来时（目录档/纯序列的目录名）保留抽象措辞并注明原因。
const worksetGroupingLinkText = computed(() =>
  worksetGroupingValue.value.expressible
    ? worksetGroupingValue.value.text
    : '当前作品集的标识（路径无法用占位词拼出）'
)

// 留空轨的展开态（「填匹配模式」展开行编辑器；已填轨恒展开）
const workExpandedRoles = ref<Set<string>>(new Set())

const isWorkFace = computed((): boolean => props.mode === 'rule' && categoryInput.value === 'work')
const isWorksetFace = computed((): boolean => props.mode === 'rule' && categoryInput.value === 'workset')
const isNoteFace = computed((): boolean => props.mode === 'rule' && categoryInput.value === 'note')
const isMetaFace = computed((): boolean => props.mode === 'rule' && categoryInput.value === '')

// 当前类型的规约与可用轨选项（✚2；投影缺席=类型步不可用态，既有文案）
const workSpec = computed((): AggTypeSpec | null =>
  workForm.value.workType ? aggTypeSpecOf(props.aggTypes || [], workForm.value.workType) : null
)

// ✚2 作品类型下拉清单（✚1 选 work 后的类型步）：滤除无结构角色的类型——投影
// 缺席=空清单→类型步不可用提示
const workTypeOptions = computed(() => aggTypeOptions(props.aggTypes || []))

// 主文件轨呈现词（图口径小字括注「主文件轨（视频主体）」——括注随所选类型的
// 必含轨代入；规约缺必含轨时退化为主文件轨本名）
const workMainRoleWord = computed((): string => {
  const main = workSpec.value ? (workSpec.value.roles || []).find((r) => r && r.min >= 1) : undefined
  return main ? `主文件（${aggRoleLabel(main.storeType)}）` : '主文件'
})

// ✚18 拼接行的行内占位词收集（声明序去重的基组名——与内核 structureRowCaptures
// 同口径）
function rowPlaceholderBasesOf(rows: CondxRowForm[]): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  for (const f of condxFlatRows(rows || [])) {
    for (const p of condxRowAllPlaceholders(f.condx)) {
      if (seen.has(p.base)) continue
      seen.add(p.base)
      out.push(p.base)
    }
  }
  return out
}

// ✚18 拼接行的占位项候选（轨卡/说明文件卡各自收集）：本卡匹配模式声明面内的
// 基组名按声明序去重 + 固定项 {所在目录}（决策19 保留名）。
function workIdentityCandidatesOf(rows: CondxRowForm[]): string[] {
  return [...rowPlaceholderBasesOf(rows), STRUCTURE_IDENTITY_DIRECTORY_CAPTURE]
}

// ✚19 作品集标识拼接行/集名的占位项候选：只列成员条件里出现过的占位词——
// 不列 {所在目录}（作品集标识的目录取值由「按什么归成一集」的「所属目录」选法
// 承担、集名只认成员条件里的占位词；后端两处声明面校验同口径）
function worksetMemberCandidatesOf(rows: CondxRowForm[]): string[] {
  return rowPlaceholderBasesOf(rows)
}

// —— CE 四区编辑面（方案「作品集规则产出站点侧元数据」阶段4，图
// structure-match-target-workset 第 87–174 行：✚25 集的元数据 / ✚26 说明文件 /
// ✚27 封面 / ✚28 父集标识）——

// ✚26 「+ 加说明文件」：说明文件「可加多份」＝多条 setNotes 各一张卡（图口径只示
// 一张）；新卡=说明文件模式从「+ 加条件」填起、对上条件预置一条空拼接行。未写内容
// 的空卡不落档（worksetCeSaveOf 跳过），脚手架不进档案。
function addWorksetSetNote(): void {
  worksetForm.value.setNotes.push(worksetSetNoteBlank())
}

// ✚25 「+ 提取元数据」（集的元数据子卡）：追加一条提取项——维度固定「简介」
//（表单不承载维度）、占位词未选即保存闸拦下；候选项＝成员条件声明面里的占位词。
function addWorksetSetMetadata(): void {
  worksetForm.value.setMetadata.push({ capture: '' })
}

// ✚25 集的元数据行「删行」
function removeWorksetSetMetadata(index: number): void {
  worksetForm.value.setMetadata.splice(index, 1)
}

// CE 四区两张新行表（说明文件模式/封面条件行）不在位次漂移的展平寻址面内：下传
// 空漂移表，行卡与条件编辑弹窗都不呈漂移提示（条件行自带的行级校验照常）。
const noDrift: Record<number, { group: string; word: string }[]> = {}

// ✚18 逐项（按图改——占位项=下拉、字面项=框上标「字面」的纯输入框）：占位项
// 下拉选占位词／选「字面分隔」=该项转纯字面输入框（缺省填 _；HTML 行为注
// 「选「字面分隔」可填 _ 这类固定字符」）；图未画「已加项改类型」机制——字面项
// 改回占位=删后重加（最贴图最小机制，不加图外控件）。
function setWorkIdentityPartKind(parts: StructureIdentityPartForm[], index: number, value: string): void {
  const part = parts[index]
  if (!part) return
  if (value === '__literal__') {
    part.capture = ''
    if (!part.literal) part.literal = '_'
  } else {
    part.capture = value
    part.literal = ''
  }
}

// ✚18 行尾「+ 加一项」：末尾追加一项（缺省取第一个候选占位词；候选仅剩
// {所在目录} 时同样取它——目录名即可用段）。
function addWorkIdentityPart(parts: StructureIdentityPartForm[], candidates: string[]): void {
  const first = candidates[0] || ''
  parts.push(first ? { capture: first } : { literal: '_' })
}

// ✚18 每项后「删」（可删空——缺省一项都没有，从「+ 加一项」开始）
function removeWorkIdentityPart(parts: StructureIdentityPartForm[], index: number): void {
  parts.splice(index, 1)
}

// 全规则条件行先序展平（提取段行号引用的数据源——阶段1 行号口径延续：各轨行
// 的先序展平；说明文件区随决策25 迁出作品面，作品面的展平列只含各轨）。
const workFlatRows = computed<CondxRowForm[]>(() => [
  ...workForm.value.tracks.flatMap((t) => t.rows)
])

// 行表先序位数（与 condxFlatRows 行号递增同口径：叶子行每位占一号、空行同占、
// 组行递归）——轨/说明项在展平列中的基位换算用
function workRowSpanOf(rows: CondxRowForm[]): number {
  let n = 0
  const walk = (list: CondxRowForm[]): void => {
    for (const row of list) {
      if (row.group) walk(row.group)
      else n += 1
    }
  }
  walk(rows)
  return n
}

// 各轨/各说明项在展平列中的起始行号（1 起）——位次漂移结果按此换算为轨内键
const workTrackBases = computed<number[]>((): number[] => {
  const bases: number[] = []
  let acc = 1
  for (const t of workForm.value.tracks) {
    bases.push(acc)
    acc += workRowSpanOf(t.rows)
  }
  return bases
})
const workNoteBases = computed<{ target: number; source: number }[]>((): { target: number; source: number }[] => {
  const bases: { target: number; source: number }[] = []
  let acc = 1
  for (const n of noteForm.value.notes) {
    // 卡内展平序=主文件段在前、说明文件段在后（模板里的卡内段序——图口径）
    const spanT = workRowSpanOf(n.targetRows)
    bases.push({ target: acc, source: acc + spanT })
    acc += spanT + workRowSpanOf(n.sourceRows)
  }
  return bases
})

// 位次漂移结果换算为轨内/说明项内键（卡内行号为轨内行号——图口径）
function workDriftSlice(base: number, rows: CondxRowForm[]): Record<number, { group: string; word: string }[]> {
  const span = workRowSpanOf(rows)
  const out: Record<number, { group: string; word: string }[]> = {}
  for (const key of Object.keys(occurDrift.value)) {
    const no = Number(key)
    if (no < base || no >= base + span) continue
    out[no - base + 1] = occurDrift.value[no]
  }
  return out
}
function workTrackDriftSlice(ti: number): Record<number, { group: string; word: string }[]> {
  return workDriftSlice(workTrackBases.value[ti] ?? 1, workForm.value.tracks[ti]?.rows || [])
}
function workNoteDriftSlice(
  ni: number,
  side: 'target' | 'source'
): Record<number, { group: string; word: string }[]> {
  const bases = workNoteBases.value[ni]
  const note = noteForm.value.notes[ni]
  return workDriftSlice((bases ? bases[side] : 1) ?? 1, (side === 'target' ? note?.targetRows : note?.sourceRows) || [])
}

// ✚7 成员作品区的漂移键（单一成员条件组=全规则先序展平，恒 1 基位——键恒同号）
function worksetMemberDriftSlice(): Record<number, { group: string; word: string }[]> {
  return workDriftSlice(1, worksetForm.value.memberRows)
}

// 类型选后/换类型：按新类型规约重建轨骨架，同角色轨的行与本轨标识随迁（类型
// 先行：类型规约决定可用轨与角色基数）
function onWorkTypeChange(value: string): void {
  const prev = new Map(workForm.value.tracks.map((t) => [t.role, t]))
  workForm.value.tracks = workStructureSkeletonOf(value, props.aggTypes || []).map((t) => {
    const old = prev.get(t.role)
    return old ? { role: t.role, rows: old.rows, identity: old.identity } : t
  })
  workExpandedRoles.value = new Set()
}

function workTrackExpanded(role: string): boolean {
  return workExpandedRoles.value.has(role)
}

function expandWorkTrack(role: string): void {
  const next = new Set(workExpandedRoles.value)
  next.add(role)
  workExpandedRoles.value = next
}

// 轨卡的只读出现约束徽标（可选与否和能有几份由类型规约决定，卡上只显示不能改）
function workTrackBoundText(track: StructureTrackForm): string {
  const roleSpec = workSpec.value ? (workSpec.value.roles || []).find((r) => r && r.storeType === track.role) : undefined
  return structureTrackBoundText(roleSpec ? roleSpec.min : 0, roleSpec ? roleSpec.max : 0)
}

function addWorkNote(): void {
  noteForm.value.notes.push({
    name: '说明文件',
    targetRows: [],
    sourceRows: [],
    link: { pairs: [{ target: [], source: [] }], sameDirectory: false },
    content: []
  })
}

// —— ✚24 对上条件拼接行（✚18 同款控件的关系版：占位项带位次、字面项、删/加一项）——

// 一侧拼接行的占位项候选（带位次）：本边模式声明面内各占位词按出现次数逐位出条
// 目——位1=「{词}」、位 N≥2=「{词·第N处}」（写法沿用条件行相等值校验的位次呈现，
// 与内核 StructureNoteLinkPart.Occur 的位次口径一致）。不列 {所在目录}——关系占
// 位项只认本边模式声明面（内核 validateNoteLinkSide 无保留名豁免）。
function noteLinkSideOptions(rows: CondxRowForm[]): { value: string; label: string }[] {
  const out: { value: string; label: string }[] = []
  for (const [base, count] of structureRowCaptureCountsOf(rows)) {
    for (let o = 1; o <= count; o++) {
      const word = structureIdentityWordOf(base)
      out.push({ value: `${base}#${o}`, label: o > 1 ? `{${word}·第${o}处}` : `{${word}}` })
    }
  }
  return out
}

// 占位项的当前取值键（词根#位次——与 noteLinkSideOptions 的条目值同构）。
function noteLinkPartValue(part: NoteLinkPartForm): string {
  return `${part.capture || ''}#${part.occur || 1}`
}

// 占位项下拉选词／选「字面分隔」=该项转纯字面输入框（缺省填 _——✚18 同款最小
// 机制；图未画「已加项改类型」——字面改回占位=删后重加）。
function setNoteLinkPartKind(parts: NoteLinkPartForm[], index: number, value: string): void {
  const part = parts[index]
  if (!part) return
  if (value === '__literal__') {
    part.capture = ''
    part.occur = undefined
    if (!part.literal) part.literal = '_'
  } else {
    const cut = value.lastIndexOf('#')
    part.capture = cut > 0 ? value.slice(0, cut) : value
    const occur = Number(value.slice(cut + 1))
    part.occur = occur > 1 ? occur : undefined
    part.literal = ''
  }
}

// 行尾「+ 加一项」：末尾追加一项（缺省取候选首位；无边模式声明时退字面项 _）。
function addNoteLinkPart(parts: NoteLinkPartForm[], rows: CondxRowForm[]): void {
  const first = noteLinkSideOptions(rows)[0]
  parts.push(first ? { capture: first.value.slice(0, first.value.lastIndexOf('#')), occur: undefined } : { literal: '_' })
}

// 项后「删」（可删空——空对在保存面剔出落档、闸门按「空侧」拦半边）。
function removeNoteLinkPart(parts: NoteLinkPartForm[], index: number): void {
  parts.splice(index, 1)
}

// 「+ 加一对」：末尾追加一对空拼接行（多对之间「且」——决策5）。
function addNoteLinkPair(note: NoteStructureForm['notes'][number]): void {
  note.link.pairs.push({ target: [], source: [] })
}

// 「删对」（多对才有删——单对保留作脚手架，删后用闸门的「关系为空」红字指路）。
function removeNoteLinkPair(note: NoteStructureForm['notes'][number], index: number): void {
  note.link.pairs.splice(index, 1)
}

// 作品结构保存闸门错误（✚3 轨区红字与保存拦截共用同一清单）
const workGateErrors = computed((): string[] =>
  isWorkFace.value ? workStructureFormErrors(workForm.value, props.aggTypes || []) : []
)

// 说明结构保存闸门错误（✚24 红字与保存拦截共用同一清单——镜像内核
// validateNoteStructure/validateNoteLink/validateNoteLinkSide：两侧模式与关系、
// 占位项声明面/位次；另镜像收窄——说明规则带提取动作/合成策略即拒，表单态里残留
// 的别的类别面的行在此拦下）
const noteGateErrors = computed((): string[] => {
  if (!isNoteFace.value) return []
  const errs = noteStructureFormErrors(noteForm.value)
  if (extractionRows.value.length) {
    errs.push('说明规则不得携带提取动作（extractions）：说明规则页没有「产出」区——说明文件不从文件名提取元数据，只把正文整段送进内容去向（要提取元数据，请写在作品规则或元数据规则的产出区）')
  }
  if (roleRows.value.length || dimRows.value.length) {
    errs.push('说明规则不得携带合成策略（synthesis）：正文整段进一个维度，没有多来源需要合成')
  }
  return errs
})

// 作品集结构保存闸门错误（✚7/✚19 红字与保存拦截共用同一清单——镜像内核
// validateWorksetStructure：成员条件非空、归集依据三选一、占位词声明面等；CE
// 阶段4 增集元数据/说明文件/封面/父集标识四区）
const worksetGateErrors = computed((): string[] =>
  isWorksetFace.value ? worksetStructureFormErrors(worksetForm.value) : []
)

// CE 四区闸门错误按区块分头呈现（新增控件旁给行级/区块级提示——与保存闸门同一
// 清单，按区块名前缀切分；其余条目仍留在产出区尾部一处，照既有风格）：说明文件
//（✚26）、封面（✚27）、父集标识（✚28）、集的元数据（✚25）
const worksetSetNoteGateErrors = computed((): string[] =>
  worksetGateErrors.value.filter((e) => e.startsWith('说明文件'))
)
const worksetCoverGateErrors = computed((): string[] =>
  worksetGateErrors.value.filter((e) => e.startsWith('封面卡'))
)
const worksetParentGateErrors = computed((): string[] =>
  worksetGateErrors.value.filter((e) => e.startsWith('父集标识'))
)
const worksetSetMetadataGateErrors = computed((): string[] =>
  worksetGateErrors.value.filter((e) => e.startsWith('集的元数据'))
)
const worksetBaseGateErrors = computed((): string[] =>
  worksetGateErrors.value.filter((e) => !/^(说明文件|封面卡|父集标识|集的元数据)/.test(e))
)

// ✚19 拼接项/集名的显示串（占位项={词}、字面项=原文；组内以＋相连）——集名卡
// 预览行与手动拼接选法的预览基词共用
function worksetPartsText(parts: StructureIdentityPartForm[]): string {
  return (parts || [])
    .map((p) => (p && p.capture ? `{${structureIdentityWordOf(p.capture)}}` : (p && p.literal) || ''))
    .filter((s) => s)
    .join('＋')
}

// 集名卡预览行（✚7 图第三行句式「预览：按 {编号} 归到一处的命中作品 → 一个作品集，
// 集名取 {标题}」同型）：按所选归集依据与集名组合实时改口；集名留空=兜底（用
// 归集依据取值代替——图第二行小字同义）
const worksetPreviewLine = computed((): string => {
  const g = worksetForm.value.grouping
  const basis = g.mode === 'seqKey' ? '编号文件组' : g.mode === 'directory' ? '所在目录' : worksetPartsText(g.parts) || '自定义拼接'
  const name = worksetForm.value.name.length ? worksetPartsText(worksetForm.value.name) : '上面分组方式的取值'
  return `预览：按 ${basis} 归到一处的命中作品 → 一个作品集，集名取 ${name}`
})

// 提取元数据汇总卡文案（D 帧3「作者←{作者} 标题←{标题}」）
const extractionSummaryText = computed((): string =>
  extractionRows.value.map((r) => extractionSummarySeg(r)).join(' ')
)

// 单条提取行的汇总段：「维度←来源摘要」（capture={词}、结构面携卡名前缀——
// 决策22 选卡再选占位词；constant=常量值、其余=来源短词）
function extractionSummarySeg(row: ExtractionRow): string {
  const dim = row.dimension || '?'
  let src = row.from || '?'
  if (row.from === 'capture') {
    const word = `{${aggIdentityWordOf(row.captureName) || row.captureName}}`
    src = isStructureFace.value && row.cardKind ? `${structureCardLabelOf(row)}·${word}` : word
  } else if (row.from === 'constant' || row.from === 'adjudication') src = row.constant || '常量'
  return `${dim}←${src}`
}

// 条件编辑弹窗的行号基（结构规则=轨/说明项/成员条件区的展平基位——漂移键换算
// 用；其余=null）。CE 四区两张新行表（setnote=说明文件卡的说明文件模式、cover=
// 封面卡）不在提取行的展平寻址面内（提取按卡引用），基位只用于区内行号，恒 1。
interface CondxEditionOwner {
  kind: 'main' | 'track' | 'note' | 'member' | 'setnote' | 'cover'
  index: number
  base: number
  // side 仅说明规则面（kind='note'）携带：开窗所在的段（target=主文件段、
  // source=说明文件段——CF 决策26/27 卡内两边各自的行表与区内键）
  side?: 'target' | 'source'
}
const condxRowEditOwner = ref<CondxEditionOwner | null>(null)
// 条件编辑弹窗的行树（结构规则=所在轨/说明项/成员条件区的行表——相等值校验对方
// 行在区内求值，与内核逐面编译同口径；其余=null=主行表）
const condxRowEditRootRows = ref<CondxRowForm[] | null>(null)

// 条件编辑弹窗的漂移键（结构规则=所在轨/说明项段/成员条件区的区内键；其余=全局
// 展平键）
const condxRowEditOccurDrift = computed<Record<number, { group: string; word: string }[]>>(() => {
  const owner = condxRowEditOwner.value
  if (!owner || owner.kind === 'main') return occurDrift.value
  // CE 四区新行表（说明文件模式/封面条件行）不在位次漂移的展平寻址面内：无漂移键
  if (owner.kind === 'setnote' || owner.kind === 'cover') return {}
  if (owner.kind === 'note') {
    const note = noteForm.value.notes[owner.index]
    const rows = (owner.side === 'source' ? note?.sourceRows : note?.targetRows) || []
    return workDriftSlice(owner.base, rows)
  }
  const rows = owner.kind === 'track'
    ? workForm.value.tracks[owner.index]?.rows || []
    : worksetForm.value.memberRows
  return workDriftSlice(owner.base, rows)
})

// 条件卡〔编辑〕/〔+ 加条件〕开窗（顶层卡与组框内成员卡同一链路——成员卡经组框
// 内编辑器逐层上浮至此）：空行按新增态开（首步条件种类选择）、已设内容按编辑态直达
function openCondxRowEdit(row: CondxRowForm, no: number): void {
  condxRowEditTarget.value = row
  condxRowEditNo.value = no
  condxRowEditMode.value = row.condition ? 'edit' : 'add'
  condxRowEditOwner.value = null
  condxRowEditRootRows.value = null
  condxRowDialogState.value = true
}

// 结构规则的轨/说明项段/成员条件区行卡〔编辑〕/〔+ 加条件〕开窗：同一弹窗，行树=
// 所在行表（相等值校验对方行在区内求值）、漂移键=区内键。说明规则开窗自 CF 起
// 分段（side=主文件段/说明文件段——noteForm 说明文件卡的两边各自成区）；CE 阶段4
// 增两处（kind='setnote'=说明文件卡的说明文件模式段、kind='cover'=封面卡）——
// 两者各成一张行表，行号=区内行号（不在提取行的展平寻址面内）。
function openWorkRowEdit(
  row: CondxRowForm,
  no: number,
  kind: 'track' | 'note' | 'member' | 'setnote' | 'cover',
  index: number,
  side?: 'target' | 'source'
): void {
  condxRowEditTarget.value = row
  condxRowEditNo.value = no
  condxRowEditMode.value = row.condition ? 'edit' : 'add'
  let rows: CondxRowForm[]
  let base: number
  if (kind === 'track') {
    rows = workForm.value.tracks[index]?.rows || []
    base = workTrackBases.value[index] ?? 1
  } else if (kind === 'note') {
    const note = noteForm.value.notes[index]
    rows = (side === 'source' ? note?.sourceRows : note?.targetRows) || []
    base = (workNoteBases.value[index] ? (side === 'source' ? workNoteBases.value[index].source : workNoteBases.value[index].target) : 1) ?? 1
  } else if (kind === 'setnote') {
    rows = worksetForm.value.setNotes[index]?.sourceRows || []
    base = 1
  } else if (kind === 'cover') {
    rows = worksetForm.value.coverRows
    base = 1
  } else {
    rows = worksetForm.value.memberRows
    base = 1
  }
  condxRowEditOwner.value = { kind, index, base, side }
  condxRowEditRootRows.value = rows
  condxRowDialogState.value = true
}

// 条件编辑弹窗〔确定〕：草稿就地回写行对象（negated/condition——行对象身份
// 不变，行号引用与换位链不受影响；行树深侦听触发位次漂移刷新与摘要重算）
function onCondxRowEditConfirm(row: CondxRowForm, draft: CondxRowForm): void {
  row.negated = draft.negated
  row.condition = draft.condition
}

// 条件编辑弹窗〔取消〕：新增态移除开窗时追加的空行（全树定位——组内追加的行
// 同链移除；规整移除=删 0 位行后新首行接词清零）；编辑态不动（草稿即弃）
function onCondxRowEditCancel(row: CondxRowForm): void {
  if (condxRowEditMode.value !== 'add') return
  const hit = condxFindRowList(condxRowEditRootRows.value ?? condxRows.value, row)
  if (hit) condxRemoveRow(hit.list, hit.idx)
}
const condxText = ref('')
const condxJsonMode = ref(false)
const condxError = ref('')
// JSON 模式下最近一次成功解析的结构（占位词清单与摘要跟随它；解析失败保留旧值）
const condxParsed = ref<CondxRowForm[] | null>(null)
const extractionRows = ref<ExtractionRow[]>([])
const extractionsText = ref('')
const extractionsJsonMode = ref(false)
const extractionsError = ref('')

// JSON 解析（成功/失败带原文错误信息——V8 报文自带行/列位置）
function tryParseJSON(text: string): { ok: boolean; value?: unknown; error?: string } {
  try {
    return { ok: true, value: JSON.parse(text) }
  } catch (err) {
    return { ok: false, error: err instanceof Error ? err.message : String(err) }
  }
}

// 任意 JSON → 条件行列表（缺 condition/group 的坏形态保结构不丢：原样进
// JSON 高级模式，避免结构化缺省静默改写档案内容）
function normalizeCondxRows(raw: unknown): CondxRowForm[] | null {
  if (Array.isArray(raw)) return cloneJSON(raw) as CondxRowForm[]
  return null
}

// 提取动作 JSON → 行模型（seqOnly 由 when 内容派生；scan 行的范围默认 path；
// capture 行的行号缺省 1——v4 前期档案单行即行 1；结构规则的按卡引用读入
// cardKind/cardTrack/cardGroup——决策22·第九版：选卡再选占位词；说明卡随决策25
// 退役（noteName 键消亡，携带该键的旧动作在构造校验即拒，装载面读不到）
function actionToRow(action: ExtractionActionJSON): ExtractionRow {
  const when = action.when ?? null
  const card = (action.card || {}) as ExtractionCardRefJSON
  return {
    dimension: action.dimension || '',
    from: action.from || 'capture',
    captureName: action.captureName || '',
    captureRow: action.row || 1,
    refRule: action.refRule || '',
    constant: action.constant || '',
    scanScope: action.scanScope || 'path',
    roleName: action.roleName || '',
    seqOnly: checkRequiredConjunct(when),
    when: when,
    cardKind: card.trackRole ? 'track' : card.memberGroup ? 'member' : '',
    cardTrack: card.trackRole || '',
    cardGroup: card.memberGroup || 0
  }
}

// 结构规则面的按卡引用 → JSON（card 键；两类卡只携其一，与内核
// StructureCardRef 的 json 标签逐键一致——决策22；说明文件卡随决策25 退役）
function structureCardRefOf(row: ExtractionRow): ExtractionCardRefJSON {
  if (row.cardKind === 'track') return { trackRole: row.cardTrack }
  return { memberGroup: row.cardGroup || 1 }
}

// 结构规则面是否在编辑中（work/workset/note——提取来源=按卡引用、只出占位词
// 来源、无 when/seqOnly；说明规则恒无提取动作，本旗标只影响装载缺省与行寻址面）
const isStructureFace = computed((): boolean => isWorkFace.value || isWorksetFace.value || isNoteFace.value)

// capture 行的「行N·{词}」下拉取值拆装
function setRowCapture(row: ExtractionRow, value: string): void {
  const idx = value.indexOf('/')
  if (idx < 0) return
  row.captureRow = Number(value.slice(0, idx)) || 1
  row.captureName = value.slice(idx + 1)
}

// refCapture 行的「供给方·占位词」下拉取值拆装（值编码 refRule/row/captureName
// 三元——从右侧拆两刀，兼容含「/」的规则 ID）
function setRowRefCapture(row: ExtractionRow, value: string): void {
  const rowIdx = value.lastIndexOf('/')
  if (rowIdx < 0) return
  const nameIdx = value.lastIndexOf('/', rowIdx - 1)
  if (nameIdx < 0) return
  row.refRule = value.slice(0, nameIdx)
  row.captureRow = Number(value.slice(nameIdx + 1, rowIdx)) || 1
  row.captureName = value.slice(rowIdx + 1)
}

// 行模型 → 提取动作 JSON（seqOnly 落到该行 when 的并入/移除；仅携带有值字段；
// scan 行=范围 + 角色透传，不带 when/捕获组/常量——内核校验拒绝面同构）。
// 结构规则面（work/workset）走按卡引用（决策22）：card 键替代行号寻址、恒不
// 落 when/row（后端同口径拒收——来源只支持占位词、无生效条件）。
function rowsToActions(): ExtractionActionJSON[] {
  return extractionRows.value.map((row) => {
    if (isStructureFace.value) {
      // 结构规则面：来源恒占位词（capture）+按卡引用；角色名随声明透传；
      // when/row 恒不落（内核 validateStructureExtractions 拒收面同构）。
      const action: ExtractionActionJSON = { dimension: row.dimension, from: 'capture' }
      if (row.cardKind === 'track' || row.cardKind === 'member') {
        action.card = structureCardRefOf(row)
      }
      action.captureName = row.captureName
      if (row.roleName) action.roleName = row.roleName
      return action
    }
    if (row.from === 'scan') {
      const scanAction: ExtractionActionJSON = {
        dimension: row.dimension,
        from: 'scan',
        scanScope: row.scanScope || 'path'
      }
      if (row.roleName) scanAction.roleName = row.roleName
      return scanAction
    }
    const action: ExtractionActionJSON = { dimension: row.dimension, from: row.from }
    if (row.from === 'capture') {
      action.captureName = row.captureName
      // v4 寻址=行号+占位词（行 1 缺省不落 JSON，与内核 omitempty 同口径）
      if (row.captureRow > 1) action.row = row.captureRow
    }
    if (row.from === 'refCapture') {
      // refCapture 寻址=供给方规则+行号+占位词三元（refRule 往返不丢；行 1 缺省同口径）
      action.refRule = row.refRule
      action.captureName = row.captureName
      if (row.captureRow > 1) action.row = row.captureRow
    }
    if (row.from === 'constant' || row.from === 'adjudication') action.constant = row.constant
    if (row.roleName) action.roleName = row.roleName
    const when = row.seqOnly ? buildWhenWithSeqAtom(row.when) : buildWhenWithoutSeqAtom(row.when)
    if (when != null) action.when = when
    return action
  })
}

// —— 识别段联动：上半改行/改模板 → 占位词清单与提取段下拉即时跟随 ——

// 当前生效的条件行表（JSON 模式=最近一次成功解析；结构化模式=行列表；结构
// 规则=各轨/各说明项段/成员条件区的行先序展平——提取段「行N·{词}」按全规则先序
// 行号寻址，阶段1 行号口径延续；说明规则面=说明文件卡两段行展平〔主文件段在前、
// 说明文件段在后〕——CF 决策26/27）
const activeCondxRows = computed<CondxRowForm[]>(() => {
  if (isWorkFace.value) return workFlatRows.value
  if (isWorksetFace.value) return worksetForm.value.memberRows
  if (isNoteFace.value) return noteForm.value.notes.flatMap((n) => [...n.targetRows, ...n.sourceRows])
  return condxJsonMode.value && condxParsed.value ? condxParsed.value : condxRows.value
})

const captureList = computed(() => condxCaptures(activeCondxRows.value))

// 已声明的「行N·组名」寻址集合（提取行引用校验；captureName=英文组名——
// 内核寻址口径）
const declaredCaptures = computed<Set<string>>(() => new Set(captureList.value.map((c) => `${c.row}/${c.group}`)))

// —— 结构规则面的按卡引用（决策22·第九版：来源选择器从「第 N 行·{词}」改为
// 选卡再选占位词；结构规则下不列出占位词以外的来源、无 when）——

// 卡候选：作品规则=参与的轨卡（角色值）；作品集规则=成员条件卡（组序——编辑面
// 单一成员条件组，恒第 1 组）。卡只在承载匹配模式时入列（留空轨不参与——与求
// 值面同口径）。说明文件卡随决策25 退役（作品规则不再有说明文件、说明规则没有
// 提取动作）。
interface StructureExtractionCardOption {
  kind: 'track' | 'member'
  value: string
  label: string
}

const structureExtractionCards = computed<StructureExtractionCardOption[]>(() => {
  const out: StructureExtractionCardOption[] = []
  if (isWorkFace.value) {
    for (const track of workForm.value.tracks || []) {
      if (!track || !track.rows.length) continue
      out.push({ kind: 'track', value: `t:${track.role}`, label: `「${aggRoleLabel(track.role)}」文件` })
    }
  } else if (isWorksetFace.value) {
    if ((worksetForm.value.memberRows || []).length) {
      out.push({ kind: 'member', value: 'm:1', label: '成员条件（第 1 组）' })
    }
  }
  return out
})

// 行的按卡引用 → 下拉取值键（t:角色 / m:组序）
function structureCardKeyOf(row: ExtractionRow): string {
  if (row.cardKind === 'track') return `t:${row.cardTrack}`
  if (row.cardKind === 'member') return `m:${row.cardGroup || 1}`
  return ''
}

// 下拉取值键 → 行的按卡引用（换卡后就地清空占位词——原词大概率不在新卡声明
// 面内，行级红字指路重选）
function setRowStructureCard(row: ExtractionRow, value: string): void {
  const sep = value.indexOf(':')
  if (sep < 0) return
  const kind = value.slice(0, sep)
  const rest = value.slice(sep + 1)
  row.cardKind = kind === 't' ? 'track' : 'member'
  row.cardTrack = kind === 't' ? rest : ''
  row.cardGroup = kind === 'm' ? Number(rest) || 1 : 0
  row.captureName = ''
}

// 所引用卡承载的行表（轨卡=该角色轨的行、成员条件卡=成员条件区行表）
function structureCardRowsOf(row: ExtractionRow): CondxRowForm[] {
  if (row.cardKind === 'track') {
    const hit = (workForm.value.tracks || []).find((t) => t && t.role === row.cardTrack)
    return hit ? hit.rows : []
  }
  if (row.cardKind === 'member') return worksetForm.value.memberRows || []
  return []
}

function cardCaptureOptions(row: ExtractionRow) {
  return structureExtractionCaptureOptions(structureCardRowsOf(row))
}

// 按卡引用的卡名呈现片段（产出卡摘要与占位词选项分组头共用）
function structureCardLabelOf(row: ExtractionRow): string {
  if (row.cardKind === 'track') return `「${aggRoleLabel(row.cardTrack)}」文件`
  if (row.cardKind === 'member') return `成员条件（第 ${row.cardGroup || 1} 组）`
  return ''
}

// —— 作用域附件通路（剧本2）：供给方候选、供给方占位词声明与提取行接线校验 ——

function refRuleById(ruleId: string): RuleArchiveItem | undefined {
  return (props.allRules || []).find((r) => r.id === ruleId)
}

function refRuleLabel(ruleId: string): string {
  const hit = refRuleById(ruleId)
  return hit ? hit.description || hit.id : ruleId
}

// 本规则条件行引用的供给方规则 ID 集（refScope 行扫描——按出现序去重；JSON
// 模式=最近一次成功解析的行表）
const refScopeProviderIds = computed<string[]>(() => condxRefScopeProviders(activeCondxRows.value))

// 供给方候选（剧本2 帧2 / 剧本A 帧3-4）：「库根」恒在列、排首位、缺省选中
//（sentinel，无供给方求值/悬空）；其后只列纯目录规则（只含目录行的规则——
// 定群/聚合/混合目标天然出局）、启用、非本条自身；停用/悬空（conditions
// 缺席）排除。候选可携带任意作用域附件（规则来源或库根，嵌套多层皆入列）；
// 环不在前端拦截，保存期由后端构造校验报错兜底（弹窗保留、可改选重存）。
// 规则项文本=规则描述；无纯目录规则时仅库根一项（帧4，无空态红字）。
const refScopeCandidates = computed<{ id: string; label: string }[]>(() => {
  const selfId = props.rule && !props.rule.isNew ? props.rule.id : ''
  const rules = (props.allRules || [])
    .filter((r) => {
      // aggregate 类别已随决策7 退役（载入即跳过、不进 allRules），不再过滤
      if (!r || r.id === selfId || r.enabled === false) return false
      if (!Array.isArray(r.conditions) || !r.conditions.length) return false
      return condxRowsAllDirTarget(r.conditions)
    })
    .map((r) => ({ id: r.id, label: r.description || r.id }))
  return [{ id: REFSCOPE_LIBRARY_ROOT, label: '库根' }, ...rules]
})

// 供给方·占位词分组：按供给方顺序分组列出各供给方上半声明的「第 N 行 · {词}」；
// 供给方当前档案声明为真源——供给方改过模板后旧引用自然不在列。
// 重复段词（多值产出）不进本下拉：接线禁引，与后端口径一致。
interface RefCaptureGroup {
  ruleId: string
  label: string
  index: number
  captures: CondxCaptureDecl[]
}

const refCaptureGroups = computed<RefCaptureGroup[]>(() => {
  const out: RefCaptureGroup[] = []
  refScopeProviderIds.value.forEach((ruleId, i) => {
    const member = refRuleById(ruleId)
    if (!member) return
    const rows = Array.isArray(member.conditions) ? (member.conditions as CondxRowForm[]) : []
    out.push({ ruleId, label: member.description || member.id, index: i + 1, captures: condxCaptures(rows, { includeRepeat: false }) })
  })
  return out
})

// 已声明的「成员/行N/组名」寻址集合（refCapture 提取行引用校验）
const declaredRefCaptures = computed<Set<string>>(() =>
  new Set(refCaptureGroups.value.flatMap((g) => g.captures.map((c) => `${g.ruleId}/${c.row}/${c.group}`)))
)

// 英文组名 → 中文显示词（含位次化组名）统一走 ruleFormModel 的 condxGroupWordOf
// （失效行残影与产出卡摘要共用同一呈现口径）。

// 失效占位词残影选项（剧本三·帧1）：行值不在成员现声明中时补一枚禁用选项，
// 让行上仍按「成员 · 第 N 行 · {词}」呈现且不可重选
const refCaptureStaleOptions = computed<{ value: string; label: string }[]>(() => {
  const declared = declaredRefCaptures.value
  const out: { value: string; label: string }[] = []
  const seen = new Set<string>()
  for (const row of extractionRows.value) {
    if (row.from !== 'refCapture' || !row.refRule || !row.captureName) continue
    const key = `${row.refRule}/${row.captureRow}/${row.captureName}`
    if (declared.has(key) || seen.has(key)) continue
    seen.add(key)
    out.push({ value: key, label: `${refRuleLabel(row.refRule)} · 第 ${row.captureRow} 行 · {${condxGroupWordOf(row.captureName)}}` })
  }
  return out
})

// 首个「供给方捕获」行位置（提取段「来自供给方规则」分组头的插入点）。
function isFirstRefCaptureRow(index: number): boolean {
  if (extractionRows.value[index]?.from !== 'refCapture') return false
  return extractionRows.value.slice(0, index).every((r) => r.from !== 'refCapture')
}

// 镜像缺失提示：按供给方×占位词组名聚合——供给方在多行声明同组词、本表供给方
// 捕获行只接线其中部分行时，在该组首条接线行下提示（未接线行形态命中时取不到
// 值）；供给方声明与接线数据均来自本地。
function refCaptureMirrorWarn(row: ExtractionRow, index: number): string {
  if (row.from !== 'refCapture' || !row.refRule || !row.captureName) return ''
  const group = refCaptureGroups.value.find((g) => g.ruleId === row.refRule)
  if (!group) return ''
  const declared = [...new Set(group.captures.filter((c) => c.group === row.captureName).map((c) => c.row))].sort((a, b) => a - b)
  if (declared.length < 2) return ''
  const wired = extractionRows.value
    .filter((r) => r.from === 'refCapture' && r.refRule === row.refRule && r.captureName === row.captureName)
    .map((r) => r.captureRow)
  const firstWired = extractionRows.value.findIndex(
    (r) => r.from === 'refCapture' && r.refRule === row.refRule && r.captureName === row.captureName
  )
  if (firstWired >= 0 && firstWired < index) return ''
  const wiredUnique = [...new Set(wired)].sort((a, b) => a - b)
  const missing = declared.filter((n) => wiredUnique.indexOf(n) < 0)
  if (!wiredUnique.length || !missing.length) return ''
  const list = (nums: number[]): string => nums.join('、')
  return `⚠ {${condxGroupWordOf(row.captureName)}}在被引用规则的第 ${list(declared)} 行都声明，只接了第 ${list(wiredUnique)} 行——第 ${list(missing)} 行形态命中时取不到值`
}

// —— 产出卡展开态与摘要 ——

// 产出卡展开态：〔编辑〕切换；行级校验不过的行缺省展开（保存闸门呈现不因收起
// 而不可见），显式收起后不再自动展开
const outOpenMap = ref<Record<number, boolean>>({})
function outIsOpen(i: number): boolean {
  if (outOpenMap.value[i] !== undefined) return outOpenMap.value[i]
  const row = extractionRows.value[i]
  return !!row && !!extractionRowHint(row)
}
function toggleOutOpen(i: number): void {
  outOpenMap.value[i] = !outIsOpen(i)
}

// 产出卡摘要文本（纯函数派生：维度 ← 来源摘要+角色/仅序列成员小缀）；结构
// 规则面的来源摘要携卡名前缀（决策22——「维度 ← 卡名·{词}」）
function outCardText(row: ExtractionRow): string {
  const cardText = isStructureFace.value ? structureCardLabelOf(row) : ''
  const v = extractionCardView(
    {
      dimension: row.dimension,
      from: row.from,
      captureName: row.captureName,
      captureRow: row.captureRow,
      refRule: row.refRule,
      constant: row.constant,
      scanScope: row.scanScope,
      roleName: row.roleName,
      seqOnly: row.seqOnly,
      cardText: cardText || undefined
    },
    refRuleLabel
  )
  return `${v.dimLabel} ← ${v.fromText}${v.roleSuffix}`
}

// 条件卡片区计数（条件行数——括号子组递归计）
const condxCardCount = computed(() => condxFlatRows(condxRows.value).length)

// 条件行换位落地（moved 事件，顶层编辑器与组框内编辑器逐层上浮两路）：行表已在编辑器内
// 就地内容交换，此处按随行上抛的全局行号映射改写三类行号引用（决策3）——提取行
// captureRow 与生效条件 when 树捕获操作数、条件树值校验 againstRow（递归子组）；
// refCapture 行号指向供给方规则不改写（供给方行号与消费方行表无关）。提取区
// JSON 模式下移动按钮整体禁用（自决2），无 JSON 文本失同步面。
function onCondxRowsMoved(map: CondxRowNoMap): void {
  condxMoveRemapRefs(condxRows.value, extractionRows.value, map)
  rekeyOccurDriftByMap(map)
}

// 位次漂移基线随行换位重挂（行号键改写）：换位属「行号重排」，不在漂移检测
// 「行集稳定、行内模板变更」覆盖面内——基线与既有漂移项按映射改键，避免合法
// 换位被误报为「模板位次已变化」（引用已由上方重映射跟随，无需用户复核）。
function rekeyOccurDriftByMap(map: CondxRowNoMap): void {
  const snapshot = new Map<number, CondxOccEntry[]>()
  for (const [no, entries] of occurSnapshot) {
    const to = map[no]
    snapshot.set(to === undefined ? no : to, entries)
  }
  occurSnapshot = snapshot
  const drift: Record<number, { group: string; word: string }[]> = {}
  for (const no of Object.keys(occurDrift.value)) {
    const to = map[Number(no)]
    if (to !== undefined) drift[to] = occurDrift.value[Number(no)]
  }
  occurDrift.value = drift
}

// 结构规则的轨/说明项段/成员条件区行换位（moved 事件）：行卡行号=区内行号（图口径）、
// 提取引用=全规则展平行号——区内映射换算为展平映射后只重写提取行引用；相等值校验
// 的对方行（againstRow）按区内映射就地改写本区行表（与内核逐面编译同口径）。
// 成员条件区=单一成员组、恒 1 基位（区内键即展平键）。说明规则面按段换位
//（side=主文件段/说明文件段——CF 决策26/27）。CE 四区新行表（setnote/cover）不在
// 提取行的展平寻址面内：只就地改写本区行表，不重写提取引用、不动漂移键。
function onWorkRowsMoved(
  kind: 'track' | 'note' | 'member' | 'setnote' | 'cover',
  index: number,
  localMap: CondxRowNoMap,
  side?: 'target' | 'source'
): void {
  let rows: CondxRowForm[]
  let base: number
  if (kind === 'track') {
    rows = workForm.value.tracks[index]?.rows || []
    base = workTrackBases.value[index] ?? 1
  } else if (kind === 'note') {
    const note = noteForm.value.notes[index]
    rows = (side === 'source' ? note?.sourceRows : note?.targetRows) || []
    base = (workNoteBases.value[index] ? (side === 'source' ? workNoteBases.value[index].source : workNoteBases.value[index].target) : 1) ?? 1
  } else if (kind === 'setnote') {
    rows = worksetForm.value.setNotes[index]?.sourceRows || []
    base = 1
  } else if (kind === 'cover') {
    rows = worksetForm.value.coverRows
    base = 1
  } else {
    rows = worksetForm.value.memberRows
    base = 1
  }
  const offset = base - 1
  // 相等值校验对方行：轨内键就地改写（仅本轨行表）
  condxMoveRemapRefs(rows, [], localMap)
  // CE 四区新行表止步于此（不在提取行号展平面内）
  if (kind === 'setnote' || kind === 'cover') return
  // 提取行引用（captureRow/when 树 rN.组名）：展平键=轨内键+基位偏移
  const globalMap: CondxRowNoMap = {}
  for (const key of Object.keys(localMap)) {
    const from = Number(key)
    const to = localMap[from]
    globalMap[from + offset] = (to === undefined ? from : to) + offset
  }
  condxMoveRemapRefs([], extractionRows.value, globalMap)
  rekeyOccurDriftByMap(globalMap)
}

// 摘要行（一行人话）：先序递归拼接（组=圆括号包成员、接词随行、行号=全局先序
// 号）；目录行多段模板与作用域附件按直译句呈现（refLabelOf 解析供给方完整
// 描述——决策7 前端镜像，与弹窗行卡/后端 patternSummary 同源）。
const condxSummary = computed((): string => {
  const flat = condxFlatRows(activeCondxRows.value)
  if (!flat.length) return '（无条件行）'
  return condxRowsSummary(activeCondxRows.value, { refLabelOf: refRuleLabel })
})

// —— 位次漂移 diff（风险1 缓解）：编辑会话内模板变更前后位次表对照 ——

// 上一快照（按展平行号存位次表）与漂移结果（行号→受影响组名+显示词）；弹窗
// 打开时复位基线，模板每变一次即 diff+刷新。
let occurSnapshot = new Map<number, CondxOccEntry[]>()
const occurDrift = ref<Record<number, { group: string; word: string }[]>>({})

function refreshOccurDrift(rows: CondxRowForm[]): void {
  const flat = condxFlatRows(rows)
  const next = new Map<number, CondxOccEntry[]>()
  for (const f of flat) next.set(f.row, condxRowAllPlaceholders(f.condx))
  // 行集结构变化（加/删行导致展平行号重排）时放弃对照、重建基线——位次漂移
  // 检测只覆盖「行集稳定、行内模板变更」的编辑形态（风险1 主形态）；行号重排
  // 的引用失效由既有「已不在上半声明」校验兜底。
  const stable = flat.length === occurSnapshot.size && flat.every((f) => occurSnapshot.has(f.row))
  const drift: Record<number, { group: string; word: string }[]> = {}
  if (stable) {
    for (const f of flat) {
      const before = occurSnapshot.get(f.row)
      if (!before) continue
      const after = next.get(f.row) || []
      if (condxOccurEntriesEqual(before, after)) {
        // 本行位次表未变：沿用既有漂移提示——跨多次无关编辑保留，直至该行
        // 模板再变（重算）或漂移被修复（重算为空）。
        if (occurDrift.value[f.row]) drift[f.row] = occurDrift.value[f.row]
        continue
      }
      const hit = condxOccurDrift(before, after)
      if (hit.length) drift[f.row] = hit
    }
  }
  occurSnapshot = next
  occurDrift.value = drift
}

// 位次表是否未变（签名序列逐一相等——位次表由模板确定性地推导，签名同序即同表）。
function condxOccurEntriesEqual(a: CondxOccEntry[], b: CondxOccEntry[]): boolean {
  return a.length === b.length && a.every((e, i) => e.sig === b[i].sig)
}

watch(
  () => [condxRows.value, condxParsed.value, workForm.value.tracks.map((t) => t.rows), noteForm.value.notes.flatMap((n) => [n.targetRows, n.sourceRows]), worksetForm.value.memberRows] as const,
  () => refreshOccurDrift(activeCondxRows.value),
  { deep: true }
)

// 全部漂移项展平（提取行 when/接线文本反查用）。
function allOccurDrift(): { row: number; group: string; word: string }[] {
  const out: { row: number; group: string; word: string }[] = []
  for (const rowNo of Object.keys(occurDrift.value)) {
    for (const d of occurDrift.value[Number(rowNo)] || []) {
      out.push({ row: Number(rowNo), group: d.group, word: d.word })
    }
  }
  return out
}

// 提取行的漂移提示：capture 引用受影响组名，或 when 条件（含组合接线限定名
// rN.组名）文本命中受影响组名（词边界防 tag 命中 tag__2）。
// 行内漂移提示（模板面/值校验面）随条件行区块迁入 CondxRowsEditor，经
// occurDrift prop 读取本组件刷新结果。结构规则面走按卡引用（决策22）、无行号
// 寻址面，恒无漂移提示。
function extractionDriftWarn(row: ExtractionRow): string {
  if (isStructureFace.value) return ''
  const drift = allOccurDrift()
  if (!drift.length) return ''
  if (row.from === 'capture' && row.captureName) {
    const hit = drift.find((d) => d.row === row.captureRow && d.group === row.captureName)
    if (hit) return `⚠ 第 ${hit.row} 行模板里占位词的出现顺序已变化：{${hit.word}} 的指向可能已改变，请复核本行引用`
  }
  if (row.when != null) {
    const text = JSON.stringify(row.when)
    for (const d of drift) {
      const re = new RegExp(`(^|[^A-Za-z0-9_])${d.group.replace(/[$()*+.?[\\\]^{|}]/g, (s) => `\\${s}`)}(?![A-Za-z0-9_])`)
      if (re.test(text)) {
        return `⚠ 生效条件（when）/条件表达式引用的占位词出现位置已变化（第 ${d.row} 行 {${d.word}}），请复核本行条件`
      }
    }
  }
  return ''
}

// JSON 模式下边输入边解析：合法即刷新清单/摘要，非法就地显示错误位置、不丢输入
watch(condxText, () => {
  if (!condxJsonMode.value) return
  const parsed = tryParseJSON(condxText.value)
  if (parsed.ok && Array.isArray(parsed.value)) {
    condxParsed.value = parsed.value as CondxRowForm[]
    condxError.value = condxRowsError(condxParsed.value)
  } else if (parsed.ok) {
    condxError.value = '顶层须为 JSON 数组（条件行列表）'
  } else {
    condxError.value = parsed.error || '解析失败'
  }
})

// 进入 JSON 高级模式：现行行表序列化为原文（双向同步——结构化改动能带进 JSON）
function toggleCondxJson(): void {
  if (condxJsonMode.value) {
    // 切回结构化：须先通过解析（失败留在 JSON 模式、显示错误位置、不丢输入）
    const parsed = tryParseJSON(condxText.value)
    if (!parsed.ok || !Array.isArray(parsed.value)) {
      condxError.value = parsed.ok ? '顶层须为 JSON 数组（条件行列表）' : parsed.error || '解析失败'
      return
    }
    const rows = normalizeCondxRows(parsed.value)
    if (!rows) {
      condxError.value = '顶层须为 JSON 数组（条件行列表）'
      return
    }
    // 切回结构化：旧词 {键}/{作品} 书写归一显示为 {公共段}/{作品标识}（保存即落档新词）
    condxRows.value = condxNormalizeRows(rows)
    condxParsed.value = null
    condxJsonMode.value = false
    condxError.value = condxRowsError(condxRows.value)
    return
  }
  condxText.value = JSON.stringify(activeCondxRows.value, null, 2)
  condxJsonMode.value = true
  const parsed = tryParseJSON(condxText.value)
  if (parsed.ok && Array.isArray(parsed.value)) {
    condxParsed.value = parsed.value as CondxRowForm[]
    condxError.value = condxRowsError(condxParsed.value)
  }
}

// —— 提取段行：增删与行级就地校验（组引用存在性随上半联动） ——

function extractionRowHint(row: ExtractionRow): string {
  if (isStructureFace.value) {
    // 结构规则面（决策22·第九版）：来源恒占位词、按卡引用、无 when/行号。
    if (!row.dimension) return '须选择维度'
    if (row.when != null) return '结构规则的提取动作不支持生效条件（when）——请删除本行的条件'
    if (row.from !== 'capture') return '结构规则的提取来源只支持占位词（capture）——请改回占位词来源'
    if (row.cardKind === '') return '须选择取值来源（文件类别/成员条件）'
    if (!row.captureName) return '须选择占位词'
    if (!cardCaptureOptions(row).some((option) => option.value === row.captureName)) {
      return '引用的占位词已不在所选区域的模板里'
    }
    return ''
  }
  if (!row.dimension) return '须选择维度'
  if (row.from === 'capture') {
    if (!row.captureName) return '须选择占位词'
    if (!declaredCaptures.value.has(`${row.captureRow}/${row.captureName}`)) return '引用的占位词已不在匹配条件里声明'
  }
  if (row.from === 'refCapture') {
    if (!row.refRule || !row.captureName) return '须选择被引用规则·占位词'
    if (refScopeProviderIds.value.indexOf(row.refRule) < 0) return '被引用规则不在本规则目录行的「引用目录规则」条件中'
    // 失效＝被引用规则改过模板/被引用规则悬空——行级标红锚文案
    if (!declaredRefCaptures.value.has(`${row.refRule}/${row.captureRow}/${row.captureName}`)) {
      return '引用的占位词已不在被引用规则里声明'
    }
  }
  if (row.from === 'scan') {
    // 帧五可裁点①：仅库内集合维度可扫描（作者/标签/作品集）。
    if (!SCAN_DIMENSIONS.includes(row.dimension)) return '库内比对仅支持 作者/标签（无库内集合的维度不适用）'
    if (!SCAN_SCOPE_OPTIONS.some((s) => s.value === (row.scanScope || 'path'))) return '须选择扫描范围'
  }
  if ((row.from === 'constant' || row.from === 'adjudication') && !row.constant.trim()) {
    return '常量来源须填写固定文本'
  }
  return ''
}

// scan 行的维度下拉只列可扫描维度（作者/标签——作品集维度已退役）。
function dimOptionsOf(row: ExtractionRow): { value: string; label: string }[] {
  if (row.from === 'scan') return DIMENSION_OPTIONS.filter((d) => SCAN_DIMENSIONS.includes(d.value))
  return DIMENSION_OPTIONS
}

// scan 行说明文案里的库内集合名（作者/标签）。
function scanDimLabel(dim: string): string {
  const hit = DIMENSION_OPTIONS.find((d) => d.value === dim)
  return hit ? hit.label : dim
}

function extractionRowHasOtherConds(row: ExtractionRow): boolean {
  return hasOtherConds(row.when)
}

function addExtractionRow(): void {
  extractionRows.value.push({
    dimension: 'author',
    from: 'capture',
    captureName: '',
    captureRow: 1,
    refRule: '',
    constant: '',
    scanScope: 'path',
    roleName: '',
    seqOnly: false,
    when: null,
    cardKind: '',
    cardTrack: '',
    cardGroup: 0
  })
}

function removeExtractionRow(index: number): void {
  extractionRows.value.splice(index, 1)
}

// 提取段 JSON 高级模式（复杂 when 树直通原文）：进入=行序列化（seqOnly 已并入），
// 切回=解析重建行（seqOnly 从 when 重新派生，往返不丢）
function toggleExtractionsJson(): void {
  if (extractionsJsonMode.value) {
    const parsed = tryParseJSON(extractionsText.value)
    if (!parsed.ok) {
      extractionsError.value = parsed.error || '解析失败'
      return
    }
    if (!Array.isArray(parsed.value)) {
      extractionsError.value = '顶层须为 JSON 数组'
      return
    }
    extractionRows.value = (parsed.value as ExtractionActionJSON[]).map(actionToRow)
    extractionsJsonMode.value = false
    extractionsError.value = ''
    return
  }
  extractionsText.value = JSON.stringify(rowsToActions(), null, 2)
  extractionsJsonMode.value = true
  extractionsError.value = ''
}

// —— setAdjust 模式指派态（剧本E 语义随迁） ——

type Dest = '' | 'author' | 'title' | 'tag' | 'collection' | 'variable' | 'anchor' | 'seq'

const assignMap = ref<Record<string, string>>({})
const memberOnly = ref(true)
let adjustBaseline = ''

function dimLabel(dim: string): string {
  switch (dim) {
    case 'author': return '作者'
    case 'title': return '作品名'
    case 'collection': return '作品集'
    case 'tag': return '标签'
    default: return dim
  }
}

function clueValueText(c: ClueView): string {
  return c.kind === 'dirLevelStripped' ? `${c.label}（剥壳 → ${c.value}）` : c.value
}

// 线索指派可选目的地（按线索类别）——与原调整面同款：序号段→序号/不用；序列
//（setSeqKey，剧本E——值=群键/公共前缀，与文件名段行同权限，指集名即「集名=
// 群键」）→集名/作者/作品名/标签/不用；文件名段→集名组合/可变/作者/作品名/
// 标签/不用；目录名分段→集名组合/可变/作者/不用（可勾多段连续组合）；目录层
//（含剥壳变体）→作者/作品名/标签/目录锚定/不用；库根名/其余→维度/不用。
function destOptionsOf(c: ClueView): { value: Dest; label: string }[] {
  if (c.kind === 'setSeq') {
    return [
      { value: 'seq', label: '序号' },
      { value: '', label: '不用' }
    ]
  }
  if (c.kind === 'setSeqKey') {
    return [
      { value: '', label: '不用' },
      { value: 'collection', label: '作品集名' },
      { value: 'author', label: '作者' },
      { value: 'title', label: '作品名' },
      { value: 'tag', label: '标签' }
    ]
  }
  if (c.kind === 'setSeg') {
    return [
      { value: '', label: '不用' },
      { value: 'collection', label: '作品集名（可多段组合）' },
      { value: 'variable', label: '逐件可变' },
      { value: 'author', label: '作者' },
      { value: 'title', label: '作品名' },
      { value: 'tag', label: '标签' }
    ]
  }
  if (c.kind === 'setDirSeg') {
    return [
      { value: '', label: '不用' },
      { value: 'collection', label: '作品集名（可多段组合）' },
      { value: 'variable', label: '逐件可变' },
      { value: 'author', label: '作者' }
    ]
  }
  if (c.kind === 'dirLevel' || c.kind === 'dirLevelStripped') {
    return [
      { value: '', label: '不用' },
      { value: 'author', label: '作者' },
      { value: 'title', label: '作品名' },
      { value: 'tag', label: '标签' },
      { value: 'anchor', label: '限定目录名' }
    ]
  }
  return [
    { value: '', label: '不用' },
    { value: 'author', label: '作者' },
    { value: 'title', label: '作品名' },
    { value: 'tag', label: '标签' }
  ]
}

// 单选目的地互斥：作者/作品名/目录锚定/序号各至多一条线索持有——新指派挤掉
// 旧持有（集名组合/标签/可变允许多条）。
const SINGLE_DESTS: Dest[] = ['author', 'title', 'anchor', 'seq']

function onAssignChange(clueRef: string): void {
  const dest = assignMap.value[clueRef]
  if (!dest || SINGLE_DESTS.indexOf(dest as Dest) < 0) return
  for (const c of (props.suggestion && props.suggestion.clues) || []) {
    if (c.ref !== clueRef && assignMap.value[c.ref] === dest) assignMap.value[c.ref] = ''
  }
}

// 行级就地提示（剧本E 失败路径；保存校验照旧由后端拒绝）：①同一维度（集名）指了
// 互斥多来源（序列/文件名段/目录段混指）→「一个维度只能有一个来源」；②目录段
// 组合不连续 →「目录段组合须为连续段」。
function collectionFamilyOf(c: ClueView): string {
  if (c.kind === 'setSeqKey') return 'seq'
  if (c.kind === 'setDirSeg') return 'dir'
  if (c.kind === 'setSeg') return 'file'
  return 'other'
}

function clueRowHint(c: ClueView): string {
  const sugg = props.suggestion
  if (!sugg || (assignMap.value[c.ref] || '') !== 'collection') return ''
  const holders = (sugg.clues || []).filter((x) => (assignMap.value[x.ref] || '') === 'collection')
  const families = new Set(holders.map(collectionFamilyOf))
  if (families.size > 1) return '一个维度只能有一个来源'
  if (collectionFamilyOf(c) === 'dir') {
    const ords = holders
      .filter((x) => x.kind === 'setDirSeg')
      .map((x) => x.ordinal || 0)
      .sort((a, b) => a - b)
    for (let i = 1; i < ords.length; i++) {
      if (ords[i] !== ords[i - 1] + 1) return '目录段组合须为连续段'
    }
  }
  return ''
}

// 还原默认指派（剧本E 默认跟随识别形态的应答预填值）
function resetAssignDefaults(): void {
  const sugg = props.suggestion
  if (!sugg) return
  const next: Record<string, string> = {}
  for (const c of sugg.clues || []) next[c.ref] = ''
  for (const ref of sugg.defaultCollectionSegRefs || []) next[ref] = 'collection'
  for (const ref of sugg.defaultVariableSegRefs || []) next[ref] = 'variable'
  if (sugg.defaultSeqSegRef) next[sugg.defaultSeqSegRef] = 'seq'
  if (sugg.defaultAuthorClueRef) next[sugg.defaultAuthorClueRef] = 'author'
  assignMap.value = next
  memberOnly.value = sugg.defaultMemberOnly === true
}

// 调整面脏标志（供父组件切换选中目标前的未保存确认）
const adjustDirty = computed((): boolean => {
  if (props.mode !== 'setAdjust') return false
  return JSON.stringify({ a: assignMap.value, m: memberOnly.value }) !== adjustBaseline
})

watch(adjustDirty, (dirty) => emit('dirty-change', dirty))

// —— 打开时取初始值（destroy-on-close：每次打开重建，取消后再开回上次保存态） ——

function initFromProps(): void {
  if (props.mode === 'rule') {
    const rule = props.rule
    descInput.value = (rule && rule.description) || ''
    enabledInput.value = rule ? rule.enabled !== false : true
    // ✚1 类别与结构编辑面装载（阶段8/9；✚21 决策25）：category=work 装作品结构
    // 表单（按类型规约补全轨骨架）、category=workset 装作品集结构表单（✚7/✚19）、
    // category=note 装说明结构表单（✚24）；元数据类别沿条件行编辑面。各形态字段
    // 互斥（内核 prepareRuleEntryJSON 保证），按类别分流装载。
    categoryInput.value = rule && rule.category === 'work'
      ? 'work'
      : rule && rule.category === 'workset'
        ? 'workset'
        : rule && rule.category === 'note' ? 'note' : ''
    const structure = (rule && rule.structure) || null
    workForm.value = rule && rule.category === 'work' && structure
      ? workStructureFormOf(structure as WorkStructureInput, props.aggTypes || [])
      : { workType: '', tracks: [] }
    noteForm.value = rule && rule.category === 'note' && structure
      ? noteStructureFormOf(structure as NoteStructureInput)
      : noteStructureFormOf(null)
    worksetForm.value = rule && rule.category === 'workset' && structure
      ? worksetStructureFormOf(structure as WorksetStructureInput)
      : worksetStructureFormOf(null)
    workExpandedRoles.value = new Set()
    condxRowEditOwner.value = null
    condxRowEditRootRows.value = null
    const synth = (rule && rule.synthesis) || {}
    roleRows.value = ((synth.roles || []) as { source: string; roleName: string }[]).map((r) => ({
      source: r.source || 'filename',
      roleName: r.roleName || ''
    }))
    dimRows.value = ((synth.dimPolicies || []) as { dimension: string; strategy: string }[]).map((d) => ({
      dimension: d.dimension || 'title',
      strategy: d.strategy || 'union'
    }))
    // 显式复位跨开关存留的编辑态（AutoHeightDialog destroy-on-close 只销毁插槽
    // 内容，本组件 setup 态跨开关存留——每个字段都须重置后再按初值分支）
    condxJsonMode.value = false
    condxText.value = ''
    // 元数据类别编辑面复位（结构规则不落规则级条件行——workset/work 装结构表单）
    const defaultRows = (): CondxRowForm[] => [
      {
        connector: '',
        negated: false,
        condition: { target: 'file', format: { mode: 'template', tpl: '【{作者}】{标题}' }, badges: [], attach: [] },
        group: null
      }
    ]
    if (!rule || (rule.isNew && !Array.isArray(rule.conditions))) {
      condxRows.value = defaultRows()
    } else if (Array.isArray(rule.conditions)) {
      // 旧档 {键}/{作品} 模板归一显示为 {公共段}/{作品标识}（与保存载荷构造同一归一函数——
      // 弹窗所见即保存所得）；复制条目（isNew+携内容）同路装载
      condxRows.value = condxNormalizeRows(cloneJSON(rule.conditions)) as CondxRowForm[]
    } else if (rule.conditions != null) {
      // 历史坏档（conditions 非数组）：原文进 JSON 高级模式，避免结构化缺省
      // 形态静默改写档案内容（旧词归一为语义等价换词，不属于形态改写）
      condxJsonMode.value = true
      condxText.value = JSON.stringify(condxNormalizeRows(rule.conditions), null, 2)
    } else {
      // 无 conditions 键的历史残档：缺省模板行起步（既有行为不变）
      condxRows.value = defaultRows()
    }
    condxError.value = ''
    condxParsed.value = null
    if (condxJsonMode.value) {
      const parsed = tryParseJSON(condxText.value)
      if (parsed.ok && Array.isArray(parsed.value)) {
        condxParsed.value = parsed.value as CondxRowForm[]
      } else {
        condxError.value = parsed.ok ? '顶层须为 JSON 数组（条件行列表）' : parsed.error || '解析失败'
      }
    } else {
      condxError.value = condxRowsError(condxRows.value)
    }
    // 位次漂移基线复位（编辑会话内模板变更前后对照的「前」快照——打开弹窗
    // 取值不算变更，不产生漂移提示）
    occurSnapshot = new Map(condxFlatRows(activeCondxRows.value).map((f) => [f.row, condxRowAllPlaceholders(f.condx)] as const))
    occurDrift.value = {}
    // 旧聚合产出的编辑态还原已随决策7 退役：aggregate/metadataFile/workSetAggregation
    // 键的条目内核载入即跳过（载入失败行），编辑弹窗不再读取这些键。
    extractionsJsonMode.value = false
    extractionsText.value = ''
    // 复制条目（isNew+携提取数组）装载其内容；新建缺省样例起步。结构规则面
    //（work/workset）新建=空提取集起步——缺省样例是元数据面的行寻址形态
    //（captureName+row），对结构面是非法形态（须按卡引用，决策22）；编辑/复
    // 制既有结构规则按卡引用数组原样装载。
    const rawExtractions: unknown = isStructureFace.value
      ? Array.isArray(rule && rule.extractions)
        ? rule.extractions
        : []
      : !rule
        ? NEW_EXTRACTIONS_SAMPLE
        : rule.isNew && !Array.isArray(rule.extractions)
          ? NEW_EXTRACTIONS_SAMPLE
          : rule.extractions
    if (Array.isArray(rawExtractions)) {
      extractionRows.value = (cloneJSON(rawExtractions) as ExtractionActionJSON[]).map(actionToRow)
    } else {
      // 非数组历史坏档：保原文进 JSON 高级模式（缺省=空规则，结构化空行集）
      extractionRows.value = []
      if (rawExtractions != null) {
        extractionsJsonMode.value = true
        extractionsText.value = JSON.stringify(rawExtractions, null, 2)
      }
    }
    extractionsError.value = ''
    return
  }
  assignMap.value = cloneJSON(props.initialAssigns || {})
  memberOnly.value = props.initialMemberOnly === true
  adjustBaseline = JSON.stringify({ a: assignMap.value, m: memberOnly.value })
  emit('dirty-change', false)
}

watch(
  () => props.state,
  (open) => {
    if (open) initFromProps()
    // 主弹窗关闭时随关条件编辑弹窗（避免对已不在场行树的陈旧草稿会话做回写）
    else condxRowDialogState.value = false
  },
  { immediate: true }
)

// —— 保存 / 取消 ——

function cancel(): void {
  emit('update:state', false)
}

// rule 模式保存载荷构造（含全部闸门：JSON 合法性/条件行完整/提取行校验——
// 不过就地标红返回 null）。保存与命中预览共用本构造路径：预览载荷即
// 归一后的保存草稿（{公共段}/{作品标识} 旧词归一在 conditions 构造层执行），非原始表单值——
// 预览=保存后口径。
function buildRulePayload(): RuleSavePayload | null {
  // 作品规则（结构编辑面，阶段8）：闸门走结构清单（workStructureFormErrors
  // ——必含轨留空/参与的轨标识为空两处必拦，其余按后端校验同序镜像），载荷=category+structure
  if (isWorkFace.value) return buildWorkRulePayload()
  // 作品集规则（✚7/✚19 编辑面，阶段9）：闸门走 worksetStructureFormErrors
  //（成员条件非空/归集依据三选一/占位词声明面——镜像内核 validateWorksetStructure），
  // 载荷=category+structure（members/grouping/name；不落 conditions——内核拒收）
  if (isWorksetFace.value) return buildWorksetRulePayload()
  // 说明规则（✚21/✚24 编辑面，CF 决策26/27）：闸门走 noteGateErrors（镜像内核
  // validateNoteStructure＋决策25 收窄的提取动作/合成策略拒收），载荷=
  // category+structure（只落 notes；提取动作与合成策略恒空——说明规则页没有
  // 「产出」区与「合成策略」区，内核携非空即拒）
  if (isNoteFace.value) return buildNoteRulePayload()
  // JSON 合法性闸门：识别/提取任一停在 JSON 模式且解析不过 → 不关窗不保存
  if (condxJsonMode.value) {
    if (condxError.value || !condxParsed.value) return null
  }
  // 条件行完整性闸门（v4·元数据类别）：行表校验不过 → 行内已标红，此处拦住
  if (!condxJsonMode.value) {
    const rowErr = condxRowsError(condxRows.value)
    if (rowErr) {
      condxError.value = rowErr
      return null
    }
  }
  // 模板尾内联扩展名守卫（决策8 甲案·与内核同口径）：文件名行模板对去扩展名
  // 的文件名求值，尾字面白名单扩展名恒不命中——保存拦截并指路「扩展名是」
  // 附加条件（结构化与 JSON 高级模式同拦）
  {
    const metaTailExtErr = condxFileRowInlineExtError(
      condxJsonMode.value ? condxParsed.value ?? [] : condxRows.value
    )
    if (metaTailExtErr) {
      condxError.value = metaTailExtErr
      return null
    }
  }
  // 保存载荷构造层统一执行旧词归一（{键} → {公共段}、{作品} → {作品标识}，
  // 语义等价）：结构化与
  // JSON 高级模式同路径——JSON 手写 {键}/{作品} 保存亦落档新词
  const conditions = condxNormalizeRows(condxJsonMode.value ? condxParsed.value : condxRows.value)
  const built = buildExtractionsPayload()
  if (!built.ok) return null
  const extractions = built.value
  const rule = props.rule
  // 落档类别：✚1 选择器生效——元数据规则缺省类别（category 键省略）；旧聚合
  // 模型（aggregate 推导与 identity/aggregate/metadataFile/workSetAggregation
  // 旧产出键）已随决策7 退役、载荷恒不产出这些键（内核读到即整条拒收）
  return {
    id: rule && !rule.isNew ? rule.id : '',
    description: descInput.value,
    source: (rule && rule.source) || 'manual',
    enabled: enabledInput.value,
    conditions: conditions,
    extractions: extractions,
    synthesis: {
      dimPolicies: dimRows.value.filter((d) => d.dimension && d.strategy),
      roles: roleRows.value.filter((r) => r.source && r.roleName)
    }
  }
}

// 提取段载荷构造（保存与作品结构载荷共用；不过=ok:false，extractionsError 就地
// 标红）：JSON 高级模式=解析+占位词引用校验；结构化=行级校验+行序列化
function buildExtractionsPayload(): { ok: true; value: unknown } | { ok: false } {
  if (extractionsJsonMode.value) {
    const parsed = tryParseJSON(extractionsText.value)
    if (!parsed.ok) {
      extractionsError.value = parsed.error || '解析失败'
      return { ok: false }
    }
    if (!Array.isArray(parsed.value)) {
      extractionsError.value = '顶层须为 JSON 数组'
      return { ok: false }
    }
    extractionsError.value = ''
    // 占位词引用校验（JSON 模式）：引用未声明「行N·{词}」→ 行号化错误就地列出
    const problems: string[] = []
    ;(parsed.value as ExtractionActionJSON[]).forEach((action, i) => {
      if (action && action.from === 'capture' && action.captureName) {
        const rowNo = action.row || 1
        if (!declaredCaptures.value.has(`${rowNo}/${action.captureName}`)) {
          problems.push(`第 ${i + 1} 行引用占位词「第 ${rowNo} 行·{${action.captureName}}」未在匹配区声明`)
        }
      }
      if (action && action.from === 'refCapture') {
        const rowNo = action.row || 1
        const inProviders = refScopeProviderIds.value.indexOf(action.refRule || '') >= 0
        if (!action.refRule || !action.captureName || !inProviders || !declaredRefCaptures.value.has(`${action.refRule}/${rowNo}/${action.captureName}`)) {
          problems.push(`第 ${i + 1} 行：引用的占位词已不在被引用规则里声明`)
        }
      }
    })
    if (problems.length) {
      extractionsError.value = problems.join('；')
      return { ok: false }
    }
    return { ok: true, value: parsed.value }
  }
  // 结构化行：任一行级校验不过 → 行内已标红，此处拦住不保存
  if (extractionRows.value.some((row) => extractionRowHint(row))) return { ok: false }
  return { ok: true, value: rowsToActions() }
}

// 作品规则（结构编辑面）保存载荷构造（阶段8 续做）：structure=阶段1 落档形态
//（workStructureToSave——键序 workType/tracks 逐键对齐内核 json 标签；轨=
// role/rows/identity，notes/grouping 不落——说明文件迁入说明规则〔决策25〕、
// 归集依据属作品集规则〔决策20〕），键序紧跟 category；conditions 不落（结构
// 声明取代）；提取段与合成策略照常并落（决策12：产出区只余「成员文件的元数据
// （可选）」）。
function buildWorkRulePayload(): RuleSavePayload | null {
  if (workGateErrors.value.length) return null
  const built = buildExtractionsPayload()
  if (!built.ok) return null
  const rule = props.rule
  return {
    id: rule && !rule.isNew ? rule.id : '',
    description: descInput.value,
    source: (rule && rule.source) || 'manual',
    enabled: enabledInput.value,
    category: 'work',
    structure: workStructureToSave(workForm.value),
    extractions: built.value,
    synthesis: {
      dimPolicies: dimRows.value.filter((d) => d.dimension && d.strategy),
      roles: roleRows.value.filter((r) => r.source && r.roleName)
    }
  }
}

// 作品集规则（✚7/✚19/✚25–✚28 编辑面）保存载荷构造（阶段9 / CE 阶段4）：
// structure=落档形态（worksetStructureToSave——键序 members/grouping/name /
// setMetadata/setNotes/cover/parent 逐键对齐内核 json 标签；分组=mode/（parts，
// manual 选法才落）；集名可空=键省略〔留空走兜底——决策13〕；CE 四区空=键省略），
// 键序紧跟 category；conditions 不落（workset 条目拒规则级条件行——内核
// prepareRuleEntryJSON）；提取段与合成策略照常并落（决策12：成员的元数据子卡；
// 集的元数据在 structure.setMetadata 里、不走提取段）。成员行号引用=成员区行先序
// 展平。
function buildWorksetRulePayload(form = worksetForm.value): RuleSavePayload | null {
  if (worksetStructureFormErrors(form).length) return null
  const built = buildExtractionsPayload()
  if (!built.ok) return null
  const rule = props.rule
  return {
    id: rule && !rule.isNew ? rule.id : '',
    description: descInput.value,
    source: (rule && rule.source) || 'manual',
    enabled: enabledInput.value,
    category: 'workset',
    structure: worksetStructureToSave(form),
    extractions: built.value,
    synthesis: {
      dimPolicies: dimRows.value.filter((d) => d.dimension && d.strategy),
      roles: roleRows.value.filter((r) => r.source && r.roleName)
    }
  }
}

const candidateConditionDraft = ref<CondxRowForm | null>(null)
const editingCandidateMember = computed(() =>
  !!props.candidateMode && condxRowDialogState.value && condxRowEditOwner.value?.kind === 'member'
)

function overlayCandidateCondition(rows: CondxRowForm[], target: CondxRowForm, draft: CondxRowForm): CondxRowForm[] {
  return rows.map((row) => {
    if (row === target) return { ...row, negated: draft.negated, condition: draft.condition }
    return Array.isArray(row.group)
      ? { ...row, group: overlayCandidateCondition(row.group, target, draft) }
      : row
  })
}

const candidateDraft = computed(() => {
  if (!props.candidateMode || !props.state || !isWorksetFace.value) return null
  let form = worksetForm.value
  if (editingCandidateMember.value) {
    const target = condxRowEditTarget.value
    const draft = candidateConditionDraft.value
    if (!target || !draft?.condition) return null
    form = { ...form, memberRows: overlayCandidateCondition(form.memberRows, target, draft) }
  }
  const payload = buildWorksetRulePayload(form)
  return payload ? JSON.stringify(payload) : null
})

const candidateDraftStarted = computed(() =>
  !!props.candidateMode && condxFlatRows(worksetForm.value.memberRows).length > 0
)

watch([candidateDraft, editingCandidateMember, candidateDraftStarted], ([payload, nested, started]) => {
  if (props.candidateMode) emit('candidate-draft', payload, nested, started)
}, { immediate: true })

watch(condxRowDialogState, (open) => {
  if (!open) candidateConditionDraft.value = null
}, { flush: 'sync' })

// 说明规则（✚21/✚24 编辑面）保存载荷构造（CF 决策26/27）：structure=落档形态
//（noteStructureToSave——只落 notes，说明项键序 name/target/source/link/content
// 逐键对齐内核 json 标签），键序紧跟 category；conditions 不落（note 条目拒规则级
// 条件行——内核 prepareRuleEntryJSON）；提取动作与合成策略恒空（决策25 收窄⑤
// ——说明规则页没有「产出」区与「合成策略」区，携非空即拒；noteGateErrors 在
// 表单态残留别的类别面的行时同样拦下）。
function buildNoteRulePayload(): RuleSavePayload | null {
  if (noteGateErrors.value.length) return null
  const rule = props.rule
  return {
    id: rule && !rule.isNew ? rule.id : '',
    description: descInput.value,
    source: (rule && rule.source) || 'manual',
    enabled: enabledInput.value,
    category: 'note',
    structure: noteStructureToSave(noteForm.value),
    extractions: [],
    synthesis: { dimPolicies: [], roles: [] }
  }
}

function save(): void {
  if (props.mode === 'rule') {
    const payload = buildRulePayload()
    if (!payload) return
    emit('save', payload)
    return
  }
  // setAdjust：任一指派行级提示在场 → 拦住不保存（行内已标红）
  const sugg = props.suggestion
  if (sugg && (sugg.clues || []).some((c) => clueRowHint(c))) return
  emit('save', { assigns: assignMap.value, memberOnly: memberOnly.value })
}

// —— 命中预览（E 件·剧本三帧1-3）：按钮触发、不随表单实时联动；等待态/结果卡
// 与表单互不干扰，等待期间保存/取消行为保持既有 ——

// 预览可用性（帧3 判定）：父组件按库根会话在场性与识别快照态传入；缺省视为
// 可用（setAdjust 模式不渲染按钮，无消费面）。
const previewEnabled = computed((): boolean => props.previewAvailable !== false)

// 预览按钮文案（帧1/帧3 逐字）：等待态「预览中…」；禁用态「预览匹配（不可用）」；
// 常态「预览匹配」。
const previewButtonLabel = computed((): string => {
  if (props.previewing) return '预览中…'
  return previewEnabled.value ? '预览匹配' : '预览匹配（不可用）'
})

// 预览触发（帧1）：载荷走与保存同一条草稿构造路径（同一闸门与 {公共段}/{作品标识} 旧词归一）；
// 校验不过时不发请求（行内已标红、就地呈现）；等待/禁用态不可再点。
function preview(): void {
  if (props.previewing || !previewEnabled.value) return
  const payload = buildRulePayload()
  if (!payload) return
  emit('preview', payload)
}

// 结果卡关闭（帧2：可 [×] 关闭后改表单重试）——结果态归父组件，清空经事件上抛
function closePreview(): void {
  emit('preview-close')
}

// 样例行文案（帧2 模板「· {fileName}（{dirRelKey}）→ {result}」）：result 缺省
// （纯门组合退化形态）时仅文件名+目录，不渲染「→ 」尾巴。
function previewSampleLine(s: RulePreviewSampleView): string {
  const base = `· ${s.fileName}（${s.dirRelKey ?? ''}）`
  return s.result ? `${base}→ ${s.result}` : base
}
</script>

<style scoped>
/* 两段式规则编辑弹窗（剧本F）：主题令牌呈现（--app-* 家族） */
.li-red-header {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
  flex-wrap: wrap;
}

.li-red-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-red-header-note {
  font-size: 12px;
  color: var(--app-text-secondary);
  word-break: break-all;
}

.li-red-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 2px 4px;
}

.li-red-candidate-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.65fr) minmax(0, 1fr);
  gap: 16px;
}

.li-red-candidate-layout > .li-red-body {
  max-height: calc(86vh - 120px);
  min-width: 0;
  overflow: auto;
}

@media (max-width: 760px) {
  .li-red-candidate-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .li-red-candidate-layout > .li-red-body {
    max-height: calc(62vh - 135px);
  }
}

/* 用户终审反馈批（预览结果卡撑高弹窗→页面级原生滚动条）：结果卡在 footer 槽，
   而壳 AutoHeightDialog 的表单区封顶测量发生在 @open 时刻（卡未在场、footer 仅
   按钮行高），卡出现后 footer 增高不会反馈进壳的测量——弹窗被整体撑出视口、
   .el-overlay 出原生滚动条。此处卡在场时表单区同步收窄让位：弹窗总高 ≈
   头部+表单+按钮行+卡 ≤ 头部+（76vh-170px）+按钮行+min(24vh,220px) ≤ 100vh
   （170px≈头部+按钮行+弹窗内衬固定高度，含窄窗换行余量）。 */
.li-red-body--preview {
  max-height: calc(76vh - 170px);
}

.li-red-meta {
  display: flex;
  align-items: center;
  gap: 12px;
}

.li-red-meta .el-input {
  flex: 1;
}

.li-red-sec {
  display: flex;
  flex-direction: column;
  gap: 8px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  padding: 12px;
}

.li-red-sec-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.li-red-sec-head .li-red-sec-title {
  margin-right: auto;
}

.li-red-sec-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text-primary);
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
}

.li-red-sec-note {
  font-size: 12px;
  font-weight: normal;
  color: var(--app-text-secondary);
}

.li-red-summary {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
  word-break: break-all;
}

.li-red-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-text-secondary);
}

.li-red-error {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-color-danger);
  word-break: break-all;
}

.li-red-label {
  font-size: 12px;
  color: var(--app-text-regular);
}

/* 捕获组声明清单（名称 + 来源正则） */
.li-red-caps {
  display: flex;
  flex-direction: column;
  gap: 4px;
  border: 1px dashed var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  padding: 8px 10px;
}

.li-red-cap-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}

.li-red-cap-name {
  flex-shrink: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--app-color-primary);
}

/* 重复段词标注（多值产出）：提取段可引用、三面禁引的清单提示 */
.li-red-cap-multi {
  flex-shrink: 0;
  font-size: 11px;
  line-height: 1;
  padding: 2px 5px;
  border-radius: var(--app-radius);
  border: 1px solid var(--app-border-color-light);
  color: var(--app-text-secondary);
}

.li-red-cap-expr {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: Consolas, 'Courier New', monospace;
}

.li-red-json-area :deep(textarea) {
  font-family: Consolas, 'Courier New', monospace;
  font-size: 12px;
  line-height: 1.6;
}

/* 产出卡（总览）：容器纵向承载恒定高度摘要行+可选展开编辑器；左缘 success 绿
   3px 竖条（与识别条件行主色蓝条色彩分野，行区域标识沿用） */
.li-out-card {
  display: flex;
  flex-direction: column;
  gap: 4px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-left: 3px solid var(--el-color-success);
  border-radius: var(--app-radius);
  padding: 0 10px;
}

.li-out-card.is-invalid {
  border-color: var(--app-color-danger);
}

/* 产出卡展开编辑区：主行（维度←来源）+ 副行（角色/条件/剥壳提示）+ 行级提示 */
.li-out-editor {
  display: flex;
  flex-direction: column;
  gap: 6px;
  border-top: 1px dashed var(--app-border-color-lighter, var(--app-border-color-light));
  padding: 8px 0;
}

/* 产出卡摘要行（条目符号前缀已按 BT 决策5 全数去除，行首即文案） */
.li-red-ex-main {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.li-red-ex-dim {
  width: 110px;
}

.li-red-arrow {
  color: var(--app-text-secondary);
}

.li-red-ex-from {
  width: 170px;
}

.li-red-ex-capture {
  width: 200px;
}

.li-red-ex-const {
  width: 200px;
}

.li-red-ex-sub {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.li-red-strip-note {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-red-ex-scan {
  width: 150px;
}

.li-red-scan-note {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-red-ex-role {
  width: 130px;
}

.li-red-cond {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--app-text-regular);
  cursor: pointer;
}

.li-red-other {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.li-red-row-hint {
  margin: 0;
  font-size: 12px;
  color: var(--app-color-danger);
  word-break: break-all;
}

/* 合成策略（随旧表单随迁） */
.li-red-synth-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--app-text-regular);
}

.li-red-synth-head > span {
  margin-right: auto;
}

.li-red-inline-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.li-red-inline-select {
  width: 140px;
}

.li-red-inline-input {
  flex: 1;
}

/* setAdjust：草稿映射与表达式呈现 */
.li-red-maps {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.li-red-map {
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-size: 12px;
}

.li-red-map-dim {
  color: var(--app-text-primary);
  font-weight: 600;
}

.li-red-map-from {
  color: var(--app-text-secondary);
}

.li-red-drafts {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.li-red-draft {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12px;
}

.li-red-draft-id {
  color: var(--app-color-primary);
  word-break: break-all;
}

.li-red-draft-desc {
  color: var(--app-text-secondary);
  word-break: break-all;
}

/* setAdjust：线索指派行（剧本E） */
.li-red-clue-table {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.li-red-clue-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}

.li-red-clue-hint {
  flex-basis: 100%;
  font-size: 12px;
  color: var(--app-color-danger);
  word-break: break-all;
}

.li-red-clue-label {
  flex-shrink: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-red-clue-value {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.li-red-clue-select {
  flex-shrink: 0;
  max-width: 110px;
  font-size: 12px;
  color: var(--app-text-regular);
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius);
  background: var(--app-bg-surface);
  padding: 1px 4px;
}

/* 底部动作区：保存错误文案（父组件回填）+ 动作按钮；换行承载命中预览结果卡与
   说明小字（整行元素 flex-basis 100%） */
.li-red-footer {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.li-red-save-error {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  color: var(--app-color-danger);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.li-red-footer-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

/* —— 命中预览（E 件·剧本三）：结果卡（帧2）+ 失败文案/禁用态说明小字（帧3） —— */

/* 结果卡：弹窗底部整行、按钮行上方；只读呈现与表单互不干扰；高度封顶
   min(24vh, 220px)（超高样例在卡内样例区滚动，不再撑高 footer/弹窗——
   与 .li-red-body--preview 表单区收窄配套，见其注释） */
.li-red-preview-card {
  flex-basis: 100%;
  display: flex;
  flex-direction: column;
  gap: 6px;
  border: 1px solid var(--app-border-color-light);
  border-radius: var(--app-radius);
  background: var(--app-bg-surface);
  padding: 10px 12px;
  max-height: min(24vh, 220px);
}

/* 样例区自身内滚（SetRulePanel .li-sr-members 同款形态）；min-height:0 允许在
   卡封顶时收缩（flex 子项默认不缩破内容高） */
.li-red-preview-samples {
  min-height: 0;
  overflow-y: auto;
}

.li-red-preview-head {
  display: flex;
  align-items: center;
}

.li-red-preview-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-red-preview-close {
  margin-left: auto;
}

.li-red-preview-stat {
  margin: 0;
  font-size: 13px;
  color: var(--app-text-primary);
}

.li-red-preview-samples-label,
.li-red-preview-sample {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-text-regular);
  word-break: break-all;
}

.li-red-preview-note {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* 预览失败文案（RPC 失败/后端降级）与帧3 禁用态说明小字：按钮行下方整行 */
.li-red-preview-error {
  flex-basis: 100%;
  font-size: 12px;
  color: var(--app-color-danger);
  word-break: break-all;
}

.li-red-preview-unavailable {
  flex-basis: 100%;
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* 卡片总览区标题（「条件（N）」「产出（N）」） */
.li-red-zone-head {
  display: flex;
  align-items: center;
}

.li-red-zone-title {
  margin-right: auto;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

/* 引用行卡（与条件卡同款）：容器纵向承载恒定高度主行+可选展开区；左缘主色
   3px 竖条（识别条件行行区域标识沿用） */
.li-condx-card {
  display: flex;
  flex-direction: column;
  gap: 4px;
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-left: 3px solid var(--el-color-primary);
  border-radius: var(--app-radius);
  padding: 0 10px;
}

.li-condx-card.is-invalid {
  border-color: var(--app-color-danger);
}

/* 卡片主行：恒定一行高（高度显式约束——卡片高度不随条件内部复杂度增长） */
.li-condx-card-line {
  height: 40px;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: none;
}

.li-condx-card-no {
  flex: none;
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text-secondary);
}

/* 卡片摘要正文：单行截断（悬浮 title 看全文） */
.li-condx-card-tpl {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: var(--app-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 卡片徽标（引用/✗/⚠ 等）：小色块 */
.li-condx-card-flag {
  flex: none;
  font-size: 11px;
  line-height: 1;
  padding: 3px 5px;
  border-radius: var(--app-radius);
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  color: var(--app-text-secondary);
  white-space: nowrap;
}

.li-condx-card-flag.is-ref {
  color: var(--app-color-primary);
  border-color: var(--app-color-primary);
}

.li-condx-card-flag.is-warn {
  color: var(--app-color-warning, var(--app-text-secondary));
  border-color: var(--app-color-warning, var(--app-border-color-light));
}

.li-condx-card-flag.is-err {
  color: var(--app-color-danger);
  border-color: var(--app-color-danger);
}

/* 卡片展开区（引用行卡成员明细/产出卡编辑器入口共用） */
.li-condx-card-more {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: flex-start;
  border-top: 1px dashed var(--app-border-color-lighter, var(--app-border-color-light));
  padding: 6px 0 8px;
}

.li-condx-del {
  margin-left: auto;
}

/* W4 引用行卡展开区：候选下拉两行（描述 + ID 小字） */
.li-ref-select {
  width: 100%;
  max-width: 420px;
}

.li-ref-opt {
  display: flex;
  flex-direction: column;
  gap: 2px;
  line-height: 1.4;
  padding: 2px 0;
}

.li-ref-opt-desc {
  font-size: 13px;
  color: var(--app-text-primary);
}

.li-ref-opt-id {
  font-size: 11px;
  color: var(--app-text-secondary);
}

/* F：引用行下只读平铺成员条件行 */
.li-ref-flat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-left: 14px;
  padding-left: 10px;
  border-left: 2px solid var(--app-border-color-lighter, var(--app-border-color-light));
}

.li-ref-flat-line {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
  word-break: break-all;
}

/* D：引用行静态告警（✗ 单行序列零提取成员=红色警示）与提示（⚠ 成员独立产出） */
.li-ref-alert {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-color-danger);
  word-break: break-all;
}

/* D：提示级 ⚠（成员独立产出 / 镜像缺失） */
.li-ref-notice,
.li-red-mirror-warn {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-color-warning, var(--app-text-secondary));
  word-break: break-all;
}

/* F：提取段「来自供给方规则」分组头（转写提示小字常驻） */
.li-red-ref-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 4px 0;
}

.li-red-ref-group-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text-regular);
}

.li-red-ref-group-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--app-text-secondary);
}

/* —— 聚合规则编辑面（两级类别·剧本3）—— */

/* 类别选择行（新建首步）：[元数据规则] [聚合规则] 两枚可选按钮+类别说明小字 */
.li-red-cat {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.li-red-cat-note {
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* 条件编辑弹窗目标卡同款的类型按钮区与轨道分配行样式已随旧聚合弹窗退役——
   本组件 scoped 样式不再保留（阶段9 零引用收口） */

/* —— 作品规则结构编辑面（多文件结构性匹配独立成层方案·第八版 阶段8 续做：
      ✚1~✚6、✚18——✚13 弹窗与 ✚14 挂法已废）—— */

/* ✚1 类别行：标签+下拉+三类别说明小字 */
.li-red-category {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.li-wstruct-category {
  width: 160px;
  flex: none;
}

/* ✚2 类型行 */
.li-wstruct-typerow {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

/* ✚29 本集的值：归集依据行右侧的取值拼法（可换行——多行成员条件的两种拼法以
   「 / 」并列时会变长；等宽字体便于与占位词模板对照） */
.li-wstruct-value-note {
  min-width: 0;
  flex: 1;
  color: var(--app-text-secondary);
  font-family: var(--app-font-mono, monospace);
  font-size: 12px;
  line-height: 1.6;
  word-break: break-all;
}

.li-wstruct-type {
  width: 200px;
  flex: none;
}

/* ✚17 合并单行标题：标题后紧跟区块说明小字（旧区头的 margin-right:auto 不适用） */
.li-wstruct-zone-title {
  margin-right: 8px;
}

.li-wstruct-zonenote {
  margin-right: auto;
  flex: 1;
  min-width: 0;
  font-size: 12px;
  color: var(--app-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* ✚3 轨卡（已填/已展开）：纵向承载轨头+行编辑器；留空轨=细条卡（一行高） */
.li-wstruct-track {
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  padding: 6px 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.li-wstruct-thin {
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  padding: 0 10px;
}

.li-wstruct-track-head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  min-width: 0;
}

.li-wstruct-track-name {
  flex: none;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-wstruct-bound {
  flex: none;
  font-size: 12px;
  color: var(--app-text-secondary);
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  padding: 2px 8px;
}

.li-wstruct-spacer {
  flex: 1;
}

.li-wstruct-cell-label {
  flex: none;
  font-size: 12px;
  color: var(--app-text-primary);
}

.li-wstruct-dims {
  width: 170px;
  flex: none;
}

.li-wstruct-addrow {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
}

/* ✚24 说明文件卡三段（照已审图 structure-match-target-note）：段头=段名加粗+
   灰注（主文件/说明文件/对上条件）；段间留白隔开 */
.li-wstruct-subzone-head {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-top: 10px;
}

.li-wstruct-subzone-title {
  font-weight: 600;
  font-size: 14px;
  color: var(--app-text-primary);
}

/* 对上条件一对：拼接行容器（行下提示归属本对）；「等于」加号位同款分隔词；
   「删对」靠行尾 */
.li-wstruct-linkpair {
  margin-top: 4px;
}

.li-wstruct-eq {
  flex: none;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.li-wstruct-pair-del {
  margin-left: 4px;
}

/* ✚18 标识拼接行（轨卡/说明文件卡同一控件，按图改）：占位项=下拉、字面项=框上
   标「字面」小字的纯输入框（下拉选「字面分隔」即转字面项）；项间加号+每项后
   「删」+行尾「+ 加一项」；相邻两项都是占位项时行下提示（决策21③，不拦截——
   提示行复用 .li-red-hint） */
.li-wstruct-idrow {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.li-wstruct-id-label {
  flex: none;
  font-size: 13px;
  color: var(--app-text-secondary);
}

.li-wstruct-id-plus {
  flex: none;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text-secondary);
}

.li-wstruct-id-select {
  width: 150px;
  flex: none;
}

/* 字面项：框上「字面」小标（图 11px 灰字）+纯输入框 */
.li-wstruct-id-lit {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 1px;
  flex: none;
}

.li-wstruct-id-lit-label {
  font-size: 11px;
  line-height: 1;
  color: var(--app-text-secondary);
}

.li-wstruct-id-literal {
  width: 90px;
}

.li-wstruct-id-add {
  flex: none;
}

/* ✚19 手动拼接右注（图右侧灰注「（手动拼接时出现；候选项＝成员条件里的占位词）」
   ——拼接行下方右对齐一行） */
.li-wstruct-note-end {
  text-align: right;
}

/* ✚25 产出卡的两张子卡片（作品集页，各卡自计）：子卡外形同轨卡（边框+圆角+
   内衬），卡头=标题（计数）＋灰注＋右侧「+ 提取元数据」；非作品集页的清单容器
   只是同间距的纵向列（既有排版不变） */
.li-out-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.li-wstruct-subcard {
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  padding: 6px 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.li-wstruct-subcard-head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.li-wstruct-subcard-title {
  flex: none;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text-primary);
}

/* ✚26 内容去向标签（画法同规则管理页类别标：细边框小标签） */
.li-wstruct-content-tag {
  flex: none;
  font-size: 12px;
  color: var(--app-text-primary);
  border: 1px solid var(--app-border-color-lighter, var(--app-border-color-light));
  border-radius: var(--app-radius);
  padding: 2px 8px;
}

/* ✚25 集的元数据行：维度固定「简介」← 占位词下拉（来源只允许占位词） */
.li-wstruct-setmeta-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.li-wstruct-setmeta-dim {
  flex: none;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text-primary);
}
</style>
