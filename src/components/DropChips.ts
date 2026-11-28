/** 掉落 chip 列表（供表格列与详情抽屉共用） */
import { defineComponent, type PropType, type VNode } from 'vue';
import type { RelicDropBrief } from '@shared/types.ts';
import { dropChips } from './cells.ts';

export const DropChips = defineComponent({
  name: 'DropChips',
  props: {
    drops: { type: Array as PropType<RelicDropBrief[]>, required: true },
    rarity: { type: String as PropType<'Common' | 'Uncommon' | 'Rare'>, default: 'Common' },
    onItem: { type: Function as PropType<(item: string) => void>, required: true },
  },
  setup(props) {
    return (): VNode => dropChips(props.drops, props.rarity, props.onItem) as unknown as VNode;
  },
});

export default DropChips;
