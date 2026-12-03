// Package app 把数据层通过 MyGo 的 IPC 暴露给前端。
//
// 它只做转发：不缓存、不改写、不加业务逻辑，用哪份数据由 dataset.Store 决定。
// 绑定的名字由 MyGo 生成（*API 去掉指针得服务名 API，方法名原样），所以前端
// 调用的是 API.Dataset / API.Status / API.Versions；这些名字只出现在前端的
// src/core/bridge.ts 与 src/features/relics/api.ts 两处。
package app

import "warframe-relicdb/internal/dataset"

// API 是绑定给前端的服务。状态由 NewAPI 注入，之后只读。
type API struct {
	ds *dataset.Store
}

// NewAPI 构造绑定用的服务。
//
// 数据在 dataset.NewStore 里已经加载完（失败会直接返回错误、不进入这里），
// 所以这些方法不需要再处理「数据没加载」的情况。
func NewAPI(ds *dataset.Store) *API {
	return &API{ds: ds}
}

// Dataset 返回当前生效的完整数据集（relics.json 整体，约 3 MB）。
//
// 直接返回 Store 缓存的指针：前端拿到的是同一份快照，重新加载时整体替换。
func (a *API) Dataset() (*dataset.Dataset, error) {
	return a.ds.Dataset(), nil
}

// Status 返回当前数据来源与四个计数，给界面显示「现在用的是哪份数据」。
func (a *API) Status() (dataset.Status, error) {
	return a.ds.Status(), nil
}

// Versions 返回 Prime 物品的发布版本索引（内嵌 versions.json，用户目录不覆盖）。
func (a *API) Versions() (*dataset.Versions, error) {
	return a.ds.Versions()
}
