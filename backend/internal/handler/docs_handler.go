package handler

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// DocsHandler serves the OpenAPI 3 specification and an interactive Swagger UI page.
type DocsHandler struct {
	specPath string
}

func NewDocsHandler(configuredPath string) *DocsHandler {
	candidates := []string{
		configuredPath,
		"docs/openapi.yaml",
		"../docs/openapi.yaml",
		"/app/docs/openapi.yaml",
	}
	resolved := ""
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			resolved = p
			break
		}
	}
	return &DocsHandler{specPath: resolved}
}

func (h *DocsHandler) Spec(c *gin.Context) {
	if h.specPath == "" {
		c.String(http.StatusNotFound, "openapi.yaml not found")
		return
	}
	data, err := os.ReadFile(h.specPath)
	if err != nil {
		c.String(http.StatusInternalServerError, "failed to read openapi spec")
		return
	}
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", data)
}

func (h *DocsHandler) UI(c *gin.Context) {
	const html = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>QFlow API Documentation</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      SwaggerUIBundle({
        url: '/docs/openapi.yaml',
        dom_id: '#swagger-ui',
        deepLinking: true
      });
    };
  </script>
</body>
</html>`
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}
