package handlers

import (
	"strconv"
	"testing"

	"github.com/disgoorg/snowflake/v2"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
)

func newGuildTestClient() *bot.Client {
	client := &bot.Client{Caches: cache.New(cache.WithCaches(cache.FlagGuilds | cache.FlagChannels | cache.FlagRoles | cache.FlagThreadMembers))}
	client.EventManager = bot.NewEventManager(client)
	return client
}

func guildCreate(guildID snowflake.ID, channelIDs ...snowflake.ID) gateway.EventGuildCreate {
	e := gateway.EventGuildCreate{GatewayGuild: discord.GatewayGuild{Guild: discord.Guild{ID: guildID, Name: "g"}}}
	for _, id := range channelIDs {
		e.Channels = append(e.Channels, testChannel(id, guildID, discord.ChannelTypeGuildText))
	}
	return e
}

func testChannel(id, guildID snowflake.ID, typ discord.ChannelType) discord.GuildChannel {
	var c discord.UnmarshalChannel
	data := `{"id":"` + id.String() + `","type":` + strconv.Itoa(int(typ)) + `,"guild_id":"` + guildID.String() + `","name":"c"}`
	if err := c.UnmarshalJSON([]byte(data)); err != nil {
		panic(err)
	}
	return c.Channel.(discord.GuildChannel)
}

func channelIDs(client *bot.Client, guildID snowflake.ID) map[snowflake.ID]bool {
	ids := map[snowflake.ID]bool{}
	for c := range client.Caches.ChannelsForGuild(guildID) {
		ids[c.ID()] = true
	}
	return ids
}

// With the fork's guild-filed channel cache, a repeat GUILD_CREATE still
// drops channels deleted meanwhile, and leaves other guilds alone.
func TestGuildCreateReplacesChannels(t *testing.T) {
	client := newGuildTestClient()
	gatewayHandlerGuildCreate(client, 1, 0, guildCreate(1, 10, 11))
	gatewayHandlerGuildCreate(client, 2, 0, guildCreate(2, 20))
	gatewayHandlerGuildCreate(client, 3, 0, guildCreate(1, 10)) // 11 deleted while away
	if got := channelIDs(client, 1); len(got) != 1 || !got[10] {
		t.Fatalf("guild 1 channels %v, want only 10", got)
	}
	if got := channelIDs(client, 2); len(got) != 1 || !got[20] {
		t.Fatalf("guild 2 channels %v, want 20 untouched", got)
	}
	if n := client.Caches.ChannelsLen(); n != 2 {
		t.Fatalf("%d channels cached, want 2", n)
	}
}

// Leaving a guild removes its channels and its threads' members (found
// through ChannelsForGuild), and nothing of another guild.
func TestGuildDeleteRemovesThreadMembers(t *testing.T) {
	client := newGuildTestClient()
	gatewayHandlerGuildCreate(client, 1, 0, guildCreate(1, 10))
	gatewayHandlerGuildCreate(client, 2, 0, guildCreate(2, 20))
	for guild, thread := range map[snowflake.ID]snowflake.ID{1: 15, 2: 25} {
		client.Caches.AddChannel(testChannel(thread, guild, discord.ChannelTypeGuildPublicThread))
		client.Caches.AddThreadMember(discord.ThreadMember{ThreadID: thread, UserID: 7})
	}
	gatewayHandlerGuildDelete(client, 3, 0, gateway.EventGuildDelete{ID: 1})
	if _, ok := client.Caches.ThreadMember(15, 7); ok {
		t.Fatal("the left guild's thread member is still cached")
	}
	if _, ok := client.Caches.ThreadMember(25, 7); !ok {
		t.Fatal("the other guild's thread member was removed")
	}
	if got := channelIDs(client, 1); len(got) != 0 {
		t.Fatalf("left guild channels %v, want none", got)
	}
}

// A startup: the first GUILD_CREATE of 2,000 servers with 30 channels each.
// Upstream clears each server's channels on GUILD_CREATE; with a plain
// DefaultCache that scanned every cached channel, 750 ms in all. With the
// fork's guild-filed cache it is about 18 ms.
func BenchmarkStartupGuildCreates(b *testing.B) {
	events := make([]gateway.EventGuildCreate, 2000)
	for g := range events {
		ids := make([]snowflake.ID, 30)
		for i := range ids {
			ids[i] = snowflake.ID(100000 + g*30 + i)
		}
		events[g] = guildCreate(snowflake.ID(g+1), ids...)
	}
	for b.Loop() {
		client := newGuildTestClient()
		for i, e := range events {
			gatewayHandlerGuildCreate(client, i, 0, e)
		}
	}
}
