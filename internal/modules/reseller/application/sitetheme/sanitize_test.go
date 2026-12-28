package sitetheme

import (
	"errors"
	"strings"
	"testing"
)

func uploadsOnly() imageResolver { return newImageResolver(nil) }

func TestSanitizeCSSRejectsUnsafeConstructs(t *testing.T) {
	cases := map[string]string{
		"import":                 `@import "https://evil.test/a.css";`,
		"import url":             `@import url(//evil.test/a.css);`,
		"escaped import":         `@\69mport "https://evil.test/a.css";`,
		"font face":              `@font-face { font-family: x; src: url(/uploads/a.woff) }`,
		"external url":           `a { background: url(https://evil.test/p.png) }`,
		"external quoted url":    `a { background: url( "https://evil.test/p.png" ) }`,
		"protocol relative":      `a { background: url(//evil.test/p.png) }`,
		"uppercase url":          `a { background: URL(https://evil.test/p.png) }`,
		"escaped url":            `a { background: \75rl(https://evil.test/p.png) }`,
		"backslash host":         `a { background: url("\/\/evil.test/p.png") }`,
		"url in custom property": `:root { --x: url(https://evil.test/p.png) }`,
		"image-set string":       `a { background: image-set("https://evil.test/p.png" 1x) }`,
		"webkit image-set":       `a { background: -webkit-image-set("https://evil.test/p.png" 1x) }`,
		"javascript url":         `a { background: url(javascript:alert(1)) }`,
		"expression":             `a { width: expression(alert(1)) }`,
		"uploads traversal":      `a { background: url(/uploads/../api/v1/x) }`,
		// 浏览器可能把 NBSP 当分隔符，后面的 url( 仍会生效
		"non-ascii before url": "a { background: \u00a0url(https://evil.test/p.png) }",
		"unclosed comment":     `a { color: red } /* `,
		"unclosed string":      "a { content: \"x\n }",
		"unbalanced close":     `a { color: red } }`,
		"unbalanced open":      `a { color: red`,
		"null byte":            "a { color: red\x00 }",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := sanitizeCSS(input, uploadsOnly())
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("expected validation error, got out=%q err=%v", out, err)
			}
		})
	}
}

func TestSanitizeCSSKeepsOrdinaryStyles(t *testing.T) {
	input := `@charset "utf-8";
/* 首页 url(https://not-loaded.test) */
.hero::before { content: "\201C 你好 url("; }
@media (max-width: 640px) { .a > .b:not([data-x="y"]) { width: calc(100% - 2rem) } }
@keyframes spin { to { transform: rotate(1turn) } }
.bg { background: url( '/uploads/reseller/2026/12/a.png' ) center / cover }
.icon { background: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg'/%3E") }`
	out, err := sanitizeCSS(input, uploadsOnly())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{
		`content: "\201C 你好 url("`,
		`.a > .b:not([data-x="y"]) { width: calc(100% - 2rem) }`,
		`url("/uploads/reseller/2026/12/a.png") center / cover`,
		`url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg'/%3E")`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "@charset") {
		t.Errorf("charset should be dropped: %s", out)
	}
	again, err := sanitizeCSS(out, uploadsOnly())
	if err != nil || again != out {
		t.Fatalf("sanitizing must be idempotent, err=%v\n%s", err, again)
	}
}

func TestSanitizeCSSReportsLineNumber(t *testing.T) {
	_, err := sanitizeCSS("a { color: red }\n/* x\ny */\n@import 'a.css';", uploadsOnly())
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Args[0] != 4 || validation.Args[1] != "@import" {
		t.Fatalf("expected line 4 @import, got %+v", err)
	}
}

func sanitizeForTest(t *testing.T, input string) (string, map[string]struct{}) {
	t.Helper()
	sanitizer := &htmlSanitizer{resolve: uploadsOnly(), removed: map[string]struct{}{}}
	out, err := sanitizer.sanitize(input)
	if err != nil {
		t.Fatalf("sanitize failed: %v", err)
	}
	return out, sanitizer.removed
}

func TestSanitizeHTMLRemovesActiveContent(t *testing.T) {
	inputs := []string{
		`<script>alert(1)</script>`,
		`<SCRIPT SRC=//evil.test/x.js></SCRIPT>`,
		`<img src="/uploads/a.png" onerror="alert(1)">`,
		`<svg onload="alert(1)"><script>alert(1)</script></svg>`,
		`<math><mtext><style><img src=/uploads/x.png onerror=alert(1)></style></mtext></math>`,
		`<a href="javascript:alert(1)">x</a>`,
		"<a href=\"java\tscript:alert(1)\">x</a>",
		`<a href="data:text/html,<script>alert(1)</script>">x</a>`,
		`<iframe src="https://evil.test"></iframe>`,
		`<form action="https://evil.test"><input name="password"><button>登录</button></form>`,
		`<noscript><p title="</noscript><img src=/uploads/x.png onerror=alert(1)>"></noscript>`,
		`<custom-tag><script>alert(1)</script></custom-tag>`,
		`<div style="background:url(https://evil.test/p.png)">x</div>`,
		`<style>@import url(https://evil.test)</style>`,
		`<template><script>alert(1)</script></template>`,
		`<base href="https://evil.test">`,
		`<meta http-equiv="refresh" content="0;url=https://evil.test">`,
		`<img src="https://evil.test/track.png">`,
	}
	for _, input := range inputs {
		out, removed := sanitizeForTest(t, input)
		lower := strings.ToLower(out)
		for _, banned := range []string{"<script", "onerror", "onload", "javascript:", "data:text", "<iframe", "<form", "<input", "<button", "evil.test", "<style", "<svg", "<meta", "<base"} {
			if strings.Contains(lower, banned) {
				t.Errorf("input %q still contains %q: %s", input, banned, out)
			}
		}
		if len(removed) == 0 {
			t.Errorf("input %q should report what was removed", input)
		}
	}
}

func TestSanitizeHTMLKeepsLayoutAndLinks(t *testing.T) {
	out, removed := sanitizeForTest(t, `<section class="hero" style="color: red" aria-label="横幅"><h2>欢迎</h2>
<main><p>自动<b>发货</b></p></main><a href="/products" target="_blank">选购</a><a href="https://t.me/shop">客服</a><img src="/uploads/reseller/a.png" alt="图"></section>`)
	for _, want := range []string{
		`<section class="hero" style="color: red" aria-label="横幅">`, `<p>自动<b>发货</b></p>`,
		`href="/products"`, `rel="noopener noreferrer"`, `href="https://t.me/shop"`, `<img src="/uploads/reseller/a.png" alt="图"/>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if _, ok := removed["<main>"]; !ok || strings.Contains(out, "<main") {
		t.Errorf("unknown wrapper should be unwrapped and reported: %s %v", out, removed)
	}
	again, _ := sanitizeForTest(t, out)
	if again != out {
		t.Fatalf("sanitizing must be idempotent:\n%s\n%s", out, again)
	}
}
