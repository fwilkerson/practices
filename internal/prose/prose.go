// Package prose reads the text that a Go module holds for people: its Markdown files, and the messages that its
// programs show. With package internal/style, this lists the long sentences of a README:
//
//	for _, p := range style.LongSentences(prose.Text("README.md", src), style.LongInMarkdown) {
//		fmt.Printf("README.md:%d: %s\n", p.Line, p.Msg)
//	}
//
// # Captures
//
// A capture is a file that saves what a test saw a program show its user, so that a reviewer can read it. TestRefund
// saves its capture as testdata/shown/TestRefund.txtar, in the directory of its package:
//
//	TestRefund shows each state below. go test writes this file again on each run.
//	-- a refund of an order that does not exist --
//	$ shop refund 42
//	shop: no order 42. Run shop orders to list them.
//
// Package capture writes the file, with the path from [CaptureFile] and the content from [Capture]. [Captures] lists
// the captures of a module, and [Stale] lists those whose top-level test is gone. [Unshown] lists the messages in
// the code that no capture shows.
//
// Stale does not report the capture of a deleted subtest. Delete that file by hand, since its messages still count as
// shown.
package prose

import "iter"

// Text returns the lines of a Markdown file or a capture, each with its line number and without its markup. Pass them
// to style.LongSentences, with style.LongInMarkdown or style.LongInCapture as the message for each long sentence. The [
// of a link stays, since it adds no word:
//
//	line of the file                       what Text yields
//	See [the guide](guide.md) for *more*.  "See [the guide for more."
//	Run `go tool style -l` first.          "Run code first."
//	## Refunds                             ""
//
// An empty line ends a sentence. Text yields one for each heading, table row and line of code, and for each line of a
// front matter or of an HTML comment. It also yields one before each list item, with the item's line number. Where an
// HTML comment follows text on its line, Text drops the comment, and the sentence goes on.
//
// In a capture, a sentence ends with its line, or at a colon or semicolon that a space follows. So Text yields an
// empty line after each such part.
//
// Text never opens path. It takes src for a capture if path is a .txtar file under testdata/shown, and for Markdown
// otherwise.
func Text(path string, src []byte) iter.Seq2[int, string] {
	if isCapture(path) {
		return captureText(string(src))
	}

	return markdownText(string(src))
}
