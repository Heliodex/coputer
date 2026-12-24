package main

import (
	"reflect"

	"github.com/Heliodex/coputer/ast/lex"
)

var (
	exprGlobalType = reflect.TypeFor[AstExprGlobal]()
	exprLocalType = reflect.TypeFor[AstExprLocal]()
)

// valueReferences reports whether any node inside v uses a variable called name that is declared before start, or is global.
func valueReferences(v reflect.Value, name string, start lex.Position) bool {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		return !v.IsNil() && valueReferences(v.Elem(), name, start)
	case reflect.Slice:
		for i := range v.Len() {
			if valueReferences(v.Index(i), name, start) {
				return true
			}
		}
	case reflect.Struct:
		switch v.Type() {
		case exprGlobalType:
			return v.Interface().(AstExprGlobal).Name == name
		case exprLocalType:
			local := v.Interface().(AstExprLocal).Local

			return local.Name == name && local.Location.Begin.Before(start)
		}

		for i := range v.NumField() {
			// a shadowed local is a different variable
			if v.Type().Field(i).Name != "Shadow" && valueReferences(v.Field(i), name, start) {
				return true
			}
		}
	}

	return false
}

// referencesOuter reports whether expr uses a variable called name from outside itself.
func referencesOuter(expr AstExpr, name string) bool {
	return valueReferences(reflect.ValueOf(expr), name, expr.GetLocation().Begin)
}
