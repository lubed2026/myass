package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"gitee.com/lubed/myass/asm"
	"runtime"
	"sync"
)

// ============================================================
// 配置
// ============================================================

type cliConfig struct {
	sources   []string
	outDir    string
	format    string // "bin" 或 "elf"
	quiet     bool
	keepGoing bool
	help      bool
}

func parseCLI(args []string) (*cliConfig, error) {
	cfg := &cliConfig{outDir: "build"}
	i := 0
	for i < len(args) {
		a := args[i]
		switch a {
		case "-h", "--help":
			cfg.help = true
			i++
		case "-q", "--quiet":
			cfg.quiet = true
			i++
		case "-k", "--keep-going":
			cfg.keepGoing = true
			i++
		case "-s", "--source":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s 缺少参数", a)
			}
			cfg.sources = append(cfg.sources, args[i+1])
			i += 2
		case "-o", "--output":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s 缺少参数", a)
			}
			cfg.outDir = args[i+1]
			i += 2
		case "-f", "--format":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s 缺少参数", a)
			}
			f := strings.ToLower(args[i+1])
			if f != "bin" && f != "elf" && f != "elf32" && f != "elf64" && f !="win32" && f!="win64" {
				return nil, fmt.Errorf("格式必须是 bin 或 elf，得到 %q", f)
			}
			cfg.format = f
			i += 2

		default:
			if strings.HasPrefix(a, "-") {
				return nil, fmt.Errorf("未知选项 %s", a)
			}
			cfg.sources = append(cfg.sources, a)
			i++
		}
	}
	return cfg, nil
}

// ============================================================
// 路径展开：文件 / 目录 / glob → 去重后的文件列表
// ============================================================

func resolveSources(patterns []string) ([]string, error) {
	var files []string
	seen := map[string]bool{}

	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if seen[abs] {
			return
		}
		seen[abs] = true
		files = append(files, abs)
	}

	for _, p := range patterns {
		// 1. glob 模式
		if strings.ContainsAny(p, "*?[") {
			matches, err := filepath.Glob(p)
			if err != nil {
				return nil, fmt.Errorf("glob %q 非法: %v", p, err)
			}
			sort.Strings(matches)
			for _, m := range matches {
				info, err := os.Stat(m)
				if err != nil {
					continue
				}
				if info.IsDir() {
					dirFiles, err := scanDir(m)
					if err != nil {
						return nil, err
					}
					for _, f := range dirFiles {
						add(f)
					}
				} else if isAsmFile(m) {
					add(m)
				}
			}
			continue
		}

		// 2. 目录
		info, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("无法访问 %q: %v", p, err)
		}
		if info.IsDir() {
			dirFiles, err := scanDir(p)
			if err != nil {
				return nil, err
			}
			for _, f := range dirFiles {
				add(f)
			}
			continue
		}

		// 3. 单文件
		if !isAsmFile(p) {
			fmt.Fprintf(os.Stderr, "警告: %s 扩展名不是 .asm/.s/.nasm，仍尝试汇编\n", p)
		}
		add(p)
	}
	return files, nil
}

func scanDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取目录 %q: %v", dir, err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if isAsmFile(e.Name()) {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

func isAsmFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".asm" || ext == ".s" || ext == ".nasm"
}

// ============================================================
// 批量汇编
// ============================================================
func runBatch(cfg *cliConfig) int {
	files, err := resolveSources(cfg.sources)
	if err != nil { fmt.Fprintln(os.Stderr, "错误:", err); return 2 }
	if len(files) == 0 { fmt.Fprintln(os.Stderr, "错误: 未找到任何源文件"); return 2 }

	if err := os.MkdirAll(cfg.outDir, 0755); err != nil {
		fmt.Fprintln(os.Stderr, "错误: 创建输出目录失败:", err)
		return 2
	}

	type result struct {
		file   string
		out    string
		code   []byte
		errs   []error
	}

	jobs := make(chan string, len(files))
	for _, f := range files {
		jobs <- f
	}
	close(jobs)

	workers := runtime.NumCPU()
	if workers > len(files) { workers = len(files) }
	if workers < 1 { workers = 1 }

	results := make(chan result, len(files))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				data, err := os.ReadFile(f)
				if err != nil {
					results <- result{file: f, errs: []error{err}}
					continue
				}
				var code []byte
				var errs []error
				switch cfg.format {
				case "elf64":
					code, errs = asm.AssembleELF64(string(data),64)
				case "elf32":
					code, errs = asm.AssembleELF32(string(data),32)
				case "elf":
					code, errs = asm.AssembleELF(string(data),64)
				case "win64":
					code, errs = asm.AssembleCOFF(string(data), asm.IMAGE_FILE_MACHINE_AMD64, true)
				case "win32":
					code, errs = asm.AssembleCOFF(string(data), asm.IMAGE_FILE_MACHINE_I386, false)
				default:
					code, errs = asm.FlatBin(string(data))
				}
				results <- result{file: f, code: code, errs: errs}
			}
		}()
	}
	go func() { wg.Wait(); close(results) }()

	success, failed := 0, 0
	for r := range results {
		if len(r.errs) > 0 {
			failed++
			for _, e := range r.errs {
				fmt.Fprintf(os.Stderr, "  %s: %v\n", filepath.Base(r.file), e)
			}
			continue
		}
		ext := ".bin"
		if cfg.format == "elf" { ext = ".elf" }
		if cfg.format == "elf32" || cfg.format == "elf64" { ext = ".o" }
		if cfg.format == "win32" || cfg.format == "win64" {
			ext = ".obj"
		}
		outName := strings.TrimSuffix(filepath.Base(r.file), filepath.Ext(r.file)) + ext
		outPath := filepath.Join(cfg.outDir, outName)
		mode := os.FileMode(0644)
		if cfg.format == "elf" { mode = 0755 }
		if err := os.WriteFile(outPath, r.code, mode); err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "  %s: 写入失败: %v\n", outPath, err)
			continue
		}
		success++
		if !cfg.quiet {
			fmt.Printf("  %s → %s (%d 字节)\n", filepath.Base(r.file), outPath, len(r.code))
		}
	}

	if !cfg.quiet {
		fmt.Printf("\n完成: 成功 %d, 失败 %d\n", success, failed)
	}
	if failed > 0 { return 1 }
	return 0
}

//func assembleFile(path,format string) ([]byte, []error) {
//	data, err := os.ReadFile(path)
//	if err != nil {
//		return nil, []error{fmt.Errorf("读取失败: %v", err)}
//	}
//
//	if format == "elf64" {//64位可重定位
//		return asm.AssembleELF64(string(data))
//	} else if format == "elf32" {//32位可重定位
//		return asm.AssembleELF32(string(data))
//	}else if format == "elf" {//64位可执行
//		return asm.AssembleELF(string(data))
//	}
//	return asm.FlatBin(string(data)) //bin
//}

// ============================================================
// main 与帮助
// ============================================================

func printUsage() {
	fmt.Fprintln(os.Stderr, `用法: asm [选项] [源文件...]

选项:
  -s, --source <path>   添加源文件、目录或 glob 模式（可重复）
                        例: -s a.asm  -s examples/  -s "src/*.asm"
  -o, --output <dir>    输出目录（默认 "build"）
  -f, --format <fmt>    输出格式：bin（默认）或 elf
  -k, --keep-going      遇错继续处理下一个文件
  -q, --quiet           安静模式（只输出错误）
  -h, --help            显示帮助

示例:
  asm -s examples/
  asm -s src/*.asm -o build
  asm -s a.asm -s b.asm -k -o out`)
}

func main() {
	cfg, err := parseCLI(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		printUsage()
		os.Exit(2)
	}
	if cfg.help {
		printUsage()
		return
	}

	os.Exit(runBatch(cfg))
}
