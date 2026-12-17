# What this fork changes

This is [disgo](https://github.com/disgoorg/disgo) at upstream's master
commit `1eab7cf` (15 December 2026: v0.20.0 plus 30 fixes and additions) with
[snowflake](https://github.com/disgoorg/snowflake) v2.0.3 beside it in
`snowflake/` (both Apache 2.0: `LICENSE`, `snowflake/LICENSE`). `UPSTREAM`
records the versions. The module paths are unchanged
(`github.com/disgoorg/disgo`, `github.com/disgoorg/snowflake/v2`), so code
written for disgo builds against the fork unchanged: a program switches with
`replace` lines (see README.md).

Every change is listed here. Files added by the fork start with `fork_`;
changed spots in upstream files say `Fork:`, apart from the many
`json.Unmarshal` calls in `discord` and `gateway` that became
`unmarshal` or `peekType` (step 3 below). The rest is byte for
byte upstream. In git, the fork is the `master` branch, which has
upstream's history in it. It started on v0.20.0 (`04b75e6`); upstream's
master up to `1eab7cf` was merged in since, which brought upstream's own fixes for gateway, voice and rate
limiter races and deadlocks, reconnects after close, DAVE buffer sizes, 429
handling, and new fields (message `actor`, audio embeds, checkbox
components, application event webhooks).

## Faster decoding, same results

The fork decodes every gateway event to exactly what upstream gives, field
by field. It just reads the bytes fewer times. Upstream decoded each event
about five times over: a scan to find the frame, the envelope with `"d"` as
a raw copy (a check, a decode and a copy), then `"d"` itself (another check
and decode). Then every channel, component, interaction and permission
overwrite inside it was read twice more: once for its `"type"`, once in full.
Each of those reads ran encoding/json's legacy check of the whole value
first.

- **Each frame is decoded once** (`gateway/fork_decode.go`). It is read
  once, as before, which validates it and keeps stream transports in step.
  Then it is decoded key by key, with `"d"` going straight into its event
  type when `"op"` and `"t"` came first, as Discord sends them. The JSON
  decoders are pooled.
- **Messages decode from the stream** (`discord/message.go`): `Message`
  implements `UnmarshalJSONFrom`, which encoding/json prefers, so a message
  is not scanned out into bytes first.
- **No second check** (`discord/fork_json.go`, `gateway/fork_decode.go`):
  the `UnmarshalJSON` methods decode bytes their caller already checked, so
  they skip encoding/json's re-check.
- **Type peeks stop early** (`peekType`): reading a `"type"` stops at that
  key instead of decoding the rest of the object.
- **Wrappers decode from the stream**: 61 types decode by unwrapping into
  an inner struct (each channel type, the layout components, interaction
  data, `GatewayGuild`, `Embed` and more). Each now also has an
  `UnmarshalJSONFrom` twin with the same body, so encoding/json no longer
  scans every nesting level out into bytes before handing it over.
- **Permission overwrites decode once**: all three kinds have the same
  fields, so the fork decodes them once into the common shape and picks the
  kind, instead of peeking at `"type"` and decoding again.
- **Messages decode in place**: a `Message` (600 bytes) is decoded
  straight into its destination, instead of into a copy that was then
  copied over. A plain quoted nonce (no escapes) is taken as is, where
  upstream made an extra string first; anything else takes upstream's
  path. Together these cut a chat message's allocations by a quarter.
- **Permissions parse in place**: a quoted run of up to 18 digits, which is
  every permission value Discord sends, is parsed without a string
  allocation. Anything else takes upstream's path.
- **Generated decoders** (`discord/fork_decoders_gen.go`): `Message`,
  `Embed` and the types inside them (users, members, attachments,
  reactions, emoji, message references, embed parts) are decoded by plain
  Go code instead of encoding/json's reflection, which walks each struct's
  layout field by field. A chat message frame decodes in 3.9 µs instead of
  5.7, with the same allocations. The code is written by a generator,
  `fork_gen_test.go`, from the types themselves. See "Generated decoders"
  below.

Equivalence is built in, not hoped for: the fast options differ from
encoding/json's only in what happens on an error. Any error, or anything
unusual (a frame that isn't an object, `"OP"` in capitals, an escaped
`"type"` key), sends that value back through encoding/json or disgo's own
decoder. So whatever upstream decodes, the fork decodes to the same result,
and whatever upstream rejects, the fork rejects too; only the wording of
some errors can differ. The one deliberate difference is that an object
with `"type"` twice, which Discord never sends, uses the first where
encoding/json uses the last.

### Generated decoders

The generated code copies encoding/json's rules with disgo's options
(`fork_decoders.go` holds the shared helpers):

- names match exactly, or else case-insensitively by `strings.EqualFold`;
- escaped names are unescaped first, and unknown names are skipped;
- a repeated name decodes again on top, so the last one wins;
- `null` leaves strings, numbers, bools and structs as they were, and sets
  pointers and slices to nil;
- a nil slice given `[]` becomes empty, not nil;
- numbers must be integers in range;
- strings are unescaped, with invalid UTF-8 replaced, and short ones come
  from a cache, as encoding/json does;
- fields with their own `UnmarshalJSON` get the raw value, as encoding/json
  passes it.

Anything else (`time.Time`, components, maps, a value of the wrong kind) is
handed to encoding/json before any of it is read, so it is exact by
construction.

The generator refuses a type it can't decode exactly: one with its own
unmarshal methods, embedded fields, unusual tag options, or two names that
match each other case-insensitively. `TestGeneratedDecodersUpToDate` fails
while the generated file is out of date. To regenerate:

```sh
FORK_GEN=1 GOWORK=off go test -run TestGeneratedDecodersUpToDate ./discord
```

`fork_decoders_test.go` decodes every input both with the generated code
and with encoding/json alone, through `UnmarshalJSON`, `json.Unmarshal` and
the gateway's options. It requires both to succeed with equal values, or
both to fail. The inputs are:

- the message frames;
- 81 edge cases: other cases, Unicode folds such as `ſ` for `s`,
  escapes, repeats, nulls after values, wrong kinds, overflow, invalid
  UTF-8 and broken JSON;
- 20,000 random mutations of the message frames.

`FuzzGeneratedDecoders` runs the same comparison under Go's fuzzer, which
found no difference in over a million inputs. Planting a bug in a rule (a
null clearing a string, no case-insensitive names, `[]` giving nil,
overflow accepted, escapes left in) makes these tests fail.

`Message.UnmarshalJSON` no longer fills `RawD`. Only raw events use it, and
with `WithEnableRawEvents` the transport decodes with upstream's decoder,
which is kept as `gateway.UnmarshalMessageRaw`.

## Other changes

- **snowflake**: `ID.UnmarshalJSON` parses a quoted decimal in place,
  twice as fast. Anything else (escapes, unquoted, errors) takes upstream's
  path. `ID.MarshalJSON` makes one allocation instead of two and is five
  times faster.
- **REST** (`rest/rest_endpoints.go`): `Endpoint.Compile` builds the URL
  in one pass, without fmt for IDs, strings and integers. It also works out
  the rate limiter's bucket key once; upstream rebuilt that twice per
  request.
- **Event listeners** (`bot/event_manager.go`): the listener list is copied
  on write, so dispatching reads it without taking a lock. A listener can
  add or remove listeners without a deadlock (upstream fixed the same
  after v0.20.0 by copying the list on every event). Listeners see one event
  at a time across all shards, as in v0.20.0; upstream's master now runs
  them in parallel by default, which listeners written for v0.20.0 aren't
  ready for. The opt-in `bot.WithConcurrentDispatch()` runs shards in
  parallel, for listeners that are safe for concurrent use.
- **No panics on a DM channel where a server channel was expected**
  (`discord.AsGuildChannel`). This applies to `GUILD_CREATE`,
  `CHANNEL_CREATE`, `CHANNEL_UPDATE`, `CHANNEL_DELETE`, `CreateGuildChannel`
  and `GetGuildChannels`. Upstream panicked; the fork returns an error
  wrapping `discord.ErrNotGuildChannel`.
- **Components decode through one body each** (`discord/component.go`:
  action rows, sections, containers and labels), shared by `UnmarshalJSON`
  and the fork's `UnmarshalJSONFrom`, so the two can't drift apart. A
  component where Discord doesn't allow it is skipped, as upstream does
  since v0.20.0.
- **A frame that would panic is skipped, not fatal**: upstream panics on a
  few payloads Discord shouldn't send, such as a subcommand group mixed with
  plain options. Nothing in the gateway reader recovered, so one such frame
  crashed the whole program. The fork turns any panic left while decoding
  into an error wrapping `gateway.ErrDecodePanic`, which the transport logs
  before skipping the frame, as it does for any bad frame.
- **The channel cache is filed by server** (`cache/fork_channel_cache.go`,
  the default channel cache). `ChannelsForGuild` and
  `RemoveChannelsByGuildID` touch only that server's channels; upstream
  scanned every cached channel of every server. With 2,000 servers of 30
  channels, `ChannelsForGuild` takes 355 ns instead of 1.26 ms. It matters
  more since upstream (after v0.20.0) clears a server's channels on every
  `GUILD_CREATE`: that scan made startup grow with the square of the server
  count, 750 ms for those 2,000 servers against 18 ms now
  (`bot/handlers/fork_guild_handlers_test.go`). Leaving a server finds its
  threads the same way. A cache passed with `WithChannelCache` is used as
  given, with upstream's scans.
- **Member permissions look up only the member's roles**
  (`cache/caches.go`): `MemberPermissions` and `MemberPermissionsInChannel`
  went from about 1 µs and 8 allocations to 370 to 430 ns and none, by
  reading each of the member's roles by ID instead of filtering every role
  of the server into a new slice. `MemberRoles` does the same; its order is
  now the member's (it was the cache's map order). `fork_channel_cache_test.go`
  checks both against upstream's code on random input.
- **Voice connections survive moves and reconnects** (`voice/conn.go`,
  `audio_sender.go`, `audio_receiver.go`, `udp_conn.go`;
  `fork_conn_test.go`). Upstream lost the audio in several ways:
  - Any voice reconnect closed the UDP socket under the audio sender, which
    then closed itself and its frame provider for good. The sender and
    receiver now drop frames while the conn reconnects and carry on; the
    conn closes them when it closes. They also don't pull frames until the
    conn has its session key, so playback pauses instead of running on
    unheard.
  - Moved to another channel, the old voice session stayed open, so the
    new one failed with "already connected" and the bot went silent. A move
    now closes the old session and opens one for the new channel.
  - Discord closes the voice session with 4014 or 4022 both when the bot is
    disconnected and when it is moved or the voice server changes; upstream
    left the call on either. The conn now waits for the main gateway's voice
    state: no channel closes it, a channel moves it. If no new session
    starts within 10 seconds, it connects anew in its channel.
  - A new session has a new SSRC and needs "speaking" before audio, but the
    sender sent it only once. The conn now sends the last speaking state
    again on each new session.
  - Smaller: a UDP write or read before the conn opens is an error, not a
    nil-pointer panic; the session key is swapped under the UDP conn's lock
    (a data race with the sender on reconnect); the audio loops' cancel
    func is set before their goroutine starts, so Close right after Open
    doesn't panic.
  Upstream has open pull requests for parts of this (#583, #603, #604); the
  fork's version keeps upstream's way of reconnecting, reusing the gateway,
  UDP conn and DAVE session.
- **Voice IP discovery resends its request** (`voice/udp_conn.go`) every
  half second until the answer comes, within the same 5 seconds. UDP can
  drop the packet; upstream sent it once, so one lost packet cost 5 seconds
  and then failed the join. `fork_udp_conn_test.go` drops requests on a
  real socket.
- **Compressed frames are read straight into the transport's buffer**
  (zstd-stream and zlib-stream), which keeps its storage. Upstream read each
  websocket message into a new slice and then copied it. `fork_transport_test.go`
  runs both transports over a real websocket, with frames split across
  messages; upstream had no transport tests.
- `go.mod`: `go 1.27.0`, for encoding/json/jsontext and json v2. It also
  replaces snowflake with `./snowflake` for building and testing here.
  Programs using the fork need their own replace for it, since Go ignores a
  dependency's replace lines.

## Measured

These are on an i5-11400F with Go 1.27, comparing upstream v0.20.0 with the
fork.

| | upstream | fork |
|---|---|---|
| Decode a chat message frame | 9.9 µs | 3.9 µs |
| Decode a rich message (components, embeds, reply, poll) | 43.7 µs | 18.3 µs |
| Decode an interaction | 25.7 µs | 12.8 µs |
| Decode a GUILD_CREATE (12 channels, members, roles) | 466 µs | 176 µs |
| Decode one text channel | 10.1 µs | 5.2 µs |
| snowflake `UnmarshalJSON` / `MarshalJSON` | 52 / 140 ns | 24 / 26 ns |
| Dispatch an event to 2 listeners, 12 goroutines | one lock | 1.8 ns, no lock (concurrent) |

In a whole bot (gateway JSON through every handler), a chat message went
from 13.8 µs to 5.7 µs and a server join from 497 µs to about 185 µs.

## Checking it

```sh
GOWORK=off go test ./...                  # disgo's tests and the fork's (fork_*_test.go)
cd snowflake && GOWORK=off go test ./...  # snowflake's
sh forkcheck/check.sh                     # every frame, fork against upstream
```

`forkcheck/check.sh` builds the same program twice, against this fork and
against upstream disgo from the Go module cache or proxy. Both decode the 76
frames in `forkcheck/frames.jsonl` (made by `frames.py`), and the script
compares every field of every result, unexported fields included. The frames
cover:

- every channel type, permission overwrite type and component type,
  Components v2 included;
- every interaction type and option type;
- rich messages;
- about twenty other events;
- odd input: key order, capitals, escaped keys, missing or wrong types, and
  broken frames.

It prints `same as upstream disgo <version>` when nothing differs.

`frames.py` leaves out two inputs Discord never sends, because upstream
panics on them: a DM channel in `CHANNEL_CREATE` or in a server's channel
list, and a subcommand group mixed with plain options. The fork returns an
error for both (`fork_decode_test.go`).

## Moving to a new upstream version

1. Merge upstream: `git remote add upstream
   https://github.com/disgoorg/disgo` (once), then `git fetch upstream` and
   `git merge upstream/master` (or a release tag). Note the new version in
   `UPSTREAM`.
2. Conflicts come only where the fork changed upstream's code: keep each
   `Fork:` change listed above, on top of upstream's new code. On GitHub,
   never use "Sync fork" with "Discard commits": it throws the fork away.
3. In the `discord` and `gateway` packages, turn `json.Unmarshal(data, ...)`
   inside `UnmarshalJSON` methods into `unmarshal(data, ...)`, and type
   peeks into `peekType`, the same way as here. Give each `UnmarshalJSON`
   that only unwraps into an inner struct (it reads `data` once) an
   `UnmarshalJSONFrom` twin, as the existing ones are (search for
   "decodes as UnmarshalJSON does").
4. Regenerate the decoders (see "Generated decoders"). The generator
   stops with a message if a type changed in a way it can't decode exactly;
   take that type out of `genTypes`.
5. Run the three checks above. `forkcheck/check.sh` reads the upstream
   version from `UPSTREAM`.
