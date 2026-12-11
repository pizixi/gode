package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/editorconfig/editorconfig-core-go/v2"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
)

type fileRules struct {
	indent editor.IndentStyle
	width  int
	eol    string
	final  int8 // 0 = 未指定，1 = 保留末尾换行，-1 = 删除末尾换行。
}

func (r fileRules) hasIndent() bool { return r.width > 0 || r.indent != editor.IndentAuto }

type parsedRule struct {
	doc       *editorconfig.Editorconfig
	warn, err error
}

// projectRuleParser 为同一项目复用已解析的配置文件、缺失记录和 glob。
type projectRuleParser struct {
	*editorconfig.CachedParser
	files map[string]parsedRule
}

func (p *projectRuleParser) ParseIni(name string) (*editorconfig.Editorconfig, error) {
	doc, warn, err := p.ParseIniGraceful(name)
	return doc, errors.Join(warn, err)
}

func (p *projectRuleParser) ParseIniGraceful(name string) (*editorconfig.Editorconfig, error, error) {
	if v, ok := p.files[name]; ok {
		return v.doc, v.warn, v.err
	}
	if len(p.files) >= 96 {
		clear(p.files)
		p.CachedParser = editorconfig.NewCachedParser()
	}
	v := readRuleFile(name)
	p.files[name] = v
	return v.doc, v.warn, v.err
}

func readRuleFile(name string) (v parsedRule) {
	const limit = 64 << 10
	info, err := os.Stat(name)
	if err != nil {
		v.err = err
		return
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		v.err = errors.New("EditorConfig 文件超出读取限制")
		return
	}
	f, err := os.Open(name)
	if err != nil {
		v.err = err
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		v.err = errors.New("无法完整读取 EditorConfig 文件")
		return
	}
	v.doc, v.warn, v.err = editorconfig.ParseGraceful(bytes.NewReader(b))
	return
}

type projectRuleCache struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	config editorconfig.Config
}

func newProjectRuleCache() *projectRuleCache {
	ctx, cancel := context.WithCancel(context.Background())
	parser := &projectRuleParser{CachedParser: editorconfig.NewCachedParser(), files: make(map[string]parsedRule)}
	return &projectRuleCache{ctx: ctx, cancel: cancel, config: editorconfig.Config{Parser: parser}}
}

func (c *projectRuleCache) read(path string) (fileRules, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return fileRules{}, false
	}
	d, warning, err := c.config.LoadGraceful(path)
	var rules fileRules
	if d == nil {
		return rules, err != nil
	}
	switch d.IndentStyle {
	case editorconfig.IndentStyleSpaces:
		rules.indent = editor.IndentSpaces
	case editorconfig.IndentStyleTab:
		rules.indent = editor.IndentTabs
	}
	size, _ := strconv.Atoi(d.IndentSize)
	rules.width = size
	if rules.indent == editor.IndentTabs || size <= 0 {
		rules.width = d.TabWidth
	}
	if rules.width < 0 || rules.width > 32 {
		rules.width = 0
	}
	switch d.EndOfLine {
	case editorconfig.EndOfLineLf:
		rules.eol = eolLF
	case editorconfig.EndOfLineCrLf:
		rules.eol = eolCRLF
	case editorconfig.EndOfLineCr:
		rules.eol = eolCR
	}
	if d.InsertFinalNewline != nil {
		rules.final = -1
		if *d.InsertFinalNewline {
			rules.final = 1
		}
	}
	return rules, warning != nil || err != nil
}

func (d *ide) dropProjectRules() {
	if d.ruleCache != nil {
		d.ruleCache.cancel()
		d.ruleCache = nil
	}
	for _, tabs := range [][]*ideTab{d.tabs, d.tabs2} {
		for _, tab := range tabs {
			tab.rules, tab.rulesCache, tab.rulesLoading, tab.rulesError = fileRules{}, nil, false, false
		}
	}
}

func (a *App) ensureProjectRules(tab *ideTab) {
	d := a.ide
	if a.runDemo || tab == nil || tab.buf == nil || !isFileTab(tab) || !diskBacked(d.fs, tab.path) {
		return
	}
	if d.ruleCache == nil {
		d.ruleCache = newProjectRuleCache()
	}
	cache := d.ruleCache
	if tab.rulesCache == cache {
		return
	}
	tab.rulesCache, tab.rulesLoading = cache, true
	path := d.fs.Abs(tab.path)
	a.bg("读取项目规则", func() func() {
		defer diag.SpanSlow("ide", "读取 EditorConfig", 120*time.Millisecond)()
		rules, problem := cache.read(path)
		return func() {
			if d.ruleCache != cache || tab.rulesCache != cache {
				return
			}
			tab.rules, tab.rulesLoading, tab.rulesError = rules, false, problem
			if problem {
				ideLog.Warn("项目规则读取异常", "path", path)
			}
		}
	})
}

func (a *App) refreshProjectRules() {
	a.ide.dropProjectRules()
	a.redraw()
}

func (t *ideTab) targetEOL() string {
	if !t.eolManual && t.rules.eol != "" {
		return t.rules.eol
	}
	return t.eolNow()
}

func (t *ideTab) eolSource() string {
	if t.eolManual {
		return "当前文件手动选择"
	}
	if t.rules.eol != "" {
		return "项目 .editorconfig · 保存时生效"
	}
	return "文件内容检测"
}

func (a *App) indentSource(tab *ideTab) string {
	switch {
	case tab.rulesLoading:
		return "正在读取项目规则…"
	case tab.rulesError:
		return "项目规则读取异常，其他设置仍可用"
	case tab.rules.hasIndent():
		return "项目 .editorconfig"
	case a.indentPreference().value != indentFollow:
		return "全局偏好"
	default:
		return "文件与语言检测"
	}
}

func applyFinalNewline(text string, mode int8) string {
	switch mode {
	case 1:
		if text != "" && !strings.HasSuffix(text, "\n") {
			return text + "\n"
		}
	case -1:
		return strings.TrimRight(text, "\n")
	}
	return text
}

func (a *App) demoProjectRules(mode string) {
	if !a.runDemo {
		return
	}
	if tab := a.ide.cur(); tab != nil {
		tab.rules, tab.rulesLoading, tab.rulesError = fileRules{}, mode == "loading", mode == "error"
		switch mode {
		case "project":
			tab.rules = fileRules{indent: editor.IndentSpaces, width: 2, eol: eolLF, final: 1}
		case "global":
			a.prefs.Set(pEdIndent, 1)
		case "auto":
			a.prefs.Reset(pEdIndent)
		}
	}
}
