package helpers

import (
	"strings"
	"testing"
)

func TestSanitizeHTMLRemovesDangerousContent(t *testing.T) {
	input := `<p onclick="alert(1)">Hello <a href="javascript:alert(1)">bad</a> ` +
		`<a href="https://example.com" target="_blank">good</a></p>` +
		`<script>alert(1)</script><iframe src="https://evil.example"></iframe>` +
		`<img src="x.png" onerror="alert(1)"><img src="javascript:alert(1)">`

	got := SanitizeHTML(input)

	forbidden := []string{"onclick", "javascript:", "onerror", "<script", "<iframe"}
	for _, item := range forbidden {
		if strings.Contains(strings.ToLower(got), item) {
			t.Fatalf("sanitized output still contains %q: %s", item, got)
		}
	}

	expected := []string{
		`<p>Hello`,
		`<a>bad</a>`,
		`<a href="https://example.com" target="_blank" rel="noopener noreferrer">good</a>`,
		`<img src="x.png"/>`,
	}
	for _, item := range expected {
		if !strings.Contains(got, item) {
			t.Fatalf("sanitized output missing %q: %s", item, got)
		}
	}
}

func TestSanitizeHTMLAllowsSafeMarkup(t *testing.T) {
	input := `<h2 id="intro">Title</h2><pre><code class="language-go">x := 1</code></pre>` +
		`<p><a href="#fn:1">note</a><img src="photo.png" alt="photo"></p>`
	got := SanitizeHTML(input)

	expected := []string{
		`<h2 id="intro">Title</h2>`,
		`<pre><code class="language-go">x := 1</code></pre>`,
		`<a href="#fn:1">note</a>`,
		`<img src="photo.png" alt="photo"/>`,
	}
	for _, item := range expected {
		if !strings.Contains(got, item) {
			t.Fatalf("sanitized output missing %q: %s", item, got)
		}
	}
}

func TestRenderMarkdownSanitizesRawHTML(t *testing.T) {
	got := RenderMarkdown("**bold** <script>alert(1)</script> [link](javascript:alert(1))")

	if strings.Contains(strings.ToLower(got), "script") || strings.Contains(got, "javascript:") {
		t.Fatalf("rendered markdown contains dangerous content: %s", got)
	}
	if !strings.Contains(got, "<strong>bold</strong>") {
		t.Fatalf("rendered markdown lost formatting: %s", got)
	}
}

func TestRenderMarkdownHandlesEmptyLinkDestination(t *testing.T) {
	got := RenderMarkdown("[empty]() and [angle]<>")

	if !strings.Contains(got, "empty") || !strings.Contains(got, "angle") {
		t.Fatalf("rendered markdown lost link text: %s", got)
	}
}
