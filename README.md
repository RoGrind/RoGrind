<img src="web/logo.svg" width="72" alt="">

# RoGrind

**Grind smarter.** Codes, timers, goals and macros for Roblox on Windows 10 and 11.

## Download

Get **RoGrind-Setup.exe** from [Releases](https://github.com/RoGrind/RoGrind/releases/latest) and run it. (**RoGrind.exe** is the same app without installing.) Windows may say "Windows protected your PC" because the app isn't signed yet. You can read all the code here, and check the file against `SHA256SUMS.txt`.

Updates install from inside the app: click **Update now** when one shows up.

## What it does

- **Knows your game.** Join a game and RoGrind shows its codes, timers and goals.
- **Codes.** Copy them in one click, and mark the ones that are used or dead.
- **Timers.** Get a Windows notification when a reward or restock is ready.
- **Goals.** Enter your progress and see about how long is left.
- **Presets.** One click sets up 30 popular games, each with ready-made macros. You can also search all of Roblox.
- **Live numbers.** Players online, visits and ratings for every game.
- **Favorites.** Keep games on your home page and get told when they update.
- **Stats.** Playtime, streaks, top games and macro counts.
- **Phone alerts.** Get told when a timer or goal is ready, through the free ntfy app.
- **Market.** Earn coins by using RoGrind and spend them on your profile.
- **Macros.** Record keys and clicks, or write them yourself.

| Key | Does |
| --- | --- |
| F6 | Start or stop your macro |
| F7 | Start or stop recording |
| F8 | Show or hide RoGrind |
| End | Emergency stop while a macro runs |

## Writing a macro

One step per line. Times are in milliseconds (1000 = 1 second).

```
click            click where the mouse is
click 0.5 0.5    click the middle of the Roblox window
rclick           right click
key E            tap a key
hold W 2000      hold a key
wait 500         do nothing
```

Macros can only click, press keys and wait. They stop when you leave Roblox. Mouse movement and camera turns aren't recorded.

## Can macros get me banned?

Yes, they can. Some games ban macros and Roblox could act on accounts too. Check each game's rules first. RoGrind doesn't hide macros from anti-cheat.

## Privacy

- Never asks for your Roblox password or cookie.
- Never changes or injects into Roblox.
- Finds your game from the log files Roblox saves on your PC, then asks Roblox for the game's name.
- Checks this GitHub page for updates and new codes, and gets game pictures and player counts from Roblox.
- If you connect your phone, alert text goes through ntfy.sh. Anyone who knows your private alert name can read it.
- Accounts are optional. Your Roblox username is your account: you prove it's yours by putting a message in your Roblox bio, then make a RoGrind password. RoGrind never asks for your Roblox password. Accounts and online saves (timers, goals, macros, favorites, stats and profile) are kept on Supabase. Other signed-in players can see your Roblox username, level, hours, streak and badges unless you hide yourself. Your bio and market items show too. You can delete your account in Settings.
- While it's open, RoGrind counts itself as online using a random ID that changes every launch. If you're signed in, it also tells the server you're active so you earn coins.
- If you're signed in, a picture you upload is public. It goes through an automatic nudity check first ([nsfwjs](https://github.com/infinitered/nsfwjs), MIT license).
- If you add a Roblox username, it's only used to look up your public name and picture.
- Everything else stays in `%LOCALAPPDATA%\RoGrind`.
- Only listens to keys while you're recording, and only keeps the ones pressed in Roblox. Don't type anything private while recording.

## Requests

Use the Requests page in the app, or [open one here](https://github.com/RoGrind/RoGrind/issues).

## Adding codes

Edit `data/games.json`. Everyone's app picks it up next time it starts. Set `macros` to `allowed`, `not_allowed` or `unknown`.

RoGrind isn't made by or connected to Roblox Corporation.
