# Spot Clicker

Watches spots on your screen and clicks the moment one changes color.
Built for grabbing red packets on more than one account at once.

## Getting started

1. Unzip and run `SpotClicker.exe`. There's nothing to install.
   - If Windows shows **"Windows protected your PC"**, click **More info → Run anyway**.
     This happens because the program isn't code-signed.
2. Put your two account windows **side by side** so neither one covers the other.
3. Click **Add spot**, then click the place in the first window where the red packet appears.
   A magnifier shows the exact pixel and the color the clicker sees.
   Repeat for the second window.
4. Choose what to do when you press Start:
   - **Click once when the color changes:** one click each time the spot changes color.
   - **Click for N seconds after it changes:** clicks repeatedly after a change, at the speed you set.
   - **Just click every N ms:** a plain auto-clicker — clicks the spots on a timer and
     ignores color entirely. This mode doesn't read the screen, so it's the lightest on your PC.
5. Press **F6** (or the Start button). In the color modes, do this while the spots show their
   normal color — that becomes the "start color", and any change from it triggers a click.

Each spot is watched separately. If packets appear in both windows at the same moment,
both clicks go out together, less than a millisecond apart.

## Hotkeys

| Key | What it does |
|---|---|
| **F6** | Start / stop watching |
| **F7** | Add a spot at the mouse position |
| **F8** | Set the selected spot's click point at the mouse position |
| **Esc** | Cancel picking a spot |
| Mouse into the **top-left corner** | Emergency stop |

## Settings

- **Set click point:** by default a spot clicks where it watches. Use this to watch one place
  but click another (for example, watch the chat and click the "open" button).
  Right-click while picking to go back to clicking the watched spot itself.
- **Trigger when the color changes by more than X:** lower values are more sensitive.
  The default of 40 ignores tiny flickers but catches a red packet easily.
- **After clicking, watch again in X ms:** after a click, the spot waits this long,
  then treats whatever color is there as the new normal and keeps watching.
  Turn it off to make each spot click only once per Start.
- **Put the mouse back:** returns the cursor to where it was after every click,
  so you can keep using the mouse.
- **Non-activating click:** see the next section. Use it when two windows keep stealing
  focus from each other.
- **Check the screen every X ms:** 1 ms is fast and light on CPU.
  0 checks continuously (slightly faster, but uses a full CPU core).
  This setting only matters in the color modes; the plain timer mode doesn't read the screen.

The bottom of the window shows live stats: how long one screen check takes, checks per second,
and the last reaction time (from change seen to click sent).

## The "Non-activating click" option (two accounts)

A normal click **activates** the window it lands on — brings it to the front. When you click
two game windows in turn, the active window keeps flipping between them, and a game that only
accepts input while it's active can drop the clicks that land mid-flip. That flipping also
makes the desktop lag.

**Non-activating click** fixes this: it moves the cursor to the spot, then delivers the click
to the window as a *message* instead of a hardware press, so the window never comes to the
front. Neither window steals focus, so clicks aren't dropped and the lag goes away.

**You must test whether your game accepts it**, because some games read your real cursor and
ignore a message click. To test: tick the box, set up one spot on a button that's safe to click,
and see if it registers. If it does, you're set. If nothing happens, untick it and use the
normal (hardware) click. The cursor still briefly visits each spot either way — that part can't
be avoided for a game that reads the cursor position.

## Lag

If your desktop lags while clicking two windows:
- Use **Just click every N ms** mode if you don't need color detection — it doesn't read the
  screen at all, which is the biggest single cause of load.
- Turn on **Non-activating click** (above) so the two windows stop fighting over focus.
- In a color mode, raise **Check the screen every** to 5–10 ms — barely changes reaction time,
  big drop in CPU.
- Run **one copy** of Spot Clicker with two spots, not two separate copies.

## Tips

- The spots must stay **visible on screen**. Don't minimize the account windows or cover the
  spots with other windows. The app warns you if its own window covers a spot.
- If an account window was started **as administrator**, run Spot Clicker as administrator too.
  Otherwise Windows blocks its clicks.
- Keep the account windows in the same place each time. Spot positions are saved automatically
  (in `%APPDATA%\SpotClicker\config.json`).

## Building from source

Requires Go 1.24+. From the `source` folder:

```
go install github.com/tc-hib/go-winres@v0.3.3
go-winres make --arch amd64
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o SpotClicker.exe .
```
