/** 部件拥有数量控件（`− 2 +`），抽屉里用；表格列直接用 cells.ts 的 ownStepper() */
import { defineComponent, type VNode } from 'vue';
import { ownStepper } from './cells.ts';

export const OwnStep = defineComponent({
  name: 'OwnStep',
  props: {
    /** 当前拥有数量 */
    count: { type: Number, required: true },
    /** 是否已凑齐 */
    filled: { type: Boolean, default: false },
    /** 无障碍提示用的名字 */
    label: { type: String, default: '' },
  },
  emits: {
    minus: () => true,
    plus: () => true,
  },
  setup(props, { emit }) {
    return (): VNode =>
      ownStepper({
        count: props.count,
        filled: props.filled,
        label: props.label,
        onMinus: () => emit('minus'),
        onPlus: () => emit('plus'),
      });
  },
});

export default OwnStep;
