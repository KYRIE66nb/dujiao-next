package sitetheme

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
)

const (
	// MaxPackageSize 是风格包（ZIP）的大小上限。
	MaxPackageSize = 10 << 20
	// 解压后的总量与文件数上限，防止压缩炸弹。
	maxUnpackedSize   = 30 << 20
	maxPackageEntries = 200

	manifestFile   = "theme.json"
	stylesheetFile = "style.css"
	homeTopFile    = "blocks/home-top.html"
	homeBottomFile = "blocks/home-bottom.html"
	footerFile     = "blocks/footer.html"
	imagesDir      = "images/"
)

var packageImageExtensions = map[string]struct{}{".png": {}, ".jpg": {}, ".jpeg": {}, ".gif": {}, ".webp": {}, ".svg": {}}

// themePackage 是解析后的风格包；指针为 nil 表示包里没有对应文件。
type themePackage struct {
	manifest   *resellerdomain.SiteTheme
	css        *string
	homeTop    *string
	homeBottom *string
	footer     *string
	images     map[string][]byte
	ignored    []string
}

func parsePackage(data []byte) (*themePackage, error) {
	if len(data) > MaxPackageSize {
		return nil, invalid("error.reseller_theme_package_too_large", MaxPackageSize>>20)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, invalid("error.reseller_theme_package_invalid")
	}
	if len(reader.File) > maxPackageEntries {
		return nil, invalid("error.reseller_theme_package_too_many_files", maxPackageEntries)
	}

	files := make(map[string]*zip.File, len(reader.File))
	for _, file := range reader.File {
		name := normalizeEntryName(file.Name)
		if name == "" || file.FileInfo().IsDir() || isArchiveNoise(name) {
			continue
		}
		files[name] = file
	}
	root := commonRoot(files)

	pkg := &themePackage{images: map[string][]byte{}}
	remaining := int64(maxUnpackedSize)
	recognized := false
	for fullName, file := range files {
		name := strings.TrimPrefix(fullName, root)
		target := pkg.textTarget(name)
		isImage := strings.HasPrefix(name, imagesDir) && isPackageImage(name)
		if name != manifestFile && target == nil && !isImage {
			pkg.ignored = append(pkg.ignored, name)
			continue
		}
		content, err := readEntry(file, remaining)
		if err != nil {
			return nil, err
		}
		remaining -= int64(len(content))
		if isImage {
			pkg.images[name] = content
			continue
		}
		recognized = true
		if !utf8.Valid(content) {
			return nil, invalid("error.reseller_theme_file_encoding", name)
		}
		if name == manifestFile {
			manifest := &resellerdomain.SiteTheme{}
			if err := json.Unmarshal(bytes.TrimPrefix(content, []byte("\ufeff")), manifest); err != nil {
				return nil, invalid("error.reseller_theme_manifest_invalid")
			}
			pkg.manifest = manifest
			continue
		}
		text := string(content)
		*target = &text
	}
	if !recognized {
		return nil, invalid("error.reseller_theme_package_empty")
	}
	sort.Strings(pkg.ignored)
	return pkg, nil
}

func (p *themePackage) textTarget(name string) **string {
	switch name {
	case stylesheetFile:
		return &p.css
	case homeTopFile:
		return &p.homeTop
	case homeBottomFile:
		return &p.homeBottom
	case footerFile:
		return &p.footer
	default:
		return nil
	}
}

// applyTo 用包内文件替换草稿的对应部分，包里没有的部分保持不变。
func (p *themePackage) applyTo(theme resellerdomain.SiteTheme) resellerdomain.SiteTheme {
	if p.manifest != nil {
		css, blocks := theme.CSS, theme.Blocks
		theme = *p.manifest
		theme.CSS, theme.Blocks = css, blocks
	}
	for target, content := range map[*string]*string{
		&theme.CSS:               p.css,
		&theme.Blocks.HomeTop:    p.homeTop,
		&theme.Blocks.HomeBottom: p.homeBottom,
		&theme.Blocks.Footer:     p.footer,
	} {
		if content != nil {
			*target = *content
		}
	}
	return theme
}

// manifest 是导出时写入 theme.json 的字段，样式和区块各自成文件。
type manifest struct {
	Base      string                      `json:"base"`
	ColorMode string                      `json:"color_mode"`
	Radius    string                      `json:"radius"`
	Font      string                      `json:"font"`
	Light     resellerdomain.ThemePalette `json:"light"`
	Dark      resellerdomain.ThemePalette `json:"dark"`
}

func buildPackage(theme resellerdomain.SiteTheme) ([]byte, error) {
	meta, err := json.MarshalIndent(manifest{
		Base: theme.Base, ColorMode: theme.ColorMode, Radius: theme.Radius, Font: theme.Font,
		Light: theme.Light, Dark: theme.Dark,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range []struct{ name, content string }{
		{manifestFile, string(meta) + "\n"},
		{stylesheetFile, theme.CSS},
		{homeTopFile, theme.Blocks.HomeTop},
		{homeBottomFile, theme.Blocks.HomeBottom},
		{footerFile, theme.Blocks.Footer},
		{imagesDir, ""},
	} {
		file, err := writer.Create(entry.name)
		if err != nil {
			return nil, err
		}
		if entry.content == "" {
			continue
		}
		if _, err := io.WriteString(file, entry.content); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// readEntry 按剩余额度读取，不信任压缩包里声明的大小。
func readEntry(file *zip.File, limit int64) ([]byte, error) {
	source, err := file.Open()
	if err != nil {
		return nil, invalid("error.reseller_theme_package_invalid")
	}
	defer source.Close()
	content, err := io.ReadAll(io.LimitReader(source, limit+1))
	if err != nil {
		return nil, invalid("error.reseller_theme_package_invalid")
	}
	if int64(len(content)) > limit {
		return nil, invalid("error.reseller_theme_package_too_large", maxUnpackedSize>>20)
	}
	return content, nil
}

func normalizeEntryName(raw string) string {
	name := strings.ToLower(strings.ReplaceAll(raw, `\`, "/"))
	return strings.TrimPrefix(path.Clean("/"+name), "/")
}

func isArchiveNoise(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(name, "__macosx/") || base == "thumbs.db" || strings.HasPrefix(base, ".")
}

// commonRoot 兼容“压缩整个文件夹”的情况：所有文件都在同一个顶层目录下时去掉这一层。
func commonRoot(files map[string]*zip.File) string {
	root := ""
	for name := range files {
		slash := strings.IndexByte(name, '/')
		if slash < 0 {
			return ""
		}
		if root == "" {
			root = name[:slash+1]
		} else if root != name[:slash+1] {
			return ""
		}
	}
	if root == imagesDir || root == "blocks/" {
		return ""
	}
	return root
}

func isPackageImage(name string) bool {
	_, ok := packageImageExtensions[path.Ext(name)]
	return ok
}
