package builder

import (
	"bufio"
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// styleCSSPaths 全量内联样式清单，生产构建与测试夹具共用同一份——
// 历史上测试曾维护独立副本，ui/ 系列新增后漏同步导致构建 panic。
var styleCSSPaths = []string{
	// 共享 UI 令牌库（canonical，编辑器/迁移页也复用同一份）
	"embed/assets/css/ui/tokens.css",
	"embed/assets/css/base.css",
	"embed/assets/css/ui/controls.css",
	"embed/assets/css/ui/frame.css",
	"embed/assets/css/ui/back-home.css",
	// home
	"embed/assets/css/home/apps.css",
	"embed/assets/css/home/bookmarks.css",
	"embed/assets/css/home/hero.css",
	"embed/assets/css/home/search.css",
	"embed/assets/css/home/toolbar.css",
	"embed/assets/css/home/navadmin.css",
	// settings
	"embed/assets/css/settings/layout.css",
	"embed/assets/css/settings/theme.css",
}

func TaskForStyles(gofile string) {

	content := doMinifyCSS(styleCSSPaths)

	initInlineStyle("/** 月出惊山鸟，时鸣春涧中。**/ "+content, gofile)

	fmt.Println("打包样式文件 ... [OK]")

}

func initInlineStyle(data string, gofile string) {
	content := "package define\nconst PAGE_INLINE_STYLE = " + `"` + strings.ReplaceAll(data, "\"", "\\\"") + `"`
	fmtContent, err := format.Source([]byte(content))
	if err != nil {
		fmt.Println("序列化内容失败", err)
	}
	err = os.WriteFile(gofile, fmtContent, os.ModePerm)
	if err != nil {
		fmt.Println("保存文件出错", err)
	}
}

func doMinifyCSS(cssPathes []string) string {
	cssAll := concatenateCSS(cssPathes)
	cssAllNoComments := RemoveCppStyleComments(RemoveCStyleComments(cssAll))

	// read line by line
	minifiedCss := ""
	scanner := bufio.NewScanner(bytes.NewReader(cssAllNoComments))
	for scanner.Scan() {
		// all leading and trailing white space of each line are removed
		minifiedCss += strings.TrimSpace(scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}

	return minifiedCss
}

// https://siongui.github.io/2016/03/09/go-minify-css/

func RemoveCStyleComments(content []byte) []byte {
	// http://blog.ostermiller.org/find-comment
	ccmt := regexp.MustCompile(`/\*([^*]|[\r\n]|(\*+([^*/]|[\r\n])))*\*+/`)
	return ccmt.ReplaceAll(content, []byte(""))
}

func RemoveCppStyleComments(content []byte) []byte {
	cppcmt := regexp.MustCompile(`//.*`)
	return cppcmt.ReplaceAll(content, []byte(""))
}

func concatenateCSS(cssPathes []string) []byte {
	var cssAll []byte
	for _, cssPath := range cssPathes {
		println("concatenating " + cssPath + " ...")
		b, err := os.ReadFile(filepath.Clean(cssPath))
		if err != nil {
			panic(err)
		}
		cssAll = append(cssAll, b...)
	}
	return cssAll
}
