package validate

import (
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// compiler adalah pembungkus kecil di atas jsonschema v6 agar validate.go
// tidak bergantung langsung pada bentuk API-nya.
type compiler struct {
	c *jsonschema.Compiler
}

func newCompiler() *compiler {
	c := jsonschema.NewCompiler()
	// Skema kita self-contained (tanpa $ref antar-file) — tegaskan format
	// (pattern/format) dan jangan pernah mengunduh skema eksternal.
	c.AssertFormat()
	return &compiler{c: c}
}

func (cc *compiler) addResource(url string, doc any) error {
	return cc.c.AddResource(url, doc)
}

func (cc *compiler) compile(url string) (*jsonschema.Schema, error) {
	return cc.c.Compile(url)
}
