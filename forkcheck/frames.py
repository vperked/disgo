# Writes frames.jsonl: gateway frames covering every kind of value the fork
# decodes differently (channels, overwrites, components, interactions,
# messages) plus odd inputs. Run: python3 frames.py > frames.jsonl
import json

G = "1000"
TS = "2025-03-01T12:00:00.000000+00:00"
def user(i, name="u", bot=False):
    return {"id": str(i), "username": name, "global_name": name.title(), "avatar": "a_abc", "discriminator": "0", "public_flags": 64, "bot": bot,
            "avatar_decoration_data": {"asset": "x", "sku_id": "5"}, "primary_guild": {"identity_guild_id": G, "identity_enabled": True, "tag": "TAG", "badge": "b"}}
def member(i):
    return {"user": user(i), "roles": ["1001", "1002"], "joined_at": TS, "premium_since": None, "deaf": False, "mute": False, "flags": 2, "pending": False,
            "nick": "nick", "avatar": None, "communication_disabled_until": None, "permissions": "2147483647"}
ow = [{"id": "1001", "type": 0, "allow": "1024", "deny": "2048"}, {"id": "7", "type": 1, "allow": "0", "deny": "8"}, {"id": "8", "type": 7, "allow": "1", "deny": "0"}]
def chan(t, i, **kw):
    c = {"id": str(i), "type": t, "guild_id": G, "name": f"c{i}", "position": i % 7, "permission_overwrites": ow, "parent_id": "50", "nsfw": False, "flags": 0}
    c.update(kw); return c
channels = [
    chan(0, 10, topic="hi", last_message_id="99", rate_limit_per_user=5, last_pin_timestamp=TS, default_auto_archive_duration=1440),
    {"id": "11", "type": 1, "last_message_id": "3", "recipients": [user(7)], "flags": 0},
    chan(2, 12, bitrate=64000, user_limit=5, rtc_region=None, video_quality_mode=1, status="lofi", rate_limit_per_user=0),
    {"id": "13", "type": 3, "name": "group", "icon": None, "owner_id": "7", "recipients": [user(7), user(8)], "last_message_id": None, "application_id": None},
    chan(4, 14),
    chan(5, 15, topic="news"),
    chan(13, 16, bitrate=64000, user_limit=0, rtc_region="us-east", topic="stage"),
    chan(15, 17, topic="forum", available_tags=[{"id": "1", "name": "bug", "moderated": True, "emoji_id": None, "emoji_name": "🐛"}],
         default_reaction_emoji={"emoji_id": None, "emoji_name": "👍"}, default_thread_rate_limit_per_user=3, default_sort_order=0, default_forum_layout=1, template="t"),
    chan(16, 18, available_tags=[], default_reaction_emoji=None, default_sort_order=None),
    {"id": "19", "type": 99, "guild_id": G, "name": "future", "position": 1, "new_thing": {"x": 1}},
]
thread = {"id": "20", "type": 11, "guild_id": G, "parent_id": "10", "owner_id": "7", "name": "thread", "last_message_id": "21", "message_count": 3, "member_count": 2,
          "rate_limit_per_user": 0, "flags": 2, "total_message_sent": 3, "applied_tags": ["1"],
          "thread_metadata": {"archived": False, "auto_archive_duration": 1440, "archive_timestamp": TS, "locked": False, "invitable": True, "create_timestamp": TS},
          "member": {"id": "20", "user_id": "7", "join_timestamp": TS, "flags": 0}}
odd_channels = [
    {"Type": 2, "id": "30", "guild_id": G, "name": "caps"},                 # case-insensitive "type"
    {"id": "31", "guild_id": G, "name": "notype"},                           # no type
    {"\\u0074ype": 4, "id": "32", "name": "escaped"},                        # escaped name
    {"id": "33", "name": "late", "permission_overwrites": [{"type": 1, "id": "9", "allow": "1", "deny": "2"}], "type": 0},  # type last
]
emoji = {"id": "41", "name": "e", "roles": [], "user": user(7), "require_colons": True, "managed": False, "animated": True, "available": True}
def btn(i, style=1, **kw):
    b = {"type": 2, "id": i, "style": style, "label": f"b{i}", "custom_id": f"c:{i}", "disabled": False, "emoji": {"name": "😀"}}; b.update(kw); return b
components = [
    {"type": 1, "id": 1, "components": [btn(2), btn(3, 5, url="https://x.example", custom_id=None), btn(4, 6, sku_id="9", custom_id=None)]},
    {"type": 1, "components": [{"type": 3, "custom_id": "s", "placeholder": "p", "min_values": 1, "max_values": 2, "options": [{"label": "A", "value": "a", "description": "d", "emoji": {"name": "x", "id": "5"}, "default": True}]}]},
    {"type": 1, "components": [{"type": 5, "custom_id": "u", "default_values": [{"id": "7", "type": "user"}]}, {"type": 6, "custom_id": "r"}, {"type": 7, "custom_id": "m"}, {"type": 8, "custom_id": "ch", "channel_types": [0, 5]}]},
    {"type": 9, "id": 10, "components": [{"type": 10, "id": 11, "content": "text"}], "accessory": {"type": 11, "id": 12, "media": {"url": "https://x.example/a.png"}, "description": "d", "spoiler": False}},
    {"type": 9, "components": [{"type": 10, "content": "t"}], "accessory": btn(13)},
    {"type": 17, "id": 20, "accent_color": 255, "spoiler": False, "components": [
        {"type": 10, "content": "in"}, {"type": 14, "divider": True, "spacing": 2},
        {"type": 12, "items": [{"media": {"url": "https://x.example/b.png", "width": 1, "height": 2, "content_type": "image/png"}, "description": None, "spoiler": True}]},
        {"type": 13, "file": {"url": "attachment://f.txt"}, "spoiler": False, "name": "f.txt", "size": 3},
        {"type": 1, "components": [btn(21)]}]},
    {"type": 99, "id": 30, "whatever": [1, 2]},
]
def msg(i, **kw):
    m = {"type": 0, "tts": False, "timestamp": TS, "pinned": False, "mentions": [user(8)], "mention_roles": ["1001"], "mention_everyone": False, "id": str(i), "flags": 0,
         "embeds": [], "edited_timestamp": None, "content": f"m{i}", "components": [], "channel_id": "10", "author": user(7), "attachments": [], "guild_id": G, "member": member(7)}
    m.update(kw); return m
ref = msg(900)
rich = msg(901, type=19, components=components, flags=32768, message_reference={"type": 0, "message_id": "900", "channel_id": "10", "guild_id": G}, referenced_message=ref,
           embeds=[{"type": "rich", "title": "t", "description": "d", "url": "https://x.example", "timestamp": TS, "color": 1, "footer": {"text": "f", "icon_url": "https://x.example/i"},
                    "image": {"url": "https://x.example/i.png", "width": 1, "height": 1}, "author": {"name": "a"}, "fields": [{"name": "n", "value": "v", "inline": True}]}],
           attachments=[{"id": "77", "filename": "a.png", "size": 1, "url": "https://x.example/a", "proxy_url": "https://x.example/p", "width": 1, "height": 1, "content_type": "image/png", "flags": 0}],
           sticker_items=[{"id": "88", "name": "s", "format_type": 1}], reactions=[{"count": 2, "count_details": {"burst": 0, "normal": 2}, "me": True, "me_burst": False, "emoji": {"id": None, "name": "👍"}, "burst_colors": []}],
           poll={"question": {"text": "Q"}, "answers": [{"answer_id": 1, "poll_media": {"text": "y", "emoji": {"name": "✅"}}}], "expiry": TS, "allow_multiselect": True, "layout_type": 1,
                 "results": {"is_finalized": False, "answer_counts": [{"id": 1, "count": 3, "me_voted": True}]}},
           interaction_metadata={"id": "5", "type": 2, "user": user(7), "authorizing_integration_owners": {"0": G}, "name": "cmd"},
           message_snapshots=[{"message": {"type": 0, "content": "fwd", "embeds": [], "attachments": [], "timestamp": TS, "edited_timestamp": None, "flags": 0, "mentions": [], "mention_roles": [], "components": [components[0]]}}],
           thread=thread, call={"participants": ["7"], "ended_timestamp": None}, application_id="5", webhook_id=None, position=4, nonce=123, activity={"type": 1, "party_id": "p"})
def opt(name, t, **kw):
    o = {"name": name, "type": t}; o.update(kw); return o
resolved = {"users": {"7": user(7)}, "members": {"7": {k: v for k, v in member(7).items() if k != "user"}}, "roles": {"1001": {"id": "1001", "name": "r", "color": 1, "colors": {"primary_color": 1}, "hoist": False, "position": 1, "permissions": "8", "managed": False, "mentionable": True, "flags": 0}},
            "channels": {"10": {"id": "10", "type": 0, "name": "c", "permissions": "8", "parent_id": None}}, "attachments": {"77": {"id": "77", "filename": "f", "size": 1, "url": "u", "proxy_url": "p"}},
            "messages": {"900": ref}}
def inter(t, data, **kw):
    i = {"type": t, "id": "60", "application_id": "5", "token": "tok", "version": 1, "guild_id": G, "channel_id": "10", "channel": chan(0, 10), "member": member(7), "locale": "en-US", "guild_locale": "en-US",
         "app_permissions": "8", "entitlements": [], "authorizing_integration_owners": {"0": G, "1": "7"}, "context": 0, "attachment_size_limit": 10485760, "data": data}
    if data is None: del i["data"]
    i.update(kw); return i
interactions = [
    inter(1, None),
    inter(2, {"id": "70", "name": "cmd", "type": 1, "guild_id": G, "resolved": resolved, "options": [
        opt("s", 3, value="str"), opt("i", 4, value=5), opt("b", 5, value=True), opt("u", 6, value="7"), opt("c", 7, value="10"), opt("r", 8, value="1001"), opt("m", 9, value="7"), opt("n", 10, value=1.5), opt("a", 11, value="77")]}),
    inter(2, {"id": "70", "name": "cmd", "type": 1, "options": [opt("grp", 2, options=[opt("sub", 1, options=[opt("x", 3, value="y")])])]}),
    inter(2, {"id": "70", "name": "cmd", "type": 1, "options": [opt("sub", 1, options=[opt("x", 4, value=2)])]}),
    inter(2, {"id": "71", "name": "User", "type": 2, "target_id": "7", "resolved": resolved}),
    inter(2, {"id": "72", "name": "Msg", "type": 3, "target_id": "900", "resolved": resolved}),
    inter(2, {"id": "73", "name": "launch", "type": 4}),
    inter(3, {"custom_id": "c:2", "component_type": 2, "id": 2}, message=msg(902, components=components[:3])),
    inter(3, {"custom_id": "s", "component_type": 3, "values": ["a"]}, message=msg(903)),
    inter(3, {"custom_id": "u", "component_type": 5, "values": ["7"], "resolved": resolved}, message=msg(904)),
    inter(3, {"custom_id": "r", "component_type": 6, "values": ["1001"], "resolved": resolved}, message=msg(904)),
    inter(3, {"custom_id": "m", "component_type": 7, "values": ["7", "1001"], "resolved": resolved}, message=msg(904)),
    inter(3, {"custom_id": "ch", "component_type": 8, "values": ["10"], "resolved": resolved}, message=msg(904)),
    inter(4, {"id": "70", "name": "cmd", "type": 1, "options": [opt("s", 3, value="pa", focused=True), opt("i", 4, value="1")]}),
    inter(5, {"custom_id": "modal", "components": [
        {"type": 1, "components": [{"type": 4, "custom_id": "t", "value": "typed", "id": 1}]},
        {"type": 18, "id": 2, "component": {"type": 4, "custom_id": "t2", "value": "v"}},
        {"type": 18, "id": 3, "component": {"type": 3, "custom_id": "s2", "values": ["a"]}},
        {"type": 10, "id": 4, "content": "shown"}], "resolved": resolved}, message=msg(905)),
    inter(9, {"x": 1}),
    {"type": 2, "id": "61", "application_id": "5", "token": "t", "version": 1, "user": user(7), "channel_id": "11", "channel": channels[1], "context": 1, "locale": "de",
     "authorizing_integration_owners": {"1": "7"}, "data": {"id": "70", "name": "dm", "type": 1}},
]
guild = {"id": G, "name": "g", "icon": None, "owner_id": "7", "region": None, "afk_channel_id": None, "afk_timeout": 300, "verification_level": 1, "default_message_notifications": 1,
         "explicit_content_filter": 2, "roles": [resolved["roles"]["1001"]], "emojis": [emoji], "features": ["COMMUNITY"], "mfa_level": 0, "system_channel_id": "10",
         "system_channel_flags": 0, "rules_channel_id": None, "max_members": 500000, "vanity_url_code": None, "premium_tier": 2, "preferred_locale": "en-US",
         "public_updates_channel_id": None, "nsfw_level": 0, "premium_progress_bar_enabled": False, "stickers": [{"id": "88", "name": "s", "tags": "t", "type": 2, "format_type": 1, "available": True, "guild_id": G}],
         "joined_at": TS, "large": False, "unavailable": False, "member_count": 3, "voice_states": [{"user_id": "7", "channel_id": "12", "session_id": "s", "deaf": False, "mute": False, "self_deaf": False, "self_mute": True, "self_video": False, "suppress": False, "request_to_speak_timestamp": None}],
         "members": [member(7), member(8)], "channels": [c for c in channels if c["type"] not in (1, 3)] + [odd_channels[3]], "threads": [thread],
         "presences": [{"user": {"id": "7"}, "status": "online", "client_status": {"desktop": "online"}, "activities": [{"name": "g", "type": 0, "created_at": 1700000000000, "timestamps": {"start": 1700000000000}}]}],
         "stage_instances": [], "guild_scheduled_events": [{"id": "95", "guild_id": G, "channel_id": "12", "creator_id": "7", "name": "ev", "scheduled_start_time": TS, "privacy_level": 2, "status": 1, "entity_type": 2}],
         "soundboard_sounds": [], "incidents_data": None}
frames = []
def f(t, d, s=1): frames.append({"op": 0, "s": s, "t": t, "d": d})
f("GUILD_CREATE", guild)
for c in channels + odd_channels:
    if c.get("type") not in (1, 3): f("CHANNEL_CREATE", c)  # upstream panics on DMs here
f("CHANNEL_UPDATE", channels[0]); f("CHANNEL_DELETE", channels[7]); f("THREAD_CREATE", dict(thread, newly_created=True)); f("THREAD_UPDATE", thread)
f("THREAD_LIST_SYNC", {"guild_id": G, "channel_ids": ["10"], "threads": [thread], "members": [thread["member"]]})
f("MESSAGE_CREATE", rich); f("MESSAGE_UPDATE", rich); f("MESSAGE_CREATE", msg(906, type=7, member=None, guild_id=None))
for c in components: f("MESSAGE_CREATE", msg(907, components=[c]))
for i in interactions: f("INTERACTION_CREATE", i)
f("READY", {"v": 10, "user": user(5, "bot", True), "guilds": [{"id": G, "unavailable": True}], "session_id": "s", "resume_gateway_url": "wss://x", "shard": [0, 1], "application": {"id": "5", "flags": 0}})
f("GUILD_MEMBER_ADD", dict(member(9), guild_id=G)); f("GUILD_MEMBER_UPDATE", dict(member(9), guild_id=G)); f("GUILD_MEMBER_REMOVE", {"guild_id": G, "user": user(9)})
f("GUILD_ROLE_CREATE", {"guild_id": G, "role": resolved["roles"]["1001"]})
f("PRESENCE_UPDATE", dict(guild["presences"][0], guild_id=G)); f("VOICE_STATE_UPDATE", dict(guild["voice_states"][0], guild_id=G, member=member(7)))
f("MESSAGE_REACTION_ADD", {"user_id": "7", "type": 0, "message_id": "5", "message_author_id": "6", "member": member(7), "emoji": emoji, "channel_id": "10", "burst": False, "guild_id": G, "burst_colors": []})
f("MESSAGE_DELETE_BULK", {"ids": ["1", "2"], "channel_id": "10", "guild_id": G}); f("TYPING_START", {"channel_id": "10", "guild_id": G, "user_id": "7", "timestamp": 1700000000, "member": member(7)})
f("AUTO_MODERATION_ACTION_EXECUTION", {"guild_id": G, "action": {"type": 1, "metadata": {"custom_message": "no"}}, "rule_id": "3", "rule_trigger_type": 1, "user_id": "7", "channel_id": "10", "message_id": "4", "content": "bad", "matched_keyword": "bad", "matched_content": "bad"})
f("GUILD_AUDIT_LOG_ENTRY_CREATE", {"guild_id": G, "id": "2", "user_id": "7", "target_id": "10", "action_type": 11, "changes": [{"key": "name", "old_value": "a", "new_value": "b"}, {"key": "permission_overwrites", "new_value": ow}]})
f("INVITE_CREATE", {"channel_id": "10", "code": "abc", "created_at": TS, "guild_id": G, "inviter": user(7), "max_age": 0, "max_uses": 0, "temporary": False, "uses": 0})
f("WEBHOOKS_UPDATE", {"guild_id": G, "channel_id": "10"}); f("GUILD_EMOJIS_UPDATE", {"guild_id": G, "emojis": [emoji]})
f("STAGE_INSTANCE_CREATE", {"id": "1", "guild_id": G, "channel_id": "16", "topic": "t", "privacy_level": 2})
f("ENTITLEMENT_CREATE", {"id": "1", "sku_id": "2", "application_id": "5", "user_id": "7", "type": 8, "deleted": False, "starts_at": None, "ends_at": None})
# Added upstream after v0.20.0: actor, audio embeds, flags_new on partial
# applications, poll vote and rate limit events, misplaced components skipped.
f("MESSAGE_CREATE", msg(908, type=7, actor=user(8), embeds=[{"type": "audio", "url": "https://x.example/a.mp3",
  "audio": {"url": "https://x.example/a.mp3", "proxy_url": "https://p.example/a.mp3", "content_type": "audio/mpeg", "description": "song"}}]))
f("MESSAGE_CREATE", msg(909, components=[{"type": 1, "components": [{"type": 10, "content": "x"}]},
  {"type": 9, "components": [{"type": 1, "components": []}], "accessory": {"type": 10, "content": "y"}},
  {"type": 17, "components": [{"type": 18, "label": "l", "component": {"type": 1, "components": []}}]}]))
f("READY", {"v": 10, "user": user(5, "bot", True), "guilds": [], "session_id": "s", "resume_gateway_url": "wss://x", "shard": [0, 1],
  "application": {"id": "5", "flags": 8388608, "flags_new": "8796101410816"}})
f("MESSAGE_POLL_VOTE_ADD", {"user_id": "7", "channel_id": "10", "message_id": "4", "guild_id": G, "answer_id": 1})
f("MESSAGE_POLL_VOTE_REMOVE", {"user_id": "7", "channel_id": "10", "message_id": "4", "guild_id": G, "answer_id": 2})
f("RATE_LIMITED", {"opcode": 8, "retry_after": 2.5, "meta": {"guild_id": G, "nonce": "n"}})
f("RATE_LIMITED", {"opcode": 99, "retry_after": 1, "meta": {"x": [1]}})
f("GUILD_SCHEDULED_EVENT_CREATE", guild["guild_scheduled_events"][0]); f("SOMETHING_NEW", {"a": [1]}); f("RESUMED", None)
for fr in frames: print(json.dumps(fr, ensure_ascii=False))
# Odd frames, written by hand.
print('{"t":"MESSAGE_DELETE","s":12,"op":0,"d":{"id":"5","channel_id":"4","guild_id":"3"}}')
print('{"d":{"id":"5","channel_id":"4"},"t":"MESSAGE_DELETE","s":12,"op":0}')
print('{"OP":0,"t":"MESSAGE_DELETE","d":{"id":"5","channel_id":"4"}}')
print('{"op":10,"d":{"heartbeat_interval":41250}}')
print('{"op":11}')
print('{"op":9,"d":true}')
print('{"op":0,"t":"MESSAGE_DELETE","d":{"id":5,"channel_id":"4"}}')
print('{"op":0,"t":"CHANNEL_CREATE","d":{"type":"zero","id":"1"}}')
print('{"op":0,"t":"CHANNEL_CREATE","d":{"type":0,"id":"1","position":"high"}}')
print('{"op":0,"t":"INTERACTION_CREATE","d":{"type":3,"id":"1","data":{"component_type":"x"}}}')
print('[1,2]')
