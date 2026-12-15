package segment

import (
	"fmt"

	"github.com/Diaszano/csl/internal/config"
)

// evalWhen: every operator set on the node must hold; any/all combine child nodes.
// A node with a field and no operator requires the field to exist.
func evalWhen(c *Context, w *config.When) bool {
	if w.Field != "" && !evalField(c, w) {
		return false
	}
	if len(w.Any) > 0 {
		any := false
		for i := range w.Any {
			if evalWhen(c, &w.Any[i]) {
				any = true
				break
			}
		}
		if !any {
			return false
		}
	}
	for i := range w.All {
		if !evalWhen(c, &w.All[i]) {
			return false
		}
	}
	return true
}

func evalField(c *Context, w *config.When) bool {
	v, present := c.In.Get(w.Field)
	n, isNum := v.(float64)
	hasOp := false
	check := func(set bool, ok bool) bool {
		if set {
			hasOp = true
			return ok
		}
		return true
	}
	ok := check(w.Exists != nil, w.Exists != nil && present == *w.Exists) &&
		check(w.Eq != nil, present && fmt.Sprint(v) == fmt.Sprint(w.Eq)) &&
		check(w.Ne != nil, !present || fmt.Sprint(v) != fmt.Sprint(w.Ne)) &&
		check(w.Gt != nil, isNum && w.Gt != nil && n > *w.Gt) &&
		check(w.Gte != nil, isNum && w.Gte != nil && n >= *w.Gte) &&
		check(w.Lt != nil, isNum && w.Lt != nil && n < *w.Lt) &&
		check(w.Lte != nil, isNum && w.Lte != nil && n <= *w.Lte)
	if !hasOp {
		return present
	}
	return ok
}
