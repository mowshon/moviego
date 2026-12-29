package ffmpeg

import "strings"

// SafeInputPath guards a filename that begins with '-' from being parsed as a
// flag by prefixing "./", mirroring the FFmpeg filename-safety rule. It applies
// equally to input and output filenames (FFmpeg parses both positionally), so
// the encoders use it for the output path too.
func SafeInputPath(path string) string {
	if strings.HasPrefix(path, "-") {
		return "./" + path
	}
	return path
}

// filterOptionEscaper backslash-escapes the characters special to a filtergraph
// option value (level 1: \ ' :). filterGraphEscaper escapes the characters
// special to a filter description (level 2: \ ' [ ] , ;). FFmpeg unescapes a
// filtergraph in two passes — first the graph description, then the option
// value — so a value must be escaped at both levels, option first. Backslash is
// listed first in each replacer so the escapes it inserts are not themselves
// re-escaped (strings.Replacer scans once, left to right). FFmpeg args are
// passed directly (no shell), so shell-level escaping is not needed.
var (
	filterOptionEscaper = strings.NewReplacer(
		`\`, `\\`,
		`'`, `\'`,
		`:`, `\:`,
	)
	filterGraphEscaper = strings.NewReplacer(
		`\`, `\\`,
		`'`, `\'`,
		`[`, `\[`,
		`]`, `\]`,
		`,`, `\,`,
		`;`, `\;`,
	)
)

// escapeFilterValue escapes a string so it is safe as a filtergraph option
// value (e.g. the file= path of lut3d). Because FFmpeg unescapes an option
// value twice — once for the filtergraph and once for the option — the string
// is escaped at the option level and then at the graph level over that result.
// It does not add the leading "./" guard — that is for positional CLI
// filenames, not filter values.
func escapeFilterValue(s string) string {
	return filterGraphEscaper.Replace(filterOptionEscaper.Replace(s))
}
