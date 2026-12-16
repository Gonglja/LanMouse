# 统一 GUI 保存配置按钮设计

日期：2026-12-16
状态：已确认

## 目标

统一桌面 GUI 各配置页的保存按钮：文案、样式、位置一致，同时保留各页原有保存逻辑与校验提示。

## 设计

- 新增公共底栏辅助函数 `saveBar(onClick func())`：渲染 `ui.Row().Style(rowStyle)`，内容为 `primaryAction(tr("Save settings"), nil, onClick)` + `ui.Text(a.notice).Style(s.Grow(1), mutedStyle)`。
- 各配置页在所有卡片之后调用 `a.saveBar(...)`：
  - 电脑页：`a.saveBar(a.saveSettings)`
  - 屏幕布局页：`a.saveBar(a.applyLayoutToConfig)`（移除卡片顶部的「应用布局」按钮与卡片内 notice）
  - 快捷键页：`a.saveBar(a.submitHotkey)`（移除编辑卡片内的保存行）
  - 设置页：`a.saveBar(a.saveSettingsAndLanguage)`（移除通用卡片内的「应用语言」按钮行；新增 `saveSettingsAndLanguage`，先保存设置，成功后再应用语言，最终提示「设置已保存。」）
- 按钮文案统一为 `Save settings`（中文「保存设置」）。
- i18n 清理不再引用的 `Apply layout`、`Apply language`、`Save hotkey` 词条。

## 测试

- `go test ./...` 与 `go build ./...` 通过。
