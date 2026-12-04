package testutil

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
)

// StartRedis starts an in-memory Redis and points common.RDB at it for the test.
func StartRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	mr := miniredis.RunT(t)
	require.NoError(t, common.InitRedis("redis://"+mr.Addr()+"/0"))
	t.Cleanup(func() {
		_ = common.RDB.Close()
		common.RDB = nil
		common.RedisEnabled = false
	})
	return mr
}
