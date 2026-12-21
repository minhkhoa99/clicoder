package tool

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
)

// maxAttachDir caps the names a directory attachment lists.
const maxAttachDir = 200

// Attach appends to text each "@path" it names that exists in root: a file as the read tool shows it, a
// directory as its list of names. "@" counts at the start or after whitespace; other words are left alone.
func Attach(ctx context.Context, root, text string) string {
	var b strings.Builder
	b.WriteString(text)
	seen := map[string]bool{}
	for _, w := range strings.Fields(text) {
		p, body, dir := attachment(ctx, root, strings.TrimPrefix(w, "@"))
		if !strings.HasPrefix(w, "@") || p == "" || seen[p] {
			continue
		}
		seen[p] = true
		tag := "file"
		if dir {
			tag = "dir"
		}
		b.WriteString("\n\n<" + tag + " path=\"" + p + "\">\n" + body + "</" + tag + ">")
	}
	return b.String()
}

// attachment reads the path p names, trailing punctuation cut first, else p itself; "" when there is none to attach.
func attachment(ctx context.Context, root, p string) (path, body string, dir bool) {
	for _, c := range []string{strings.TrimRight(p, ".,;:!?)'\""), p} { // Windows drops a trailing "."
		if c == "" {
			continue
		}
		abs, err := Resolve(root, c)
		if err != nil {
			return "", "", false
		}
		info, err := os.Stat(abs)
		switch {
		case err != nil:
			continue
		case info.IsDir():
			return c, dirList(abs), true
		case !info.Mode().IsRegular(): // a FIFO would block the read
			return "", "", false
		}
		in, _ := json.Marshal(map[string]string{"path": c})
		if out, err := (Read{Root: root}).Run(ctx, in); err == nil {
			return c, out, false
		}
		return "", "", false
	}
	return "", "", false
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
