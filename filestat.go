package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// =============================================================================
// 文件后缀统计工具
//
// 功能说明:
//   1. 递归扫描指定目录下的所有文件
//   2. 按文件后缀名分组统计: 文件数量 + 总大小
//   3. 以对齐表格形式输出统计结果
//   4. 支持排除指定目录、按不同维度排序
//
// 使用方式:
//   go run filestat.go <目录路径> [选项]
//
// 选项:
//   -exclude string   排除目录名，多个用逗号分隔 (如: .git,node_modules)
//   -sort string      排序方式: count(默认)|size|name
//   -quiet            静默模式: 关闭扫描进度输出（脚本/CI 或输出被捕获时使用）
//
// 适用平台: Windows / Linux / MacOS（纯 Go 标准库，跨平台兼容）
// =============================================================================

// NoExtLabel 无扩展名文件的标签
const NoExtLabel = "(无后缀)"

// ValidSortBy 合法的排序方式
var ValidSortBy = map[string]bool{"count": true, "size": true, "name": true}

// ExtStat 单个扩展名的统计信息
type ExtStat struct {
	Extension string // 扩展名，如 ".go"、".txt"；无扩展名为 "(无后缀)"
	Count     int    // 文件数量
	TotalSize int64  // 所有文件总大小（字节）
}

// ScanResult 扫描结果汇总
type ScanResult struct {
	Stats      []ExtStat     // 按扩展名分组的统计列表
	TotalFiles int           // 文件总数
	TotalSize  int64         // 所有文件总大小
	TotalDirs  int           // 目录总数
	ScanErrors int           // 扫描错误数（如权限不足跳过的文件）
	Duration   time.Duration // 扫描耗时
}

// =============================================================================
// main 入口
// =============================================================================

func main() {
	// ---- 参数校验 ----
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	// 解析位置参数与标志
	targetDir := ""
	excludeDirs := ""
	sortBy := "count"
	quiet := false

	// 简单参数解析：第一个非 flag 参数为目录路径
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-exclude":
			if i+1 >= len(args) {
				exitWithError("-exclude 需要一个参数值")
			}
			i++
			val := args[i]
			if strings.HasPrefix(val, "-") {
				exitWithError(fmt.Sprintf("-exclude 的值不能以 - 开头: %s", val))
			}
			excludeDirs = val
		case arg == "-sort":
			if i+1 >= len(args) {
				exitWithError("-sort 需要一个参数值")
			}
			i++
			val := args[i]
			if strings.HasPrefix(val, "-") {
				exitWithError(fmt.Sprintf("-sort 的值不能以 - 开头: %s", val))
			}
			sortBy = val
		case strings.HasPrefix(arg, "-exclude="):
			excludeDirs = strings.TrimPrefix(arg, "-exclude=")
		case strings.HasPrefix(arg, "-sort="):
			sortBy = strings.TrimPrefix(arg, "-sort=")
		case arg == "-quiet":
			quiet = true
		case strings.HasPrefix(arg, "-"):
			exitWithError(fmt.Sprintf("未识别的选项: %s", arg))
		default:
			if targetDir == "" {
				targetDir = arg
			} else {
				fmt.Fprintf(os.Stderr, "[警告] 忽略多余的位置参数: %s\n", arg)
			}
		}
	}

	if targetDir == "" {
		printUsage()
		os.Exit(1)
	}

	// 校验排序参数
	if !ValidSortBy[sortBy] {
		exitWithError(fmt.Sprintf("无效的排序方式: %s (可选: count|size|name)", sortBy))
	}

	// ---- 路径校验 ----
	cleanPath, err := validateDir(targetDir)
	if err != nil {
		exitWithError(err.Error())
	}

	fmt.Println("========================================")
	fmt.Println("  文件后缀统计工具")
	fmt.Println("========================================")
	fmt.Printf("  目标目录: %s\n", cleanPath)
	if excludeDirs != "" {
		fmt.Printf("  排除目录: %s\n", excludeDirs)
	}
	fmt.Printf("  排序方式: %s\n", sortBy)
	fmt.Println("========================================")
	fmt.Println()

	// ---- 解析排除目录列表 ----
	excludeSet := parseExcludeList(excludeDirs)

	// ---- 核心逻辑: 扫描目录 ----
	if !quiet {
		fmt.Fprintln(os.Stderr, "开始扫描目录…")
	}
	result, err := scanDirectory(cleanPath, excludeSet, quiet)
	if err != nil {
		exitWithError(fmt.Sprintf("扫描目录失败: %v", err))
	}

	if result.TotalFiles == 0 {
		if result.ScanErrors > 0 {
			fmt.Printf("[结果] 未统计到文件，但有 %d 个文件/目录因权限不足被跳过。\n", result.ScanErrors)
		} else {
			fmt.Println("[结果] 目录中没有文件。")
		}
		os.Exit(0)
	}

	// ---- 排序 ----
	sortStats(result.Stats, sortBy)

	// ---- 输出统计报表 ----
	printStats(result)
}

// =============================================================================
// 路径校验
// =============================================================================

// validateDir 校验路径是否存在且为目录，返回规范化后的路径
func validateDir(rawPath string) (string, error) {
	clean := filepath.Clean(rawPath)
	info, err := os.Stat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("路径不存在: %s", clean)
		}
		return "", fmt.Errorf("路径访问失败: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("路径不是目录: %s", clean)
	}
	return clean, nil
}

// =============================================================================
// 工具函数
// =============================================================================

// exitWithError 输出错误信息并退出程序
func exitWithError(msg string) {
	fmt.Fprintf(os.Stderr, "\n[错误] %s\n", msg)
	os.Exit(1)
}

// printUsage 打印命令行使用说明
func printUsage() {
	fmt.Println("用法: go run filestat.go <目录路径> [选项]")
	fmt.Println()
	fmt.Println("  统计指定目录下不同后缀文件的数量及总大小")
	fmt.Println()
	fmt.Println("选项:")
	fmt.Println("  -exclude string   排除目录名，多个用逗号分隔 (如: .git,node_modules)")
	fmt.Println("  -sort string      排序方式: count(默认)|size|name")
	fmt.Println("  -quiet            静默模式: 关闭扫描进度（脚本/CI 或输出被捕获时使用）")
	fmt.Println()
	fmt.Println("示例:")
	fmt.Println("  go run filestat.go /data/project")
	fmt.Println("  go run filestat.go /data/project -exclude .git,node_modules")
	fmt.Println("  go run filestat.go /data/project -sort=size")
	fmt.Println()
	fmt.Println("说明:")
	fmt.Println("  - 递归扫描所有子目录")
	fmt.Println("  - 无扩展名文件归入 \"(无后缀)\" 分组")
	fmt.Println("  - 点文件(如 .gitignore)按 filepath.Ext 规则处理，扩展名为 .gitignore")
	fmt.Println("  - 扩展名统一转为小写统计 (.GO 和 .go 合并)")
	fmt.Println("  - 默认按文件数量降序排列")
}

// parseExcludeList 将逗号分隔的排除目录字符串解析为 set
func parseExcludeList(excludeStr string) map[string]bool {
	set := make(map[string]bool)
	if excludeStr == "" {
		return set
	}
	for _, name := range strings.Split(excludeStr, ",") {
		name = strings.TrimSpace(name)
		if name != "" {
			set[name] = true
		}
	}
	return set
}

// =============================================================================
// 显示宽度计算（处理 CJK 等宽字符对齐问题）
// =============================================================================

// runeDisplayWidth 返回单个 rune 在终端中的显示列数
// CJK 字符（中日韩统一表意文字等）占 2 列，其余占 1 列
func runeDisplayWidth(r rune) int {
	if unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r) {
		return 2
	}
	// 全角 ASCII 与全角符号范围 (U+FF00–U+FFEF)
	if r >= 0xFF00 && r <= 0xFFEF {
		return 2
	}
	return 1
}

// displayWidth 返回字符串在终端中的显示列数
func displayWidth(s string) int {
	width := 0
	for _, r := range s {
		width += runeDisplayWidth(r)
	}
	return width
}

// padRight 在字符串右侧填充空格，使其显示宽度达到指定列数
func padRight(s string, targetWidth int) string {
	dw := displayWidth(s)
	if dw >= targetWidth {
		return s
	}
	return s + strings.Repeat(" ", targetWidth-dw)
}

// padLeft 在字符串左侧填充空格，使其显示宽度达到指定列数
func padLeft(s string, targetWidth int) string {
	dw := displayWidth(s)
	if dw >= targetWidth {
		return s
	}
	return strings.Repeat(" ", targetWidth-dw) + s
}

// =============================================================================
// 核心业务逻辑
// =============================================================================

// scanDirectory 递归扫描目录，按扩展名分组统计文件数量和大小。
// quiet 为 true 时关闭进度输出（适用于脚本/CI 或输出被捕获的场景）。
func scanDirectory(root string, excludeSet map[string]bool, quiet bool) (*ScanResult, error) {
	startTime := time.Now()
	result := &ScanResult{}
	extMap := make(map[string]*ExtStat)

	// 扫描计数器：walk 回调在单一 goroutine 上顺序执行，进度 goroutine 并发读取，
	// 因此使用 atomic 保证跨 goroutine 可见性。
	var (
		totalFiles atomic.Int64
		totalSize  atomic.Int64
		totalDirs  atomic.Int64
		scanErrors atomic.Int64
		scannedF   atomic.Int64
		scannedD   atomic.Int64
		warnOcc    atomic.Bool
	)

	// 启动进度报告 goroutine（仅非 quiet 模式）
	stop := make(chan struct{})
	if !quiet {
		go progressReporter(stop, &scannedF, &scannedD, &warnOcc)
	}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		// 处理访问错误（如权限不足）
		if err != nil {
			scanErrors.Add(1)
			warnOcc.Store(true)
			fmt.Fprintf(os.Stderr, "[警告] 无法访问 %s: %v\n", path, err)
			return nil // 跳过，不中断遍历
		}

		// 处理目录
		if d.IsDir() {
			// 跳过排除目录
			if excludeSet[d.Name()] && path != root {
				return fs.SkipDir
			}
			if path != root {
				totalDirs.Add(1)
			}
			scannedD.Add(1)
			return nil
		}

		// 处理文件
		info, ierr := d.Info()
		if ierr != nil {
			scanErrors.Add(1)
			warnOcc.Store(true)
			fmt.Fprintf(os.Stderr, "[警告] 无法访问 %s: %v\n", path, ierr)
			return nil
		}

		size := info.Size()
		totalFiles.Add(1)
		totalSize.Add(size)
		scannedF.Add(1)

		// 提取扩展名
		ext := filepath.Ext(path)
		if ext == "" {
			ext = NoExtLabel
		}
		// 统一扩展名为小写，避免 .GO 和 .go 被分开统计
		ext = strings.ToLower(ext)

		// 更新统计（仅本回调所在 goroutine 写入，无需加锁）
		stat, exists := extMap[ext]
		if !exists {
			stat = &ExtStat{Extension: ext}
			extMap[ext] = stat
		}
		stat.Count++
		stat.TotalSize += size

		return nil
	})

	// 停止进度报告（由其输出完成提示）
	close(stop)

	if err != nil {
		return nil, err
	}

	// 将 map 转为 slice
	for _, stat := range extMap {
		result.Stats = append(result.Stats, *stat)
	}

	result.TotalFiles = int(totalFiles.Load())
	result.TotalSize = totalSize.Load()
	result.TotalDirs = int(totalDirs.Load())
	result.ScanErrors = int(scanErrors.Load())
	result.Duration = time.Since(startTime)
	return result, nil
}

// isTerminal 判断文件是否为终端(TTY)。
// 说明：标准库在 Unix 上通过 ModeCharDevice 可靠识别控制台；Windows 控制台不设置该位，
// 因此 Windows 下统一按非终端处理（使用换行式进度），避免旋转动画在日志/管道中输出乱码。
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// progressReporter 在扫描期间周期性向 stderr 输出进度，告知用户程序仍在运行。
//   - 终端(TTY)且无警告打断时：用 \r 同行刷新旋转动画，体验清爽
//   - 被管道/重定向或无 TTY 时：每行换行输出，便于日志阅读
//   - 一旦出现警告(打印到 stderr 换行)，为避免覆盖警告，自动切换为换行模式
func progressReporter(stop <-chan struct{}, files, dirs *atomic.Int64, warn *atomic.Bool) {
	term := isTerminal(os.Stderr)
	spinner := []string{"|", "/", "-", "\\"}
	idx := 0
	ticker := time.NewTicker(800 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			// 扫描结束：输出完成提示并退出
			if term && !warn.Load() {
				// 清除 spinner 行并输出完成提示
				fmt.Fprintf(os.Stderr, "\r扫描完成 ✓%s\n", strings.Repeat(" ", 30))
			} else {
				fmt.Fprintln(os.Stderr, "扫描完成 ✓")
			}
			return
		case <-ticker.C:
			idx = (idx + 1) % len(spinner)
			f := files.Load()
			d := dirs.Load()
			if term && !warn.Load() {
				fmt.Fprintf(os.Stderr, "\r%s 扫描中… 已处理 %d 个文件 / %d 个目录", spinner[idx], f, d)
			} else {
				fmt.Fprintf(os.Stderr, "%s 扫描中… 已处理 %d 个文件 / %d 个目录\n", spinner[idx], f, d)
			}
		}
	}
}

// =============================================================================
// 输出格式化
// =============================================================================

// formatSize 将字节数转为人类可读格式
func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)
	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.2f TB", float64(bytes)/float64(TB))
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

// sortStats 按指定方式排序统计结果
// 主排序键相同时，按扩展名字母序作为次级排序键，保证结果稳定
func sortStats(stats []ExtStat, sortBy string) {
	switch sortBy {
	case "size":
		sort.SliceStable(stats, func(i, j int) bool {
			if stats[i].TotalSize != stats[j].TotalSize {
				return stats[i].TotalSize > stats[j].TotalSize
			}
			return stats[i].Extension < stats[j].Extension
		})
	case "name":
		sort.SliceStable(stats, func(i, j int) bool {
			return stats[i].Extension < stats[j].Extension
		})
	default: // "count"
		sort.SliceStable(stats, func(i, j int) bool {
			if stats[i].Count != stats[j].Count {
				return stats[i].Count > stats[j].Count
			}
			return stats[i].Extension < stats[j].Extension
		})
	}
}

// printStats 输出统计报表
func printStats(result *ScanResult) {
	// 计算各列最大显示宽度用于对齐
	maxExtWidth := displayWidth("后缀")
	maxCountWidth := displayWidth("文件数")
	maxSizeWidth := displayWidth("总大小")
	maxPercentWidth := displayWidth("占比")

	for _, s := range result.Stats {
		if dw := displayWidth(s.Extension); dw > maxExtWidth {
			maxExtWidth = dw
		}
		countStr := fmt.Sprintf("%d", s.Count)
		if dw := displayWidth(countStr); dw > maxCountWidth {
			maxCountWidth = dw
		}
		sizeStr := formatSize(s.TotalSize)
		if dw := displayWidth(sizeStr); dw > maxSizeWidth {
			maxSizeWidth = dw
		}
		percentStr := fmt.Sprintf("%.1f%%", float64(s.Count)/float64(result.TotalFiles)*100)
		if dw := displayWidth(percentStr); dw > maxPercentWidth {
			maxPercentWidth = dw
		}
	}

	// 列间距
	gap := "  "
	// 分隔线宽度 = 1(前导空格) + extW + gap + countW + gap + sizeW + gap + percentW
	sepLen := 1 + maxExtWidth + len(gap) + maxCountWidth + len(gap) + maxSizeWidth + len(gap) + maxPercentWidth
	sep := strings.Repeat("-", sepLen)

	// 表头（后缀左对齐，数值列右对齐）
	fmt.Println(sep)
	fmt.Printf(" %s%s%s%s%s%s%s\n",
		padRight("后缀", maxExtWidth), gap,
		padLeft("文件数", maxCountWidth), gap,
		padLeft("总大小", maxSizeWidth), gap,
		padLeft("占比", maxPercentWidth))
	fmt.Println(sep)

	// 数据行
	for _, s := range result.Stats {
		percent := float64(s.Count) / float64(result.TotalFiles) * 100
		countStr := fmt.Sprintf("%d", s.Count)
		sizeStr := formatSize(s.TotalSize)
		percentStr := fmt.Sprintf("%.1f%%", percent)
		fmt.Printf(" %s%s%s%s%s%s%s\n",
			padRight(s.Extension, maxExtWidth), gap,
			padLeft(countStr, maxCountWidth), gap,
			padLeft(sizeStr, maxSizeWidth), gap,
			padLeft(percentStr, maxPercentWidth))
	}
	fmt.Println(sep)

	// 汇总信息
	fmt.Println()
	fmt.Println("========================================")
	fmt.Println("  汇总统计")
	fmt.Println("========================================")
	fmt.Printf("  文件总数: %d\n", result.TotalFiles)
	fmt.Printf("  目录总数: %d\n", result.TotalDirs)
	fmt.Printf("  后缀种类: %d\n", len(result.Stats))
	fmt.Printf("  总大小:   %s (%d bytes)\n", formatSize(result.TotalSize), result.TotalSize)
	if result.ScanErrors > 0 {
		fmt.Printf("  扫描错误: %d 个文件/目录被跳过\n", result.ScanErrors)
	}
	fmt.Printf("  扫描耗时: %v\n", result.Duration.Round(time.Millisecond))
	fmt.Println("========================================")
}
