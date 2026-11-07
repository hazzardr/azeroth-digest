package trends

import (
	"fmt"
	"strings"
)

// Money formats copper as gold, silver and copper, leaving out leading zero units: "1g 5s 20c", "4s", "35c".
func Money(copper int64) string {
	sign := ""
	if copper < 0 {
		sign, copper = "-", -copper
	}
	g, s, c := copper/10000, copper/100%100, copper%100
	var parts []string
	if g > 0 {
		parts = append(parts, fmt.Sprintf("%dg", g))
	}
	if s > 0 {
		parts = append(parts, fmt.Sprintf("%ds", s))
	}
	if c > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%dc", c))
	}
	return sign + strings.Join(parts, " ")
}
