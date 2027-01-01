// Package formvalue preserves net/http.Request.FormValue precedence on Fiber.
package formvalue

import (
	"mime"
	"net/http"

	"github.com/valyala/fasthttp"

	"github.com/gofiber/fiber/v3"
)

// Get returns the first value for key, including an explicitly empty value.
// URL-encoded POST/PUT/PATCH bodies take precedence over query parameters;
// query parameters take precedence over multipart values. Returned strings own
// their storage and can safely outlive the request. Parse errors are ignored,
// as with net/http.Request.FormValue.
func Get(c fiber.Ctx, key string) string {
	request := c.Request()
	contentType := string(request.Header.ContentType())
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err == nil && (mediaType == fiber.MIMEApplicationForm || mediaType == fiber.MIMEMultipartForm) {
		// fasthttp's parsers match the type and boundary parameter name
		// case-sensitively. MIME parameter values, especially boundaries,
		// retain their original case when formatted.
		if normalized := mime.FormatMediaType(mediaType, params); normalized != contentType {
			request.Header.SetContentType(normalized)
		}
	}
	method := c.Method()
	if err == nil && mediaType == fiber.MIMEApplicationForm &&
		(method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch) {
		if args := request.PostArgs(); args.Has(key) {
			return string(args.Peek(key))
		}
	}
	if args := request.URI().QueryArgs(); args.Has(key) {
		return string(args.Peek(key))
	}
	if err == nil && mediaType == fiber.MIMEMultipartForm {
		return multipartValue(c, key)
	}
	return ""
}

func multipartValue(c fiber.Ctx, key string) string {
	form, err := c.Request().MultipartFormWithLimit(c.App().Config().BodyLimit)
	if err == nil {
		if values := form.Value[key]; len(values) > 0 {
			return values[0]
		}
	}
	return ""
}

// Last returns the last duplicate value for key, with the same layer
// precedence as Get (body > query > multipart). 仅供设置处理器解析
// checkbox+hidden 成对提交：hidden(0) 在前、checkbox(1) 在后，勾选时
// 浏览器按 DOM 序发送两个值，末值才是开关真实状态。其余调用方一律用 Get。
func Last(c fiber.Ctx, key string) string {
	request := c.Request()
	contentType := string(request.Header.ContentType())
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err == nil && (mediaType == fiber.MIMEApplicationForm || mediaType == fiber.MIMEMultipartForm) {
		if normalized := mime.FormatMediaType(mediaType, params); normalized != contentType {
			request.Header.SetContentType(normalized)
		}
	}
	method := c.Method()
	if err == nil && mediaType == fiber.MIMEApplicationForm &&
		(method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch) {
		if args := request.PostArgs(); args.Has(key) {
			return argsLast(args, key)
		}
	}
	if args := request.URI().QueryArgs(); args.Has(key) {
		return argsLast(args, key)
	}
	if err == nil && mediaType == fiber.MIMEMultipartForm {
		return multipartLast(c, key)
	}
	return ""
}

func argsLast(args *fasthttp.Args, key string) string {
	last := ""
	args.VisitAll(func(k, v []byte) {
		if string(k) == key {
			last = string(v)
		}
	})
	return last
}

func multipartLast(c fiber.Ctx, key string) string {
	form, err := c.Request().MultipartFormWithLimit(c.App().Config().BodyLimit)
	if err == nil {
		if values := form.Value[key]; len(values) > 0 {
			return values[len(values)-1]
		}
	}
	return ""
}
