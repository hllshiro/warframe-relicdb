/** 出处 chip 列表（供表格列与详情抽屉共用） */
import { defineComponent, type PropType, type VNode } from 'vue';
import type { RelicLocation } from '@shared/types.ts';
import { locList } from './cells.ts';

export const LocList = defineComponent({
  name: 'LocList',
  props: {
    locs: { type: Array as PropType<RelicLocation[]>, required: true },
    max: { type: Number, default: 3 },
    focus: { type: Function as PropType<(loc: RelicLocation) => void>, required: true },
  },
  setup(props) {
    return (): VNode => locList(props.locs, props.focus, props.max) as unknown as VNode;
  },
});

export default LocList;
