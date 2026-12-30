package module

import "strings"

func GetLinkpath(linktext string) string {
	path, _, _ := strings.Cut(linktext, "#")
	return path
}
