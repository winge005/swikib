package helpers

import (
	"reflect"
	"testing"
)

func TestImageSourcesFromHTML(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{
			name: "double quoted",
			in:   `<p>text</p><img src="one.png">`,
			want: []string{"one.png"},
		},
		{
			name: "single quoted",
			in:   `<img alt='x' src='two.png'>`,
			want: []string{"two.png"},
		},
		{
			name: "unquoted",
			in:   `<img src=three.png>`,
			want: []string{"three.png"},
		},
		{
			name: "uppercase tag and attribute",
			in:   `<IMG ALT="x" SRC="four.png">`,
			want: []string{"four.png"},
		},
		{
			name: "self closing and multiple",
			in:   `<img src="a.png"/><img data-src="no.png" src="b.png">`,
			want: []string{"a.png", "b.png"},
		},
		{
			name: "missing and empty src",
			in:   `<img alt="x"><img src=""><img src="  "><img src="ok.png">`,
			want: []string{"ok.png"},
		},
		{
			name: "src before other attributes",
			in:   `<img src="first.png" class="big" title="x">`,
			want: []string{"first.png"},
		},
		{
			name: "malformed markup is tolerated",
			in:   `<div><img src="broken.png"<p></div>`,
			want: []string{"broken.png"},
		},
		{
			name: "no images",
			in:   `<p>hello <a href="x">link</a></p>`,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ImageSourcesFromHTML(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ImageSourcesFromHTML(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestReplaceImageSources(t *testing.T) {
	replacements := map[string]string{
		"a.png": "images/a.png",
		"b.png": "images/b.png",
	}

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "replaces mapped source and keeps surrounding markup",
			in:   `<p>text</p><img src="a.png"><br>`,
			want: `<p>text</p><img src="images/a.png"><br>`,
		},
		{
			name: "replaces single quoted source",
			in:   `<img src='b.png'>`,
			want: `<img src="images/b.png">`,
		},
		{
			name: "leaves unmapped source untouched",
			in:   `<img src="c.png">`,
			want: `<img src="c.png">`,
		},
		{
			name: "trims whitespace when matching",
			in:   `<img src=" a.png ">`,
			want: `<img src="images/a.png">`,
		},
		{
			name: "ignores data-src",
			in:   `<img data-src="a.png">`,
			want: `<img data-src="a.png">`,
		},
		{
			name: "no replacements returns input verbatim",
			in:   `<img src="a.png">`,
			want: `<img src="a.png">`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mapping := replacements
			if tt.name == "no replacements returns input verbatim" {
				mapping = nil
			}
			if got := ReplaceImageSources(tt.in, mapping); got != tt.want {
				t.Fatalf("ReplaceImageSources(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
