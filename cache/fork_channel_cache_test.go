package cache

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/disgoorg/snowflake/v2"

	"github.com/disgoorg/disgo/discord"
)

func channelIDsOf(seq func(func(discord.GuildChannel) bool)) []snowflake.ID {
	var ids []snowflake.ID
	for c := range seq {
		ids = append(ids, c.ID())
	}
	slices.Sort(ids)
	return ids
}

// The guild-filed channel cache behaves as upstream's (a DefaultCache behind
// channelCacheImpl) through random puts, moves between guilds, removals by
// ID, filter and guild, and policy refusals.
func TestGuildChannelsMatchDefaultCache(t *testing.T) {
	refuse := func(c discord.GuildChannel) bool { return c.ID()%17 != 0 }
	for seed := range uint64(20) {
		r := rand.New(rand.NewPCG(seed, 1))
		want := NewChannelCache(NewCache(FlagChannels, FlagChannels, refuse))
		got := NewChannelCache(newGuildChannels(FlagChannels, FlagChannels, refuse))
		check := func(step int, op string) {
			t.Helper()
			if w, g := want.ChannelsLen(), got.ChannelsLen(); w != g {
				t.Fatalf("seed %d step %d %s: len %d, want %d", seed, step, op, g, w)
			}
			if w, g := channelIDsOf(want.Channels()), channelIDsOf(got.Channels()); !slices.Equal(w, g) {
				t.Fatalf("seed %d step %d %s: channels %v, want %v", seed, step, op, g, w)
			}
			for guild := snowflake.ID(1); guild <= 5; guild++ {
				if w, g := channelIDsOf(want.ChannelsForGuild(guild)), channelIDsOf(got.ChannelsForGuild(guild)); !slices.Equal(w, g) {
					t.Fatalf("seed %d step %d %s: guild %d channels %v, want %v", seed, step, op, guild, g, w)
				}
			}
			for id := snowflake.ID(100); id < 140; id++ {
				wc, wok := want.Channel(id)
				gc, gok := got.Channel(id)
				if wok != gok || (wok && (wc.GuildID() != gc.GuildID() || wc.Name() != gc.Name())) {
					t.Fatalf("seed %d step %d %s: channel %d differs", seed, step, op, id)
				}
			}
		}
		for step := range 400 {
			id := snowflake.ID(100 + r.IntN(40))
			guild := snowflake.ID(1 + r.IntN(5))
			var op string
			switch n := r.IntN(10); {
			case n < 5:
				op = "put"
				c := benchChannel(t, id, guild, 1)
				want.AddChannel(c)
				got.AddChannel(c)
			case n < 7:
				op = "remove"
				w, wok := want.RemoveChannel(id)
				g, gok := got.RemoveChannel(id)
				if wok != gok || (wok && w.ID() != g.ID()) {
					t.Fatalf("seed %d step %d: remove %d gave %v %v, want %v %v", seed, step, id, g, gok, w, wok)
				}
			case n < 8:
				op = "remove guild"
				want.RemoveChannelsByGuildID(guild)
				got.RemoveChannelsByGuildID(guild)
			case n < 9:
				op = "remove if"
				odd := func(c discord.GuildChannel) bool { return c.ID()%2 == 1 && c.GuildID() == guild }
				want.ChannelCache().RemoveIf(odd)
				got.ChannelCache().RemoveIf(odd)
			default:
				op = "stop early"
				for range got.ChannelsForGuild(guild) {
					break
				}
			}
			check(step, op)
		}
	}
}

// Without FlagChannels nothing is stored, as in DefaultCache.
func TestGuildChannelsHonourFlags(t *testing.T) {
	c := NewChannelCache(newGuildChannels(FlagGuilds, FlagChannels, nil))
	c.AddChannel(benchChannel(t, 100, 1, 1))
	if c.ChannelsLen() != 0 || len(channelIDsOf(c.ChannelsForGuild(1))) != 0 {
		t.Fatal("a channel was stored without FlagChannels")
	}
}

// The default config uses the guild-filed cache.
func TestDefaultChannelCacheIsFiledByGuild(t *testing.T) {
	if c := New(WithCaches(FlagChannels)).ChannelCache(); c == nil {
		t.Fatal("no channel cache")
	} else if _, ok := c.(*guildChannels); !ok {
		t.Fatalf("default channel cache is %T", c)
	}
}

// upstreamMemberPermissions is upstream v0.20.0's MemberPermissions, with
// MemberRoles inlined as it was.
func upstreamMemberPermissions(c Caches, member discord.Member) discord.Permissions {
	if guild, ok := c.Guild(member.GuildID); ok && guild.OwnerID == member.User.ID {
		return discord.PermissionsAll
	}
	var permissions discord.Permissions
	if publicRole, ok := c.Role(member.GuildID, member.GuildID); ok {
		permissions = publicRole.Permissions
	}
	for role := range c.Roles(member.GuildID) {
		if slices.Contains(member.RoleIDs, role.ID) {
			permissions = permissions.Add(role.Permissions)
			if permissions.Has(discord.PermissionAdministrator) {
				return discord.PermissionsAll
			}
		}
	}
	return permissions
}

// Permissions and member roles come out as upstream's, for random members:
// roles repeated, unknown, from another guild, @everyone listed, admin.
func TestMemberPermissionsMatchUpstream(t *testing.T) {
	c := New(WithCaches(FlagsAll))
	const guild = snowflake.ID(1)
	c.AddGuild(discord.CacheGuild{Guild: discord.Guild{ID: guild, OwnerID: 9}})
	c.AddRole(discord.Role{ID: guild, GuildID: guild, Permissions: discord.PermissionViewChannel})
	for i := range 12 {
		p := discord.Permissions(1) << (i + 10)
		if i == 11 {
			p = discord.PermissionAdministrator
		}
		c.AddRole(discord.Role{ID: snowflake.ID(100 + i), GuildID: guild, Permissions: p})
	}
	c.AddRole(discord.Role{ID: 500, GuildID: 2, Permissions: discord.PermissionBanMembers}) // another guild's
	r := rand.New(rand.NewPCG(7, 7))
	pool := []snowflake.ID{guild, 500, 999}
	for i := range 12 {
		pool = append(pool, snowflake.ID(100+i))
	}
	for range 2000 {
		m := discord.Member{GuildID: guild, User: discord.User{ID: snowflake.ID(1 + r.IntN(10))}}
		for range r.IntN(6) {
			m.RoleIDs = append(m.RoleIDs, pool[r.IntN(len(pool))])
		}
		if w, g := upstreamMemberPermissions(c, m), c.MemberPermissions(m); w != g {
			t.Fatalf("member %v: permissions %v, want %v", m.RoleIDs, g, w)
		}
		var want, got []snowflake.ID
		for role := range c.Roles(guild) {
			if slices.Contains(m.RoleIDs, role.ID) {
				want = append(want, role.ID)
			}
		}
		for _, role := range c.MemberRoles(m) {
			got = append(got, role.ID)
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(want, got) {
			t.Fatalf("member %v: roles %v, want %v", m.RoleIDs, got, want)
		}
	}
}
