// Package harvest holds the file our addon saved in the game, compiled in.
// internal/harvest reads it.
package harvest

import _ "embed"

// File is the saved file, as Lua.
//
//go:embed ForeverHarvest.lua
var File []byte
