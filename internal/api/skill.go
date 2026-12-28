package api

import (
	"archive/zip"
	"bytes"
	"embed"
	"net/http"
	"sync"

	"github.com/gofiber/fiber/v3"
)

//go:embed skill
var skillFS embed.FS

var skillFiles = []string{"SKILL.md", "client.py", "client.mjs"}

var (
	skillZipOnce  sync.Once
	skillZipBytes []byte
	skillZipErr   error
)

// buildSkillZip 一次性打包 skill 目录为 zip；内容为静态嵌入资源，构建失败
// 只可能在编译期嵌入缺失时发生，运行期结果固定可缓存。
func buildSkillZip() ([]byte, error) {
	skillZipOnce.Do(func() {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for _, name := range skillFiles {
			data, err := skillFS.ReadFile("skill/" + name)
			if err != nil {
				skillZipErr = err
				return
			}
			w, err := zw.Create(name)
			if err != nil {
				skillZipErr = err
				return
			}
			if _, err := w.Write(data); err != nil {
				skillZipErr = err
				return
			}
		}
		if err := zw.Close(); err != nil {
			skillZipErr = err
			return
		}
		skillZipBytes = buf.Bytes()
	})
	return skillZipBytes, skillZipErr
}

// serveSkillPack 免令牌下发 Skill 包：内容与 /api/health 同级的接口说明，
// 不含任何凭据或实例信息。
func serveSkillPack(c fiber.Ctx) error {
	data, err := buildSkillZip()
	if err != nil {
		return fiber.ErrInternalServerError
	}
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", `attachment; filename="flare-skill.zip"`)
	return c.Status(http.StatusOK).Send(data)
}
