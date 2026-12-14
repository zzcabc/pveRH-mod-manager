package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"pveRH-mod-manager/internal/archiveutil"
)

var formatters = map[string]func(*formatPlan) error{
	"高数羽衫": planGaoshu,
	"林秋鲑鱼": planSalmon,
	"慕容梧萱": planMurong,
	"慕容孤晴": planMurong, // 兼容旧作者目录
	"梧萱梦汐": planWXM,
}

var formatLock sync.Mutex

// 只在发布文件时阻塞列表查询，读取归档和核对哈希期间仍能下载现有资源。
var libraryLock sync.RWMutex

type formatFile struct {
	Source string `json:"source"`
	Entry  string `json:"entry,omitempty"`
	Target string `json:"target"`
	SHA256 string `json:"sha256,omitempty"`
}

type formatReport struct {
	DryRun        bool         `json:"dry_run"`
	Authors       []string     `json:"authors"`
	InputFiles    int          `json:"input_files"`
	SkippedInputs int          `json:"skipped_inputs"`
	OutputFiles   int          `json:"output_files"`
	Written       int          `json:"written"`
	Unchanged     int          `json:"unchanged"`
	Unmatched     []string     `json:"unmatched,omitempty"`
	Files         []formatFile `json:"files,omitempty"`
	omitted       map[archiveEntry]bool
}

type archiveEntry struct{ source, name string }

// 作者规则只描述映射。实际写入统一由发布步骤执行，预览与正式整理使用同一份计划。
type formatPlan struct {
	author, source string
	files          []string
	entries        map[string][]string
	mappings       []formatFile
}

func targetDir(author, version, category, name string) string {
	return path.Join(author+"-"+version, category, name)
}

func (p *formatPlan) add(src, dst string) { p.addEntry(src, "", dst) }

func (p *formatPlan) addEntry(src, entry, dst string) {
	p.mappings = append(p.mappings, formatFile{Source: src, Entry: entry, Target: dst})
}

// 不单独分发的来源仍可作为某个 MOD 的依赖被明确引用。
func (p *formatPlan) skip(src string)             { p.skipEntry(src, "") }
func (p *formatPlan) skipEntry(src, entry string) { p.addEntry(src, entry, "") }

func planAuthor(root, author string, report *formatReport) error {
	p := formatPlan{author: author, source: filepath.Join(root, author), entries: make(map[string][]string)}
	err := filepath.WalkDir(p.source, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("源目录含链接或非常规文件 %s", file)
		}
		rel, err := filepath.Rel(p.source, file)
		if err != nil {
			return err
		}
		p.files = append(p.files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return err
	}
	slices.Sort(p.files)
	if err := formatters[author](&p); err != nil {
		return err
	}
	// 仅输出有明确目标的文件。未识别的来源只列入报告，原件留在源目录。
	used := make(map[string]map[string]bool)
	selected := make(map[string]bool)
	for _, op := range p.mappings {
		if used[op.Source] == nil {
			used[op.Source] = make(map[string]bool)
		}
		used[op.Source][op.Entry] = true
		if op.Target == "" {
			if op.Entry != "" {
				report.omitted[archiveEntry{path.Join(author, op.Source), op.Entry}] = true
			}
			continue
		}
		if !archiveutil.ValidPath(op.Source) || !archiveutil.ValidPath(op.Target) || op.Entry != "" && !archiveutil.ValidPath(op.Entry) {
			return fmt.Errorf("无效的整理路径 %q → %q", op.Source, op.Target)
		}
		selected[op.Source] = true
		op.Source = path.Join(author, op.Source)
		op.Target = path.Join(author, op.Target)
		report.Files = append(report.Files, op)
	}
	for _, src := range p.files {
		if !selected[src] {
			report.SkippedInputs++
		}
		entries := used[src]
		if entries == nil {
			report.Unmatched = append(report.Unmatched, path.Join(author, src))
		} else if !entries[""] {
			for _, name := range p.entries[src] {
				if !entries[name] {
					report.Unmatched = append(report.Unmatched, path.Join(author, src)+"!"+name)
					report.omitted[archiveEntry{path.Join(author, src), name}] = true
				}
			}
		}
	}
	report.InputFiles += len(p.files)
	report.Authors = append(report.Authors, author)
	return nil
}

func runFormat(srcRoot, dstRoot, author string, dryRun bool) (*formatReport, error) {
	if !formatLock.TryLock() {
		return nil, fmt.Errorf("正在整理资源，请稍后重试")
	}
	defer formatLock.Unlock()
	src, dst, err := formatRoots(srcRoot, dstRoot)
	if err != nil {
		return nil, err
	}
	if author != "all" && formatters[author] == nil {
		return nil, fmt.Errorf("不支持格式化作者: %s", author)
	}
	report := &formatReport{DryRun: dryRun, omitted: make(map[archiveEntry]bool)}
	for _, name := range []string{"高数羽衫", "林秋鲑鱼", "慕容梧萱", "慕容孤晴", "梧萱梦汐"} {
		if author != "all" && author != name {
			continue
		}
		if _, err := os.Lstat(filepath.Join(src, name)); os.IsNotExist(err) && author == "all" {
			continue
		}
		if err := planAuthor(src, name, report); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(report.Authors) == 0 {
		return nil, fmt.Errorf("源目录没有受支持的作者 %s", src)
	}
	targets := make(map[string]bool)
	for _, op := range report.Files {
		targets[strings.ToLower(op.Target)] = true
	}
	report.OutputFiles = len(targets)
	if !dryRun && report.OutputFiles > 0 {
		if err := publishFormat(src, dst, report); err != nil {
			return nil, err
		}
	}
	return report, nil
}

func printFormat(baseDir, author string, dry bool) error {
	report, err := runFormat(baseDir, formatOutput, author, dry)
	if err != nil {
		return err
	}
	if formatJSON {
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	if dry {
		for _, op := range report.Files {
			src := op.Source
			if op.Entry != "" {
				src += "!" + op.Entry
			}
			fmt.Printf("%s → %s\n", src, op.Target)
		}
	}
	for _, name := range report.Unmatched {
		fmt.Printf("未识别，仅保留原件: %s\n", name)
	}
	fmt.Printf("作者 %s，来源 %d，跳过 %d，目标 %d，新增 %d，已存在且一致 %d，待核对 %d\n", strings.Join(report.Authors, "、"), report.InputFiles, report.SkippedInputs, report.OutputFiles, report.Written, report.Unchanged, len(report.Unmatched))
	return nil
}

func formatAuthorMods(baseDir, author string) error { return printFormat(baseDir, author, false) }
func dryRunFormat(baseDir, author string) error     { return printFormat(baseDir, author, true) }
