# v1-filestat-counter 交付计划

## 概述

开发 Go 命令行工具 `filestat`，统计指定目录下不同后缀文件的数量及总大小。

## 阶段划分

### P1: 核心扫描统计引擎
- 递归遍历目录
- 按扩展名分组统计（数量 + 大小）
- 数据结构定义
- 基本功能验证

### P2: 输出格式化与排序
- 人类可读大小格式化（KB/MB/GB）
- 表格对齐输出
- 排序（默认按数量降序）
- 汇总信息输出

### P3: CLI 参数与边界处理
- 命令行参数解析（`-exclude`、`-sort` 等）
- 使用说明输出
- 边界情况处理（空目录、权限不足等）
- 编译验证与最终测试

## 目录结构

```text
docs/plans/v1-filestat-counter/
├── plan.md              (本文件)
├── phases/
│   ├── P1-dev.md
│   ├── P1-review.md
│   ├── P2-dev.md
│   ├── P2-review.md
│   ├── P3-dev.md
│   └── P3-review.md
├── reviews/
│   ├── P1-review-report.md
│   ├── P2-review-report.md
│   └── P3-review-report.md
└── iterations/
```

## 产出文件

- `filestat.go` — 工具主程序（项目根目录，遵循单文件约定）
