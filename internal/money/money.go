// Package money formats WoW copper amounts (10,000 copper = 1 gold).
package money

import "fmt"

// Format renders copper as "12g 03s 04c", "3s 04c" or "4c".
func Format(copper int64) string {
	sign := ""
	if copper < 0 {
		sign, copper = "-", -copper
	}
	g, s, c := copper/10000, copper/100%100, copper%100
	switch {
	case g > 0:
		return fmt.Sprintf("%s%dg %02ds %02dc", sign, g, s, c)
	case s > 0:
		return fmt.Sprintf("%s%ds %02dc", sign, s, c)
	default:
		return fmt.Sprintf("%s%dc", sign, c)
	}
}
