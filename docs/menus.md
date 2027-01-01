# Menus and keys

[Documentation](README.md) › Menus and keys

Say has one kind of menu, everywhere: on the home screen, on the call screen,
in the window and in a terminal. The same keys, marks and colours work in
all of them.

## The home screen

As it starts, Say shows its node coming into the Yggdrasil network: your
address, the peers it has, the network itself, each with `✓` once it is there.
The home screen comes as soon as there are peers and the network is found;
Enter, a click or a tap brings it at once, and without a network it comes
after 15 seconds.

While no call is on, Say shows its home screen: a menu in columns. The column
you are in stands in the middle, with its chosen line on the middle row. The
arrows move the list under it, past the lines that only tell something or
cannot be done now: those are never chosen. To its left is the column you came from, with
the line you took. To its right is a preview of what the chosen line opens.

| Window | Terminal |
| --- | --- |
| ![](images/gui-home.png) | ![](images/term-home.png) |

The first column has five lines:

- **Call history**: the calls, newest first: ↙ incoming or ↗ outgoing, the
  name (or the address), when, and how long, or **not answered**. Enter or a
  click calls back; → (the system look: «i») opens the person's card, or the
  card they sent for confirmation. After an answered call with an unknown
  peer, you can save a new contact with the address from that call.
  Unanswered calls without a card only offer a callback. In the system look this is the
  **History** tab.

  Each call is a plain file, so the folder can be synced:
  `history/<address>/<date time>.txt` (the address's colons are `꞉`), holding
  the length and whether it was answered, with the attributes `user.from` and
  `user.to`. A call nobody took is written once for each device called.
- **Contacts**: your card, then the people and any cards awaiting confirmation. See
  [Contacts](contacts.md).
- **Call an address**: a field. Type or paste an address and press Enter: it
  shows under the field, opened to **Call** and **Call in ghost mode**. If it
  is not an address, the line blinks.
- **Invite a friend** in the Apple system view has a **+** button. Press it
  to create a single-use invitation valid for 48 hours. Opening the page
  creates nothing. **Invitations** lists the newest first. Use **…** to copy,
  share, show the QR code, edit or delete an active invitation. Use the
  back arrow on the QR page to return to the list.

  Choose **… → Edit** to name the link, set its lifetime or change the
  number of people it admits. **Save** updates the same link and keeps
  its count. Only a change of lifetime restarts the countdown. The back
  arrow leaves the editor without saving. A multi-use link keeps its menu
  while it is active. A used single-use invitation shows the contact’s
  current name when available. The trash button removes the invitation
  after confirmation and leaves the contact in the address book.

  In the classic view, select **+** below the invitation list. Enter a name or choose a lifetime or usage limit.
  Leaving the form creates one link. Leaving an untouched form creates none.
  To make an unnamed, unrestricted link, explicitly select **No limit**
  in either picker and return to the list. Open an active
  invitation to see its QR code above the actions. Use the copy icon to
  copy the link. Confirm deletion with the trash icon to revoke the link.
  Existing contacts stay in the address book.

  Sharing, copying and showing a QR code include the Say addresses on your
  card and your linked devices. Your current address comes first. The page
  opens the list in Say so the recipient can choose a device to call.
  The QR omits the photo. The text link can include a small photo
  when it is public without exceptions. The page reads the addresses and
  invitation from the URL fragment.
  Create a link for one person by setting its limit to 1. Leave either
  the people limit or the time limit unset for unrestricted use on that
  dimension. The first limit reached closes the invitation. Sharing the
  same link again keeps its counter. All listed devices use one pass.
  Enable contact sync to share changes. Two disconnected devices can
  each accept the last use before they sync.
  An invitation permits a new caller when **Who can call me** is **My
  contacts**. **Never allow** and **Nobody** take priority. When you
  answer, Say saves the invited caller's card automatically. Removing
  the contact revokes the personal pass exchanged after answer with
  compatible peers. **Everyone** still permits public calls.
- **Settings**: the contacts (where they come from, your card, how names
  show), this device's label, the network, ghost mode, menu sounds and Say's
  icon (in the Dock or in the tray).
  Under **Privacy**, open **Exceptions** for your photo, About, birthday
  or calls. With **Everybody**, choose whom to exclude. With **Nobody**,
  choose whom to allow. With **My contacts**, choose which list to edit first.

Under a line at the bottom is `x`. In the window it hides the window; Say
keeps waiting for calls (see [Window, tray and terminal](window.md)). In a
terminal it quits.

## Keys and the mouse

| Key | What it does |
| --- | --- |
| ↑ ↓ | Choose a line |
| → or Enter | Open the chosen line, or do it |
| ← or Esc | Go back a column |
| Letters | Jump to a name that starts with them (in a list of names) |
| Typing on a field | Edit it at once: no Enter needed to start |
| ← → on a slider | Move it a step (Esc or `<` goes back); a click on its line puts it there |
| Pasting an address | Open the two ways to call it |

Click an action to run it. Clicking a text field gives it focus and keeps it selected. On a phone or a tablet, in a menu, a
swipe anywhere is the arrow that way (keep the finger down to go on), and a
tap anywhere is Enter on the chosen line. In the window, hovering over a video
pane during a call shows that pane's menu.

## Lines and marks

A person opens to their card: their names and nickname (fields, each saved
as you leave it), then **Call** 📞 and **Call in ghost mode** 👻, which call
all their devices at once (the first to answer is the call; the others stop
ringing), then their devices by label. A device opens to its label and
read-only address and a call to it alone, plain or in ghost mode; this
device has none: it is never called. The calls cannot be chosen while you are
off the network. People in the list show the picture on their card at the
right, or their initials (in the system look at the left).
A new contact's form begins with the picture too: it is chosen there, before
the card is made.

| Window | Terminal |
| --- | --- |
| ![](images/gui-contacts.png) | ![](images/term-contacts.png) |
| ![](images/gui-contact.png) | ![](images/term-contact.png) |

Each mark sits to the left of its text:

| Mark | Meaning |
| --- | --- |
| ✓ (green) | On, or chosen |
| `x` (orange) | Off |
| ● green / red / grey | In **Diagnostics**: works / does not / being asked |

At the right of a line:

| Sign | Meaning |
| --- | --- |
| `>` | Opens a menu of its own (only where nothing else is at the right) |
| 📞 / 👻 | Call / call in ghost mode (a terminal: `✆` / `⊘`) |
| ⧉ | Copies |
| a picture or initials | A person's card |

A line that opens further, and every line of a menu of choices (ticks,
switches), starts at the left; the names line up under the marks. A block
set apart from the one above it (the calls, the devices, Open Say and Quit
in the tray, the voice's sample) has a dashed line over it (the system's
look: its own line). A choice made in a menu it opens is
shown after its name: **Hide Eyes**, **Interface Classic**, **Voice
Ghost**. Opening a menu chooses its most used line (a person: **Call**).

Under the line at the bottom of a menu:

| Item | What it does |
| --- | --- |
| `+` (green) | Add an invitation or link your own device |
| ⧉ | Copy: a device's address; on your own card, Share (the phone: at the top) |
| 🗑 (red) | Delete. The first press turns it into **Delete forever**; the second deletes. Moving off it, or leaving the menu, turns it back into 🗑 (a terminal: `−`; the phone: a trash can at the top) |
| `<` | Back one column |
| `x` (orange) | Close: back to the first column (in the folders of the contacts' path: back to the path); there, hide the window or quit. In a call's menu it hangs up; on the dialling screen it cancels the call |

## Fields

An empty field shows its placeholder even when selected. Only the cursor
blinks. The first typed or pasted character replaces the placeholder.
Clearing the field brings it back. Moving to another line keeps the edited
value in the form. Press Enter to advance or to perform a field’s action,
such as calling an address. Below, an
address being typed into **Call an address**:

| Window | Terminal |
| --- | --- |
| ![](images/gui-dial.png) | ![](images/term-dial.png) |

## Settings

| Window | Terminal |
| --- | --- |
| ![](images/gui-settings.png) | ![](images/term-settings.png) |

- **Contacts** (see [Contacts](contacts.md)):
  - **OS address book** (macOS) and **Contacts folder**: where the contacts
    come from; the one in use is ticked, Enter chooses the other and stays
    here;
  - the folder's path (to choose another folder; not on the phone, where the
    folder is the app's own);
  - **History folder**: where the call history is kept (at first `history`
    in the contacts folder; not on the phone);
  - **My card**: which card is yours; while none is, `+` makes one;
  - **Show contacts as**: nickname, first and last name, last and first
    name, or initials and last name.
- **This device**: what this device is called on your card (without a card
  of yours, **My card** first).
- **Privacy**: who can see your photo, your About and your birthday, and who
  can call you; under them **Local network** and **P2P** (✓ on, `x` off):
  local discovery for calls and linked device sync, and direct links
  during calls (see [How it works](network.md)). Also
  in the tray's **Settings**, ticked when on. Off on the command line
  (`-nolan`, `-nodirect`), they stay off.
- **Appearance**: how people are shown wherever Say shows them (their
  pictures and both views of a call), then what ghost mode covers of you. Over
  the menu stands your camera's picture as both make it; a choice under the
  cursor shows at once, the one kept again when the cursor leaves it. The
  camera runs only while the picture is shown: leaving **Appearance**, a call,
  hiding or minimizing the window turns it off. Without a camera: the noise,
  then the test card.
  - **Face shape**: **Square**, **Rectangle**, **Tall rectangle**, **Oval**,
    **Tall oval**, **Pyramid**, **Hexagon**, **Star**, **Flower** or
    **Heart**. The rectangle (by the golden ratio) takes a third less video
    traffic, at times half, for the peer sends only what you see. Until one
    is chosen, each place has its own shape.
  - **Points** and **Depth** (a star, a flower), and **Rounding**, a slider
    from 0 to 100%: a square at 100% is a circle.
  - **Edge width**: how far the edge goes into transparency (0: sharp);
    **Fade** is how: **Linear**, **Exponential**, **Inverse exponential**,
    **Pixels**, **Dots**, **Stripes** or **Torn edge**, with their **Grain
    size** and **Scatter**.
  - **Colour shift**: the picture's colours moved apart; **Shift colours**:
    which.
  - **Neon**: a glowing tube along the edge, the frame in its colour (**Neon
    colour**). **Motion** moves the neon's light and the edge.
  - **Blue noise** (✓ on, `x` off, the default): every picture and every
    video, yours and the other side's, in black and white points. Only what
    you see changes: the video sent stays as it is, and the other side sees
    you by their own settings.
  - **Hide**: what a rectangle covers in your picture in ghost mode, the
    **eyes** (the default) or the whole **face**; **Turn with the eyes** (for
    the eyes; ✓ on, `x` off, the default): the rectangle lies along them, and
    so do the mosaic's cubes; **Fill**: the rectangle **black** (the default),
    of your **accent colour**, or of **noise** (the no-signal one), or a
    **mosaic** of cubes (hides less than the others).

  In a call the frames go round the shape, their plates and lines bent along
  it. A terminal that shows images (kitty, Ghostty) has the same frames as the
  window; in any other a line of characters winds round the shape in steps.
- **Voice**: the voice the peer hears instead of yours in
  ghost mode (for now `-ghost`, see [Options](options.md)). It is made from
  your speech before it is sent: the words stay, your voice does not, and it
  keeps changing, so it cannot be tuned back.
- **Interface** → **Menu sounds** (✓ on, `x` off): a short quiet sound for each thing done
  in a menu — moving, opening, back, closing, a choice, a switch, copied,
  something not possible, `+`, `−`, a field set, a key typed. Also in the
  tray's **Settings**.
- **Interface** (macOS, Windows, Linux): the look of Say's window, **Classic** (its menu
  in Say's own look) or **System** (the system's own look). On macOS the
  tray's icon shows the menu under it in either. See [Window, tray and terminal](window.md).
- **Diagnostics**: how Say is connected, asked again each time it is
  opened: **Network** (this device on the Yggdrasil network), **Relay** (the
  server that wakes phones answers; up to 25 seconds; not shown in a build of
  your own, which has none) and, on a phone,
  **Registered with the relay** (to be woken for calls). A green dot: yes;
  red: no; grey: being asked.
  - **Voice sample**: what the voices are heard on here: a female or a male
    voice, or your own (**Record**: five seconds from the microphone). Each
    plays as it is as the cursor comes onto it.
  - **Ghost** (a low bass robot, the default), **Robot** (a near-monotone
    computer), and your own voices, **Voice 2**, **Voice 3**… (`+` adds one
    with random settings). The one in use is ticked. Moving onto a voice plays
    it; entering one makes it the voice and plays the sample through it,
    round and round.
  - In a voice: its name (your own voices: a field), then its settings as
    "name value", each opening its values; a value is heard as soon as the
    cursor is on it, without the sample starting over, and kept with Enter.
    **Pitch**, **Timbre**, **Variability** (steady to wandering and jumping),
    **Depth** (one voice, a bass under it, bass and a chorus), **Metal**,
    **Softness**, **Whisper**, **Glitch** (stutters and drop-outs, as a bad
    link), **Source** (saw, square, pulses, noise), **Steps** (the pitch in
    steps, as notes), **Radio**, **Echo**, **Tremolo**. **Random** and
    **Reset** (back to how it was on entering) under them; **Default** for
    Ghost (its own settings as Say comes); `−` deletes a voice of your own.

## Colours

- Each frame is drawn by the same generator in the window and in the terminal
  (as images in a terminal that shows them, in lines and corners in any
  other). Windows without video (the home menu,
  the dialling screen, an incoming call, the chat) take the chat's colour. A
  call's video menu takes its video's colour.
- The menu you are in shows its text in its frame's colour, inverted. The
  columns beside it are grey, marks included.
- The chosen line's block takes its mark's colour: red for `x`, `−` and a red
  dot, green for `+`, ✓ and a green dot. A line without a mark takes its
  text's colour. On the block, the text and the mark are white or black,
  whichever reads better.
