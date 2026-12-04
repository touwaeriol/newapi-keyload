package common_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/testutil"
)

func TestSecretEncryption(t *testing.T) {
	common.AppConfig.CryptoSecret = "secret-a"
	encrypted, err := common.EncryptSecret("my-password")
	require.NoError(t, err)
	assert.NotContains(t, encrypted, "my-password")

	plain, err := common.DecryptSecret(encrypted)
	require.NoError(t, err)
	assert.Equal(t, "my-password", plain)

	common.AppConfig.CryptoSecret = "secret-b"
	_, err = common.DecryptSecret(encrypted)
	assert.Error(t, err, "a different CRYPTO_SECRET must not decrypt")

	common.AppConfig.CryptoSecret = ""
	_, err = common.EncryptSecret("x")
	assert.ErrorIs(t, err, common.ErrCryptoSecretMissing)
}

func TestMaskSecret(t *testing.T) {
	assert.Equal(t, "sk-a****wxyz", common.MaskSecret("sk-abcdefghwxyz"))
	assert.Equal(t, "*****", common.MaskSecret("short"))
}

func TestInitRedis(t *testing.T) {
	testutil.StartRedis(t)
	require.True(t, common.RedisEnabled)
	require.NoError(t, common.RDB.Set(context.Background(), "k", "v", 0).Err())
	assert.Equal(t, "v", common.RDB.Get(context.Background(), "k").Val())
}
