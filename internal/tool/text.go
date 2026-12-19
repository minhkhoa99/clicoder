package tool

import (
	"bytes"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// Runes shown per line: grep shows context around a match; read needs whole lines for edit.
const (
	grepLineRunes = 300
	readLineRunes = 2000
)

// decodeText returns data as UTF-8 text: UTF-16 with a BOM is converted, a UTF-8 BOM is
// dropped. binary is true when the first 8KB of the remaining data contain a NUL byte.
func decodeText(data []byte) (text []byte, binary bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		data = fromUTF16(data[2:], func(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 })
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		data = fromUTF16(data[2:], func(b []byte) uint16 { return uint16(b[1]) | uint16(b[0])<<8 })
	default:
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	}
	return data, bytes.IndexByte(data[:min(len(data), 8<<10)], 0) >= 0
}

func fromUTF16(b []byte, unit func([]byte) uint16) []byte {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, unit(b[i:i+2]))
	}
	out := make([]byte, 0, len(units))
	for _, r := range utf16.Decode(units) {
		out = utf8.AppendRune(out, r)
	}
	return out
}

// eachLine calls fn with 1-based line numbers and lines without "\n" or "\r\n"
// until fn returns false. It has no line-length limit.
func eachLine(data []byte, fn func(n int, line []byte) bool) {
	for n := 1; len(data) > 0; n++ {
		line := data
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			data = nil
		}
		if !fn(n, bytes.TrimSuffix(line, []byte{'\r'})) {
			return
		}
	}
}

// clip shortens line to limit runes around byte offset at, marking each cut.
func clip(line string, at, limit int) string {
	if utf8.RuneCountInString(line) <= limit {
		return line
	}
	start := max(0, at-limit/2)
	for start > 0 && !utf8.RuneStart(line[start]) {
		start--
	}
	end := start
	for n := 0; n < limit && end < len(line); n++ {
		_, size := utf8.DecodeRuneInString(line[end:])
		end += size
	}
	out := line[start:end]
	if start > 0 {
		out = "…[" + strconv.Itoa(start) + " bytes]" + out
	}
	if end < len(line) {
		out += "…[" + strconv.Itoa(len(line)-end) + " bytes]"
	}
	return out
}
