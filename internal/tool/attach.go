package tool

import (
	"context"
	"html"
	"os"
	"slices"
	"strconv"
	"strings"
)

const (
	maxAttachDir = 200     // names a directory attachment lists
	maxAttach    = 8 << 20 // bytes: a bigger file is not attached, so it is never read whole
)

// Attach appends to text each "@path" it names that exists in root: a file as the read tool shows it, a
// directory as its list of names. "@" counts at the start or after whitespace; other words are left alone.
// skipped are the "@" words it could not attach: missing, outside root, binary, too big.
func Attach(ctx context.Context, root, text string) (out string, skipped []string) {
	var b strings.Builder
	b.WriteString(text)
	seen := map[string]bool{}
	for _, w := range strings.Fields(text) {
		if !strings.HasPrefix(w, "@") || len(w) == 1 {
			continue // a plain word is never looked up, let alone read
		}
		a := attachment(ctx, root, w[1:])
		switch {
		case a.path == "":
			skipped = append(skipped, w)
			continue
		case seen[a.abs]: // the same file spelled twice
			continue
		}
		seen[a.abs] = true
		tag := "file"
		if a.dir {
			tag = "dir"
		}
		body := strings.ReplaceAll(a.body, "</"+tag+">", "<\\/"+tag+">") // the text cannot end the block
		b.WriteString("\n\n<" + tag + " path=\"" + html.EscapeString(a.path) + "\">\n" + body + "</" + tag + ">")
	}
	return b.String(), skipped
}

// attachment reads the path p names, trailing punctuation cut first, else p itself; path "" when there is
// none to attach.
func attachment(ctx context.Context, root, p string) attached {
	for _, c := range []string{strings.TrimRight(p, ".,;:!?)'\""), p} { // Windows drops a trailing "."
		if c == "" {
			continue
		}
		abs, err := Resolve(root, c)
		if err != nil {
			return attached{}
		}
		info, err := os.Stat(abs)
		switch {
		case err != nil:
			continue
		case info.IsDir():
			return attached{path: c, abs: abs, body: dirList(abs), dir: true}
		case !info.Mode().IsRegular() || info.Size() > maxAttach: // a FIFO would block, a huge file would stall
			return attached{}
		}
		if body, ok := fileText(ctx, abs); ok {
			return attached{path: c, abs: abs, body: body}
		}
		return attached{}
	}
	return attached{}
}

// fileText is a text file's lines as the read tool shows them; false for a binary file or a read error.
func fileText(ctx context.Context, abs string) (string, bool) {
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", false
	}
	text, binary := decodeText(data)
	if binary {
		return "", false
	}
	out, err := readLines(ctx, text, 1, defaultReadLimit)
	return out, err == nil
}

// dirList is a directory's names, sorted, folders with a "/", at most maxAttachDir of them.
func dirList(abs string) string {
	ents, err := os.ReadDir(abs)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() {
			n += "/"
		}
		names = append(names, n)
	}
	slices.Sort(names)
	var b strings.Builder
	for i, n := range names {
		if i == maxAttachDir {
			b.WriteString("… " + strconv.Itoa(len(names)-i) + " more\n")
			break
		}
		b.WriteString(n + "\n")
	}
	return b.String()
}
