package mission

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

func luaDump(w *strings.Builder, v any, ind string) {
	switch x := v.(type) {
	case string:
		w.WriteString(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "\\\n").Replace(x) + `"`)
	case bool:
		w.WriteString(strconv.FormatBool(x))
	case int:
		w.WriteString(strconv.Itoa(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			x = 0
		}
		w.WriteString(strconv.FormatFloat(x, 'f', -1, 64))
	case tb:
		k := make([]string, 0, len(x))
		for n := range x {
			k = append(k, n)
		}
		sort.Strings(k)
		w.WriteString("\n" + ind + "{\n")
		for _, n := range k {
			w.WriteString(ind + "\t[\"" + n + "\"] = ")
			luaDump(w, x[n], ind+"\t")
			w.WriteString(",\n")
		}
		w.WriteString(ind + "}")
	case map[int]any:
		k := make([]int, 0, len(x))
		for n := range x {
			k = append(k, n)
		}
		sort.Ints(k)
		w.WriteString("\n" + ind + "{\n")
		for _, n := range k {
			w.WriteString(ind + "\t[" + strconv.Itoa(n) + "] = ")
			luaDump(w, x[n], ind+"\t")
			w.WriteString(",\n")
		}
		w.WriteString(ind + "}")
	case mixed:
		m := tb{}
		for a, b := range x.s {
			m[a] = b
		}
		var in strings.Builder
		luaDump(&in, x.n, ind)
		var out strings.Builder
		luaDump(&out, m, ind)
		a, b := strings.TrimSuffix(in.String(), ind+"}"), strings.TrimPrefix(out.String(), "\n"+ind+"{\n")
		w.WriteString(a + b)
	case tl:
		m := map[int]any{}
		for i, e := range x {
			m[i+1] = e
		}
		luaDump(w, m, ind)
	default:
		panic(fmt.Sprintf("lua : %T", v))
	}
}

func luaFile(name string, v any) string {
	var w strings.Builder
	w.WriteString(name + " = ")
	luaDump(&w, v, "")
	w.WriteString("\n")
	return w.String()
}
