package budget

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// DefaultLimits caps tool output at 200 lines / 16KB.
var DefaultLimits = Limits{MaxLines: 200, MaxBytes: 16 << 10}

// Truncate keeps the head and tail of s and marks what was cut. Output is valid UTF-8.
func Truncate(s string, lim Limits) (string, bool) {
	s = strings.ToValidUTF8(s, "�")
	if lineCount(s) <= lim.MaxLines && len(s) <= lim.MaxBytes {
		return s, false
	}
	headEnd := capHead(s, headLinesEnd(s, lim.MaxLines/2), lim.MaxBytes/2)
	tailStart := capTail(s, tailLinesStart(s, lim.MaxLines/2), lim.MaxBytes/2)
	if headEnd >= tailStart {
		return s, false
	}
	dropped := strings.Count(s[headEnd:tailStart], "\n")
	head := s[:headEnd]
	if !strings.HasSuffix(head, "\n") {
		head += "\n"
	}
	marker := fmt.Sprintf("[cắt %d dòng; dùng grep hoặc read với dải dòng]\n", dropped)
	return head + marker + s[tailStart:], true
}

func lineCount(s string) int {
	n := strings.Count(s, "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

// headLinesEnd is the byte offset just after the first n lines.
func headLinesEnd(s string, n int) int {
	end := 0
	for range n {
		i := strings.IndexByte(s[end:], '\n')
		if i < 0 {
			return len(s)
		}
		end += i + 1
	}
	return end
}

// tailLinesStart is the byte offset where the last n lines begin.
func tailLinesStart(s string, n int) int {
	body := strings.TrimSuffix(s, "\n")
	start := len(body)
	for range n {
		i := strings.LastIndexByte(body[:start], '\n')
		if i < 0 {
			return 0
		}
		start = i
	}
	return start + 1
}

func capHead(s string, end, maxBytes int) int {
	if end <= maxBytes {
		return end
	}
	for end = maxBytes; end > 0 && !utf8.RuneStart(s[end]); end-- {
	}
	return end
}

func capTail(s string, start, maxBytes int) int {
	if len(s)-start <= maxBytes {
		return start
	}
	for start = len(s) - maxBytes; start < len(s) && !utf8.RuneStart(s[start]); start++ {
	}
	return start
}
