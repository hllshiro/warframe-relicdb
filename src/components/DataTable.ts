/**
 * 通用数据表格：列定义 + 排序表头 + 行点击。
 * 单元格由列定义里的 cell() 返回 VNode 或字符串，复杂内容（出处 chip、掉落 chip）
 * 都在 cells.ts 里拼装，视图组件只负责「列是什么」。
 */
import { defineComponent, h, type PropType, type VNode } from 'vue';

export interface Column<T> {
  /** 列键，同时用于排序 */
  key: string;
  /** 表头文字 */
  label: string;
  /** 是否可排序 */
  sortable?: boolean;
  /** 单元格渲染 */
  cell: (row: T) => VNode | string | Array<VNode | string>;
  /** 单元格附加 class */
  cellClass?: string;
}

export const DataTable = defineComponent({
  name: 'DataTable',
  props: {
    columns: { type: Array as PropType<Array<Column<any>>>, required: true },
    rows: { type: Array as PropType<any[]>, required: true },
    sortKey: { type: String, default: '' },
    sortDir: { type: Number as PropType<1 | -1>, default: 1 },
    rowKey: { type: Function as PropType<(row: any) => string>, required: true },
    rowClass: { type: Function as PropType<(row: any) => string>, default: () => '' },
    sticky: { type: Boolean, default: true },
  },
  emits: {
    sort: (_key: string) => true,
    rowClick: (_row: any) => true,
  },
  setup(props, { emit }) {
    const arrowFor = (key: string): string => {
      if (!props.sortKey || props.sortKey !== key) return '⇅';
      return props.sortDir === 1 ? '▲' : '▼';
    };

    return () => {
      const head = h(
        'thead',
        {},
        [
          h(
            'tr',
            {},
            props.columns.map((col) =>
              h(
                'th',
                {
                  key: col.key,
                  class: col.sortable ? 'sortable' : '',
                  onClick: col.sortable ? () => emit('sort', col.key) : undefined,
                },
                [
                  col.label,
                  col.sortable
                    ? h('span', { class: 'arrow' }, arrowFor(col.key))
                    : null,
                ],
              ),
            ),
          ),
        ],
      );

      const body = h(
        'tbody',
        {},
        props.rows.length === 0
          ? [
              h(
                'tr',
                {},
                h(
                  'td',
                  { colspan: props.columns.length, class: 'empty-block' },
                  '没有匹配的记录，试试放宽筛选条件',
                ),
              ),
            ]
          : props.rows.map((row) =>
              h(
                'tr',
                {
                  key: props.rowKey(row),
                  class: props.rowClass(row),
                  onClick: (e: MouseEvent) => {
                    const target = e.target as HTMLElement | null;
                    if (target && target.closest('.noRowClick')) return;
                    emit('rowClick', row);
                  },
                },
                props.columns.map((col) =>
                  h('td', { key: col.key, class: col.cellClass ?? '' }, [
                    col.cell(row) as VNode | string,
                  ]),
                ),
              ),
            ),
      );

      return h('table', { class: props.sticky ? 'sticky1' : '' }, [head, body]);
    };
  },
});

export default DataTable;

