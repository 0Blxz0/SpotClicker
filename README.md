# Spot Clicker

Watches spots on your screen and clicks the moment one changes color, or clicks them on a
timer, all together or taking turns.
Built for grabbing red packets on more than one account at once.

## Getting started

1. Unzip and run `SpotClicker.exe`. There's nothing to install.
   - If Windows shows **"Windows protected your PC"**, click **More info → Run anyway**.
     This happens because the program isn't code-signed.
2. Put your two account windows **side by side** so neither one covers the other.
3. Click **Add spot**, then click the place in the first window where the red packet appears.
   A magnifier shows the exact pixel and the color the clicker sees.
   Repeat for the second window.
4. Pick a mode on the right:
   - **On change:** one click each time the spot changes color.
   - **Burst:** clicks repeatedly for a while after a change, at the speed you set.
   - **Timer:** a plain auto-clicker. Every spot that's on clicks at the same time, every N ms,
     and color is ignored. This mode doesn't read the screen, so it's the lightest on your PC.
   - **Sequence:** the spots take turns. See [Sequence mode](#sequence-mode) below.
5. Press **F6** (or the Start button). In the color modes, do this while the spots show their
   normal color. That becomes the "start color", and any change from it triggers a click.

In the color modes each spot is watched separately. If packets appear in both windows at the
same moment, both clicks go out together, less than a millisecond apart.

## Naming spots

Double-click a spot in the list to give it a name, like "Left account". You can also select it
and click **Rename** or press **F2**. Enter saves the name and Esc cancels; clicking somewhere
else saves it too. To remove a name, clear the box.

Names can be up to 40 characters and are saved with the spot. Long ones are cut short in the
list. A spot without a name shows as "Spot 1", "Spot 2" and so on.

While you type a name, hotkeys that are plain letters, numbers or editing keys are paused so
you can type them. F-keys and Ctrl / Alt combinations keep working.

## Switching spots on and off

Each spot in the list has its own switch. A spot that's switched off stays in the list with
its position saved, but it isn't watched or clicked in any mode. Use it to pause one account
without losing its spot. You can flip switches while the clicker is running.

Click the switch, or select the spot and press **Space**.

## Sequence mode

The spots take turns, going down the list and then starting again from the top.
Spots that are switched off are skipped.

- **Clicks per spot:** how many times each spot clicks before moving on.
- **Time between clicks:** the gap between those clicks on the same spot.
- **Delay before next spot:** the pause when moving from one spot to the next
  (and from the last spot back to the first).

For example, with 3 clicks per spot, 100 ms between clicks and a 500 ms delay:
spot 1 clicks at 0, 100 and 200 ms, then spot 2 clicks at 700, 800 and 900 ms,
then spot 3 at 1400, 1500 and 1600 ms, then back to spot 1 at 2100 ms.

Set clicks per spot to 1 to just cycle through your spots, one click each.

## Hotkeys

Every button, mode and switch can have a hotkey. Click **Hotkeys** at the top of the window,
click the box next to an action, then press the keys you want: a single key like F9, or a
combination like Ctrl+Shift+1. Backspace clears the box; Esc cancels.

You can set hotkeys for:
- **General:** Start / stop, Add spot at the mouse, Set click point at the mouse, Add spot and
  Set click point (pick them on screen), Rename and Remove selected spot, Clear all spots, Cancel picking.
- **Switch mode:** On change, Burst, Timer, Sequence.
- **Switch options:** Watch again after a click, Non-activating click, Put the mouse back,
  Show markers, Keep this window on top, Theme.
- **Switch spots on / off:** one for each of spots 1 to 10.

Hotkeys work in any window, even while your game has the focus. While Spot Clicker is open,
other programs don't receive those keys, so avoid plain letters or numbers you type with
(use them with Ctrl or Alt instead). If one key is already set for another action, the other
action loses it. If another program has the keys, the box turns red and they won't work.
Opening the Hotkeys window stops the clicker, and the hotkeys are paused until you click Done.

The defaults:

| Key | What it does |
|---|---|
| **F6** | Start / stop |
| **F7** | Add a spot at the mouse position |
| **F8** | Set the selected spot's click point at the mouse position |
| **Esc** | Cancel picking a spot |

These keys work in the list and can't be changed:

| Key | What it does |
|---|---|
| **Space** | Switch the selected spot on or off |
| **F2** | Rename the selected spot |
| **Delete** | Remove the selected spot |
| Mouse into the **top-left corner** | Emergency stop (anywhere) |

## Settings

- **Set click point:** by default a spot clicks where it watches. Use this to watch one place
  but click another (for example, watch the chat and click the "open" button).
  Right-click while picking to go back to clicking the watched spot itself.
- **Change threshold:** how much the color must change to trigger a click. Lower values are more
  sensitive. The default of 40 ignores tiny flickers but catches a red packet easily.
- **Watch again after X ms:** after a click, the spot waits this long,
  then treats whatever color is there as the new normal and keeps watching.
  Switch it off to make each spot click only once per Start.
- **Check the screen every X ms:** 1 ms is fast and light on CPU.
  0 checks continuously (slightly faster, but uses a full CPU core).
  This setting only matters in the color modes; Timer and Sequence don't read the screen.
- **Non-activating click:** see the next section. Use it when two windows keep stealing
  focus from each other.
- **Put the mouse back:** returns the cursor to where it was after every click,
  so you can keep using the mouse.
- **Theme** (top right): Auto follows Windows' light or dark setting; click to switch to
  Light or Dark.

The line under the spots list shows live stats while running: how long one screen check takes,
checks per second, and the last reaction time (from change seen to click sent).

## The "Non-activating click" option (two accounts)

A normal click **activates** the window it lands on: it brings that window to the front. When you click
two game windows in turn, the active window keeps flipping between them, and a game that only
accepts input while it's active can drop the clicks that land mid-flip. That flipping also
makes the desktop lag.

**Non-activating click** fixes this: it moves the cursor to the spot, then delivers the click
to the window as a *message* instead of a hardware press, so the window never comes to the
front. Neither window steals focus, so clicks aren't dropped and the lag goes away.

**You must test whether your game accepts it**, because some games read your real cursor and
ignore a message click. To test: switch it on, set up one spot on a button that's safe to click,
and see if it registers. If it does, you're set. If nothing happens, switch it off and use the
normal (hardware) click. The cursor still briefly visits each spot either way. That part can't
be avoided for a game that reads the cursor position.

## Lag

If your desktop lags while clicking two windows:
- Use **Timer** or **Sequence** mode if you don't need color detection. They don't read the
  screen at all, which is the biggest single cause of load.
- Turn on **Non-activating click** (above) so the two windows stop fighting over focus.
- In a color mode, raise **Check the screen every** to 5–10 ms. It barely changes reaction time
  and makes a big drop in CPU.
- Run **one copy** of Spot Clicker with two spots, not two separate copies.

## Tips

- The spots must stay **visible on screen**. Don't minimize the account windows or cover the
  spots with other windows. The app warns you if its own window covers a spot that's on.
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

`go test ./...` runs the tests for the click engine (sequence turns, switching spots off),
the hotkeys and the spot names.
