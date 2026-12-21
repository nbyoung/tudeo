package lang

import (
	"fmt"
	"strconv"
)

func itoa(i int) string { return strconv.Itoa(i) }

func fmtSprint(v any) string { return fmt.Sprint(v) }
