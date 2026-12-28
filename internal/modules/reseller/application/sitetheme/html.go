package sitetheme

import (
	"errors"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var allowedTags = map[string]struct{}{
	"div": {}, "section": {}, "article": {}, "header": {}, "footer": {}, "nav": {}, "aside": {},
	"h1": {}, "h2": {}, "h3": {}, "h4": {}, "h5": {}, "h6": {}, "p": {}, "span": {}, "br": {}, "hr": {},
	"a": {}, "img": {}, "ul": {}, "ol": {}, "li": {}, "dl": {}, "dt": {}, "dd": {},
	"strong": {}, "b": {}, "em": {}, "i": {}, "u": {}, "s": {}, "small": {}, "mark": {}, "sub": {}, "sup": {},
	"blockquote": {}, "code": {}, "pre": {}, "figure": {}, "figcaption": {}, "details": {}, "summary": {},
	"table": {}, "thead": {}, "tbody": {}, "tfoot": {}, "tr": {}, "th": {}, "td": {}, "caption": {},
}

// 连同内容一起移除的元素：脚本、嵌入页面，以及可用来仿冒登录或付款的表单。
var droppedTags = map[string]struct{}{
	"script": {}, "style": {}, "iframe": {}, "frame": {}, "frameset": {}, "object": {}, "embed": {}, "applet": {},
	"form": {}, "input": {}, "button": {}, "select": {}, "textarea": {}, "option": {},
	"svg": {}, "math": {}, "template": {}, "noscript": {}, "link": {}, "meta": {}, "base": {}, "title": {},
	"audio": {}, "video": {}, "canvas": {}, "dialog": {},
}

var allowedAttributes = map[string]map[string]struct{}{
	"":    {"class": {}, "title": {}, "role": {}, "style": {}},
	"a":   {"href": {}, "target": {}},
	"img": {"src": {}, "alt": {}, "width": {}, "height": {}, "loading": {}},
	"td":  {"colspan": {}, "rowspan": {}},
	"th":  {"colspan": {}, "rowspan": {}},
}

var allowedLinkSchemes = map[string]struct{}{"": {}, "http": {}, "https": {}, "mailto": {}, "tel": {}, "tg": {}}

// htmlSanitizer 按白名单过滤区块 HTML，并收集被移除的内容供代理查看。
type htmlSanitizer struct {
	resolve imageResolver
	removed map[string]struct{}
}

func (s *htmlSanitizer) sanitize(raw string) (string, error) {
	context := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(strings.TrimPrefix(raw, "\ufeff")), context)
	if err != nil {
		return "", err
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, node := range nodes {
		root.AppendChild(node)
	}
	if err := s.cleanChildren(root); err != nil {
		return "", err
	}
	var out strings.Builder
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if err := html.Render(&out, child); err != nil {
			return "", err
		}
	}
	return strings.TrimSpace(out.String()), nil
}

func (s *htmlSanitizer) cleanChildren(parent *html.Node) error {
	for child := parent.FirstChild; child != nil; {
		next := child.NextSibling
		switch child.Type {
		case html.TextNode:
		case html.ElementNode:
			unwrapped, err := s.cleanElement(parent, child)
			if err != nil {
				return err
			}
			if unwrapped != nil {
				next = unwrapped
			}
		default:
			parent.RemoveChild(child)
		}
		child = next
	}
	return nil
}

// cleanElement 处理单个元素。白名单外的普通标签只去掉标签本身，
// 此时返回被提升的首个子节点，由调用方继续检查。
func (s *htmlSanitizer) cleanElement(parent, node *html.Node) (*html.Node, error) {
	tag := strings.ToLower(node.Data)
	if _, dropped := droppedTags[tag]; dropped || node.Namespace != "" {
		s.report("<" + tag + ">")
		parent.RemoveChild(node)
		return nil, nil
	}
	if _, ok := allowedTags[tag]; !ok {
		s.report("<" + tag + ">")
		first := node.FirstChild
		for child := node.FirstChild; child != nil; child = node.FirstChild {
			node.RemoveChild(child)
			parent.InsertBefore(child, node)
		}
		if first == nil {
			first = node.NextSibling
		}
		parent.RemoveChild(node)
		return first, nil
	}
	keep, err := s.cleanAttributes(tag, node)
	if err != nil {
		return nil, err
	}
	if !keep {
		parent.RemoveChild(node)
		return nil, nil
	}
	return nil, s.cleanChildren(node)
}

func (s *htmlSanitizer) cleanAttributes(tag string, node *html.Node) (keep bool, err error) {
	attributes := make([]html.Attribute, 0, len(node.Attr))
	hasSource := false
	for _, attr := range node.Attr {
		key := strings.ToLower(attr.Key)
		_, global := allowedAttributes[""][key]
		_, specific := allowedAttributes[tag][key]
		if attr.Namespace != "" || (!global && !specific && !strings.HasPrefix(key, "aria-")) {
			s.report(key)
			continue
		}
		value := attr.Val
		switch key {
		case "style":
			cleaned, styleErr := sanitizeCSS(value, s.resolve)
			var validation *ValidationError
			if errors.As(styleErr, &validation) && validation.Key == "error.reseller_theme_image_missing" {
				return false, styleErr
			}
			if styleErr != nil || strings.ContainsAny(cleaned, "{}") {
				s.report("style=\"" + shorten(value) + "\"")
				continue
			}
			value = cleaned
		case "href":
			if !isAllowedLink(value) {
				s.report("href=\"" + shorten(value) + "\"")
				continue
			}
			value = strings.TrimSpace(value)
		case "src":
			resolved, resolveErr := s.resolve(value)
			if errors.Is(resolveErr, errExternalImage) {
				s.report("<img src=\"" + shorten(value) + "\">")
				return false, nil
			}
			if resolveErr != nil {
				return false, resolveErr
			}
			value, hasSource = resolved, true
		case "target":
			if value != "_blank" {
				continue
			}
			attributes = append(attributes, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
		}
		attributes = append(attributes, html.Attribute{Key: key, Val: value})
	}
	node.Attr = attributes
	return tag != "img" || hasSource, nil
}

func (s *htmlSanitizer) report(item string) { s.removed[item] = struct{}{} }

func isAllowedLink(raw string) bool {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "//") || strings.ContainsAny(value, "\\\n\r\t") {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	_, ok := allowedLinkSchemes[strings.ToLower(parsed.Scheme)]
	return ok
}
