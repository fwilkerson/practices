package main

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// These are the parts of the patterns below. \x60 is a backtick, and $ is the end of a line. A comment or a string that
// never closes runs to \z, the end of the file.
const (
	blockComment = `/\*.*?(?:\*/|\z)`
	slashComment = `//.*?$`
	pageComment  = `<!--.*?(?:-->|\z)`
	// A backslash takes the next character with it, and a CRLF counts as one character.
	quoted = `"(?:\\\r\n|\\.?|[^\\\n])*?(?:"|$)|'(?:\\\r\n|\\.?|[^\\\n])*?(?:'|$)`
	// In '', the second quote opens another string at once, so 'it''s' reads as two strings side by side.
	sqlQuoted = `'[^']*(?:'|\z)|"[^"]*(?:"|\z)`
	// A name is a token, so that neither the E of LIKE'a' nor the dollar signs of a$b$c open anything.
	sqlName = `[\pL_][\pL\pN_$]*`
)

var (
	cssTokens   = tokens(blockComment, quoted)
	jsTokens    = tokens(slashComment+`|`+blockComment, quoted+`|[\x60{}]`)
	templTokens = tokens(slashComment+`|`+blockComment+`|`+pageComment, quoted+`|\x60[^\x60]*(?:\x60|\z)`)

	// A /* and a dollar quote only open here. Go's regular expressions can match no nested comment, nor two equal tags.
	sqlTokens = tokens(`--.*?$`,
		`/\*|[eE]'(?:''|\\.?|[^\\'])*(?:'|\z)|`+sqlName+`|\$(?:[\pL_][\pL\pN_]*)?\$|`+sqlQuoted)
	// Between two dollar quotes, a quote opens no string.
	sqlUnitTokens = tokens(`--.*?$`, `/\*`)
	sqlBlockEdge  = regexp.MustCompile(`/\*|\*/`)
)

// literalText matches a part of a template literal. The part starts at the opening backtick, or at the } that ends a
// ${ }. It runs to the next ${ or to the closing backtick.
var literalText = regexp.MustCompile(`(?s)\A[\x60}](?:\\.?|[^\\])*?(?:\x60|\$\{|\z)`)

// templateComment matches {{/* */}} and {{- /* */ -}}, as package text/template reads them.
var templateComment = regexp.MustCompile(
	`\{\{(?:-[ \t\r\n])?/\*(?:[^*]|\*+[^*/])*(?:\*+/(?:[ \t\r\n]-)?\}\}|\**\z)`)

var languageNames = [numLanguages]string{
	golang:     "go",
	javaScript: "js",
	typeScript: "ts",
	page:       "html",
	css:        "css",
	sql:        "sql",
	templ:      "templ",
}

// languageOf holds the language of each extension that size counts.
var languageOf = map[string]language{
	".go":    golang,
	".js":    javaScript,
	".mjs":   javaScript,
	".cjs":   javaScript,
	".jsx":   javaScript,
	".ts":    typeScript,
	".mts":   typeScript,
	".cts":   typeScript,
	".tsx":   typeScript,
	".html":  page,
	".htm":   page,
	".css":   css,
	".sql":   sql,
	".templ": templ,
}

// A language is a column of the -languages table.
type language int

const (
	golang language = iota
	javaScript
	typeScript
	page
	css
	sql
	templ
	numLanguages
)

// A marker moves through src, and marks the kind of each line that it passes.
type marker struct {
	src       []byte
	pos, line int        // line is the number of the line that holds pos, from 1.
	kinds     []lineKind // Index it by line number, from 1.
}

// all marks the rest of src, in a language that needs no more than the pattern of its comments and strings.
func (m *marker) all(tokens *regexp.Regexp) {
	for token, kind := m.next(tokens); token != ""; token, kind = m.next(tokens) {
		m.mark(m.pos+len(token), kind)
	}
}

// code moves to end, and marks each line on the way that is not blank as code.
func (m *marker) code(end int) {
	for i, text := range bytes.Split(m.src[m.pos:end], []byte("\n")) {
		if i > 0 {
			m.line++
		}

		if !blank(text) {
			m.kinds[m.line] = codeLine
		}
	}

	m.pos = end
}

// element marks the text of a <script> or a <style> element, up to end, by the rules of lang. It returns the first and
// the last line that lie wholly inside the element.
func (m *marker) element(end int, lang language) (first, last int) {
	kinds, _ := scan(m.src[m.pos:end], lang)
	opening := m.line
	m.code(end)

	first, last = opening+1, m.line-1 // The closing tag is on m.line.
	if end == len(m.src) {
		last = m.line // The element never closes.
	}

	for l := first; l <= last; l++ {
		m.kinds[l] = kinds[l-opening+1]
	}

	return first, last
}

// javaScript marks the rest of src as JavaScript or TypeScript.
func (m *marker) javaScript() {
	var opened []string // Each { and ${ that is still open.
	for token, kind := m.next(jsTokens); token != ""; token, kind = m.next(jsTokens) {
		inLiteral := token == "`"
		switch last := len(opened) - 1; {
		case token == "{":
			opened = append(opened, token)
		case token == "}" && last >= 0:
			inLiteral = opened[last] == "${"
			opened = opened[:last]
		}

		if inLiteral {
			token = string(literalText.Find(m.src[m.pos:]))
			if strings.HasSuffix(token, "${") {
				opened = append(opened, "${")
			}
		}

		m.mark(m.pos+len(token), kind)
	}
}

// mark moves to end, and gives kind to each line on the way, a blank one too.
func (m *marker) mark(end int, kind lineKind) {
	text := m.src[m.pos:end]
	last := m.line + bytes.Count(text, []byte("\n"))
	marked := last
	if end == len(m.src) && bytes.HasSuffix(text, []byte("\n")) {
		marked-- // No line follows the last newline.
	}

	for l := m.line; l <= marked; l++ {
		m.kinds[l] = max(m.kinds[l], kind)
	}

	m.pos, m.line = end, last
}

// next moves to the next match of tokens, and marks what it passes as code. It returns the match and its kind, or ""
// at the end of src.
func (m *marker) next(tokens *regexp.Regexp) (string, lineKind) {
	at := tokens.FindSubmatchIndex(m.src[m.pos:])
	if at == nil {
		m.code(len(m.src))
		return "", blankLine
	}

	token := string(m.src[m.pos+at[0] : m.pos+at[1]])
	m.code(m.pos + at[0])
	if at[2] >= 0 {
		return token, commentLine
	}

	return token, codeLine
}

// sql marks the rest of src as SQL. tokens is sqlTokens, or sqlUnitTokens between two dollar quotes.
func (m *marker) sql(tokens *regexp.Regexp) {
	for token, kind := m.next(tokens); token != ""; token, kind = m.next(tokens) {
		switch {
		case token == "/*":
			m.mark(m.pos+sqlBlockLen(m.src[m.pos:]), commentLine)
		case token[0] == '$':
			m.sqlUnit(token)
		default:
			m.mark(m.pos+len(token), kind)
		}
	}
}

// sqlUnit marks the text from one dollar quote, such as $body$, to the next that is equal.
func (m *marker) sqlUnit(quote string) {
	m.mark(m.pos+len(quote), codeLine)
	end := len(m.src)
	if n := bytes.Index(m.src[m.pos:], []byte(quote)); n >= 0 {
		end = m.pos + n
	}

	// A comment inside the unit ends with the unit.
	unit := *m
	unit.src = m.src[:end]
	unit.sql(sqlUnitTokens)

	m.pos, m.line = unit.pos, unit.line
	m.code(min(end+len(quote), len(m.src)))
}

func blank(text []byte) bool { return len(bytes.TrimSpace(text)) == 0 }

// elementLanguage returns the language of the text that follows the tag z has just read. It is page for each tag but
// <script> and <style>.
func elementLanguage(z *html.Tokenizer, tag html.TokenType) language {
	// A browser reads <script/> as <script>, and so does the tokenizer.
	if tag == html.StartTagToken || tag == html.SelfClosingTagToken {
		switch name, _ := z.TagName(); string(name) {
		case "script":
			return javaScript
		case "style":
			return css
		}
	}

	return page
}

// hideTemplateComments returns src with a space for each byte of a template's comment but a newline. So neither the
// tokenizer nor a scanner reads what the comment holds. In the kinds it returns, a line that holds nothing but such a
// comment is a commentLine.
func hideTemplateComments(src []byte) ([]byte, []lineKind) {
	comments := newMarker(src)
	hidden := bytes.Clone(src)
	for _, at := range templateComment.FindAllIndex(src, -1) {
		comments.code(at[0])
		comments.mark(at[1], commentLine)
		for i := at[0]; i < at[1]; i++ {
			if src[i] != '\n' {
				hidden[i] = ' '
			}
		}
	}

	comments.code(len(src))
	return hidden, comments.kinds
}

func newMarker(src []byte) *marker {
	return &marker{src: src, line: 1, kinds: make([]lineKind, bytes.Count(src, []byte("\n"))+2)}
}

// scan returns the kind and the language of each line of src, which is not Go. Index both by line number, from 1.
func scan(src []byte, lang language) ([]lineKind, []language) {
	m := newMarker(src)
	switch lang {
	case page:
		return scanPage(src)
	case javaScript, typeScript:
		m.javaScript()
	case css:
		m.all(cssTokens)
	case sql:
		m.sql(sqlTokens)
	case templ:
		m.all(templTokens)
	}

	return m.kinds, slices.Repeat([]language{lang}, len(m.kinds))
}

// scanPage is scan for an HTML file. A line that lies wholly inside a <script> or a <style> element is JavaScript or
// CSS, and each other line is HTML.
func scanPage(src []byte) ([]lineKind, []language) {
	src, kinds := hideTemplateComments(src)
	m := newMarker(src)
	langs := slices.Repeat([]language{page}, len(m.kinds))
	lang := page
	z := html.NewTokenizer(bytes.NewReader(src))
	for tag := z.Next(); tag != html.ErrorToken; tag = z.Next() {
		end := m.pos + len(z.Raw())
		switch {
		case tag == html.TextToken && lang != page:
			first, last := m.element(end, lang)
			for l := first; l <= last; l++ {
				langs[l] = lang
			}
		case tag == html.CommentToken && bytes.HasPrefix(z.Raw(), []byte("<!--")):
			m.mark(end, commentLine)
		default:
			m.code(end)
		}

		lang = elementLanguage(z, tag)
	}

	m.code(len(src)) // The tokenizer stops at a tag that never closes.

	// A line that holds nothing but a template's comment is a comment, even inside a JavaScript string.
	for l, kind := range kinds {
		if kind == commentLine {
			m.kinds[l] = commentLine
		}
	}

	return m.kinds, langs
}

// sqlBlockLen returns the length of the comment that src starts with. A comment in SQL may hold another.
func sqlBlockLen(src []byte) int {
	depth, end := 0, 0
	for {
		edge := sqlBlockEdge.FindIndex(src[end:])
		if edge == nil {
			return len(src)
		}

		if src[end+edge[0]] == '/' {
			depth++
		} else {
			depth--
		}

		end += edge[1]
		if depth == 0 {
			return end
		}
	}
}

// tokens compiles a language's pattern. Its one group matches a comment, so next can tell a comment from the others.
func tokens(comments, others string) *regexp.Regexp {
	return regexp.MustCompile(`(?sm)(` + comments + `)|` + others)
}
