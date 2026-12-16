// Package search 是项目内搜索 / 替换内核(与界面无关,走 workspace.FS 所以演示与真实项目通用)。
// 按行匹配,正则不跨行;每处匹配一条;列按字符(rune)计。
package search

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gode/internal/workspace"
)

// 限制:结果上限、单文件大小上限。
const (
	MaxMatches   = 20000
	MaxFile      = 2 << 20
	maxMatchText = 16 << 20
	utf8BOM      = "\ufeff"
)

// Query 是一次搜索。
type Query struct {
	Text           string
	Case           bool // 区分大小写
	Word           bool // 全词
	Regex          bool
	Include        string // 逗号分隔的 glob,空 = 全部
	Exclude        string
	NoIgnore       bool // 不跳过 target / node_modules 等产物目录
	PreserveCase   bool // 替换时保留大小写(仅替换用)
	ExtraIgnoreDir []string
	Paths          []string // 非 nil 时使用调用方已过滤的候选路径
	PathsCapped    bool
	OpenText       func(path string) (string, bool) // 调用方提供的未保存快照。
	Progress       func(Result)                     // 只读的累计结果，文件内的命中已经定稿。
}

// Match 是一处命中。Line 从 0 起;Col / End 是该行内的字符列(半开区间)。
type Match struct {
	Path               string
	Line               int
	Col, End           int
	Text               string // 整行(不含换行)
	startByte, endByte int    // 预览直接从字节边界开始读取。
	indentBytes        int    // 整行的前导空格和制表符字节数。
	groups             *[]int // 捕获组的原始字节范围，供替换预览复用。
}

// FileResult 是一个文件里的全部命中。
type FileResult struct {
	Path    string
	Matches []Match
	Digest  [sha256.Size]byte
}

// Result 是搜索结果。
type Result struct {
	Files     []FileResult
	Total     int
	Truncated bool // 到达 MaxMatches 上限
}

// Compile 把查询编译成正则:字面量转义;全词加 \b;不区分大小写加 (?i)。
func Compile(q Query) (*regexp.Regexp, error) {
	if q.Text == "" {
		return nil, errors.New("空查询")
	}
	pat := q.Text
	if !q.Regex {
		pat = regexp.QuoteMeta(pat)
	}
	if q.Word {
		pat = `\b(?:` + pat + `)\b`
	}
	if !q.Case {
		pat = "(?i)" + pat
	}
	return regexp.Compile(pat)
}

// requiresRune 判断每次匹配是否都经过至少一个字符。边界断言按可能匹配空串处理。
func requiresRune(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpNoMatch, syntax.OpCharClass, syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return true
	case syntax.OpLiteral:
		return len(re.Rune) > 0
	case syntax.OpConcat:
		return slices.ContainsFunc(re.Sub, requiresRune)
	case syntax.OpAlternate:
		for _, sub := range re.Sub {
			if !requiresRune(sub) {
				return false
			}
		}
		return true
	case syntax.OpCapture, syntax.OpPlus:
		return requiresRune(re.Sub[0])
	case syntax.OpRepeat:
		return re.Min > 0 && requiresRune(re.Sub[0])
	default:
		return false
	}
}

// Run 搜索整个项目;ctx 取消时返回已找到的部分与 ctx.Err()。
func Run(ctx context.Context, fs workspace.FS, q Query) (Result, error) {
	return RunWithCatalog(ctx, fs, q, nil)
}

func RunWithCatalog(ctx context.Context, fs workspace.FS, q Query, catalog func(workspace.EntryFilter) ([]string, bool)) (Result, error) {
	re, err := Compile(q)
	if err != nil {
		return Result{}, err
	}
	keep, err := compileScope(q)
	if err != nil {
		return Result{}, err
	}
	if catalog != nil {
		q.Paths, q.PathsCapped = catalog(keep)
	}
	nonEmpty := !q.Regex
	if q.Regex {
		if parsed, err := syntax.Parse(re.String(), syntax.Perl); err == nil {
			nonEmpty = requiresRune(parsed)
		}
	}
	var res Result
	textBudget := maxMatchText
	checkFile := func(path string) {
		var src string
		var ok bool
		if q.OpenText != nil {
			src, ok = q.OpenText(path)
		}
		if !ok {
			src, ok = readable(ctx, fs, path)
		}
		if !ok || len(src) > MaxFile {
			return
		}
		fr := searchFile(ctx, src, path, re, MaxMatches-res.Total, nonEmpty, &textBudget, &res.Truncated)
		if len(fr.Matches) > 0 {
			res.Files = append(res.Files, fr)
			res.Total += len(fr.Matches)
			if q.Progress != nil {
				q.Progress(res)
			}
		}
		res.Truncated = res.Truncated || res.Total >= MaxMatches
	}
	if q.Paths != nil || catalog != nil {
		for _, path := range q.Paths {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			if res.Truncated {
				break
			}
			if catalog != nil || keep(workspace.Entry{Path: path}) {
				checkFile(path)
			}
		}
		res.Truncated = res.Truncated || q.PathsCapped
		return res, ctx.Err()
	}
	var walk func(dir string) error
	walk = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		es, err := workspace.ListForSearch(fs, dir, q.NoIgnore)
		if err != nil {
			return nil // 读不了的目录跳过
		}
		for _, e := range es {
			if res.Truncated {
				return nil
			}
			if !workspace.SearchableEntry(e, q.NoIgnore) || !keep(e) {
				continue
			}
			if e.Dir {
				if err := walk(e.Path); err != nil {
					return err
				}
				continue
			}
			checkFile(e.Path)
		}
		return nil
	}
	err = walk("")
	return res, err
}

// readable 读文件并过滤掉太大 / 二进制 / 非 UTF-8 的。
func readable(ctx context.Context, fs workspace.FS, p string) (string, bool) {
	src, err := workspace.ReadLimitContext(ctx, fs, p, MaxFile)
	if err != nil || ctx.Err() != nil {
		return "", false
	}
	head := src
	if len(head) > 8192 {
		head = head[:8192]
	}
	if strings.IndexByte(head, 0) >= 0 || !utf8.ValidString(src) {
		return "", false
	}
	return src, true
}

// cutLine 按编辑器支持的 LF、CRLF 和 CR 切行，保留剩余原文。
func cutLine(text string) (line, rest string) {
	i := strings.IndexAny(text, "\r\n")
	if i < 0 {
		return text, ""
	}
	line, rest = text[:i], text[i+1:]
	if text[i] == '\r' {
		rest = strings.TrimPrefix(rest, "\n")
	}
	return line, rest
}

func searchFile(ctx context.Context, src, p string, re *regexp.Regexp, room int, nonEmpty bool, budget *int, capped *bool) FileResult {
	fr := FileResult{Path: p}
	find := re.FindAllStringIndex
	if re.NumSubexp() > 0 {
		find = re.FindAllStringSubmatchIndex
	}
	for lineNumber, rest := 0, strings.TrimPrefix(src, utf8BOM); rest != ""; lineNumber++ {
		if lineNumber&255 == 0 && ctx.Err() != nil {
			return fr
		}
		line, remaining := cutLine(rest)
		rest = remaining
		limit := -1
		if nonEmpty { // 只需提取剩余名额内的匹配。
			limit = room - len(fr.Matches)
		}
		var prevByte, prevCol, indentBytes int
		var text string
		for _, loc := range find(line, limit) {
			if loc[1] == loc[0] { // 空匹配(如 a* )不算
				continue
			}
			col := prevCol + utf8.RuneCountInString(line[prevByte:loc[0]])
			end := col + utf8.RuneCountInString(line[loc[0]:loc[1]])
			prevByte, prevCol = loc[1], end
			if text == "" {
				if len(line) > *budget {
					*capped = true
					return fr
				}
				*budget -= len(line)
				// 同一行的命中共用文本，避免结果继续持有整份文件。
				text = strings.Clone(line)
				indentBytes = len(line) - len(strings.TrimLeft(line, " \t"))
			}
			if len(fr.Matches) == 0 {
				fr.Digest = sha256.Sum256([]byte(src))
			}
			match := Match{
				Path: p, Line: lineNumber, Col: col, End: end, Text: text,
				startByte: loc[0], endByte: loc[1], indentBytes: indentBytes,
			}
			if len(loc) > 2 {
				if len(loc) > *budget/8 {
					*capped = true
					return fr
				}
				*budget -= len(loc) * 8
				groups := loc
				match.groups = &groups
			}
			fr.Matches = append(fr.Matches, match)
			if len(fr.Matches) >= room {
				return fr
			}
		}
	}
	return fr
}

// ───────── 替换 ─────────

// Replace 只替换 picks 列出的那些命中(被用户忽略的不动),返回替换处数。
// 正则查询里 repl 可用 $1 / ${name} 引用捕获组;PreserveCase 时按原文大小写风格调整。
func Replace(fs workspace.FS, q Query, repl string, picks []Match) (int, error) {
	r, err := NewReplacer(q, repl)
	if err != nil {
		return 0, err
	}
	byFile := map[string][]Match{}
	for _, m := range picks {
		byFile[m.Path] = append(byFile[m.Path], m)
	}
	total := 0
	for p, ms := range byFile {
		src, ok := readable(context.Background(), fs, p)
		if !ok {
			continue
		}
		out, n, err := r.rewrite(src, ms)
		if err != nil {
			return total, err
		}
		if n == 0 {
			continue
		}
		if err := fs.Write(p, out); err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// Replacer 在一批文件中共用编译过的查询。
type Replacer struct {
	OnWritten              func(path, before string)
	re                     *regexp.Regexp
	repl                   string
	captures, preserveCase bool
}

func NewReplacer(q Query, repl string) (Replacer, error) {
	if _, err := compileScope(q); err != nil {
		return Replacer{}, err
	}
	re, err := Compile(q)
	return Replacer{re: re, repl: repl, captures: q.Regex && strings.Contains(repl, "$"), preserveCase: q.PreserveCase}, err
}

// WriteFile 只修改与搜索时版本一致的文件，返回实际写入的内容和命中数。
func (r Replacer) WriteFile(fs workspace.FS, f FileResult) (string, int, error) {
	return r.WriteFileContext(context.Background(), fs, f)
}

func (r Replacer) WriteFileContext(ctx context.Context, fs workspace.FS, f FileResult) (string, int, error) {
	src, ok := readable(ctx, fs, f.Path)
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	if !ok {
		return "", 0, errors.New("文件无法读取或超出搜索大小限制")
	}
	if sha256.Sum256([]byte(src)) != f.Digest {
		return "", 0, errors.New("文件在搜索后已变化")
	}
	out, n, err := r.rewrite(src, f.Matches)
	if stopped := ctx.Err(); stopped != nil {
		return "", 0, stopped
	}
	if err != nil || n == 0 {
		return "", 0, err
	}
	if err := fs.Write(f.Path, out); err != nil {
		return "", 0, err
	}
	if r.OnWritten != nil {
		r.OnWritten(f.Path, strings.TrimPrefix(src, utf8BOM))
	}
	return out, n, nil
}

func (r Replacer) rewrite(src string, ms []Match) (string, int, error) {
	order := func(left, right Match) int {
		if left.Line != right.Line {
			return cmp.Compare(left.Line, right.Line)
		}
		return cmp.Compare(left.Col, right.Col)
	}
	if !slices.IsSortedFunc(ms, order) {
		ms = slices.Clone(ms)
		slices.SortFunc(ms, order)
	}
	for len(ms) > 0 && ms[0].Line < 0 {
		ms = ms[1:]
	}
	var out strings.Builder
	total, size, last := 0, len(src), 0
	for lineNumber, rest := 0, strings.TrimPrefix(src, utf8BOM); rest != "" && len(ms) > 0; lineNumber++ {
		start := len(src) - len(rest)
		line, remaining := cutLine(rest)
		rest = remaining
		if ms[0].Line != lineNumber {
			continue
		}
		end := 1
		for end < len(ms) && ms[end].Line == lineNumber {
			end++
		}
		updated, n, err := r.rewriteLine(line, ms[:end])
		ms = ms[end:]
		if err != nil {
			return "", 0, err
		}
		size += len(updated) - len(line)
		if size > workspace.MaxRead {
			return "", 0, errors.New("替换后的文件超出编辑器大小限制")
		}
		if n > 0 {
			out.WriteString(src[last:start])
			out.WriteString(updated)
			last = start + len(line)
			total += n
		}
	}
	if total == 0 {
		return src, 0, nil
	}
	out.WriteString(src[last:])
	return out.String(), total, nil
}

func (r Replacer) rewriteLine(line string, picks []Match) (string, int, error) {
	if len(picks) == 0 || picks[0].Text != line {
		return line, 0, nil
	}
	var matches [][]int
	if r.captures {
		matches = r.re.FindAllStringSubmatchIndex(line, -1)
	}
	var out strings.Builder
	var at, col, last, count int
	for _, m := range picks {
		if m.Col < col || m.End <= m.Col {
			continue
		}
		from := at + bytesForRunes(line[at:], m.Col-col)
		to := from + bytesForRunes(line[from:], m.End-m.Col)
		at, col = to, m.End
		var capture []int
		if r.captures {
			for len(matches) > 0 && matches[0][0] < from {
				matches = matches[1:]
			}
			if len(matches) == 0 || matches[0][0] != from || matches[0][1] != to {
				continue
			}
			capture = matches[0]
		}
		replacement := r.expand(line, from, to, capture)
		if replacement == line[from:to] {
			continue
		}
		if out.Len()+from-last+len(replacement) > workspace.MaxRead {
			return "", 0, errors.New("替换后的行超出编辑器大小限制")
		}
		out.WriteString(line[last:from])
		out.WriteString(replacement)
		last = to
		count++
	}
	if count == 0 {
		return line, 0, nil
	}
	if out.Len()+len(line)-last > workspace.MaxRead {
		return "", 0, errors.New("替换后的行超出编辑器大小限制")
	}
	out.WriteString(line[last:])
	return out.String(), count, nil
}

func (r Replacer) expand(line string, from, to int, capture []int) string {
	replacement := r.repl
	if r.captures {
		replacement = string(r.re.ExpandString(nil, r.repl, line, capture))
	}
	if r.preserveCase {
		replacement = matchCase(line[from:to], replacement)
	}
	return replacement
}

// PreviewText 使用搜索时保存的捕获位置，滚动列表时无需再次匹配整行。
func (r Replacer) PreviewText(m Match) string {
	if r.re == nil {
		return ""
	}
	loc := []int{m.startByte, m.endByte}
	if m.groups != nil {
		loc = *m.groups
	}
	return clipPreviewPrefix(r.expand(m.Text, m.startByte, m.endByte, loc), 60)
}

func bytesForRunes(text string, count int) int {
	for pos := range text {
		if count == 0 {
			return pos
		}
		count--
	}
	return len(text)
}

func (r Replacer) Sample(m Match) (string, string) {
	out, _, err := r.rewriteLine(m.Text, []Match{m})
	if err != nil {
		return "", ""
	}
	before, hit, after := Preview(m, 46)
	lo := bytesForRunes(out, max(0, m.Col-12))
	hi := lo + bytesForRunes(out[lo:], 50)
	return before + hit + after, out[lo:hi]
}

// matchCase 让 repl 沿用 orig 的大小写风格:全大写 / 全小写 / 首字母大写。
func matchCase(orig, repl string) string {
	if orig == "" || repl == "" {
		return repl
	}
	up, low := true, true
	hasLetter := false
	for _, r := range orig {
		if unicode.IsLetter(r) {
			hasLetter = true
			if unicode.IsLower(r) {
				up = false
			} else {
				low = false
			}
		}
	}
	switch {
	case !hasLetter:
		return repl
	case up && utf8.RuneCountInString(orig) > 1:
		return strings.ToUpper(repl)
	case low:
		return strings.ToLower(repl)
	}
	first, _ := utf8.DecodeRuneInString(orig)
	if unicode.IsUpper(first) {
		r, n := utf8.DecodeRuneInString(repl)
		return string(unicode.ToUpper(r)) + repl[n:]
	}
	return repl
}

// ───────── 预览 ─────────

// Preview 把命中行拆成前文、命中和后文，去掉行首缩进并限制总字符数。
func Preview(m Match, maxRunes int) (pre, hit, post string) {
	start, end, indentBytes := m.startByte, m.endByte, m.indentBytes
	if end <= start {
		col := max(0, m.Col)
		start = bytesForRunes(m.Text, col)
		end = start + bytesForRunes(m.Text[start:], max(0, m.End-col))
		indentBytes = start - len(strings.TrimLeft(m.Text[:start], " \t"))
	}
	hit = clipPreviewPrefix(m.Text[start:end], maxRunes)
	room := maxRunes - utf8.RuneCountInString(hit)
	if room <= 0 {
		return "", hit, ""
	}
	pre = clipPreviewSuffix(m.Text[min(start, indentBytes):start], room/3)
	post = clipPreviewPrefix(m.Text[end:], room-utf8.RuneCountInString(pre))
	return pre, hit, post
}

func clipPreviewPrefix(text string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if end := bytesForRunes(text, maxRunes); end < len(text) {
		_, width := utf8.DecodeLastRuneInString(text[:end])
		return text[:end-width] + "…"
	}
	return text
}

func clipPreviewSuffix(text string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	start := len(text)
	for i := 0; i < maxRunes && start > 0; i++ {
		_, width := utf8.DecodeLastRuneInString(text[:start])
		start -= width
	}
	if start == 0 {
		return text
	}
	_, width := utf8.DecodeRuneInString(text[start:])
	return "…" + text[start+width:]
}

// ───────── glob ─────────

func compileScope(query Query) (workspace.EntryFilter, error) {
	include, err := parseGlobs(query.Include, "要包含的文件")
	if err != nil {
		return nil, err
	}
	exclude, err := parseGlobs(query.Exclude, "要排除的文件")
	if err != nil {
		return nil, err
	}
	return func(entry workspace.Entry) bool {
		return !anyMatch(exclude, entry) && (entry.Dir || len(include) == 0 || anyMatch(include, entry))
	}, nil
}

type scopeGlob struct {
	pattern   *regexp.Regexp
	directory bool
}

func parseGlobs(text, label string) ([]scopeGlob, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	invalid := errors.New("「" + label + "」模式无效，请检查花括号和逗号。")
	var out []scopeGlob
	depth, start, branch := 0, 0, 0
	for offset, char := range text + "," {
		switch char {
		case '{':
			depth++
			branch = offset + 1
		case '}':
			if depth == 0 || strings.TrimSpace(text[branch:offset]) == "" {
				return nil, invalid
			}
			depth--
		case ',':
			if depth != 0 {
				if strings.TrimSpace(text[branch:offset]) == "" {
					return nil, invalid
				}
				branch = offset + 1
				continue
			}
			pattern := strings.TrimSpace(text[start:offset])
			start = offset + 1
			if pattern == "" {
				continue
			}
			pattern, directory := strings.CutSuffix(pattern, "/")
			if !directory {
				if parent, subtree := strings.CutSuffix(pattern, "/**"); subtree && parent != "" && !strings.HasSuffix(parent, "**") {
					pattern, directory = parent, true
				}
			}
			if directory && !strings.Contains(pattern, "/") {
				pattern = "/" + pattern
			}
			compiled, err := regexp.Compile(globToRegexp(pattern))
			if err != nil {
				return nil, invalid
			}
			out = append(out, scopeGlob{pattern: compiled, directory: directory})
		}
	}
	if depth != 0 || len(out) == 0 {
		return nil, invalid
	}
	return out, nil
}

func anyMatch(patterns []scopeGlob, entry workspace.Entry) bool {
	for _, glob := range patterns {
		path := entry.Path
		if glob.directory && !entry.Dir {
			separator := strings.LastIndexByte(path, '/')
			if separator < 0 {
				continue
			}
			path = path[:separator]
		}
		if glob.pattern.MatchString(path) {
			return true
		}
	}
	return false
}

// globToRegexp:** 跨目录,* 不跨目录,? 单字符,{a,b} 择一;不含 / 的模式匹配任意层的文件名或目录名。
func globToRegexp(g string) string {
	var b strings.Builder
	for i := 0; i < len(g); i++ {
		switch c := g[i]; c {
		case '*':
			if i+1 < len(g) && g[i+1] == '*' {
				i++
				if i+1 < len(g) && g[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?") // **/ 也匹配零层
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '{':
			b.WriteString("(?:")
		case '}':
			b.WriteString(")")
		case ',':
			b.WriteString("|")
		case '.', '+', '(', ')', '|', '^', '$', '[', ']', '\\':
			b.WriteString(`\` + string(c))
		default:
			b.WriteByte(c)
		}
	}
	body := b.String()
	if !strings.Contains(g, "/") {
		return `(?:^|/)` + body + `(?:$|/)`
	}
	return `^` + strings.TrimPrefix(body, "/") + `(?:$|/)`
}
