package sitetheme

import (
	"errors"
	"path"
	"strings"
)

// errExternalImage 表示图片指向站外地址；CSS 中视为错误，HTML 中移除该图片。
var errExternalImage = errors.New("external image is not allowed")

// imageResolver 把样式和区块里的图片引用换成站内地址。
type imageResolver func(ref string) (string, error)

var allowedDataImages = []string{
	"data:image/png;", "data:image/jpeg;", "data:image/gif;", "data:image/webp;", "data:image/svg+xml",
}

// newImageResolver 只放行内联图片、已上传图片，以及能用 lookup 找到的风格包内图片。
// 站外地址会把顾客的访问信息带给第三方，一律拒绝。
func newImageResolver(lookup func(name string) (string, bool)) imageResolver {
	return func(raw string) (string, error) {
		ref := strings.TrimSpace(raw)
		lower := strings.ToLower(ref)
		for _, prefix := range allowedDataImages {
			if strings.HasPrefix(lower, prefix) {
				// 输出统一用双引号包裹，内容里的双引号需转义
				return strings.ReplaceAll(ref, `"`, "%22"), nil
			}
		}
		if ref == "" || strings.HasPrefix(ref, "//") || strings.ContainsAny(ref, "\\\"'()<>:\n\t ") {
			return "", errExternalImage
		}
		if strings.HasPrefix(ref, "/uploads/") {
			if path.Clean(ref) != ref {
				return "", errExternalImage
			}
			return ref, nil
		}
		name := packageImageName(ref)
		if lookup != nil {
			if url, ok := lookup(name); ok {
				return url, nil
			}
		}
		return "", invalid("error.reseller_theme_image_missing", name)
	}
}

// packageImageName 统一风格包内图片的写法，使 ./images/a.png、../images/a.png 指向同一文件。
func packageImageName(ref string) string {
	return strings.TrimPrefix(path.Clean("/"+strings.ToLower(ref)), "/")
}
