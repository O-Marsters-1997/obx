package module

import (
	"slices"
	"strconv"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

const ApiVersion = obsidian.APIVersion

func RequireApiVersion(version string) bool {
	want, ok := versionParts(version)
	if !ok {
		return false
	}
	have, _ := versionParts(ApiVersion)
	return slices.Compare(have[:], want[:]) >= 0
}

func versionParts(version string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(version, ".")
	if len(parts) > len(out) {
		return out, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
