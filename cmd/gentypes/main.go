// Command gentypes writes web/src/shared/types.gen.ts from the Go structs of the API, so that a field renamed
// in Go breaks the build of the web app instead of a page at a client. "go test ./cmd/gentypes" fails when it is out of date.
package main

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/backup"
	"flintsoftware.vn/flint-kho/internal/suite"
)

const target = "web/src/shared/types.gen.ts"

func main() {
	if err := os.WriteFile(target, []byte(generate()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type generator struct {
	names map[reflect.Type]string
	queue []reflect.Type
	out   strings.Builder
}

func generate() string {
	g := &generator{names: map[reflect.Type]string{}}
	g.out.WriteString("// Made by \"make types\" from the Go code. Do not edit.\n\n/** A number as a form sends it: typed text, a number or nothing. */\nexport type NumberInput = number | string | null;\n")
	for _, u := range suite.Unions {
		v := reflect.ValueOf(u)
		values := make([]string, v.Len())
		for i := range values {
			values[i] = fmt.Sprintf("'%s'", v.Index(i))
		}
		t := v.Type().Elem()
		g.names[t] = g.pick(t)
		fmt.Fprintf(&g.out, "\nexport type %s = %s;\n", g.names[t], strings.Join(values, " | "))
	}
	for _, v := range append(suite.Types, backup.Copy{}) {
		g.name(reflect.TypeOf(v))
	}
	for i := 0; i < len(g.queue); i++ { // grows while structs mention other structs
		t := g.queue[i]
		fmt.Fprintf(&g.out, "\nexport interface %s {\n", g.names[t])
		for _, f := range reflect.VisibleFields(t) {
			name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.Anonymous || name == "" || name == "-" || !slices.Equal(field(t, name), f.Index) {
				continue
			}
			mark := ""
			if options == "omitempty" {
				mark = "?"
			}
			fmt.Fprintf(&g.out, "  %s%s: %s;\n", name, mark, g.typeOf(f.Type, mark != ""))
		}
		g.out.WriteString("}\n")
	}
	return g.out.String()
}

// field finds the outermost field with a json name, which is the one that is sent.
func field(t reflect.Type, name string) (best []int) {
	for _, f := range reflect.VisibleFields(t) {
		if n, _, _ := strings.Cut(f.Tag.Get("json"), ","); n == name && (best == nil || len(f.Index) < len(best)) {
			best = f.Index
		}
	}
	return best
}

func (g *generator) name(t reflect.Type) string {
	if n, ok := g.names[t]; ok {
		return n
	}
	g.names[t] = g.pick(t)
	g.queue = append(g.queue, t)
	return g.names[t]
}

// pick keeps the Go name. Where two domains use the same word, or the word alone says too little, the domain comes first.
func (g *generator) pick(t reflect.Type) string {
	taken := func(name string) bool {
		for _, n := range g.names {
			if n == name {
				return true
			}
		}
		return false
	}
	name := t.Name()
	if taken(name) || slices.Contains([]string{"Input", "Result", "View", "Copy", "Entry", "User"}, name) {
		_, path, _ := strings.Cut(t.PkgPath(), "/internal/")
		domain, _, _ := strings.Cut(strings.TrimPrefix(path, "platform/"), "/")
		name = strings.ToUpper(domain[:1]) + domain[1:] + name
	}
	if taken(name) {
		panic(fmt.Sprintf("two types are called %s", name))
	}
	return name
}

func (g *generator) typeOf(t reflect.Type, optional bool) string {
	if t == reflect.TypeFor[kernel.Num]() {
		return "NumberInput"
	}
	if n, ok := g.names[t]; ok {
		return n
	}
	switch t.Kind() {
	case reflect.Pointer:
		if optional {
			return g.typeOf(t.Elem(), false)
		}
		return g.typeOf(t.Elem(), false) + " | null"
	case reflect.Slice:
		return g.typeOf(t.Elem(), false) + "[]"
	case reflect.Map:
		return "Record<string, " + g.typeOf(t.Elem(), false) + ">"
	case reflect.Interface:
		return "unknown"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Struct:
		return g.name(t)
	case reflect.Int, reflect.Int64, reflect.Float64:
		return "number"
	}
	panic("no TypeScript for " + t.String())
}
