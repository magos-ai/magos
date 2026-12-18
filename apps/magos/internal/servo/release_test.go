package servo

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A version tag is v or none, then numbers joined by dots; the order goes by
// each number, also one past an int.
func TestVersionOrder(t *testing.T) {
	tags := []string{
		"v1.2.0", "1.10.0", "v1.9.0", "v1.9.0-rc1", "nightly", "v1.10", "v01.2",
		"v99999999999999999999.0", "v1..2", "v",
	}
	var got []string
	for _, tag := range tags {
		if _, ok := releaseNumbers(tag); ok {
			got = append(got, tag)
		}
	}
	slices.SortFunc(got, compareTags)
	assert.Equal(t, []string{"v1.2.0", "v1.9.0", "v1.10", "1.10.0", "v99999999999999999999.0"}, got)
}
