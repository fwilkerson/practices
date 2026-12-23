package main

import (
	"strings"
	"testing"
)

// TestScan checks the kind and the language of each line. want has a word for each line of src. A line of code has its
// language, a comment has //, and a line that counts as nothing has a dash.
func TestScan(t *testing.T) {
	for _, tt := range []struct {
		name string
		lang language
		src  string
		want string
	}{
		{"js: comments and code", javaScript, "// a\n\nb() // c\n/* d\n\ne */\n/* f */ g()\n", "// - js // // // js"},
		{"js: an escaped quote", javaScript, "a = '\\'/*'\nb = \"\\\"/*\"\n// c\n", "js js //"},
		{"js: a string ends at its line's end", javaScript, "a = 'b\n// c\n", "js //"},
		{"js: a backslash carries a string over a line", javaScript, "a = 'b\\\n// c'\n// d\n", "js js //"},
		{"js: the same with CRLF", javaScript, "a = 'b\\\r\n// c'\r\n// d\r\n", "js js //"},
		{"js: a literal over several lines", javaScript, "a = `b\n\n// c \\` ${d}\n`\n// e\n", "js js js js //"},
		{"js: an apostrophe in a nested literal", javaScript,
			"a = `<ul>${b.map(c => `\n<li>don't ${c}\n\n`)}\n// d\n</ul>`\n// e\n", "js js js js js js //"},
		{"js: code in a literal", javaScript, "a = `${\n// b\n\n{c: {}}\n}\n\n`\n// d\n", "js // - js js js js //"},
		{"js: a } that opens nothing", javaScript, "}\n// a\n`\n\n`\n", "js // js js js"},
		{"js: a literal that never closes", javaScript, "a = `b\n\n// c\n", "js js js"},
		{"ts: a comment that never closes", typeScript, "a\n/* b\n\n", "ts // //"},
		{"css: no // comment", css, "// a\n/* b\n\nc */\n\nd { e: '/*' }\n/* f */\n", "css // // // - css //"},
		{"css: a file that ends in a backslash", css, "a: '\\", "css"},
		{"sql: strings span lines", sql, "a 'b''\n\n-- c'\n-- d\n\"e\n-- f\"\n-- g\n", "sql sql sql // sql sql //"},
		{"sql: a backslash escapes nothing", sql, "a LIKE'\\'\n-- b\n", "sql //"},
		{"sql: but in an E string", sql, "a E'\\'\n-- b''\n-- c'\n-- d\n", "sql sql sql //"},
		{"sql: a nested comment", sql, "/* a /* b */\nc */\nd\n", "// // sql"},
		{"sql: an apostrophe in a dollar-quoted unit", sql,
			"AS $body$\n-- don't\n\nit's $$\n/* a\n\n*/\n$body$;\n-- b\n", "sql // - sql // // // sql //"},
		{"sql: a unit ends inside a comment", sql, "$$ a\n-- b $$\n'\n-- c'\n", "sql sql sql sql"},
		{"sql: a dollar sign in a name", sql, "a$b$c\n'\n-- d'\n", "sql sql sql"},
		{"sql: a unit that never closes", sql, "$$ a\n-- b\nc'\n-- d\n", "sql // sql //"},
		{"templ: comments and strings", templ,
			"// a\n<a href=\"//b\">\n<!-- c\n\n-->\n/* d */\ne := `\n\n// f`\n// g\n",
			"// templ // // // // templ templ templ //"},
		{"templ: a script is templ", templ, "<script>\nlet a\n</script>\n", "templ templ templ"},
		{"html: a script and a style", page,
			"<p>\n<!-- a\n\n-->\n<style>\n/* b */\n\nc {}\n</style>\n<script\nsrc=d>\n// e\n\nf()\n</script>\n",
			"html // // // html // - css html html html // - js html"},
		{"html: an element on one line", page, "<script>a()</script>\n<script>b()\nc()\nd()</script>\n",
			"html html js html"},
		{"html: a comment ends with its element", page, "<style>\n/* a\n</style>\n<p>\n", "html // html html"},
		{"html: a script that never closes", page, "<script>\n// a\nb()", "html // js"},
		{"html: a tag that never closes", page, "<p>\n<a href=\"\n\n<!-- b -->\n", "html html - html"},
		{"html: a comment that never closes", page, "<p>\n<!-- a\n\n<p>\n", "html // // //"},
		{"html: a template's comment", page, "{{/* <script>\n\n*/}}\n{{- /* a */ -}}\n<p>{{/* b\n*/}}\n<p>\n",
			"// // // // html // html"},
		{"html: a template's comment in a script", page,
			"<script>\na = `\n{{/* `don't\n\n*/}}\n`\n// b\n</script>\n", "html js // // // js // html"},
		{"html: CRLF line ends", page, "<p>\r\n\r\n<!-- a\r\n\r\n-->\r\n<style>\r\n\r\nb {}\r\n</style>\r\n",
			"html - // // // html - css html"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			kinds, langs := scan([]byte(tt.src), tt.lang)
			var got []string
			for l := 1; l <= len(strings.Split(strings.TrimSuffix(tt.src, "\n"), "\n")); l++ {
				got = append(got, map[lineKind]string{
					blankLine: "-", commentLine: "//", codeLine: languageNames[langs[l]],
				}[kinds[l]])
			}

			if got := strings.Join(got, " "); got != tt.want {
				t.Errorf("scan(%q)\n got %s\nwant %s", tt.src, got, tt.want)
			}

			if last := len(kinds) - 1; strings.HasSuffix(tt.src, "\n") && kinds[last] != blankLine {
				t.Errorf("scan(%q) counts a line after the last newline", tt.src)
			}
		})
	}
}
