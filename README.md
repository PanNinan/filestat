# filestat — 文件后缀统计工具

一个用 Go 编写的命令行小工具：递归扫描指定目录，按**文件后缀名**分组统计每个类型的**文件数量**与**总大小**，并以对齐表格的形式输出统计报表。

纯标准库实现，跨平台（Windows / Linux / macOS），单文件即可运行，无需任何第三方依赖。

---

## 特性

- **递归扫描**：遍历目录下所有子目录与文件。
- **按后缀分组统计**：统计每个扩展名的文件数量与总大小；无扩展名文件归入 `(无后缀)`；扩展名统一转小写（`.GO` 与 `.go` 合并）。
- **对齐表格输出**：自动按终端显示宽度对齐（含中文等宽字符），并给出各类型占比。
- **排除目录**：通过 `-exclude` 跳过 `.git`、`node_modules` 等无关目录。
- **多种排序**：支持按文件数（`count`）、总大小（`size`）、扩展名（`name`）排序；数量相同时按扩展名字母序稳定排序。
- **实时扫描进度**：扫描耗时较长时，向 **stderr** 输出实时进度（终端用旋转动画、管道/重定向用换行日志），避免命令行"假死"；可用 `-quiet` 关闭。
- **输出纯净**：进度与警告均输出到 stderr，**stdout 只含报表**，方便管道与重定向。

---

## 目录结构

```text
filestat/
├── filestat.go              # 工具主程序（单文件，遵循单文件约定）
├── docs/
│   ├── plans/               # 交付计划（v1-filestat-counter）
│   └── specs/               # 技术方案
├── .gitignore
└── README.md
```

---

## 编译与运行

无需 `go.mod`，直接使用 `go run`：

```bash
# 直接运行（推荐）
go run filestat.go <目录路径> [选项]

# 或先编译为可执行文件，再运行
go build filestat.go
./filestat <目录路径> [选项]        # Windows 下为 filestat.exe
```

---

## 参数说明

| 参数 | 说明 |
|---|---|
| `<目录路径>` | 必填，需要统计的目标目录（位置参数，第一个非 `-` 开头参数） |
| `-exclude string` | 排除的目录名，多个用逗号分隔，如 `.git,node_modules` |
| `-sort string` | 排序方式：`count`（默认，按文件数降序）\| `size`（按总大小降序）\| `name`（按扩展名升序） |
| `-quiet` | 静默模式：关闭扫描进度输出，适用于脚本 / CI 或输出被捕获时 |

---

## 使用示例

```bash
# 统计某个项目目录
go run filestat.go /data/project

# 排除版本库与依赖目录
go run filestat.go /data/project -exclude .git,node_modules

# 按总大小排序，找出"体积大户"
go run filestat.go /data/project -sort=size

# 静默模式，将报表重定向到文件（进度不会污染报表）
go run filestat.go /data/project -quiet > report.txt
```

---

## 输出说明

报表分为两部分：

**1. 分组明细表**

| 列 | 含义 |
|---|---|
| 后缀 | 文件扩展名（如 `.go`、`.txt`），无扩展名为 `(无后缀)` |
| 文件数 | 该后缀的文件数量 |
| 总大小 | 该后缀所有文件的总大小（自动转换为 KB / MB / GB / TB） |
| 占比 | 该后缀文件数占全部文件数的百分比 |

**2. 汇总统计**：文件总数、目录总数、后缀种类、总大小、扫描错误数（权限不足被跳过的文件/目录）与扫描耗时。

进度与警告信息输出在 **stderr**，因此 `>` 重定向 stdout 时报表保持纯净；将 stderr 一起重定向（`2>&1`）才会包含进度日志。

---

## 设计要点

- **遍历**：使用 `filepath.WalkDir`（`fs.DirEntry`），相比 `filepath.Walk` 避免了对目录的冗余 `os.Stat`，在大规模目录树下更快。
- **进度反馈**：扫描期间启动独立 goroutine，通过 `atomic` 计数器 + 定时器（Ticker）读取实时统计；进度写入 stderr，保证 stdout 报表可安全被管道/重定向使用。
- **TTY 自适应**：通过 `os.ModeCharDevice` 判断输出目标——终端用 `\r` 同行刷新旋转动画，管道/重定向或无 TTY 时改为每行换行输出；扫描中若出现权限警告，自动切换为换行模式以免覆盖警告内容。
- **并发**：当前为单线程顺序遍历（符合 v1 方案）；如需进一步提速可后续升级为并发遍历。

更完整的需求背景、数据模型与验证计划见 `docs/specs/v1-filestat-counter-技术方案.md`，交付阶段划分见 `docs/plans/v1-filestat-counter/`。

---

## 许可证

本项目许可证采用 MIT License。
