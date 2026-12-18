package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrationsAreNumbered(t *testing.T) {
	require.NoError(t, checkNumbers([]string{"0002_b.sql", "0001_a.sql"}))
	err := checkNumbers([]string{"0001_a.sql", "0003_b.sql"})
	require.ErrorContains(t, err, "0002", "a gap must fail and name 0002")
	require.Error(t, checkNumbers([]string{"0001_a.sql", "0001_b.sql"}), "a copy must fail")
}
