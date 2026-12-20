package tui

import "strings"

var (
	cBlock = [2]string{"/*", "*/"}
	langGo = &langSpec{
		Keywords: words("break case chan const continue default defer else fallthrough for func go goto if import " +
			"interface map package range return select struct switch type var true false nil iota"),
		Types: words("bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string " +
			"uint uint8 uint16 uint32 uint64 uintptr any comparable"),
		Line: []string{"//"}, Block: cBlock, Quotes: "\"'`",
	}
	langJS = &langSpec{
		Keywords: words("async await break case catch class const continue debugger default delete do else export " +
			"extends finally for from function if import in instanceof let new of return static super switch this " +
			"throw try typeof var void while yield true false null undefined interface type enum implements readonly"),
		Types: words("string number boolean any unknown never object void Array Promise Map Set Record"),
		Line:  []string{"//"}, Block: cBlock, Quotes: "\"'`",
	}
	langPy = &langSpec{
		Keywords: words("and as assert async await break class continue def del elif else except finally for from " +
			"global if import in is lambda nonlocal not or pass raise return try while with yield True False None self"),
		Types: words("int float str bool list dict set tuple bytes object type"),
		Line:  []string{"#"}, Quotes: "\"'",
	}
	langRust = &langSpec{
		Keywords: words("as async await break const continue crate dyn else enum extern false fn for if impl in let " +
			"loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while"),
		Types: words("i8 i16 i32 i64 i128 isize u8 u16 u32 u64 u128 usize f32 f64 bool char str String Vec Option " +
			"Result Box"),
		Line: []string{"//"}, Block: cBlock, Quotes: "\"",
	}
	langJava = &langSpec{
		Keywords: words("abstract assert break case catch class const continue default do else enum extends final " +
			"finally for if implements import instanceof interface native new package private protected public return " +
			"static super switch synchronized this throw throws try volatile while true false null var record"),
		Types: words("boolean byte char double float int long short void String Object Integer List Map"),
		Line:  []string{"//"}, Block: cBlock, Quotes: "\"'",
	}
	langCS = &langSpec{
		Keywords: words("abstract as async await base break case catch class const continue default delegate do else " +
			"enum event explicit extern false finally fixed for foreach if implicit in interface internal is lock " +
			"namespace new null operator out override params private protected public readonly ref return sealed " +
			"static struct switch this throw true try typeof using var virtual void while record"),
		Types: words("bool byte char decimal double float int long object sbyte short string uint ulong ushort " +
			"List Task"),
		Line: []string{"//"}, Block: cBlock, Quotes: "\"'",
	}
	langC = &langSpec{
		Keywords: words("auto break case catch class const constexpr continue default delete do else enum explicit " +
			"extern for friend goto if inline namespace new noexcept nullptr operator private protected public " +
			"register return sizeof static struct switch template this throw try typedef typename union using " +
			"virtual volatile while true false NULL #include #define #ifdef #ifndef #endif #if #else #pragma"),
		Types: words("bool char double float int long short signed unsigned void size_t int8_t int16_t int32_t " +
			"int64_t uint8_t uint16_t uint32_t uint64_t std string vector auto"),
		Line: []string{"//"}, Block: cBlock, Quotes: "\"'",
	}
	langJSON = &langSpec{Keywords: words("true false null"), Quotes: "\""}
	langYAML = &langSpec{Keywords: words("true false null yes no on off"), Line: []string{"#"}, Quotes: "\"'"}
	langSh   = &langSpec{
		Keywords: words("if then else elif fi for while until do done case esac in function return local export " +
			"readonly set unset shift exit break continue echo cd source"),
		Line: []string{"#"}, Quotes: "\"'",
	}
	langPS = &langSpec{
		Keywords: words("begin break catch class continue data do dynamicparam else elseif end exit filter finally " +
			"for foreach from function if in param process return switch throw trap try until using while " +
			"-eq -ne -gt -lt -ge -le -and -or -not -like -match $true $false $null"),
		Line: []string{"#"}, Block: [2]string{"<#", "#>"}, Quotes: "\"'", Fold: true,
	}
	langSQL = &langSpec{
		Keywords: words("select from where and or not insert into values update set delete create table drop alter " +
			"index join left right inner outer on as group by order having limit offset union all distinct null is " +
			"in like between case when then else end primary key foreign references default exists"),
		Types: words("int integer bigint smallint text varchar char boolean date timestamp real float numeric blob"),
		Line:  []string{"--"}, Block: cBlock, Quotes: "'\"", Fold: true,
	}
	langHTML = &langSpec{Block: [2]string{"<!--", "-->"}, Quotes: "\"'"}
	langCSS  = &langSpec{Keywords: words("!important @media @import @keyframes"), Block: cBlock, Quotes: "\"'"}
	langDiff = &langSpec{}

	// langs maps a fence's language name to its spec.
	langs = aliases(map[*langSpec]string{
		langGo: "go", langJS: "js javascript ts typescript jsx tsx", langPy: "py python", langRust: "rs rust",
		langJava: "java", langCS: "cs csharp", langC: "c h cpp c++ hpp", langJSON: "json", langYAML: "yaml yml",
		langSh: "sh bash zsh shell", langPS: "ps1 powershell pwsh", langSQL: "sql", langHTML: "html xml",
		langCSS: "css", langDiff: "diff patch",
	})
)

func words(s string) []string { return strings.Fields(s) }

func aliases(m map[*langSpec]string) map[string]*langSpec {
	out := make(map[string]*langSpec, 40)
	for spec, names := range m {
		for _, n := range strings.Fields(names) {
			out[n] = spec
		}
	}
	return out
}
