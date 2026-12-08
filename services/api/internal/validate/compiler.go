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
	// Skema kita ter-bundle di embed FS yang sama. Satu-satunya $ref
	// antar-file yang diizinkan: section-<type> -> section-config
	// (#/$defs/display, Fase A editor) — validateAgainst mendaftarkan
	// skema kerangka itu dari embed FS yang sama. TIDAK PERNAH mengunduh
	// skema eksternal. Tegaskan format (pattern/format) selalu.
	c.AssertFormat()
	return &compiler{c: c}
}

func (cc *compiler) addResource(url string, doc any) error {
	return cc.c.AddResource(url, doc)
}

func (cc *compiler) compile(url string) (*jsonschema.Schema, error) {
	return cc.c.Compile(url)
}
