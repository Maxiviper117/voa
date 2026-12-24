package behavior

import (
	_ "embed" // Bundle the reference data so packaged demos need no source checkout.
	"encoding/json"
)

//go:embed catalogue.json
var catalogue []byte

// CatalogueEntry maps one SDK feature to its Go implementation or platform contract.
type CatalogueEntry struct {
	SDK, Guide, Equivalent, Status string
}

// Catalogue returns a private copy of the documented feature inventory.
func Catalogue() ([]CatalogueEntry, error) {
	var entries []CatalogueEntry
	err := json.Unmarshal(catalogue, &entries)
	return entries, err
}
