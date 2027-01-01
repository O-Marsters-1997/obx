package module

import "strings"

type BasesPropertyType string

const (
	PropertyNote    BasesPropertyType = "note"
	PropertyFormula BasesPropertyType = "formula"
	PropertyFile    BasesPropertyType = "file"
)

type BasesProperty struct {
	Type BasesPropertyType
	Name string
}

func ParsePropertyId(id string) BasesProperty {
	prefix, name, found := strings.Cut(id, ".")
	switch t := BasesPropertyType(prefix); t {
	case PropertyNote, PropertyFormula, PropertyFile:
		if found {
			return BasesProperty{t, name}
		}
	}
	return BasesProperty{PropertyNote, id}
}
