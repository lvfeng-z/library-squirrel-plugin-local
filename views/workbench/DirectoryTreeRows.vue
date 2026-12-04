<template>
  <template v-for="row in rows" :key="row.key">
    <slot :row="row" />
    <el-collapse-transition v-if="row.expansionKey !== undefined && row.children?.length" @after-enter="emit('afterExpand')">
      <div v-if="expanded.has(row.expansionKey)">
        <DirectoryTreeRows :rows="row.children" :expanded="expanded" @after-expand="emit('afterExpand')">
          <template #default="{ row: child }">
            <slot :row="child" />
          </template>
        </DirectoryTreeRows>
      </div>
    </el-collapse-transition>
  </template>
</template>

<script setup lang="ts" generic="Row extends { key: string; expansionKey?: string; children?: Row[] }">
defineProps<{
  rows: Row[]
  expanded: ReadonlySet<string>
}>()
defineSlots<{ default(props: { row: Row }): unknown }>()
const emit = defineEmits<{ afterExpand: [] }>()
</script>
