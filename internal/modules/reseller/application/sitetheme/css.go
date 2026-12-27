package sitetheme

import (
	"errors"
	"strings"
)

// 允许的 at-rule。@import / @font-face / @namespace 等会引入外部资源或影响整页，不放行。
var allowedAtRules = map[string]struct{}{
	"media": {}, "supports": {}, "container": {}, "layer": {}, "keyframes": {}, "-webkit-keyframes": {},
}

// 这些函数可以不经 url() 直接用字符串引用资源，或属于旧浏览器的脚本入口。
var blockedCSSFunctions = map[string]struct{}{
	"image-set": {}, "-webkit-image-set": {}, "image": {}, "src": {}, "cross-fade": {}, "-webkit-cross-fade": {},
	"element": {}, "paint": {}, "expression": {}, "url-prefix": {}, "domain": {},
}

// sanitizeCSS 逐 token 检查样式并改写图片地址；遇到不允许的写法返回带行号的错误。
//
// 按 token 扫描而不是正则匹配：注释、字符串、转义都能把 url( 或 @import 拆开，正则无法穷举。
// 字符串之外的反斜杠转义直接拒绝，因此无法用 \75rl( 之类的写法绕过。
func sanitizeCSS(raw string, resolve imageResolver) (string, error) {
	src := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n").Replace(strings.TrimPrefix(raw, "\ufeff"))
	src = trimCharset(src)

	var out strings.Builder
	var brackets []byte
	line := 1
	reject := func(token string) error { return invalid("error.reseller_theme_css_invalid", line, token) }

	for i := 0; i < len(src); {
		ch := src[i]
		switch {
		case ch == 0 || ch == '\\':
			return "", reject(`\`)

		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return "", reject("/*")
			}
			comment := src[i : i+2+end+2]
			out.WriteString(comment)
			line += strings.Count(comment, "\n")
			i += len(comment)

		case ch == '"' || ch == '\'':
			end := cssStringEnd(src, i)
			if end < 0 {
				return "", reject(string(ch))
			}
			out.WriteString(src[i:end])
			line += strings.Count(src[i:end], "\n")
			i = end

		case ch == '@':
			name := cssIdent(src, i+1)
			if _, ok := allowedAtRules[strings.ToLower(name)]; !ok {
				return "", reject("@" + name)
			}
			out.WriteString("@" + name)
			i += 1 + len(name)

		case isCSSIdentChar(ch):
			name := cssIdent(src, i)
			next := i + len(name)
			if next >= len(src) || src[next] != '(' {
				out.WriteString(name)
				i = next
				continue
			}
			function := strings.ToLower(name)
			if _, blocked := blockedCSSFunctions[function]; blocked {
				return "", reject(name + "()")
			}
			if function != "url" {
				out.WriteString(name)
				i = next
				continue
			}
			ref, end, ok := cssURL(src, next+1)
			if !ok {
				return "", reject("url()")
			}
			resolved, err := resolve(ref)
			if errors.Is(err, errExternalImage) {
				return "", reject("url(" + shorten(ref) + ")")
			}
			if err != nil {
				return "", err
			}
			out.WriteString(`url("` + resolved + `")`)
			i = end

		default:
			switch ch {
			case '\n':
				line++
			case '{', '(', '[':
				brackets = append(brackets, ch)
			case '}', ')', ']':
				if len(brackets) == 0 || brackets[len(brackets)-1] != openingBracket(ch) {
					return "", reject(string(ch))
				}
				brackets = brackets[:len(brackets)-1]
			}
			out.WriteByte(ch)
			i++
		}
	}
	if len(brackets) > 0 {
		return "", reject(string(brackets[len(brackets)-1]))
	}
	return strings.TrimSpace(out.String()), nil
}

// trimCharset 去掉编辑器常自动加在开头的 @charset；内容一律按 UTF-8 处理。
func trimCharset(src string) string {
	trimmed := strings.TrimSpace(src)
	if !strings.HasPrefix(strings.ToLower(trimmed), "@charset ") {
		return src
	}
	if end := strings.IndexByte(trimmed, ';'); end >= 0 && end < 40 {
		return trimmed[end+1:]
	}
	return src
}

func isCSSIdentChar(ch byte) bool {
	// 非 ASCII 字符不算标识符：各浏览器对它们的归类不同，按分隔处理只会更严格。
	return ch == '-' || ch == '_' || (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func cssIdent(src string, start int) string {
	end := start
	for end < len(src) && isCSSIdentChar(src[end]) {
		end++
	}
	return src[start:end]
}

// cssStringEnd 返回字符串结束引号之后的位置；字符串未闭合时返回 -1。
func cssStringEnd(src string, start int) int {
	quote := src[start]
	for i := start + 1; i < len(src); i++ {
		switch src[i] {
		case quote:
			return i + 1
		case '\\':
			i++
		case '\n', 0:
			return -1
		}
	}
	return -1
}

// cssURL 解析 url( 之后的内容，返回地址和右括号之后的位置。
func cssURL(src string, start int) (ref string, end int, ok bool) {
	i := start
	skipSpace := func() {
		for i < len(src) && (src[i] == ' ' || src[i] == '\n' || src[i] == '\t') {
			i++
		}
	}
	skipSpace()
	if i < len(src) && (src[i] == '"' || src[i] == '\'') {
		stringEnd := cssStringEnd(src, i)
		if stringEnd < 0 {
			return "", 0, false
		}
		ref = src[i+1 : stringEnd-1]
		i = stringEnd
		skipSpace()
		if i >= len(src) || src[i] != ')' || strings.Contains(ref, `\`) {
			return "", 0, false
		}
		return ref, i + 1, true
	}
	closing := strings.IndexByte(src[i:], ')')
	if closing < 0 {
		return "", 0, false
	}
	ref = strings.TrimSpace(src[i : i+closing])
	if strings.ContainsAny(ref, "\"'(\\ \n\t") {
		return "", 0, false
	}
	return ref, i + closing + 1, true
}

func openingBracket(closing byte) byte {
	switch closing {
	case '}':
		return '{'
	case ')':
		return '('
	default:
		return '['
	}
}

func shorten(value string) string {
	runes := []rune(value)
	if len(runes) > 60 {
		return string(runes[:60]) + "…"
	}
	return value
}
