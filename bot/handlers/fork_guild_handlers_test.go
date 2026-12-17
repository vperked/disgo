package handlers

import (
	"testing"

	"github.com/disgoorg/snowflake/v2"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
)

// countingChannels counts RemoveChannelsByGuildID, the scan of every cached
// channel.
type countingChannels struct {
	innerChannels
	scans int
}

type innerChannels = cache.ChannelCache // a field name apart from the ChannelCache method

func (c *countingChannels) RemoveChannelsByGuildID(guildID snowflake.ID) {
	c.scans++
	c.innerChannels.RemoveChannelsByGuildID(guildID)
}

func newGuildTestClient(flags cache.Flags) (*bot.Client, *countingChannels) {
	channels := &countingChannels{innerChannels: cache.NewChannelCache(cache.NewCache[discord.GuildChannel](flags, cache.FlagChannels, nil))}
	client := &bot.Client{Caches: cache.New(cache.WithCaches(flags), cache.WithChannelCache(channels))}
	client.EventManager = bot.NewEventManager(client)
	return client, channels
}

func guildCreate(guildID snowflake.ID, channelIDs ...snowflake.ID) gateway.EventGuildCreate {
	e := gateway.EventGuildCreate{GatewayGuild: discord.GatewayGuild{Guild: discord.Guild{ID: guildID, Name: "g"}}}
	for _, id := range channelIDs {
		e.Channels = append(e.Channels, mustTextChannel(id, guildID))
	}
	return e
}

func mustTextChannel(id, guildID snowflake.ID) discord.GuildChannel {
	var c discord.UnmarshalChannel
	data := `{"id":"` + id.String() + `","type":0,"guild_id":"` + guildID.String() + `","name":"c"}`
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

// A server's first GUILD_CREATE skips the channel scan; a later one, after a
// fresh session, still drops channels deleted meanwhile (upstream's fix).
func TestGuildCreateClearsOnlyWhatWasCached(t *testing.T) {
	client, channels := newGuildTestClient(cache.FlagGuilds | cache.FlagChannels | cache.FlagRoles)

	gatewayHandlerGuildCreate(client, 1, 0, guildCreate(1, 10, 11))
	gatewayHandlerGuildCreate(client, 2, 0, guildCreate(2, 20))
	if channels.scans != 0 {
		t.Fatalf("%d channel scans on first joins, want 0", channels.scans)
	}
	if got := channelIDs(client, 1); len(got) != 2 {
		t.Fatalf("guild 1 channels %v, want 10 and 11", got)
	}

	gatewayHandlerGuildCreate(client, 3, 0, guildCreate(1, 10)) // 11 deleted while away
	if channels.scans != 1 {
		t.Fatalf("%d channel scans on a repeat join, want 1", channels.scans)
	}
	if got := channelIDs(client, 1); len(got) != 1 || !got[10] {
		t.Fatalf("guild 1 channels %v, want only 10", got)
	}
	if got := channelIDs(client, 2); len(got) != 1 || !got[20] {
		t.Fatalf("guild 2 channels %v, want 20 untouched", got)
	}

	// Left and joined again: GUILD_DELETE cleared it, so no scan is needed.
	gatewayHandlerGuildDelete(client, 4, 0, gateway.EventGuildDelete{ID: 2})
	scans := channels.scans
	gatewayHandlerGuildCreate(client, 5, 0, guildCreate(2, 21))
	if channels.scans != scans {
		t.Fatalf("%d channel scans after rejoin, want %d", channels.scans, scans)
	}
	if got := channelIDs(client, 2); len(got) != 1 || !got[21] {
		t.Fatalf("guild 2 channels %v, want only 21", got)
	}
}

// Without the guild cache the fork can't tell, so it clears as upstream does.
func TestGuildCreateClearsWithoutGuildCache(t *testing.T) {
	client, channels := newGuildTestClient(cache.FlagChannels)

	gatewayHandlerGuildCreate(client, 1, 0, guildCreate(1, 10, 11))
	gatewayHandlerGuildCreate(client, 2, 0, guildCreate(1, 10))
	if channels.scans != 2 {
		t.Fatalf("%d channel scans, want 2", channels.scans)
	}
	if got := channelIDs(client, 1); len(got) != 1 || !got[10] {
		t.Fatalf("channels %v, want only 10", got)
	}
}

// A startup: the first GUILD_CREATE of 2,000 servers with 30 channels each.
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
		client, _ := newGuildTestClient(cache.FlagGuilds | cache.FlagChannels | cache.FlagRoles)
		for i, e := range events {
			gatewayHandlerGuildCreate(client, i, 0, e)
		}
	}
}
