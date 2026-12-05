package model

import (
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/testutil"
)

var testDSN string

func TestMain(m *testing.M) {
	pg, err := testutil.StartPostgres()
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to start embedded postgres:", err)
		os.Exit(1)
	}
	testDSN = pg.DSN
	code := m.Run()
	_ = pg.Stop()
	os.Exit(code)
}

// Migrations run on a fresh database, are idempotent, and enforce the uniqueness the
// push engine relies on (one push record per channel+site, one template per site+type).
func TestMigrateSmoke(t *testing.T) {
	common.AppConfig.CryptoSecret = "test-only-secret"
	require.NoError(t, InitDB(testDSN))
	t.Cleanup(func() { _ = CloseDB() })
	require.NoError(t, Migrate(DB), "second migration must be a no-op")

	for _, table := range []string{"users", "user_sessions", "options", "sites", "site_channel_types", "templates", "channels", "push_records", "push_logs", "sync_logs"} {
		assert.True(t, DB.Migrator().HasTable(table), table)
	}

	site := &Site{Name: "main", Type: constant.SiteTypeNewAPI, BaseURL: "https://site.example", AuthType: constant.SiteAuthAPIKey, Status: constant.StatusEnabled}
	require.NoError(t, site.SetCredential("token-abcdefgh-1234"))
	require.NoError(t, DB.Create(site).Error)

	var stored Site
	require.NoError(t, DB.First(&stored, site.Id).Error)
	assert.NotContains(t, stored.Credential, "token-abcdefgh-1234", "credential must be encrypted at rest")
	plain, err := stored.PlainCredential()
	require.NoError(t, err)
	assert.Equal(t, "token-abcdefgh-1234", plain)
	assert.Equal(t, "toke****1234", stored.MaskedCredential())
	stored.AuthType = constant.SiteAuthPassword
	assert.Equal(t, "********", stored.MaskedCredential(), "a password must not leak its prefix or suffix")

	channel := &Channel{Type: 1, Key: "sk-test", Name: "c1", OwnerId: 1, ChannelInfo: ChannelInfo{IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: "polling"}}
	require.NoError(t, DB.Create(channel).Error)
	var storedChannel Channel
	require.NoError(t, DB.First(&storedChannel, channel.Id).Error)
	assert.Equal(t, channel.ChannelInfo.MultiKeySize, storedChannel.ChannelInfo.MultiKeySize)
	assert.Nil(t, storedChannel.BaseURL, "unset base_url must stay NULL so templates/rules can tell it is empty")

	require.NoError(t, DB.Create(&PushRecord{ChannelId: channel.Id, SiteId: site.Id, Status: constant.PushStatusPending}).Error)
	assert.Error(t, DB.Create(&PushRecord{ChannelId: channel.Id, SiteId: site.Id, Status: constant.PushStatusPending}).Error)

	require.NoError(t, DB.Create(&Template{SiteId: site.Id, ChannelType: 1, Attributes: "{}"}).Error)
	assert.Error(t, DB.Create(&Template{SiteId: site.Id, ChannelType: 1, Attributes: "{}"}).Error)
}
