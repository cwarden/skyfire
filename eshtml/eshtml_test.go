package eshtml

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The reference JSON in testdata/reference was written by
// testdata/dump-html.js with @html-eslint/parser 0.34.0 and es-html-parser
// 1.0.0-alpha.8, as installed with Salesforce Code Analyzer 5.16.0:
//
//	cd eshtml/testdata && ESHTML_NODE_MODULES=<node_modules> \
//		node dump-html.js --out reference --root samples samples/*
func TestParse_matches_the_reference_json_of_the_samples(t *testing.T) {
	samples, err := filepath.Glob("testdata/samples/*")
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) == 0 {
		t.Fatal("no samples")
	}
	for _, sample := range samples {
		name := filepath.Base(sample)
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(sample)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join("testdata/reference", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if got := referenceJSON(t, string(src)); !bytes.Equal(bytes.TrimSpace(want), got) {
				t.Errorf("output differs from the reference\n got: %.400s\nwant: %.400s", got, want)
			}
		})
	}
}

func referenceJSON(t *testing.T, src string) []byte {
	t.Helper()
	program, err := Parse(src)
	if err != nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(map[string]any{"error": map[string]string{"message": err.Error()}}); err != nil {
			t.Fatal(err)
		}
		return bytes.TrimSpace(buf.Bytes())
	}
	ast, err := program.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	return append(append([]byte(`{"ast":`), ast...), '}')
}

func mustParse(t *testing.T, src string) *Program {
	t.Helper()
	p, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return p
}

func tags(p *Program) []*Tag {
	var result []*Tag
	Walk(p, func(n Node) bool {
		if tag, ok := n.(*Tag); ok {
			result = append(result, tag)
		}
		return true
	})
	return result
}

func attr(tag *Tag, key string) *Attribute {
	for _, a := range tag.Attributes {
		if a.Key != nil && strings.EqualFold(a.Key.Value, key) {
			return a
		}
	}
	return nil
}

func TestParse_keeps_es_html_parsers_behavior(t *testing.T) {
	t.Run("tag names are lowercased", func(t *testing.T) {
		got := tags(mustParse(t, `<lightning:buttonIcon class="a"/>`))
		if len(got) != 1 || got[0].Name != "lightning:buttonicon" {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("a slash ends an unquoted value and the attribute list", func(t *testing.T) {
		tag := tags(mustParse(t, `<input value=a/b class="x">`))[0]
		if v := attr(tag, "value"); v == nil || v.Value.Value != "a" {
			t.Fatalf("value attribute: %+v", v)
		}
		if attr(tag, "class") != nil {
			t.Fatal("class attribute should be part of the OpenTagEnd")
		}
		if tag.OpenEnd.Value != `/b class="x">` {
			t.Fatalf("OpenEnd %q", tag.OpenEnd.Value)
		}
	})
	t.Run("a close tag that does not match is ignored", func(t *testing.T) {
		got := tags(mustParse(t, `<section><p>one<p>two</div></section>`))
		if len(got) != 3 || got[2].Parent != got[1] || got[1].Parent != got[0] || got[0].Close != nil {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("void elements and /> have no content", func(t *testing.T) {
		got := tags(mustParse(t, `<div><img src="a"><c-x/><span></span></div>`))
		if len(got) != 4 || got[3].Parent != got[0] || !*got[1].SelfClosing || !*got[2].SelfClosing {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("tags inside CDATA are parsed", func(t *testing.T) {
		got := tags(mustParse(t, `<span><![CDATA[<svg class="a"></svg>]]></span>`))
		if len(got) != 2 || got[1].Name != "svg" {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("attribute values are not decoded", func(t *testing.T) {
		tag := tags(mustParse(t, `<a title="a &amp; b">`))[0]
		if v := attr(tag, "title").Value.Value; v != "a &amp; b" {
			t.Fatalf("value %q", v)
		}
	})
	t.Run("an attribute's location starts at its key", func(t *testing.T) {
		a := attr(tags(mustParse(t, `<div class = "x"></div>`))[0], "class")
		if a.Range != (Range{5, 16}) || a.Value.Range != (Range{14, 15}) {
			t.Fatalf("attribute %v, value %v", a.Range, a.Value.Range)
		}
	})
	t.Run("comments are listed in the Program", func(t *testing.T) {
		p := mustParse(t, "<p><!-- eslint-disable-next-line x --></p>")
		if len(p.Comments) != 1 || p.Comments[0].Type != "CommentContent" || p.Comments[0].Value != " eslint-disable-next-line x " || p.Comments[0].Range != (Range{7, 35}) {
			t.Fatalf("comments %+v", p.Comments)
		}
		for _, tok := range p.Tokens {
			if strings.HasPrefix(tok.Type, "Comment") {
				t.Fatalf("comment token %+v in tokens", tok)
			}
		}
	})
	t.Run("a comment ends at --> after a run of 2, 5, 8 dashes", func(t *testing.T) {
		for src, want := range map[string]string{
			"<!-- a -->x":       " a ",
			"<!-- a --->x":      "",
			"<!-- a ---->x":     "",
			"<!-- a ----->x":    " a ---",
			"<!-- a -------->x": " a ------",
		} {
			p := mustParse(t, src)
			got := ""
			if len(p.Comments) > 0 {
				got = p.Comments[0].Value
			}
			if got != want {
				t.Errorf("%q: comment %q, want %q", src, got, want)
			}
		}
	})
	t.Run("script content is raw text", func(t *testing.T) {
		p := mustParse(t, `<script>a("<div>")</script><p></p>`)
		got := tags(p)
		if len(got) != 1 || got[0].Name != "p" {
			t.Fatalf("got %+v", got)
		}
		script := p.Body[0].(*Document).Children[0].(*ScriptTag)
		if script.Type() != "ScriptTag" || script.Value.Value != `a("<div>")` {
			t.Fatalf("script %+v", script)
		}
	})
}

func TestParse_returns_es_html_parsers_errors(t *testing.T) {
	for _, tc := range []struct{ src, message string }{
		{"<div></div\r>", "Unable to parse close tag name.\n</div\r> does not match pattern of closing tag."},
		{"<div></div >", "Unable to parse close tag name.\n</div > does not match pattern of closing tag."},
		{"<constructor>x", "Cannot read properties of undefined (reading 'parse')"},
		{"<__proto__>", "Cannot read properties of undefined (reading 'handleContentEnd')"},
	} {
		_, err := Parse(tc.src)
		if err == nil || err.Error() != tc.message {
			t.Errorf("Parse(%q) = %v, want %q", tc.src, err, tc.message)
		}
	}
	if _, err := Parse("<div></div\n>"); err != nil {
		t.Errorf("a close tag with \\n: %v", err)
	}
}

// getLineInfo is es-html-parser's getLineInfo, which the port replaces with
// a table of line starts.
func getLineInfo(input []uint16, offset int) Position {
	for line, cur := 1, 0; ; {
		next := -1
		for i := cur; i < offset && i < len(input); i++ {
			if isNewLine(input[i]) {
				if i < offset-1 && input[i] == 13 && i+1 < len(input) && input[i+1] == 10 {
					next = i + 2
				} else {
					next = i + 1
				}
				break
			}
		}
		if next < 0 {
			return Position{Line: line, Column: offset - cur}
		}
		line++
		cur = next
	}
}

func TestLineInfo_matches_es_html_parsers_getLineInfo(t *testing.T) {
	for _, src := range []string{
		"", "a", "\n", "\r", "\r\n", "a\r\nb", "\r\r\n\n", "a b c", "\r\n\r\n", "x\ry\nz\r\n",
		"\U0001F600\r\n\U0001F600", "<p>\r\n</p>\r",
	} {
		text := encode(src)
		s := newSourceCode(text)
		for offset := 0; offset <= len(text)+1; offset++ {
			if got, want := s.lineInfo(offset), getLineInfo(text, offset); got != want {
				t.Errorf("%q offset %d: got %+v, want %+v", src, offset, got, want)
			}
		}
	}
}

func TestParse_takes_linear_time(t *testing.T) {
	var b strings.Builder
	for b.Len() < 2_000_000 {
		b.WriteString("<div class=\"slds-box\" id=x>text &amp; more\r\n<!-- c --><br></div>\n")
	}
	start := time.Now()
	if _, err := Parse(b.String()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("parsing 2 MB took %s", d)
	}
}

func TestNodes_have_parents_children_and_props(t *testing.T) {
	p := mustParse(t, `<div class="a"><!-- c --><b>t</b></div>`)
	doc := p.Body[0].(*Document)
	if doc.GetParent() != p {
		t.Fatal("Document's parent is not the Program")
	}
	div := doc.Children[0].(*Tag)
	a := div.Attributes[0]
	if a.GetParent() != div || a.Key.GetParent() != a {
		t.Fatal("attribute parents")
	}
	if v, ok := div.Prop("name"); !ok || v != "div" {
		t.Fatalf("name prop %v %v", v, ok)
	}
	if v, ok := a.Prop("value"); !ok || v.(*Simple).Value != "a" {
		t.Fatalf("value prop %v %v", v, ok)
	}
	if _, ok := div.Prop("close"); !ok {
		t.Fatal("close prop")
	}
	var types []string
	div.EachChild(func(n Node) { types = append(types, n.Type()) })
	if got := strings.Join(types, " "); got != "OpenTagStart OpenTagEnd CloseTag Comment Tag Attribute" {
		t.Fatalf("children %s", got)
	}
	Walk(p, func(n Node) bool {
		if _, ok := VisitorKeys[n.Type()]; !ok {
			t.Errorf("no visitor keys for %s", n.Type())
		}
		return true
	})
}
