/**
 * 前端与 Go 之间的唯一通道。
 *
 * 应用内：window.mygo.call / window.mygo.on，方法名就是 Go 侧的名字，
 * 例如 "API.Dataset"。名字由 MyGo 按「Go 类型名.方法名」生成（*API 去指针得
 * API），所以 Go 那边改了类型名或方法名，这里必须跟着改。
 *
 * 应用外（纯浏览器打开 http://localhost:5173）：hasBridge = false，
 * 调用直接 reject 并给出指引。data/ 不在前端构建产物里，所以没有降级路径——
 * 假装能 fetch 只会制造难查的 404。
 */

/** 没有桥时的统一错误信息。开发循环靠 `go run . --dev-url=...` 提供桥梁。 */
const NO_BRIDGE = '不在应用内运行：请用 go run . --dev-url=... 或直接运行 exe';

/** MyGo 注入到 window 上的运行时里，我们真正用到的那两个方法。 */
interface MygoRuntime {
  call(method: string, ...args: unknown[]): Promise<unknown>;
  on(event: string, fn: (value: unknown) => void): () => void;
}

/**
 * 取 MyGo 的运行时；不在应用内（或被削掉了）时返回 undefined。
 *
 * 只认 `call`：它是所有能力的前提，缺了就当没有桥；`on` 单独判。
 */
function runtime(): MygoRuntime | undefined {
  if (typeof window === 'undefined') return undefined;
  const candidate = (window as unknown as { mygo?: Partial<MygoRuntime> }).mygo;
  if (!candidate || typeof candidate.call !== 'function') return undefined;
  return candidate as MygoRuntime;
}

/** 模块加载时判定一次：同一页面里桥不会中途出现或消失。 */
const bridge = runtime();

/** 当前页面是否跑在应用内（有 Go 后端）。 */
export const hasBridge = bridge !== undefined;

/**
 * 调一个 Go 方法。方法名用 Go 侧原样名字（"API.Dataset"）。
 *
 * Go 方法返回非 nil error 时 Promise 以 CallError（name === 'CallError'）reject。
 */
export function call<T>(method: string, ...args: unknown[]): Promise<T> {
  if (!bridge) return Promise.reject(new Error(NO_BRIDGE));
  return bridge.call(method, ...args) as Promise<T>;
}

/**
 * 订阅一个后端事件，返回取消订阅的函数。
 *
 * 没有桥时返回空函数，调用方不用分开处理「纯浏览器」的情况。
 */
export function on<T>(event: string, fn: (value: T) => void): () => void {
  if (!bridge || typeof bridge.on !== 'function') return () => {};
  return bridge.on(event, (value) => fn(value as T));
}

/**
 * 判断错误是否来自 bridge 调用本身（Go 方法报错、方法不存在……），
 * 用来把它和普通的 TypeError 之类写错区分开。
 */
export function isCallError(err: unknown): boolean {
  return err instanceof Error && err.name === 'CallError';
}
