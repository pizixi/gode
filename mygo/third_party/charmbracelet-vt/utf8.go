package vt

import (
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// printableASCII reports whether r is a character that can never join the
// grapheme cluster beside it. No ASCII character is a combining mark, a ZWJ, a
// spacing mark or a regional indicator, and CR and LF are not printable, so a
// cluster boundary between two of these is certain without asking the
// segmenter.
func printableASCII(r rune) bool {
	return r >= ansi.SP && r < ansi.DEL
}

func isolatedRune(char rune) bool {
	switch {
	case char >= 0x2500 && char <= 0x259F:
		return true
	case char >= 0x2800 && char <= 0x28FF:
		return true
	case char >= 0x4E00 && char <= 0x9FFF:
		return true
	case char >= 0xAC00 && char <= 0xD7A3:
		return true
	}
	return false
}

// handlePrint handles printable characters.
//
// A character is held back rather than printed straight away, because the one
// after it may be a combining mark that belongs to the same cluster. Printing
// "e" from "e\u0301" before the mark arrives puts the base in one cell and
// leaves the mark to become a zero-width cell of its own, which the next write
// or erase then destroys.
func (e *Emulator) handlePrint(r rune) {
	// No ASCII character can extend the cluster before it: none of them is
	// Extend, ZWJ, SpacingMark, Prepend, a regional indicator, or part of an
	// Indic conjunct. So an ASCII character arriving is proof that whatever is
	// buffered is finished, and the buffer can go out.
	//
	// This is also what keeps the buffer from being re-segmented as it grows.
	// Asking where the clusters are on every character costs the length of the
	// buffer each time, which is quadratic over a long run of combining marks
	// that never resolves into more than one cluster.
	if printableASCII(r) {
		// Two printable ASCII characters in a row is the common case by a wide
		// margin, and needs no segmenting at all.
		if len(e.grapheme) == 1 && printableASCII(rune(e.grapheme[0])) {
			e.handleGrapheme(asciiStrings[e.grapheme[0]], 1)
			e.grapheme = utf8.AppendRune(e.grapheme[:0], r)
			return
		}
		e.flushGrapheme()
	} else if !e.reference && isolatedRune(r) && len(e.grapheme) > 0 {
		if prev, size := utf8.DecodeRune(e.grapheme); size == len(e.grapheme) &&
			(printableASCII(prev) || isolatedRune(prev)) {
			e.printCluster(e.grapheme)
			e.grapheme = e.grapheme[:0]
		}
	}

	e.grapheme = utf8.AppendRune(e.grapheme, r)
}

// flushGrapheme flushes the current grapheme buffer, if any, and handles the
// grapheme as a single unit.
func (e *Emulator) flushGrapheme() {
	if len(e.grapheme) == 0 {
		return
	}
	if _, size := utf8.DecodeRune(e.grapheme); size == len(e.grapheme) && !e.reference {
		e.printCluster(e.grapheme)
		e.grapheme = e.grapheme[:0]
		return
	}

	// XXX: We always use [ansi.GraphemeWidth] here to report accurate widths
	// and it's up to the caller to decide how to handle Unicode vs non-Unicode
	// modes.
	method := ansi.GraphemeWidth
	graphemes := e.grapheme
	for len(graphemes) > 0 {
		cluster, width := ansi.FirstGraphemeCluster(graphemes, method)
		if len(cluster) == 0 {
			break
		}
		e.handleGrapheme(e.cluster(cluster, width).content, width)
		graphemes = graphemes[len(cluster):]
	}
	e.grapheme = e.grapheme[:0] // Reset the grapheme buffer.
}

const maxClusters = 4096

type clusterInfo struct {
	content string
	width   int
}

func (e *Emulator) printCluster(cluster []byte) {
	if len(cluster) == 1 && printableASCII(rune(cluster[0])) {
		e.handleGrapheme(asciiStrings[cluster[0]], 1)
		return
	}
	info := e.cluster(cluster, -1)
	e.handleGrapheme(info.content, info.width)
}

func (e *Emulator) cluster(cluster []byte, width int) clusterInfo {
	if info, ok := e.clusters[string(cluster)]; ok {
		return info
	}
	if width < 0 {
		_, width = ansi.FirstGraphemeCluster(cluster, ansi.GraphemeWidth)
	}
	info := clusterInfo{content: string(cluster), width: width}
	if len(e.clusters) < maxClusters {
		if e.clusters == nil {
			e.clusters = make(map[string]clusterInfo)
		}
		e.clusters[info.content] = info
	}
	return info
}

var asciiStrings = func() (table [128]string) {
	for index := range table {
		table[index] = string(rune(index))
	}
	return table
}()

func (e *Emulator) printASCII(run []byte) {
	e.flushGrapheme()
	last := len(run) - 1
	if last > 0 {
		e.printASCIICells(run[:last])
	}
	e.grapheme = append(e.grapheme[:0], run[last])
}

func (e *Emulator) printASCIICells(chars []byte) {
	scr := e.scr
	width := scr.Width()
	if e.gsingle != 0 || e.charsets[e.gl] != nil || width <= 0 {
		for _, char := range chars {
			e.handleGrapheme(asciiStrings[char], 1)
		}
		return
	}

	cell := uv.Cell{Width: 1, Style: scr.cursorPen(), Link: scr.cursorLink()}
	for _, char := range chars {
		col, row := scr.CursorPosition()
		if e.atPhantom && e.autoWrap {
			e.indexWithWrap(width)
			_, row = scr.CursorPosition()
			col = 0
		}

		cell.Content = asciiStrings[char]
		if row >= 0 && row < len(scr.buf.Lines) && col >= 0 && col < len(scr.buf.Lines[row]) && scr.buf.Lines[row][col].Width == 1 {
			if old := &scr.buf.Lines[row][col]; !old.Equal(&cell) {
				*old = cell
				scr.buf.TouchLine(col, row, 1)
			}
			scr.markUsed(row, col+1)
		} else {
			scr.SetCell(col, row, &cell)
		}

		e.atPhantom = e.autoWrap && col >= width-1
		if !e.atPhantom {
			col++
		}
		scr.setCursor(col, row, false)
	}
	e.lastChar = rune(chars[len(chars)-1])
}

// handleGrapheme handles UTF-8 graphemes.
func (e *Emulator) handleGrapheme(content string, width int) {
	awm := e.autoWrap
	cell := uv.Cell{
		Content: content,
		Width:   width,
		Style:   e.scr.cursorPen(),
		Link:    e.scr.cursorLink(),
	}

	// A single shift applies to the next character, whatever that character
	// turns out to be. Take it now, so it cannot leak onto the one after this
	// when this is a cluster no charset has a mapping for.
	single := e.gsingle
	e.gsingle = 0

	// Handle character set mappings
	if len(content) == 1 { //nolint:nestif
		var charset CharSet
		c := content[0]
		if single > 1 && single < 4 {
			charset = e.charsets[single]
		} else if c < 128 {
			charset = e.charsets[e.gl]
		} else {
			charset = e.charsets[e.gr]
		}

		if charset != nil {
			if r, ok := charset[c]; ok {
				cell.Content = r
				cell.Width = 1
			}
		}
	}

	if cell.Width == 1 && len(content) == 1 {
		e.lastChar, _ = utf8.DecodeRuneInString(content)
	}

	x, y := e.scr.CursorPosition()
	cols := e.scr.Width()
	if awm && (e.atPhantom || x > 0 && x+cell.Width > cols) {
		wrap := x
		if e.atPhantom {
			wrap = cols
		}
		e.indexWithWrap(wrap)
		_, y = e.scr.CursorPosition()
		x = 0
	}
	e.scr.SetCell(x, y, &cell)

	// Handle phantom state at the end of the line
	e.atPhantom = awm && x+max(1, cell.Width) >= cols
	if e.atPhantom {
		x = cols - 1
	} else {
		x += cell.Width
	}

	// NOTE: We don't reset the phantom state here, we handle it up above.
	e.scr.setCursor(x, y, false)
}
