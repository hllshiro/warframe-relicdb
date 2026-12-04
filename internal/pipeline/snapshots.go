package pipeline

/* ---------------- 快照文件名：给构建期同步脚本用 ---------------- */

// RelicSnapshot 是一个遗物模块快照：模块键与它在 data/raw 下的文件名。
type RelicSnapshot struct {
	// Module 是 RawModules 的键（Void / DropTables / Missions）。
	Module string
	// File 是 data/raw 下的文件名（历史命名，与模块名不同名）。
	File string
}

// VersionSnapshot 是一个版本模块快照：页面标题与它在 data/raw/versions 下的文件名。
type VersionSnapshot struct {
	// Page 是完整页面标题，同时也是 RawModules 的键。
	Page string
	// File 是 data/raw/versions 下的文件名。
	File string
}

// RelicSnapshots 按管线处理顺序返回遗物三个模块（Void、DropTables、Missions）。
//
// 加它是为了不让构建期同步脚本（cmd/regen）自己抄一份 moduleFiles：那种抄写一旦
// 与 LoadRaw 的口径分叉，脚本写出来的文件管线读不到，而报错只会说「文件不存在」。
func RelicSnapshots() []RelicSnapshot {
	names := []string{ModuleVoid, ModuleDropTables, ModuleMissions}
	out := make([]RelicSnapshot, 0, len(names))
	for _, name := range names {
		out = append(out, RelicSnapshot{Module: name, File: moduleFiles[name]})
	}
	return out
}

// VersionSnapshots 按管线处理顺序返回六个版本模块（与 meta.sources 的顺序一致）。
func VersionSnapshots() []VersionSnapshot {
	out := make([]VersionSnapshot, 0, len(versionModules))
	for _, mod := range versionModules {
		out = append(out, VersionSnapshot{Page: mod.page, File: mod.file})
	}
	return out
}
