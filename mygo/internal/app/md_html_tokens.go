package app

import (
	"io"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"
)

type mdPicture struct {
	src, alt, title, link  string
	sources                []mdPictureSource
	width, height, percent int
}

type mdPictureSource struct{ scheme, src string }

func (picture mdPicture) preferred(dark bool) string {
	for _, source := range picture.sources {
		if source.scheme == "" || dark == (source.scheme == "dark") {
			return source.src
		}
	}
	return picture.src
}

type mdHTMLToken struct {
	html.Token
	start, end int
}

func (token mdHTMLToken) attr(key string) string {
	for _, attr := range token.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func mdDimension(value string) int {
	number, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(value), "px"))
	if err != nil || number <= 0 {
		return 0
	}
	return min(number, 8192)
}

func mdImageToken(token mdHTMLToken) mdPicture {
	width := strings.TrimSpace(token.attr("width"))
	picture := mdPicture{src: token.attr("src"), alt: token.attr("alt"), title: token.attr("title"), width: mdDimension(width), height: mdDimension(token.attr("height"))}
	if number, percent := strings.CutSuffix(width, "%"); percent {
		picture.percent = min(100, mdDimension(number))
	}
	return picture
}

func mdSourceToken(token mdHTMLToken) (mdPictureSource, bool) {
	var scheme string
	switch strings.Join(strings.Fields(strings.ToLower(token.attr("media"))), "") {
	case "(prefers-color-scheme:dark)":
		scheme = "dark"
	case "(prefers-color-scheme:light)":
		scheme = "light"
	case "":
	default:
		return mdPictureSource{}, false
	}
	first, _, _ := strings.Cut(token.attr("srcset"), ",")
	fields := strings.Fields(first)
	if len(fields) == 0 {
		return mdPictureSource{}, false
	}
	return mdPictureSource{scheme: scheme, src: fields[0]}, true
}

func mdHTMLTokens(raw string, offset int) []mdHTMLToken {
	if len(raw) > 64<<10 {
		return nil
	}
	lexer := html.NewTokenizer(strings.NewReader(raw))
	var tokens []mdHTMLToken
	for {
		kind := lexer.Next()
		if kind == html.ErrorToken {
			if lexer.Err() != io.EOF {
				return nil
			}
			return tokens
		}
		start := offset
		offset += len(lexer.Raw())
		token := lexer.Token()
		if len(tokens) >= 256 {
			return nil
		}
		tokens = append(tokens, mdHTMLToken{Token: token, start: start, end: offset})
	}
}

type mdHTMLTag struct {
	start, end, pair     int
	kind, name, text, id string
	align                parser.Align
	open                 bool
	picture              mdPicture
}

func mdHTMLAlign(token mdHTMLToken) parser.Align {
	if token.Data == "center" {
		return parser.AlignCenter
	}
	value := token.attr("align")
	for declaration := range strings.SplitSeq(token.attr("style"), ";") {
		if key, align, ok := strings.Cut(declaration, ":"); ok && strings.EqualFold(strings.TrimSpace(key), "text-align") {
			value = align
		}
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "center":
		return parser.AlignCenter
	case "left":
		return parser.AlignLeft
	case "right":
		return parser.AlignRight
	}
	return parser.AlignNone
}

func mdPreCode(tokens []mdHTMLToken, start int) (string, int) {
	var body strings.Builder
	language := ""
	for index := start + 1; index < len(tokens); index++ {
		child := tokens[index]
		switch {
		case child.Type == html.TextToken:
			body.WriteString(child.Data)
		case child.Type == html.EndTagToken && child.Data == "pre":
			code := strings.TrimPrefix(body.String(), "\n")
			width := 3
			for line := range strings.Lines(code) {
				line = strings.TrimLeft(line, " \t")
				width = max(width, 1+len(line)-len(strings.TrimLeft(line, "~")))
			}
			fence := strings.Repeat("~", width)
			return fence + language + "\n" + strings.TrimSuffix(code, "\n") + "\n" + fence, index
		case child.Data == "code":
			for _, class := range strings.Fields(child.attr("class")) {
				if lang, ok := strings.CutPrefix(class, "language-"); ok {
					language = clipRunes(lang, 32)
					break
				}
			}
		case child.Data == "br":
			body.WriteByte('\n')
		default:
			return "", -1
		}
	}
	return "", -1
}

func mdHTMLTags(tokens []mdHTMLToken) []mdHTMLTag {
	var tags []mdHTMLTag
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		if token.Type == html.TextToken {
			continue
		}
		if token.Type != html.StartTagToken && token.Type != html.SelfClosingTagToken && token.Type != html.EndTagToken {
			return nil
		}
		tag := mdHTMLTag{start: token.start, end: token.end, pair: -1, name: token.Data, align: mdHTMLAlign(token), id: token.attr("id")}
		switch token.Data {
		case "div", "p", "center", "figure", "figcaption", "section", "article", "details", "a", "h1", "h2", "h3", "h4", "h5", "h6":
			if token.Type == html.SelfClosingTagToken {
				return nil
			}
			tag.kind = "start"
			if token.Type == html.EndTagToken {
				tag.kind = "end"
			} else if token.Data == "a" {
				tag.text = token.attr("href")
				if tag.id == "" {
					tag.id = token.attr("name")
				}
			} else if token.Data == "details" {
				tag.text = "详情"
				for _, attr := range token.Attr {
					tag.open = tag.open || attr.Key == "open"
				}
			}
		case "summary":
			if token.Type != html.StartTagToken {
				return nil
			}
			var label strings.Builder
			for index++; index < len(tokens); index++ {
				child := tokens[index]
				if child.Type == html.EndTagToken && child.Data == "summary" {
					tag.end = child.end
					break
				}
				switch {
				case child.Type == html.TextToken:
					label.WriteString(child.Data)
				case child.Data == "img":
					label.WriteString(child.attr("alt"))
				case child.Data == "br":
					label.WriteByte(' ')
				case !mdHTMLFormatting(child.Data):
					return nil
				}
			}
			if index == len(tokens) {
				return nil
			}
			tag.kind, tag.text = "summary", strings.Join(strings.Fields(label.String()), " ")
		case "pre":
			if token.Type != html.StartTagToken {
				return nil
			}
			code, end := mdPreCode(tokens, index)
			if end < 0 {
				return nil
			}
			tag.kind, tag.text, tag.end, index = "code", code, tokens[end].end, end
		case "img":
			if token.Type == html.EndTagToken {
				return nil
			}
			tag.kind, tag.picture = "image", mdImageToken(token)
		case "picture":
			if token.Type != html.StartTagToken {
				return nil
			}
			var sources []mdPictureSource
			for index++; index < len(tokens); index++ {
				child := tokens[index]
				if child.Type == html.EndTagToken && child.Data == "picture" {
					tag.end = child.end
					break
				}
				if child.Type == html.TextToken && strings.TrimSpace(child.Data) == "" {
					continue
				}
				if child.Type != html.StartTagToken && child.Type != html.SelfClosingTagToken {
					return nil
				}
				switch child.Data {
				case "source":
					if source, ok := mdSourceToken(child); ok {
						sources = append(sources, source)
					}
				case "img":
					tag.picture = mdImageToken(child)
				default:
					return nil
				}
			}
			if index == len(tokens) || tag.picture.src == "" {
				return nil
			}
			tag.kind, tag.picture.sources = "image", sources
		default:
			if !mdHTMLFormatting(token.Data) {
				return nil
			}
			continue
		}
		tags = append(tags, tag)
	}
	return tags
}

func mdHTMLFormatting(name string) bool {
	switch name {
	case "b", "strong", "i", "em", "code", "kbd", "samp", "u", "ins", "s", "del", "strike", "small", "sub", "sup", "mark", "br":
		return true
	}
	return false
}
