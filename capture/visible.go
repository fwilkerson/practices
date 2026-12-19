package capture

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The elements that visible treats apart. A block starts and ends a line. A raw element holds text up to its end
// tag, which visible reads as no markup.
var (
	blocks = strings.Fields(`address article aside blockquote body br caption dd details dialog div dl dt fieldset
		figcaption figure footer form h1 h2 h3 h4 h5 h6 header hr html legend li main nav ol option p pre section
		summary table tbody td tfoot th thead title tr ul`)
	unseen = []string{"script", "style", "template"}
	raw    = []string{"script", "style", "textarea", "title"}
	void   = strings.Fields("area base br col embed hr img input link meta source track wbr")
)

// attribute matches one attribute of a start tag: its name, then its value, quoted or not, if it has one.
var attribute = regexp.MustCompile(`([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?`)

// visible returns the text a user sees on page, as the package doc says.
func visible(page string) string {
	var v viewer
	for page != "" {
		i := strings.IndexByte(page, '<')
		if i < 0 {
			v.text(page)
			break
		}

		v.text(page[:i])
		page = v.tag(page[i:])
	}

	v.endLine()
	return strings.Join(v.lines, "\n") + "\n"
}

// viewer reads a page as a user sees it. lines holds each line ended, and line the text of the line not yet ended.
// While hidden is above 0, viewer is inside a hidden element named hiddenName, at that depth of such elements.
type viewer struct {
	lines      []string
	line       strings.Builder
	hidden     int
	hiddenName string
	pre        int
}

// tag reads what starts page: a tag, a comment, a declaration, or a "<" that starts none, which it adds as text. It
// returns the rest of page, or "" where the markup has no end.
func (v *viewer) tag(page string) string {
	switch {
	case strings.HasPrefix(page, "<!--"):
		return after(page, "-->")
	case strings.HasPrefix(page, "<!"), strings.HasPrefix(page, "<?"):
		return after(page, ">")
	case len(page) > 2 && page[1] == '/':
		end := strings.IndexByte(page, '>')
		if end < 0 {
			return ""
		}

		v.close(strings.ToLower(strings.TrimSpace(page[2:end])))
		return page[end+1:]
	case len(page) < 2 || !isLetter(page[1]):
		v.text("<")
		return page[1:]
	}

	end := strings.IndexByte(page, '>')
	if end < 0 {
		return ""
	}

	inside := page[1:end]
	cut := strings.IndexFunc(inside, func(r rune) bool { return r == '/' || unicode.IsSpace(r) })
	if cut < 0 {
		cut = len(inside)
	}

	name, attrs, rest := strings.ToLower(inside[:cut]), inside[cut:], page[end+1:]
	if slices.Contains(raw, name) && !strings.HasSuffix(inside, "/") {
		closing := strings.Index(strings.ToLower(rest), "</"+name)
		if closing < 0 {
			closing = len(rest)
		}

		v.open(name, attrs)
		if !slices.Contains(unseen, name) {
			v.text(rest[:closing])
		}

		v.close(name)
		return after(rest[closing:], ">")
	}

	v.open(name, attrs)
	if slices.Contains(void, name) || strings.HasSuffix(inside, "/") {
		v.close(name)
	}

	return rest
}

// open reads the start tag of an element named name, whose attributes are attrs.
func (v *viewer) open(name, attrs string) {
	values := map[string]string{}
	for _, m := range attribute.FindAllStringSubmatch(attrs, -1) {
		values[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3] + m[4])
	}

	_, hidden := values["hidden"]
	switch {
	case v.hidden > 0:
		if name == v.hiddenName {
			v.hidden++
		}

		return
	case hidden, slices.Contains(unseen, name), name == "input" && values["type"] == "hidden":
		v.hidden, v.hiddenName = 1, name
		return
	case slices.Contains(blocks, name):
		v.endLine()
	}

	if name == "pre" {
		v.pre++
	}

	shown := values["placeholder"]
	if name == "input" && slices.Contains([]string{"submit", "button", "reset"}, values["type"]) {
		shown = values["value"]
	}

	if shown != "" {
		v.text(" " + shown + " ")
	}
}

// close reads the end tag of an element named name, or the end of a void element.
func (v *viewer) close(name string) {
	switch {
	case v.hidden > 0:
		if name == v.hiddenName {
			v.hidden--
		}
	case slices.Contains(blocks, name):
		v.endLine()
		if name == "pre" {
			v.pre = max(v.pre-1, 0)
		}
	}
}

// text adds s, text between tags with its character references, to the line. Inside pre, each line break of s
// ends a line.
func (v *viewer) text(s string) {
	if v.hidden > 0 {
		return
	}

	lines := strings.Split(html.UnescapeString(s), "\n")
	for i, line := range lines {
		v.line.WriteString(line)
		if v.pre > 0 && i < len(lines)-1 {
			v.endLine()
		}
	}
}

// endLine ends the line, which is kept unless it is blank. Outside pre, each run of space in the line becomes one
// space.
func (v *viewer) endLine() {
	line := strings.TrimRight(v.line.String(), " \t\r")
	if v.pre == 0 {
		line = strings.Join(strings.Fields(line), " ")
	}

	if strings.TrimSpace(line) != "" {
		v.lines = append(v.lines, line)
	}

	v.line.Reset()
}

// after returns what follows the first end in s, or "" where s holds no end.
func after(s, end string) string {
	_, rest, found := strings.Cut(s, end)
	if !found {
		return ""
	}

	return rest
}

// isLetter reports whether c is an ASCII letter, which starts a tag's name.
func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }
