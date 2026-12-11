<div align="center">

<img src="docs/images/logo.svg" width="88" alt="">

# baton

**Keep Claude Code going across your own Claude accounts.**<br>
When the account in use hits its usage limit, baton continues the *same conversation*
on your next signed-in account. You don't need to copy anything or explain it again.

[![Release](https://img.shields.io/badge/release-v0.9.0-2b4c7e)](../../releases/latest)
![Windows 10 | 11](https://img.shields.io/badge/Windows-10%20%7C%2011-0078D6)
![x64 | arm64](https://img.shields.io/badge/arch-x64%20%7C%20arm64-555)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
[![License: MIT](https://img.shields.io/badge/license-MIT-3fa66b)](LICENSE)

**English** · [한국어](README.ko.md)

[Download](../../releases/latest) ·
[Getting started](#getting-started) ·
[Bring in a conversation](#bring-in-a-conversation-from-the-desktop-app) ·
[Show in the desktop app](#show-a-session-in-the-claude-desktop-app) ·
[Delete a conversation](#delete-a-conversation) ·
[Desktop app sign-in](#switch-the-desktop-apps-sign-in-unofficial) ·
[The office](#the-office) ·
[How it works](#how-it-works) ·
[Command line](#command-line) ·
[Things to know](#things-to-know)

<br>

<img src="docs/images/how-it-works.svg" width="860" alt="A Claude Code session hits the usage limit on the account personal; baton continues the same conversation on the account work">

</div>

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/sessions-dark.png">
  <img src="docs/images/sessions-light.png" alt="The baton window: two running sessions, recent sessions and the accounts they ran on">
</picture>

## Why baton

- 🔁 **Same conversation, next account.** baton stops Claude Code cleanly at the limit and
  starts it again on the next account with the whole conversation. The prompt that hit
  the limit is not lost. A switch takes about 5–10 seconds.
- 🔐 **Sign in once per account.** Each account signs in once (two-factor authentication
  included) and stays signed in. Claude Code itself signs in and refreshes each account,
  and baton never reads their credentials.
- 🖥️ **Made for Claude desktop app users.** baton uses the Claude Code that comes with the
  desktop app, so there is nothing else to install. It has a window in English and Korean.
- 📥 **Bring in conversations you already have.** Pick a session from the desktop app's
  Code tab, a terminal or VS Code and continue it under baton.
- 🗂️ **Show any conversation in the desktop app.** Choose, for any conversation on this PC
  (from baton, the desktop app, a terminal or VS Code), which accounts' Claude desktop app lists
  it in its Code tab, and go on with it there too. Or list every conversation in every account.
- 🗑️ **Delete conversations you no longer need.** A conversation and what Claude Code saved
  with it go to the Recycle Bin, from baton, the desktop app's lists and Claude Code's resume
  list alike. Nothing is deleted for good.
- 🔀 **Switch the desktop app between your accounts (optional).** baton can keep each of your
  accounts' sign-in to the Claude desktop app and put back the one you choose, so switching the
  app needs no email code. It is unofficial and off unless you turn it on.
- 📊 **See each account's limits.** The Accounts tab shows how much of the 5-hour and
  weekly limits each account has used and when they reset, also what the desktop app or
  claude.ai used, and every session shows its account and usage under the prompt
  (`baton · work · 5h 34% · week 12%`).
- 👀 **See what each session is doing.** The Sessions tab shows whether Claude is working,
  waiting for you or needs an answer in the session window, plus the model, how full the
  context is and the files changed in the folder (with a list of them, like the desktop app's
  changes panel).
- 🔔 **Know when a session needs you.** A Windows notification says when a session switched
  accounts, every account is limited, it needs your answer in its window or a long response is
  done; clicking it brings up that session's window, as *Show window* in the Sessions tab does.
  While Claude works, the PC does not go to sleep by itself.
- ♻️ **Pick up after a restart.** When Windows restarts or a session is cut off, the Sessions
  tab offers to reopen it as it was; a session that was working carries on with its task.
- 📱 **Remote Control.** Turn it on when you start a session to see and continue it from the
  Claude app on your phone or from claude.ai/code. It comes back on by itself after a switch.
- 🎛️ **You decide when it switches.** baton can ask before every switch, switch on its own,
  or switch only when you tell it to. You can also move a session to another account at
  any time.
- 🧭 **Keep a folder on its account.** A folder rule keeps the sessions in a folder (and the
  folders under it) on the accounts you choose, so a company repository can stay on the
  company account.
- 🏢 **An office to watch Claude work (just for fun).** Turn it on in Settings, and the Office
  tab shows every Claude Code conversation on your PC as people at work in an isometric office:
  Claude reads in the library, edits in the dev room, runs commands in the server room and comes
  to your desk with a question, and subagents arrive by elevator. Each project is a floor. Pop it
  out onto another screen if you like.
- ⌨️ **Command line included.** `baton.exe` has the same features for terminals and
  scripts.
- ⬆️ **Updates in one click.** baton tells you when a new release is out and installs it
  from GitHub after checking its checksum.

> [!IMPORTANT]
> Use only accounts you personally own. Anthropic's terms and Usage Policy also forbid
> using several accounts to get around its limits. Continuing past a usage limit on
> another account may count as exactly that, and accounts can be suspended without
> notice. See [Things to know](#things-to-know) before you turn switching on.

## Getting started

For Claude desktop app users on Windows 10/11.

1. **Download** `baton_<version>_windows_amd64.zip` from [Releases](../../releases/latest)
   and **unzip** it (right-click → *Extract All*). ARM laptops (Snapdragon and similar)
   use `…_arm64.zip`.
2. **Open `baton-app.exe`.** Windows may show *"Windows protected your PC"* the first time,
   because the program is not signed. Choose *More info → Run anyway*.
3. **Read the notice** and choose how baton switches accounts. *Ask before switching* is
   recommended.
4. **Add your accounts.** Each one signs in once in your browser. From the second account
   on, your browser may still be signed in to the first one, so keep *My browser is already
   signed in to another Claude account* checked (it is, once an account is signed in): the
   sign-in page then opens in an InPrivate window, and your normal browser sign-in stays as
   it is.
5. **Start a session.** Choose a project folder. Claude Code opens in its own window, and
   you work there as usual. You can close the baton window; sessions keep running.
6. *Optional:* **Help → Install to the Start menu** adds baton to the Start menu, and a
   taskbar pin keeps working after updates.

The Claude desktop app's own sign-in does not change unless you switch it yourself (see
[Switch the desktop app's sign-in](#switch-the-desktop-apps-sign-in-unofficial)). baton's
accounts are signed in separately from the app.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/accounts-dark.png">
  <img src="docs/images/accounts-light.png" alt="The Accounts tab: three accounts, one of them limited until the evening">
</picture>

## Bring in a conversation from the desktop app

**Bring in a conversation** lists your Claude Code conversations from every folder,
newest first. It covers sessions from the Claude desktop app (under the names the app
gave them), from a terminal or VS Code, and the ones stored on baton's accounts. Choose
one, then choose the account to start on. The conversation continues in its own folder.

<p align="center"><img src="docs/images/import.gif" width="860" alt="Bringing in a desktop-app session: search, pick it, continue it in a copy on an account"></p>

- **Not open anywhere:** the conversation itself continues under baton.
- **Still open in the desktop app or a terminal:** baton continues it in a **copy** by itself
  and says where the original is open. Two places writing to one conversation would split it,
  so baton never does that. The copy is a new conversation that carries everything said so
  far; the original stays as it is, and from then on the two go separate ways. To go on with
  the same conversation instead, quit it on the other side first (quit the desktop app
  completely, from its tray icon too: closing its window does not close the conversation; or
  end Claude Code in that terminal), then choose *Check again*.
- **Already running in baton:** starting it again does not open a second session; it brings
  that session's window to the front.
- **Its folder is gone:** baton shows that, because it can only continue a conversation
  in its own folder.

A conversation brought in without a copy is the same conversation on both sides: baton and
the desktop app read and write the same file, and whichever side opens it next continues from
everything said on the other. Claude Code does not notice when it is open in two places at
once, but baton does. If the desktop app, a terminal or another baton session opens a
conversation that baton is running, baton moves its session to a copy on the same account:
right away if Claude is idle, otherwise as soon as Claude finishes its current response (or
you answer the question it is waiting on). A notification and the session's row say so, and
the other side goes on in the original. The copy keeps the session's permission mode. The
same goes for a switch to another account and for reopening a session that was cut off: if
the conversation is open elsewhere by then, it continues in a copy.

What baton cannot prevent: a turn already under way in baton when the other side opens the
conversation (a response, or a question waiting for your answer) still goes into the original,
because baton never cuts it short. If you type on the other side before it is done, or in both
places before baton has noticed (it looks every few seconds), the conversation branches there.
Nothing is deleted, and baton's copy keeps everything said on its side.

From the command line:

```bash
baton sessions
```

```bash
baton resume 2cd067ab-193c-4e56-baa2-0b34dc203160
```

It continues in a copy by itself when the conversation is open elsewhere; add `--copy` to
leave the original as it is anyway.

## Show a session in the Claude desktop app

Click **Choose desktop app accounts** on a running session (under *Details*), in *Recent sessions*, or on
any conversation in *All conversations on this PC* (on the Sessions tab: every conversation from
baton, the desktop app, a terminal or VS Code, none of which needs opening in baton first), tick
the accounts whose Claude desktop app should list the session in its Code tab, and choose
**Apply**. Accounts you leave unticked do not list it. The account the desktop app is signed in
to is offered too, even when it is not one of baton's. Nothing is uploaded: the desktop app
opens the same conversation on this PC, so what is said on either side shows on the other. A
session can be shown once it has its first message.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/desktop-dark.png">
  <img src="docs/images/desktop-light.png" alt="The Show in the Claude desktop app dialog: personal, signed in to the desktop app now, and work are ticked; side is not used in the desktop app yet">
</picture>

- **When it shows.** For the account the desktop app is signed in to, it shows the next time
  the app starts: if the app is open now, quit it completely (also from its tray icon) and open
  it again. Your other accounts show it when you switch to them in the app. Taking a session off
  works the same way; for the account the app is signed in to, keep baton's window open until
  you have quit the app, so baton can take the entry off as the app closes.
- **One row per session in *All conversations on this PC*.** A desktop app session goes on in
  a new conversation file now and then (when its context ran out and it goes on from a summary,
  for one), and the app shows it once. baton folds a session's earlier conversations and their
  copies under its newest one the same way, so the same name does not fill the list; **Show N
  earlier parts and copies** opens them, and each can still be continued, shown or deleted on
  its own. Only what the desktop app's lists and the conversations themselves say joins them,
  never a name.
- **The choice follows the session.** After `/clear`, or when baton goes on in a copy by
  itself, the desktop app lists what the session is on now. A copy you ask for (in the window,
  or `baton resume --copy`) starts with no accounts ticked.
- **Opening it in the desktop app while baton runs it** makes baton go on in a copy, so the two
  never write over each other. The desktop app keeps the original; baton's copy shows next to
  it as "*name* (baton)".
- **Once you go on with it in the desktop app** on an account, that account's entry belongs to
  the desktop app: baton shows it ticked and locked, and you hide it by archiving it in the app.
- **To hide it, untick it in baton** rather than deleting it in the desktop app: a delete there
  can let the conversation file be cleaned up later. If you did delete it there, baton leaves it
  deleted until you tick it again.
- **A conversation made in the desktop app** stays listed for the account that made it; archive
  it in the app to hide it. When you go on in the desktop app with a conversation made in
  another account or a terminal through the app's own resume, the app puts it in that account's
  list too, and it stays there the same way (baton says it was brought in there). baton never
  changes or removes the app's own entries.
- **Some accounts cannot be chosen:** those that sign in with an API key, a cloud provider, a
  gateway or a long-lived token. The desktop app has no list for them, or baton cannot tell
  which Claude account a token is. An account baton has not checked since this version can be
  chosen once you press *Check sign-ins* on the Accounts tab (or run `baton doctor`).
- **Going on with it in the desktop app** uses the limits of the account the app is signed in to.
- **The session's row says where it shows** ("Desktop: personal, work"), and so does its row in
  *All conversations on this PC*, where you can take it off again later. A session you showed in
  the desktop app also stays in *Recent sessions*.

### Every conversation in every account (optional)

Turn on **Settings → Show every conversation in every account of the desktop app** (or run
`baton config desktop_show_all true`), and baton lists every conversation on this PC in the Code
tab of every account: baton's accounts and every account the desktop app has been signed in to.
Whichever account the app is signed in to, the same conversations show.

- **New conversations** are listed while baton's window is open, within half a minute.
- **It never goes against you.** An account where you unticked a conversation in baton, or
  deleted it in the desktop app, stays without it. The desktop app's own entries stay as they
  are, so a conversation the app lists already is not listed there twice.
- **What is left out:** a conversation whose folder is gone (it could not go on there), and the
  earlier part of a session that went on after `/clear` (the session itself is listed).
- **Turning it off** takes off what it listed. What you ticked yourself stays.
- **For the account the desktop app is signed in to**, the change shows after you quit the app
  completely (also from its tray icon) and open it again, as for one conversation.
- **Deleting a conversation while the desktop app runs** waits until you quit the app: every
  conversation is listed for the account it is signed in to, and the running app would write the
  entry back.

From the command line (account names, comma-separated; with neither option it only lists):

```bash
baton desktop 2cd067ab-193c-4e56-baa2-0b34dc203160 --show personal,work
```

## Delete a conversation

Choose **Delete conversation** on a row of *Recent sessions* or *All conversations on this PC*,
or pick a conversation in **Bring in a conversation** and choose **Delete conversation** there. baton first shows what would go:
the conversation, what Claude Code saved with it (its subagents, saved tool outputs and `/rewind`
checkpoints), baton's records of its sessions, and the desktop app's lists it is taken off.
**Move to Recycle Bin** moves all of it to the Windows Recycle Bin, where you can restore it.
It then disappears from baton, from Claude Code's resume list and from the office.

- **Nothing is deleted for good.** If the Recycle Bin cannot take something (a drive without
  one, a path too long for it, a file another program is using), baton deletes nothing and says
  why. If it stops halfway, it says what is left, and deleting again takes the rest. A
  conversation whose file is in a folder reached through a link or junction, or also has a name
  outside Claude Code's folders, is left as it is.
- **A conversation that went on apart in two places** (in baton and in the desktop app, once
  their shared file became two) has several files by its name. The dialog lists them, where
  each is kept and when it last changed, and all of them go.
- **What stays:** your project files, the folder's memory, Claude Code's prompt history,
  plans, and your other conversations. A copy baton made of a conversation is a conversation of
  its own and stays too; it keeps everything said, but large tool outputs saved with the
  deleted one no longer open from it (the dialog says when that is the case).
- **It must not be open anywhere.** A baton session running it (end it first, and close its
  window if it is still open), Claude Code in a terminal or an IDE, or the desktop app (quit it
  completely, also from its tray icon) keeps it from going; *Check again* looks once more.
- **The desktop app's own sessions are deleted in the desktop app.** If the desktop app lists a
  conversation as a session of its own (made there, or one you went on with there), delete it in
  the app; baton can then delete what the app left behind. Entries baton put in the desktop app
  are taken off with the conversation.

From the command line (`--dry-run` only shows what would go):

```bash
baton sessions delete 2cd067ab-193c-4e56-baa2-0b34dc203160
```

## Switch the desktop app's sign-in (unofficial)

The Claude desktop app is signed in to one account at a time, and signing in to another asks for
an email code every time. baton can keep each of your accounts' sign-in to the desktop app on
this PC and put back the one you choose while the app is quit, so you switch without a code. If
the app runs, baton quits it for the switch and opens it again, once nothing in it is working.

> [!IMPORTANT]
> This is not an Anthropic feature, and no Anthropic source says it is allowed. Anthropic may
> treat switching accounts, especially after a usage limit, as getting around its limits, and can
> suspend accounts. It can stop working with any update of the desktop app. It is off unless you
> turn it on, and the risk to your accounts is yours. Use only accounts you personally own.

1. Turn on **Settings → Switch the Claude desktop app between your accounts (unofficial)**, read
   the notice and tick that you accept it (or run `baton config desktop_logins true`). The
   Accounts tab then has a **Claude desktop app sign-in** card.
2. **Add an account to the desktop app** keeps the app's sign-in and empties it on this PC only.
   Sign in to your other account in the app (one email code).
3. From then on, **Switch to this account** on a row of the card switches it.
   If the app runs, baton asks first, then quits it, switches it and opens it again. With *Open
   the desktop app afterwards* ticked, baton also opens an app that was quit.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/desktop-logins-dark.png">
  <img src="docs/images/desktop-logins-light.png" alt="The Claude desktop app sign-in card on the Accounts tab: the desktop app is signed in to work now (not kept yet), and personal's sign-in was kept just now, so it can be switched to">
</picture>

- **One sign-in covers every organization of the account.** The desktop app switches between
  them without signing in again, so baton keeps one sign-in per account. The card lists each
  organization with its usage, and marks the one the app is on.
- **Never use the desktop app's Log out to change accounts.** Log out ends that sign-in on
  Claude's servers too, so baton's copy of it stops working (signing in again needs an email
  code). Use *Add an account to the desktop app* instead, and Log out only of an account you want
  to stop using.
- **Only when you ask, never while the app is working.** baton never switches the desktop app on
  its own, and never because of a usage limit. The switch itself happens with the app fully quit:
  if it runs, baton quits it first, the way Windows asks a program to quit before an update
  (`--quit` on the command line). It does not quit it while, in one of the Claude Code sessions
  the app runs, Claude is working or waiting for your answer, or something runs in the background
  (a command, an agent, a workflow, a `/loop` or a scheduled job); it names those sessions
  instead, and changes nothing. If the app does not quit within a minute (it may be asking you
  something), baton changes nothing either.
- **What baton moves:** the app's cookies, its site storage and six entries of its settings file
  (two of them encrypted tokens), as they are. baton never decrypts them and never sends them
  anywhere; the cookies and tokens stay encrypted as the app keeps them, usable only from your
  Windows account on this PC. The site storage is not encrypted (the app does not encrypt it
  either), and some of the app's own preferences kept there follow the account. They are kept in
  `%LOCALAPPDATA%\baton\desktop-logins`. Everything else of the app (its Code tab's lists, its
  other settings) stays as it is.
- **Either install of the desktop app.** It works with the app that keeps its data in
  `%LOCALAPPDATA%\Claude-Data` and with the app from the older installer (its data in
  `%APPDATA%\Claude`).
- **The desktop app uses the limits of the account it is signed in to.** Switching it does not
  change baton's accounts or sessions.
- **If a switch is cut off** (a crash, a power cut), baton shows *Put it back* until you do: quit
  the desktop app completely, then choose it (or run `baton desktop login recover`). If the app
  was used since, baton will not put it back over that sign-in when it cannot keep it: choose
  *Leave it as it is* (or `baton desktop login recover --leave-as-is`), and the app stays on the
  account it is on.
- **Turning it off, or uninstalling baton, deletes every sign-in baton kept.** The desktop app
  stays signed in to the account it is on. This signs nothing out on Claude's servers: to end a
  sign-in too, switch the app to it, use Log out there, then *Forget* it in baton.

From the command line (`--open` opens the desktop app afterwards; `--quit` quits a running app
first, when nothing in it is working, and opens it again):

```bash
baton desktop login
```

```bash
baton desktop login add
```

```bash
baton desktop login use work --quit
```

## The office

Turn on **Settings → Show the office (just for fun)**, or run `baton config office true`, and
the window gets an **Office** tab. The floor guide on the left lists each project as a floor
of the building. On the right are the session, the todo list from the meeting room's
whiteboard, and who is in the office doing what. Below, Claude runs the tests in the server
room while an Explore subagent searches the library and a Plan subagent reads up in the
search room. *Pop out* opens the office in a window of its own.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/office-dark.png">
  <img src="docs/images/office-light.png" alt="The Office tab: Claude runs the tests in the server room, an Explore subagent searches the library and a Plan subagent reads the web in the search room">
</picture>

- **Floors.** Each project folder is one floor, and every conversation from that folder is on
  it, whichever account, the desktop app or a terminal ran it. A floor keeps its number. When
  every conversation of a project has been deleted from every Claude Code folder baton knows,
  its number goes to the next new project; a project whose conversations are only old keeps
  its floor, and a floor in the building never moves.
- **Clock out.** *Clock out* over the office sends you home: you wave and leave by the
  elevator. Claude does not go home with you: it finishes what it is doing, then rests in the
  lounge, and once nobody on the floor has work left the devices and the lights go off, all but
  the servers, the lounge and the windows. Work coming in puts the lights on again while it
  lasts. *Clock in* brings you back to your desk and the lights on. baton remembers it, in every
  window, across restarts.
- **Side columns.** Drag the splitter beside the floor guide or the panel to resize it,
  double-click it to reset it, or use the keyboard on it (←/→, Shift for bigger steps,
  Home/End, Enter to fold or unfold). baton remembers the widths, for the tab and the pop-out
  window separately. When there is no room for both, the column you sized last keeps its
  width. In a narrower window the panel (then the floor guide too) opens over the office from
  a button at its top instead (Esc closes it). The page never scrolls.
- **What the office shows.** Untick a session, or a whole floor, in the floor guide to hide it
  here; the session itself is not touched, and *Follow the latest session* skips it. A new
  session shows unless its whole floor is hidden. *Show N hidden* lists what you hid, and
  *Show everything again* brings it all back.
- **Your own characters.** **Settings → Office characters → Edit** opens a window with a box for
  each pose of you, Claude and the subagents (also Claude on one baton account: *+ Claude on one
  account*). Drop a picture on a box or click it to pick one: several pictures are a
  moving pose's frames, in their names' order, and a moving GIF or WebP brings its own frames.
  The boxes are *Still*, *Walk*, *Work* (typing, at the whiteboard), *Read*, *Think*, *Talk* (also
  asking, and calling a subagent) and *Wave* (leaving), each standing or sitting, from the front
  or from behind. A box without a picture shows, faintly, what the office draws in its place:
  baton's own person until you add pictures, then your nearest pose. **↔** turns a pose to face the other way, **×** removes it, and *Back to the drawn
  one* puts the character back as baton draws it; what is replaced goes to the Recycle Bin.
- **Subagents.** The window's *All subagents* row is the subagents' characters: **+** makes
  another, and each subagent that comes is one of them, in turn, keeping it while it is there
  (three of them and four subagents: each once, and one of them again). *+ For one kind* gives
  one kind its own row (Explore, Plan, general-purpose, Workflow for a workflow's agents, or
  any kind by name): its subagents are one of those instead.
- **Sprite sheets.** *Sprite sheet* in the same window reads one picture of many frames: baton
  guesses its grid from the gaps between the figures (− and + change it), leaves the empty cells
  out (a click on a cell leaves it out or puts it back), and you pick each row's pose. *Import*
  cuts the cells into frames, mirrored first if you tick *Flip*.
- **Examples.** *Examples* in the same window opens `characters\examples`: baton's own people
  (you, Claude, a subagent) as pictures, each as a folder of poses (`me\stand.png`,
  `me\walk-1.png` … `walk-8.png`, 78 pictures of 80 × 128 px) and as a sprite sheet
  (`me-sheet.png`, a row a pose). Copy a folder one level up to see it in the office, or bring a
  sheet in with *Sprite sheet*: its rows' poses fill in by themselves. The office does not use the
  `examples` folder; its `README.txt` lists every name.
- **Any picture will do.** PNG, WebP, GIF or JPG of any size: baton trims it, clears a plain
  background (a JPG's white, a sheet's magenta) and draws it as tall as the other people, keeping
  small pixel art crisp. A picture facing right looks best; it is mirrored when the person faces
  left. Frames of one size (one canvas, as a sheet's cells) keep where they were drawn, so the
  character does not jump between poses; the standing one sets the size. Changes show in the
  office within a few seconds.
- **The folder.** The pictures are kept in the `characters` folder in baton's data folder
  (`%LOCALAPPDATA%\baton\characters`; *Open folder* opens it), and you can put them there yourself:
  `me.png`, `claude.png`, `agent.png`, `claude-<account>.png` or `agent-<type>.png` for one
  picture (`-back` at the end: from behind), or a folder of poses such as `claude\stand.png`,
  `claude\walk-1.png` … `walk-4.png`, `claude\back-sit-work.png`. A subagent's other looks are
  `agent~2`, `agent-<type>~3` and so on (up to `~99`). Settings lists a file it does
  not use, with why.

## How it works

```mermaid
sequenceDiagram
    autonumber
    participant CC1 as Claude Code<br/>(account "personal")
    participant B as baton
    participant CC2 as Claude Code<br/>(account "work")
    CC1->>B: StopFailure hook: usage limit
    B->>B: wait until Claude Code is idle
    B->>CC1: Ctrl+Break (Claude Code saves and exits)
    B->>CC2: claude -r "transcript.jsonl" "continue prompt"
    CC2-->>CC2: the same session continues with the whole conversation
```

- **One profile per account.** Each account is its own Claude Code profile
  (`CLAUDE_CONFIG_DIR`). Claude Code signs it in and refreshes it, so baton never reads or
  sends its credentials.
- **The real Claude Code.** `baton run` starts the interactive `claude.exe` in your
  console with a settings file that adds hooks. When a turn ends on a usage limit, the
  `StopFailure` hook tells baton.
- **A clean switch.** baton waits until Claude Code is idle and stops it with Ctrl+Break,
  so Claude saves the transcript and exits normally. Then baton starts it on the next
  account with `claude -r "<transcript>" "<continue prompt>"`. The session id and
  transcript file stay the same. The new account receives the whole conversation,
  including the prompt that hit the limit.
- **The window.** `baton-app.exe` shows a small local page in a WebView2 window of its
  own. WebView2 ships with Windows 11 and almost every Windows 10; without it, the page
  opens in your default browser. The window runs `baton.exe` for sign-ins, sessions and
  account changes, so the window and the command line follow the same rules. The page is
  served on 127.0.0.1 to that window only. A one-time code in the window's address is
  exchanged for a token that every request carries in a header (no cookies), and every
  request must come from the page's own origin.

## Install

The release zip contains `baton-app.exe` (the window), `baton.exe` (the command line; keep
both in the same folder), the READMEs and the licenses. You can check a download against
`checksums.txt`:

```bash
Get-FileHash baton_0.9.0_windows_amd64.zip -Algorithm SHA256
```

**Help → Install to the Start menu** in the window copies baton to
`%LOCALAPPDATA%\Programs\baton`. To use the command line from anywhere, put that folder
(or the unzipped one) on your `PATH`.

**Updating.** **Help → Update baton** asks GitHub for the newest release and shows what
changed; while the window is open it also looks every few hours and shows a banner when one
is out. *Update to …* downloads the release, checks it against the release's
`checksums.txt`, installs it to the Start menu and opens the new window. End running sessions
and close the windows baton opened first. From the command line:

```bash
baton update
```

**Claude Code.** baton uses the newest Claude Code on your PC that works with it (2.1.268 or
newer). That is the Claude Code CLI wherever it is installed (native installer, WinGet, Scoop,
npm or `PATH`), or the copy that comes with the Claude desktop app, which appears after you
open the app's Code tab once. *Settings → Advanced → Claude Code to use* lists every copy
found, with its version and, for any that cannot be used, why. There you choose Automatic, the
desktop app's (it follows the app's updates), one copy, or a path to `claude.exe`. If the one
you chose cannot be used for now, baton uses another, says so, and goes back to yours when it
can be used again; a desktop app version you chose that the app removes when it updates is
simply followed by the app's newer copy. If baton says the Claude Code CLI is too old,
*Update the CLI* runs its own `claude update` (a copy installed with WinGet, Scoop or npm is
updated with that package manager, and baton gives the command). If you also have the Claude
desktop app, opening its Code tab once is enough: baton then uses the app's own copy.
`baton config allow_desktop_bundle false` keeps Automatic from using the desktop app's copy.
To install the CLI:

```bash
powershell -c "irm https://claude.ai/install.ps1 | iex"
```

<details>
<summary><b>Build from source</b> (Go 1.27+)</summary>

```bash
go build -trimpath -o bin/baton.exe ./cmd/baton
```

```bash
go build -trimpath -ldflags "-H windowsgui -X main.guiBuild=1" -o bin/baton-app.exe ./cmd/baton
```

For a release, write its notes in `docs/releases/v<version>.md` first, then run the command below. It builds the zips (x64 and arm64) and `checksums.txt`, plus `RELEASE_NOTES.md`, the notes with the checksums for the release page. `dist\` then holds only those:

```bash
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.9.0
```

`go run ./tools/winres -version <v>` regenerates the icon, manifest and version resources.

</details>

## Command line

```bash
baton add personal        # opens Claude's sign-in for this account
baton add work --private  # each further account, in an InPrivate window
baton list
baton run                 # start Claude Code under baton
```

```text
> baton run
  ... you work in Claude Code as usual ...
  ... the account hits its limit ...
baton: usage limit on "personal" (resets 15:00) -> continuing on "work"
  ... the same session continues on "work", with the whole conversation ...
```

On the first `baton run` you choose a switch mode: `auto` (switch without asking),
`confirm` (ask before each switch) or `off` (switch only with `baton switch`).

Pass Claude Code options, and a first prompt, after `--`. Use `--account` to choose the
account:

```bash
baton run -- --model opus --permission-mode plan
```

```bash
baton run --account work -- -r "C:\path\to\session.jsonl"
```

Options you pass are kept on every switch, except the start-only ones: the session to open
(`-r`, `-c`, `--session-id`, `--fork-session`) and `--file`.

The permission mode follows the session. After a switch, baton starts the next account in
the mode the session was last in; Claude Code alone would fall back to the account's
default. Suppose you started with `--dangerously-skip-permissions` and accepted Claude
Code's warning once on any account. baton then carries that acceptance to the next account,
so the session does not stop on the warning. If you left bypass mode meanwhile (Shift+Tab),
the next account starts in the mode you were in, with bypass still available.

Put your prompt before options that take several values, such as `--add-dir a b`, because
Claude Code reads every word that follows as one of their values.

| Command | What it does |
|---|---|
| `baton gui` | open the window (the same as opening `baton-app.exe`) |
| `baton add <name> [--email <address>] [--priority N] [--private]` | create an account profile and sign in with Claude's own login (`--email` fills in the sign-in page; `--private` opens it in an InPrivate window, for when your browser is signed in to another Claude account) |
| `baton login <name> [--email <address>] [--private]` | sign an account in again, for example when `baton list` shows `needs_login`; refuses while a session runs on it |
| `baton list` | show accounts, their plan, status (`ok`, `limited until …`, `needs_login`, `blocked`) and last known usage |
| `baton enable` / `disable <name>` | include or skip an account (`enable` also clears a `blocked` mark) |
| `baton remove <name>` | log out and delete the profile; its conversations are moved to your own Claude Code first |
| `baton run [--account <name>] [-- <claude args>]` | start a supervised session |
| `baton run --restore <run>` | reopen a session that was cut off (`baton status` lists them); in a copy if its conversation is open elsewhere by now |
| `baton sessions [--max N]` | list your conversations in every folder, the desktop app's included |
| `baton resume <id> [--account <name>] [--copy]` | continue one of them in its folder: in a copy when it is open elsewhere, and one already running in baton brings that session's window to the front instead (`--copy` always leaves the original as it is) |
| `baton sessions delete <id> [--dry-run] [--yes]` | move a conversation, and what Claude Code saved with it, to the Recycle Bin (`--dry-run` only shows what would go) |
| `baton desktop <id> [--show <accounts>] [--hide <accounts>]` | say in which accounts' Claude desktop app a session is listed, or change that (comma-separated names as the listing prints them: a baton account, `desktop` for where the app is now, an account's email, or an organization's name or the start of its id; `--show` takes a name only when it means one list) |
| `baton desktop login` | list the desktop app sign-ins baton keeps and the account the app is on (needs `desktop_logins` on) |
| `baton desktop login add [--open]` | keep the desktop app's sign-in and empty it on this PC, to sign in to another account in the app |
| `baton desktop login use <name> [--open]` | switch the desktop app to a kept sign-in (a baton account name, or the label you gave it) while the app is quit |
| `baton desktop login label <name> <label>` | name a kept sign-in |
| `baton desktop login forget <name> \| --all [--yes]` | delete one kept sign-in, or all of them |
| `baton desktop login recover [--open] [--leave-as-is]` | put back a switch of the desktop app's sign-in that was cut off, or leave the app as it is instead |
| `baton desktop login tidy` | delete the copies a switch that stopped early left in the desktop app's folder |
| `baton switch [<name>] [--run <id>]` | from another terminal, move a running session to another account once its current turn ends |
| `baton stop [--run <id>]` | end a running session the careful way; you can continue it later |
| `baton status` | show accounts, running sessions, sessions that were cut off and recent switches |
| `baton sync` | share your normal Claude Code setup with every account profile (see below) |
| `baton config [<key> [<value>]]` | show or change settings (below) |
| `baton rules [set <folder> <account>[,<account>...] \| remove <folder>]` | show, add or remove folder rules (see Things to know) |
| `baton doctor` | check Claude Code (every copy found, the one in use marked `*`), the console, image paste and every sign-in, and ask each subscription's Claude Code for its plan usage |
| `baton update [--check]` | install the newest baton from GitHub (`--check` only says whether one is out) |
| `baton uninstall [--yes]` | move baton's conversations to your own Claude Code, sign every account out and delete baton's data (the desktop app sign-ins it kept included) and its Start menu entry |

**Settings** (`baton config`):

| Key | Meaning |
|---|---|
| `switch_mode` | `auto`, `confirm` or `off` |
| `on_exhausted` | what to do when every account is limited: `wait` or `stop` |
| `cooldown_seconds` | minimum time between switches |
| `max_switches_per_hour` | upper limit on switches per hour |
| `exhausted_retry_minutes` | how long to wait when the limit message has no reset time |
| `continue_prompt` | the prompt the next account receives |
| `share_user_config` | share your normal Claude Code setup with the profiles (default `true`) |
| `claude_path` | which Claude Code to use: a full path to `claude.exe` (a Scoop shim works too), `desktop` for the Claude desktop app's (follows its updates), or `auto` for the newest that works (default) |
| `allow_desktop_bundle` | let Automatic use the Claude Code that comes with the desktop app (default `true`) |
| `remote_control` | tick *Turn on Remote Control* in the window's Start dialog by default |
| `notifications` | Windows notifications from sessions: `all` (default), `important` (all but finished responses) or `off` |
| `keep_awake` | keep the PC from sleeping by itself while a session works or waits for a limit to reset (default `true`) |
| `office` | show the Office tab: Claude's work, live, as people in an office (default `false`) |
| `desktop_logins` | switch the Claude desktop app's sign-in between your accounts (default `false`; `true` shows a notice to accept first, `false` deletes the kept sign-ins) |
| `desktop_show_all` | list every conversation on this PC in every account of the Claude desktop app (default `false`; `true` lists them now and the window goes on listing new ones, `false` takes them off again) |
| `check_updates` | let the window look for a newer baton on GitHub every few hours (default `true`) |
| `gui_language` | the window's language: `auto` (as Windows has it), `ko` or `en` |
| `gui_theme` | the window's colours: `auto` (as Windows has them), `light` or `dark`; also in the window's header |

<details>
<summary><b>Your Claude Code setup on every account</b></summary>

Each account is a separate Claude Code profile. Before baton starts Claude Code in a
profile, it shares your normal setup (`%USERPROFILE%\.claude`) with it:

- `agents`, `commands`, `skills` and `output-styles` are linked (NTFS junctions).
- `settings.json`, `CLAUDE.md` and `keybindings.json` are copied. A file you edit inside a
  profile is never overwritten.
- Sign-in settings (`apiKeyHelper` and API-key or provider environment variables) are left
  out of the copy, so they cannot override the account's own sign-in.
- Plugins, MCP servers and credentials are not shared.

Run `baton sync` to refresh every profile. To turn sharing off, run
`baton config share_user_config false`.

</details>

<details>
<summary><b>Resuming</b></summary>

`baton run -- -r <session id>` finds the session wherever it is stored: in any account's
profile, or in your normal Claude Code setup (`%USERPROFILE%\.claude`) for conversations
from before baton. So you can resume any conversation on any account. `baton run -- -c`
continues the most recent conversation in the current folder from any of those places.

When Claude Code exits, baton prints a `baton run -- -r "<transcript>"` command that always
works. Claude Code's own `claude --resume <id>` hint only works on the account that started
the conversation.

baton keeps its data in `%LOCALAPPDATA%\baton` (`BATON_HOME` changes this):

- `accounts.json`, `state.json` and `config.json`
- `profiles\<name>\`: each account's own Claude Code profile
- `runs\<id>\`: hook events and a log for each session
- `logs\gui.log`: the window's own log
- `desktop.json`: the entries baton put in the Claude desktop app
- `desktop-logins\`: the desktop app sign-ins baton keeps, only while switching them is on
- `deleting\`: a short-lived mark while a conversation is being deleted

</details>

## Things to know

- **Read this before turning switching on.** Only use accounts you personally own.
  Sharing an account between people is against Anthropic's terms. Anthropic's Usage
  Policy also prohibits intentionally bypassing restrictions in its products without
  permission, and using multiple accounts to get around its safeguards. Continuing past a
  usage limit on another account may be treated as exactly that, and Anthropic can suspend
  accounts without notice. No Anthropic source says this use is allowed, so you decide at
  your own risk. baton shows this notice and asks before the first automatic switch.
- **Problem accounts stay put.** An account can be put on hold, have a billing problem or
  have its sign-in revoked. baton then does not switch away from it, so you can see the
  error in that session, and it marks the account `blocked` (baton says so when Claude Code
  exits). baton never uses a blocked account automatically. Once the problem is resolved,
  `baton enable <name>` or a successful `baton login <name>` clears the mark.
- **Account changes refuse to run inside a session.** `baton switch`, `add`, `login`,
  `remove`, `sync`, `config …`, `sessions delete` and `desktop login …` refuse to run from
  inside a supervised session. This makes
  it harder for the model in that session to move it, but it is not a security boundary,
  because the session runs as you.
- **Confirm mode asks in the session's window.** In `confirm` mode every switch needs your
  answer in that session's own console window, even one you asked for with `baton switch`.
  The baton app window does not ask. Enter means yes, and Ctrl+C stops baton. A running
  session only ever picks up a *stricter* switch mode (auto → confirm → off); a looser mode
  applies from the next `baton run`.
- **A switch waits for the current turn.** `baton switch` lets Claude Code finish the turn
  it is working on, for up to a minute; after that baton interrupts it, and the next account
  picks the task up again. In `confirm` mode baton waits up to 30 minutes, since you are
  asked anyway. Meanwhile `baton status` shows the session as `stopping`, and another
  `baton switch <name>` changes the target.
- **Each switch costs quota on the new account.** Prompt caches are per account, so the
  next account reads the whole conversation again. Running `/compact` helps long sessions.
- **Some things restart with Claude Code.** Background shells and MCP server state start
  over, and up-arrow prompt history and `/rewind` checkpoints are per profile.
- **Keys you type during the 5–10 seconds of a switch may be lost.**
- **Pictures paste with Alt+V.** In a session window, Alt+V pastes a picture from the clipboard
  (on a Korean keyboard, use the left Alt); Ctrl+V and the terminal's other paste keys paste only
  text. To attach an image file, drag it onto the window or paste its full path; `@` and part of
  a name points Claude at a file in the folder. Claude Code reads the clipboard with Windows
  PowerShell, and `baton doctor` checks that it can.
- **Sign-in failures are retried first.** When a sign-in fails, Claude Code first retries on
  its own (up to 10 times), so baton moves on only after that. A 529 "overloaded" error
  never causes a switch.
- **The first start on each profile downloads about 15 MB.** That is Claude Code's official
  plugin marketplace, which Claude Code downloads for any new profile.
- **Conversations live in the account that started them, and are never deleted with it.**
  Removing that account, or uninstalling baton, first moves its conversations into your own
  Claude Code (`%USERPROFILE%\.claude`), where `claude --resume` finds them. A file you already
  have there is never overwritten; a different one with the same name is kept next to it as
  `<name> (baton <account>)`.
- **Only baton's sessions are covered.** A session started from baton's window or with
  `baton run` switches accounts; a session started from the window is a `baton run` in its
  own console. A session that is running in the desktop app's Code tab or in an IDE
  extension does not switch. Bring it in instead (see above).
- **Remote Control follows the account.** Remote Control shows a session to the Claude
  account it runs on, so on your phone or at claude.ai/code you sign in with that account; the
  Sessions tab says which. After a switch, the session comes back on the next account. The
  account you are signed in with on your phone is a good one to put first in the order, so
  sessions stay on it until its limit. Remote Control needs a Claude subscription, and an
  organization can turn it off. It is turned on per session when it starts (the Start dialog's
  *Turn on Remote Control*, also when continuing a conversation from the list). For a session
  that is already running, type `/remote-control` in its window: Claude Code then shows it, but
  baton does not know, so it does not come back on after a switch.
- **Notifications come from the session.** Each session's `baton run` sends its own Windows
  notifications, so they come with the baton window closed too: when it switches accounts,
  when every account is limited, when baton or Claude Code waits for your answer in the
  session window, when its conversation is opened somewhere else too, when it ends
  unexpectedly, and when a response that took over 30 seconds is done. That last kind, and
  Claude Code waiting for an answer, stay quiet while that session's window is in front. A
  click brings the session's window to the front; if Windows does not allow that, the window
  flashes on the taskbar. For them baton registers its name, its icon and a `baton-session:` link
  (what a click opens) under `HKEY_CURRENT_USER\Software\Classes`; the uninstaller removes
  them. Windows' own notification settings and Do not disturb apply; *Settings → Send a test
  notification* shows whether notifications get through.
- **Keeping the PC awake.** While Claude Code works in a session, or baton moves it or waits for
  a limit to reset, baton asks Windows not to sleep when idle (`keep_awake`). The screen can
  still turn off, and choosing Sleep or closing a laptop's lid still puts it to sleep. While a
  session only waits for you, the PC sleeps as usual.
- **Show window in Windows Terminal.** *Show window* and a click on a notification bring up the
  terminal window that holds the session, which may be showing another tab.
- **Folder rules keep sessions on some accounts.** A rule (*Settings → Accounts per folder*, or
  `baton rules set C:\work\company-repo work`) applies to its folder and every folder under it;
  the closest rule wins. Sessions there start and switch only among the rule's accounts, and the
  window offers only those. With one account a session never moves: at that account's limit it
  waits or stops, as `on_exhausted` says. A running session takes on a changed rule only if it is
  stricter; anything else applies from the next session.
- **Cut-off sessions can be reopened.** A session is offered again for 7 days when Windows shut
  down, restarted or signed you out under it, or when it stopped without being ended (a crash,
  a power cut). Reopening starts it in its folder, on the account it was on if that one can be
  used, with the same Claude Code options and permission mode; one that was working is told to
  go on with its task. *Dismiss* takes it off the list (it stays in Recent sessions). From the
  command line: `baton status`, then `baton run --restore <run>`.
- **The office only reads.** It follows what Claude Code writes down: the session list
  (`sessions\*.json`) and the conversations (`projects\…\*.jsonl`, with their subagents') in your
  own `%USERPROFILE%\.claude` and in every account's profile, plus baton's own sessions. It
  installs nothing into Claude Code and changes none of its files; its files are `office.json`
  (the floor numbers) in baton's data folder and the `office_view` entry in `config.json` (the
  column widths, what you hid and when you clocked out); your own characters are in the `characters` folder, which
  *Open folder* or the character window makes when it is not there (opening it also lays out
  baton's examples in `characters\examples`). It works only while the office is on screen. It
  shows conversations baton does not run too (a terminal, VS Code, the desktop app), but not
  ones in a Claude Code folder baton does not know (another `CLAUDE_CONFIG_DIR`, WSL). *Pop out*
  opens it in an Edge window with a profile of its own (in baton's data folder). That window
  works while the baton window is open, so minimize the baton window rather than close it.
- **Changed files come from git.** The changes line needs git (Git for Windows) and a folder in
  a git repository; it lists uncommitted work against the last commit, new files included.
- **Sessions open in a Claude Code window, not in the desktop app.** baton runs Claude Code
  itself so it can move the session between accounts; the Claude desktop app has one
  sign-in of its own, which baton does not touch unless you switch it yourself (see
  [Switch the desktop app's sign-in](#switch-the-desktop-apps-sign-in-unofficial)). *Settings → Advanced → Claude Code to
  use* only picks which `claude.exe` runs (the installed CLI or the desktop app's copy). To
  list a baton session in the desktop app's Code tab as well, see
  [Show a session in the Claude desktop app](#show-a-session-in-the-claude-desktop-app).
- **Showing a session in the desktop app writes into the app's data.** baton writes one small
  entry per account in the app's data folder (one per conversation and account when every
  conversation is shown) (`claude-code-sessions\<account>\<org>\local_<id>.json`,
  shaped like the app's own), and changes or removes only entries it wrote itself;
  `desktop.json` in baton's data folder lists them. The desktop app opens conversations from
  your own Claude Code (`%USERPROFILE%\.claude`), so a conversation kept in an account's profile
  gets a second name there: an NTFS hard link to the same file, not a copy (both must be on one
  drive). baton removes that second name only once no entry in the desktop app (its own included)
  and no running or cut-off session uses it, and never the last name of the file. If something replaces one of the two files, they go separate ways: the session's row
  says so, baton stops updating that entry, and both files stay as they are. baton keeps Claude
  Code's optional transcript trimming, which would do that, off in its sessions. The desktop app
  shows no subagent details for baton's turns. While the desktop app runs, baton changes the list
  of the account it is signed in to only when you ask, because the app keeps that list in
  memory. Uninstalling baton leaves the entries; the conversations stay in your own Claude Code,
  where they open.
- **Usage comes from Claude Code.** Claude Code reports an account's 5-hour and weekly usage
  (for a Claude subscription) to the status line of a session, and baton's status line
  records it. Between sessions baton asks the account's Claude Code for it: when the window
  opens and on *Check sign-ins* (or `baton doctor`), when you open the Accounts tab and an
  account's numbers are older than five minutes, and after a reply in the desktop app (or
  another Claude Code of your own setup) ends, for that Claude account. The limits belong to
  the account, so this includes what the desktop app and claude.ai used. Each time, Claude
  Code runs for a few seconds without a window and without a prompt, so it uses none of the
  limits; baton never reads its sign-in, and asks nothing on its own otherwise. If you set a
  status line of your own (`statusLine` in your settings), baton leaves it as it is and
  records no usage from those sessions.
- **An account in several organizations.** Each organization of a Claude account has limits of
  its own, so baton counts an account in one organization as a place of its own:
  - A baton account is a Claude Code sign-in, which is to the organization you chose when you
    signed in. To use another organization's limits too, add an account and choose that
    organization when you sign in.
  - The desktop app switches between an account's organizations without signing in again, and
    keeps a Code tab list for each. *Choose desktop app accounts* offers each of them, one row
    per account and organization. Which one the app is on, baton reads from the app's own
    record of its usage, which the app writes as it enters an organization and every quarter
    of an hour. Nothing in it is a sign-in.
  - The Accounts tab shows each place's usage. A baton account's card shows its own, and lists
    the other organizations of its Claude account (none of baton's) with theirs. The desktop
    sign-in card lists every organization of each account.
  - A place's usage is its newest report: Claude Code's to baton, or the desktop app's record.
    The app's record does not say when a window resets. When Claude Code reported the same
    window earlier (it resets after the record), that time shows; otherwise none does, and the
    window counts as reset once it surely has (5 hours or 7 days after the record).
  - A plan with neither limit (the Free plan, where Claude Code cannot be used) shows *No 5-hour
    or weekly limit*: a limit not used is recorded as 0%, so a missing one is not in the plan.
  - When Claude Code gets no usage from Anthropic for a baton account, the card says *Usage
    unavailable* and when, beside the last numbers. That is what an organization whose plan has
    ended (a cancelled Team plan) answers, and Claude Code cannot be used there; it is the same
    when Anthropic cannot be reached. baton asks again after 5 minutes, not every minute.
  - An organization's name comes only from a Claude Code sign-in (your own, or a baton
    account's). One neither has signed in to shows the start of its id.
- **Update checks go to GitHub.** The window reads the releases feed of baton's GitHub page
  (`github.com/rlawlsgus/Baton/releases.atom`) and the newest release's `checksums.txt` when it
  opens and every few hours after that (`baton config check_updates false` turns this off;
  *Check for updates* still works). It does not use GitHub's API, whose limit for computers that
  are not signed in is shared by everyone on an office network. Nothing is installed without
  your click. An update is
  installed only if its zip matches the release's `checksums.txt`, which catches a broken or
  swapped download, but both come from the same GitHub release.
- **Use a Windows console.** Run baton from Windows Terminal, PowerShell or cmd. From a
  terminal that is not a Windows console, such as mintty without ConPTY, baton opens Claude
  Code in a new console window.

## Uninstall

In the window, choose **Help → Uninstall baton**. Or from the command line:

```bash
baton uninstall
```

The uninstaller first moves the conversations that started in baton into your own Claude
Code (`%USERPROFILE%\.claude`), so `claude --resume` opens them again. If one cannot be moved,
it stops and deletes nothing. Then it signs every account out through Claude Code and deletes
baton's data folder (`%LOCALAPPDATA%\baton`, each account's profile). It also deletes the
desktop app sign-ins baton kept, after settling a switch of them that was cut off (the
desktop app stays signed in to the account it is on), and removes the Start menu entry, the
entry in Windows' installed apps, the notification registration and the install folder. End
running sessions first, and let a conversation that is being deleted finish. Your Claude accounts, your own Claude Code setup and the sessions the Claude
desktop app made are not touched. Entries baton put in the desktop app stay there and open
their conversations from your own Claude Code; untick them in baton first if you do not want
them listed.

Do not delete `%LOCALAPPDATA%\baton` by hand with a tool that follows folder links while
profiles exist, because they link into `%USERPROFILE%\.claude`. baton's own uninstaller
never follows them.

## Development

```bash
go test ./...
```

```bash
go build -trimpath -o bin/baton.exe ./cmd/baton
```

```bash
python -I test/e2e/e2e_baton.py <empty dir>
```

```bash
go build -tags batontest -o bin/baton-test.exe ./cmd/baton
```

The first command runs the unit tests. Of the desktop app sign-in switching's state matrix it
covers about two states in five; `BATON_MATRIX=all` covers every state and `BATON_MATRIX=full`
every action on each (add `-timeout 40m`: they take longer than `go test`'s ten minutes). The
end-to-end test (third command) drives the real `baton.exe` and `claude.exe` in a ConPTY against
the mock Messages API from `spikes/phase0/harness`, with no real account. It covers:

- switches: automatic, manual and in confirm mode, plus waiting for a turn before a switch
- every account exhausted
- errors that must not switch: transient throttling, overload and a billing block
- a sign-in failure, which does switch
- `/clear`, and resuming by id across accounts
- a conversation open elsewhere: brought in as a copy, and a running session moving to a copy
  (in its own permission mode) when the conversation is opened elsewhere, also at a switch
- baton's status line in a session, and a status line of your own left alone
- Remote Control (`--rc`) kept on every launch, the switch included, and only on the session it
  was turned on for
- config sharing and Ctrl+C at the question
- `baton stop`, also during the question and while a switch waits
- folder rules, and reopening a cut-off session
- a second session on *Automatic* while another runs on the top account, in a new folder: it
  starts on that account too, without Claude Code's trust question, and the trust stays
- a conversation baton runs opened again in your own Claude Code: baton says so, waits for the
  response and goes on in a copy by itself; a usage limit while it is open there goes on in a
  copy on the next account
- the office: a scripted turn (reading, a command, a subagent, a question, a failing command)
  shown live, room by room, by the window's server, plus resizing its columns and hiding
  sessions and floors (this needs the test build, last command)
- showing a session in two accounts' desktop app, in a scratch data folder shaped like the
  app's: the entries, the second name, `/clear`, the app opening it while baton runs it (baton
  goes on in a copy) and unticking
- deleting a conversation into a stand-in Recycle Bin: refused while it runs or is open
  elsewhere or is the desktop app's own, then from the window and the command line, with only
  that conversation's files moved
- switching the desktop app's sign-in in a scratch data folder: the notice, adding an account,
  switching byte for byte, refusing while the app's lock file is held, and turning it off

The window's server has its own unit tests in `internal/gui`. The test build (last
command) adds `baton gui --no-window --test-spawn`, which serves the page for a browser.
There, sign-ins run hidden against a fake claude and sessions are only recorded. The test
build also stands in for the Recycle Bin (`BATON_RECYCLE`, `<BATON_HOME>\test-recycle-bin`) and
leaves the Claude desktop app out (`BATON_DESKTOP_DATA=none`, `BATON_DESKTOP_RUNNING=0`: no
desktop app is installed) unless those variables name other folders; without `BATON_HOME`, the
bin's base is `%TEMP%\baton-test`.
`spikes/phase0/RESULTS.md` records the verified Claude Code behaviour the design relies on.

## License

MIT; see [LICENSE](LICENSE). baton bundles the Go standard library and `golang.org/x/sys`
(BSD-3-Clause), whose notices are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
baton is not made by or affiliated with Anthropic.
