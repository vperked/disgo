package cache

import (
	"iter"
	"sync"

	"github.com/disgoorg/snowflake/v2"

	"github.com/disgoorg/disgo/discord"
)

// guildChannels is a Cache of guild channels that also files each channel
// under its guild (fork). It is the default channel cache: ChannelsForGuild
// and RemoveChannelsByGuildID then touch only that guild's channels, where
// the plain DefaultCache made both scan every cached channel of every guild.
// It is a Cache like any other, so writes through ChannelCache() keep the
// index in step too. It stores, filters and locks exactly as DefaultCache.
type guildChannels struct {
	mu          sync.RWMutex
	flags       Flags
	neededFlags Flags
	policy      Policy[discord.GuildChannel]
	channels    map[snowflake.ID]discord.GuildChannel
	byGuild     map[snowflake.ID]map[snowflake.ID]discord.GuildChannel
}

var _ Cache[discord.GuildChannel] = (*guildChannels)(nil)

func newGuildChannels(flags Flags, neededFlags Flags, policy Policy[discord.GuildChannel]) *guildChannels {
	return &guildChannels{
		flags:       flags,
		neededFlags: neededFlags,
		policy:      policy,
		channels:    make(map[snowflake.ID]discord.GuildChannel),
		byGuild:     make(map[snowflake.ID]map[snowflake.ID]discord.GuildChannel),
	}
}

// guildOf is the guild a channel is filed under; a nil channel has none.
func guildOf(channel discord.GuildChannel) (snowflake.ID, bool) {
	if channel == nil {
		return 0, false
	}
	return channel.GuildID(), true
}

func (c *guildChannels) Get(id snowflake.ID) (discord.GuildChannel, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	channel, ok := c.channels[id]
	return channel, ok
}

func (c *guildChannels) Put(id snowflake.ID, channel discord.GuildChannel) {
	if c.flags.Missing(c.neededFlags) {
		return
	}
	if c.policy != nil && !c.policy(channel) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.channels[id]; ok {
		c.unfile(id, old)
	}
	c.channels[id] = channel
	if guildID, ok := guildOf(channel); ok {
		group := c.byGuild[guildID]
		if group == nil {
			group = make(map[snowflake.ID]discord.GuildChannel)
			c.byGuild[guildID] = group
		}
		group[id] = channel
	}
}

// unfile takes the channel stored under id out of its guild's group.
func (c *guildChannels) unfile(id snowflake.ID, channel discord.GuildChannel) {
	guildID, ok := guildOf(channel)
	if !ok {
		return
	}
	if group := c.byGuild[guildID]; group != nil {
		delete(group, id)
		if len(group) == 0 {
			delete(c.byGuild, guildID)
		}
	}
}

func (c *guildChannels) Remove(id snowflake.ID) (discord.GuildChannel, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	channel, ok := c.channels[id]
	if ok {
		delete(c.channels, id)
		c.unfile(id, channel)
	}
	return channel, ok
}

func (c *guildChannels) RemoveIf(filterFunc FilterFunc[discord.GuildChannel]) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, channel := range c.channels {
		if filterFunc(channel) {
			delete(c.channels, id)
			c.unfile(id, channel)
		}
	}
}

func (c *guildChannels) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.channels)
}

// All yields every channel; the cache is read-locked while iterating.
func (c *guildChannels) All() iter.Seq[discord.GuildChannel] {
	return func(yield func(discord.GuildChannel) bool) {
		c.mu.RLock()
		defer c.mu.RUnlock()
		for _, channel := range c.channels {
			if !yield(channel) {
				return
			}
		}
	}
}

// forGuild yields the guild's channels; the cache is read-locked while
// iterating, as for All.
func (c *guildChannels) forGuild(guildID snowflake.ID) iter.Seq[discord.GuildChannel] {
	return func(yield func(discord.GuildChannel) bool) {
		c.mu.RLock()
		defer c.mu.RUnlock()
		for _, channel := range c.byGuild[guildID] {
			if !yield(channel) {
				return
			}
		}
	}
}

// removeGuild removes the guild's channels.
func (c *guildChannels) removeGuild(guildID snowflake.ID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.byGuild[guildID] {
		delete(c.channels, id)
	}
	delete(c.byGuild, guildID)
}
