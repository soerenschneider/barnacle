package apiserver

// The server code of barnacle's JSON API is generated from openapi.yaml, run "make generate" after changing it.

import _ "embed"

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml openapi.yaml

// Spec is the OpenAPI document the server code is generated from.
//
//go:embed openapi.yaml
var Spec []byte
