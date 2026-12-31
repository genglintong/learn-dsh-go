package appspec

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// Public defaults from the pinned desktop profile. No paths or conversation
// data are part of these instructions.
type StockSkill struct {
	Name, Description, Body, Provider string
	User                              bool
}
type StockData struct {
	Sections map[string]string
	Skills   []StockSkill
}

//go:embed stock.json
var stockJSON []byte

var Stock = sync.OnceValue(func() StockData {
	var data StockData
	if err := json.Unmarshal(stockJSON, &data); err != nil {
		panic(err)
	}
	return data
})
