package letters

import (
	"strings"
	"testing"
)

func TestSanitizeHTMLAllowsRichFormatting(t *testing.T) {
	input := `<p>Resumo com <strong>negrito</strong> e <em>itálico</em>.<br>Nova linha.</p>` +
		`<ul><li>Item 1</li><li>Item 2</li></ul>` +
		`<ol><li>Primeiro</li><li>Segundo</li></ol>` +
		`<blockquote><p>Citação relevante</p></blockquote>`

	got := SanitizeHTML(input)

	for _, want := range []string{
		"<p>Resumo com <strong>negrito</strong> e <em>itálico</em>.<br>Nova linha.</p>",
		"<ul><li>Item 1</li><li>Item 2</li></ul>",
		"<ol><li>Primeiro</li><li>Segundo</li></ol>",
		"<blockquote><p>Citação relevante</p></blockquote>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("SanitizeHTML() = %q, expected to contain %q", got, want)
		}
	}
}

func TestSanitizeHTMLStripsDisallowedTagsAndAttributes(t *testing.T) {
	input := `<p style="color:red" onclick="alert(1)" class="x">Texto <a href="javascript:alert(1)">com link</a> ` +
		`<img src="x" onerror="alert(1)"><script>alert("xss")</script><style>body{display:none}</style>` +
		`<span data-x="1">seguro</span></p>`

	got := SanitizeHTML(input)

	for _, forbidden := range []string{
		"<script", "alert(", "<style", "display:none", "<img", "onerror",
		"onclick", "style=", "class=", "<a ", "href=", "<span", "data-x",
	} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(forbidden)) {
			t.Fatalf("SanitizeHTML() = %q, must not contain %q", got, forbidden)
		}
	}

	if got != `<p>Texto com link seguro</p>` {
		t.Fatalf("SanitizeHTML() = %q, want %q", got, `<p>Texto com link seguro</p>`)
	}
}

func TestSanitizeHTMLNormalizesPastedMarkup(t *testing.T) {
	input := `<div><b>Juros</b> em <i>queda</i></div><div>Segundo parágrafo</div>`
	got := SanitizeHTML(input)

	want := `<p><strong>Juros</strong> em <em>queda</em></p><p>Segundo parágrafo</p>`
	if got != want {
		t.Fatalf("SanitizeHTML() = %q, want %q", got, want)
	}
}

func TestSanitizeHTMLReturnsEmptyForBlankContent(t *testing.T) {
	cases := []string{
		"",
		"   ",
		"<p><br></p>",
		"<p>   &nbsp;  </p>",
		"<script>evil()</script>",
	}
	for _, tc := range cases {
		if got := SanitizeHTML(tc); got != "" {
			t.Fatalf("SanitizeHTML(%q) = %q, want empty string", tc, got)
		}
	}
}

func TestPlainTextExtractsAndNormalizesText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "rich html",
			in:   `<p>Cenário <strong>global</strong> resiliente.</p><ul><li>EUA</li><li>Europa</li></ul>`,
			want: "Cenário global resiliente. EUA Europa",
		},
		{
			name: "strips script and style",
			in:   `<p>Resumo</p><script>bad()</script><style>.x{}</style><p>final</p>`,
			want: "Resumo final",
		},
		{
			name: "blank html",
			in:   `<p><br>   &nbsp; </p>`,
			want: "",
		},
		{
			name: "plain text with entities",
			in:   `<p>R$ 100 &amp; CDI &gt; 10%</p>`,
			want: "R$ 100 & CDI > 10%",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PlainText(tc.in); got != tc.want {
				t.Fatalf("PlainText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
