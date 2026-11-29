/** 一列遗物 chip（部件表「在库出处 / 全部出处」、物品总览「需要的在库遗物」共用） */
import { defineComponent, h, type PropType, type VNode } from 'vue';
import { relicChip } from './cells.ts';
import { dRelic } from '@/core/format.ts';

export const RelicChipList = defineComponent({
  name: 'RelicChipList',
  props: {
    names: { type: Array as PropType<string[]>, required: true },
    /** 判断某个遗物是否已入库（加删除线） */
    isVaulted: { type: Function as PropType<(name: string) => boolean>, default: () => false },
    /** 把英文遗物名转成中文显示（`Axi A21` → `后纪 A21`） */
    label: { type: Function as PropType<(name: string) => string>, default: dRelic },
    onOpen: { type: Function as PropType<(name: string) => void>, required: true },
    emptyText: { type: String, default: '—' },
  },
  setup(props) {
    return (): VNode => {
      if (!props.names.length) {
        return h('span', { class: 'locs-none' }, props.emptyText);
      }
      return h(
        'span',
        { class: 'srcs' },
        props.names.map((n) => relicChip(n, props.isVaulted(n), props.onOpen, props.label(n))),
      );
    };
  },
});

export default RelicChipList;
