package capture

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	blocks = strings.Fields(`address article aside blockquote body br caption dd details dialog div dl dt fieldset
		figcaption figure footer form h1 h2 h3 h4 h5 h6 header hr html legend li main nav ol option p pre section
		summary table tbody td tfoot th thead title tr ul`)
	unseen = []string{"script", "style", "template"}
	// raw elements hold text, so a < inside one starts no tag.
	raw  = []string{"script", "style", "textarea", "title"}
	void = strings.Fields("area base br col embed hr img input link meta source track wbr")
)

// attribute matches one attribute of an HTML tag, such as hidden or type="submit".
var attribute = regexp.MustCompile(`([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?`)

func visible(page string) string {
	var v viewer
	for page != "" {
		i := strings.IndexByte(page, '<')
		if i < 0 {
			v.addText(page)
			break
		}

		v.addText(page[:i])
		page = v.readTag(page[i:])
	}

	v.endLine()
	return strings.Join(v.lines, "\n") + "\n"
}

type viewer struct {
	lines []string
	line  strings.Builder
	// hiddenDepth counts the open elements named hiddenName, so an inner </div> does not end a hidden div.
	hiddenDepth int
	hiddenName  string
	preDepth    int
}

func (v *viewer) readTag(page string) string {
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
		// This < starts no tag, as in "1 < 2".
		v.addText("<")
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
			v.addText(rest[:closing])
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

func (v *viewer) open(name, attrs string) {
	values := map[string]string{}
	for _, m := range attribute.FindAllStringSubmatch(attrs, -1) {
		// At most one of these three is set, depending on how the value is quoted.
		values[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3] + m[4])
	}

	_, hidden := values["hidden"]
	switch {
	case v.hiddenDepth > 0:
		if name == v.hiddenName {
			v.hiddenDepth++
		}

		return
	case hidden, slices.Contains(unseen, name), name == "input" && values["type"] == "hidden":
		v.hiddenDepth, v.hiddenName = 1, name
		return
	case slices.Contains(blocks, name):
		v.endLine()
	}

	if name == "pre" {
		v.preDepth++
	}

	shown := values["placeholder"]
	if name == "input" && slices.Contains([]string{"submit", "button", "reset"}, values["type"]) {
		shown = values["value"]
	}

	if shown != "" {
		v.addText(" " + shown + " ")
	}
}

func (v *viewer) close(name string) {
	switch {
	case v.hiddenDepth > 0:
		if name == v.hiddenName {
			v.hiddenDepth--
		}
	case slices.Contains(blocks, name):
		v.endLine()
		if name == "pre" {
			v.preDepth = max(v.preDepth-1, 0)
		}
	}
}

func (v *viewer) addText(s string) {
	if v.hiddenDepth > 0 {
		return
	}

	lines := strings.Split(html.UnescapeString(s), "\n")
	for i, line := range lines {
		v.line.WriteString(line)
		if v.preDepth > 0 && i < len(lines)-1 {
			v.endLine()
		}
	}
}

func (v *viewer) endLine() {
	line := strings.TrimRight(v.line.String(), " \t\r")
	if v.preDepth == 0 {
		line = strings.Join(strings.Fields(line), " ")
	}

	if strings.TrimSpace(line) != "" {
		v.lines = append(v.lines, line)
	}

	v.line.Reset()
}

func after(s, end string) string {
	_, rest, found := strings.Cut(s, end)
	if !found {
		return ""
	}

	return rest
}

func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }
