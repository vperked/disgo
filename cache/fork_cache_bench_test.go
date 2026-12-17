package cache

import (
	"testing"

	"github.com/disgoorg/snowflake/v2"

	"github.com/disgoorg/disgo/discord"
)

// The cache of a bot in 2,000 servers, each with 30 channels and 25 roles.
const (
	benchGuilds   = 2000
	benchChannels = 30
	benchRoles    = 25
)

func benchChannelID(g, i int) snowflake.ID { return snowflake.ID(1_000_000 + g*benchChannels + i) }
func benchRoleID(g, i int) snowflake.ID    { return snowflake.ID(10_000_000 + g*benchRoles + i) }

func benchCaches(tb testing.TB) Caches {
	tb.Helper()
	c := New(WithCaches(FlagsAll))
	for g := 1; g <= benchGuilds; g++ {
		guildID := snowflake.ID(g)
		c.AddGuild(discord.CacheGuild{Guild: discord.Guild{ID: guildID, Name: "g", OwnerID: 1}})
		c.AddRole(discord.Role{ID: guildID, GuildID: guildID, Permissions: discord.PermissionViewChannel | discord.PermissionSendMessages})
		for i := range benchRoles {
			c.AddRole(discord.Role{ID: benchRoleID(g, i), GuildID: guildID, Position: i, Permissions: discord.PermissionAddReactions})
		}
		for i := range benchChannels {
			c.AddChannel(benchChannel(tb, benchChannelID(g, i), guildID, benchRoleID(g, 3)))
		}
	}
	return c
}

func benchChannel(tb testing.TB, id, guildID, allowed snowflake.ID) discord.GuildChannel {
	data := `{"id":"` + id.String() + `","type":0,"guild_id":"` + guildID.String() + `","name":"c","permission_overwrites":[` +
		`{"id":"` + guildID.String() + `","type":0,"allow":"0","deny":"2048"},{"id":"` + allowed.String() + `","type":0,"allow":"2048","deny":"0"}]}`
	var c discord.UnmarshalChannel
	if err := c.UnmarshalJSON([]byte(data)); err != nil {
		tb.Fatal(err)
	}
	return c.Channel.(discord.GuildChannel)
}

func benchMember(g int) discord.Member {
	return discord.Member{
		User:    discord.User{ID: 42},
		GuildID: snowflake.ID(g),
		RoleIDs: []snowflake.ID{benchRoleID(g, 1), benchRoleID(g, 3), benchRoleID(g, 7), benchRoleID(g, 20)},
	}
}

func BenchmarkCacheAtScale(b *testing.B) {
	c := benchCaches(b)
	const g = benchGuilds / 2
	guildID := snowflake.ID(g)
	member := benchMember(g)
	channel, _ := c.Channel(benchChannelID(g, 5))

	b.Run("Guild", func(b *testing.B) {
		for b.Loop() {
			c.Guild(guildID)
		}
	})
	b.Run("Channel", func(b *testing.B) {
		for b.Loop() {
			c.Channel(benchChannelID(g, 5))
		}
	})
	b.Run("Role", func(b *testing.B) {
		for b.Loop() {
			c.Role(guildID, benchRoleID(g, 3))
		}
	})
	b.Run("MemberPermissions", func(b *testing.B) {
		for b.Loop() {
			c.MemberPermissions(member)
		}
	})
	b.Run("MemberPermissionsInChannel", func(b *testing.B) {
		for b.Loop() {
			c.MemberPermissionsInChannel(channel, member)
		}
	})
	b.Run("ChannelsForGuild", func(b *testing.B) {
		for b.Loop() {
			for range c.ChannelsForGuild(guildID) {
			}
		}
	})
	b.Run("Roles", func(b *testing.B) {
		for b.Loop() {
			for range c.Roles(guildID) {
			}
		}
	})
}
