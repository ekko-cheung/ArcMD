package editor

import "testing"

func TestFormatCode(t *testing.T) {
	t.Run("Go full file and snippet", func(t *testing.T) {
		out, ok := FormatCode("go", "package main\nfunc main(){fmt.Println(1)\nfmt.Println(2)}")
		want := "package main\n\nfunc main() {\n\tfmt.Println(1)\n\tfmt.Println(2)\n}"
		if !ok || out != want {
			t.Fatalf("go full = (%v, %q), want %q", ok, out, want)
		}
		out2, ok2 := FormatCode("go", "func f(x int)int{return x+1}")
		want2 := "func f(x int) int { return x + 1 }"
		if !ok2 || out2 != want2 {
			t.Fatalf("go decl = (%v, %q), want %q", ok2, out2, want2)
		}
		out3, ok3 := FormatCode("go", "if x>0{\nfmt.Println(x)\n}")
		want3 := "if x > 0 {\n\tfmt.Println(x)\n}"
		if !ok3 || out3 != want3 {
			t.Fatalf("go stmt = (%v, %q), want %q", ok3, out3, want3)
		}
	})

	t.Run("JSON and JSONC", func(t *testing.T) {
		out, ok := FormatCode("json", `{"b":1,"a":[2,3],"url":"https://a.com?x=1&y=2"}`)
		want := "{\n  \"b\": 1,\n  \"a\": [\n    2,\n    3\n  ],\n  \"url\": \"https://a.com?x=1&y=2\"\n}"
		if !ok || out != want {
			t.Fatalf("json = (%v, %q), want %q", ok, out, want)
		}
		out2, ok2 := FormatCode("jsonc", `{"a":1,// comment`+"\n"+`"b":[2,3]}`)
		if !ok2 || out2 == "" {
			t.Fatalf("jsonc failed: (%v, %q)", ok2, out2)
		}
	})

	t.Run("HTML XML SVG", func(t *testing.T) {
		out, ok := FormatCode("html", `<div class="box"><p>Hello</p><br><span>World</span></div>`)
		want := "<div class=\"box\">\n  <p>Hello</p>\n  <br>\n  <span>World</span>\n</div>"
		if !ok || out != want {
			t.Fatalf("html = (%v, %q), want %q", ok, out, want)
		}
		svgIn := `<svg viewBox="0 0 24 24"><path d="M0 0h24"/></svg>`
		svgOut, ok := FormatCode("svg", svgIn)
		wantSVG := "<svg viewBox=\"0 0 24 24\">\n  <path d=\"M0 0h24\"/>\n</svg>"
		if !ok || svgOut != wantSVG {
			t.Fatalf("svg = (%v, %q), want %q", ok, svgOut, wantSVG)
		}
	})

	t.Run("CSS and SCSS", func(t *testing.T) {
		out, ok := FormatCode("css", `.btn{color:red;background:url("a;b");}.btn:hover{opacity:0.8;}`)
		want := ".btn {\n  color: red;\n  background: url(\"a;b\");\n}\n\n.btn:hover {\n  opacity: 0.8;\n}"
		if !ok || out != want {
			t.Fatalf("css = (%v, %q), want %q", ok, out, want)
		}
	})

	t.Run("SQL", func(t *testing.T) {
		out, ok := FormatCode("sql", `select id,name from users where active=1 and role='admin' order by id desc;`)
		want := "SELECT\n  id,\n  name\nFROM users\nWHERE active = 1\n  AND role = 'admin'\nORDER BY id DESC;"
		if !ok || out != want {
			t.Fatalf("sql = (%v, %q), want %q", ok, out, want)
		}
	})

	t.Run("Brace languages JS and Rust", func(t *testing.T) {
		out, ok := FormatCode("javascript", `function add(a,b){if(a>0){return a+b;}return b;}`)
		want := "function add(a,b) {\n  if(a>0) {\n    return a+b;\n  }\n  return b;\n}"
		if !ok || out != want {
			t.Fatalf("js = (%v, %q), want %q", ok, out, want)
		}
		rs, ok := FormatCode("rust", "fn main() {\nprintln!(\"hi\");\n}")
		wantRS := "fn main() {\n    println!(\"hi\");\n}"
		if !ok || rs != wantRS {
			t.Fatalf("rust = (%v, %q), want %q", ok, rs, wantRS)
		}
	})

	t.Run("Python and YAML dedent", func(t *testing.T) {
		py, ok := FormatCode("python", "    def foo():\n        return 1\n")
		wantPY := "def foo():\n    return 1\n"
		if !ok || py != wantPY {
			t.Fatalf("py = (%v, %q), want %q", ok, py, wantPY)
		}
		yml, ok := FormatCode("yaml", "\tname: app\n\tports:\n\t\t- 8080")
		wantYML := "name: app\nports:\n  - 8080"
		if !ok || yml != wantYML {
			t.Fatalf("yaml = (%v, %q), want %q", ok, yml, wantYML)
		}
	})

	t.Run("Invalid syntax and plain text fall back safely", func(t *testing.T) {
		if out, ok := FormatCode("", `{"a":1}`); ok || out != `{"a":1}` {
			t.Fatalf("plain should not format: (%v, %q)", ok, out)
		}
		if out, ok := FormatCode("mermaid", "graph TD; A-->B;"); ok || out != "graph TD; A-->B;" {
			t.Fatalf("mermaid should not format: (%v, %q)", ok, out)
		}
		if out, ok := FormatCode("json", `{"a": [1, 2`); ok || out != `{"a": [1, 2` {
			t.Fatalf("broken json should fall back: (%v, %q)", ok, out)
		}
		if out, ok := FormatCode("go", "func ( {"); ok || out != "func ( {" {
			t.Fatalf("broken go should fall back: (%v, %q)", ok, out)
		}
	})

	t.Run("Idempotency", func(t *testing.T) {
		cases := []struct{ lang, src string }{
			{"go", "package main\nfunc main(){println(1)}"},
			{"json", `{"k":[1,2,3]}`},
			{"html", `<div><span>ok</span></div>`},
			{"css", `a{color:red;}`},
			{"sql", `select a,b from t where x=1`},
			{"typescript", `function f(){const x=1;return x;}`},
			{"python", "  def a():\n    pass"},
		}
		for _, tc := range cases {
			first, ok := FormatCode(tc.lang, tc.src)
			if !ok {
				t.Fatalf("%s first pass failed", tc.lang)
			}
			second, ok2 := FormatCode(tc.lang, first)
			if ok2 || second != first {
				t.Fatalf("%s not idempotent: ok2=%v\nfirst:\n%s\nsecond:\n%s", tc.lang, ok2, first, second)
			}
		}
	})
}
