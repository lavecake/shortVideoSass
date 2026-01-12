package openapi

import _ "embed"

//go:embed openapi.yaml
var SpecYAML []byte

//go:embed swagger.html
var SwaggerHTML []byte
