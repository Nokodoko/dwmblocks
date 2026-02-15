# dwmblocks Configuration

## MANDATORY: Use td for Task Management

You must run td usage --new-session at conversation start (or after /clear) to see current work.
Use td usage -q for subsequent reads.

## The [--] Block (sb-session)

The `sb-session` block is dual-purpose: it shows leader mode when active, or Claude session info (falling back to `[--]`) when not. This makes the `[--]` block a global indicator that works across all dwm builds.

### Leader Mode (priority)
- **State file**: `/tmp/leader_mode` - apps write their mode name here
- **Signal**: `RTMIN+10` - signal dwmblocks after changing state
- Leader mode takes priority over session display

**Enter leader mode:**
```sh
echo "vivaldi" > /tmp/leader_mode && pkill -RTMIN+10 dwmblocks
```

**Exit leader mode:**
```sh
rm -f /tmp/leader_mode && pkill -RTMIN+10 dwmblocks
```

### Leader Colors (in sb-session)
- dwm: blue (#5F87FF)
- wezterm: purple (#AF87FF)
- nvim: green (#87FF5F)
- qutebrowser: orange (#FFAF00)
- vivaldi: red (#EF3939)
- inactive/no session: dim gray (#3A3A3A) showing [--]

### Session Mode (fallback)
When no leader mode is active, sb-session shows:
- Active Claude session name (green) from `/tmp/zellij_claude_sessions.json`
- `[--]` (dim gray) when no session is active

### Vivaldi Leader Key
Alt+V triggers `vivaldi-leader.sh` which:
1. Writes "vivaldi" to `/tmp/leader_mode` and signals dwmblocks (RTMIN+10)
2. Uses `xkeyread` to grab one keypress (3s timeout)
3. Dispatches to the action (e.g., 't' -> tabkill.py)
4. Clears the leader mode file and signals dwmblocks

The `xkeyread` utility is a tiny C program at `~/.local/src/xkeyread/` that grabs the X keyboard and reads a single keypress.

## Future Improvements

### D-Bus Approach
For more robust integration, consider using D-Bus instead of a file-based approach:
- Would allow proper event subscription
- No polling or file I/O needed
- Better for multi-process synchronization
