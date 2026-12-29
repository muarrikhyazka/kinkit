# Kinkit TV

View-only big-screen apps for Kinkit. They show the current month's income,
budget, spending, savings, budget-vs-actual per category and a 6-month trend,
refreshing every 60 seconds. They **cannot log in or change anything**: the only
account data they read comes from the token-based, read-only
`GET /api/tv/data?k=<token>` endpoint (backend-go/tvshare.go).

| Folder | Targets |
|---|---|
| `flutter/` | Android TV, Google TV, Fire TV (and any Android device) |
| `web/` | Samsung Tizen, LG webOS, and any TV / kiosk browser (plain HTML/CSS/ES5 JS, no build step) |

## 1. Get a TV token

1. Sign in to the Kinkit web app as a family admin or parent.
2. Open **Settings > Data & devices > TV / car display links**.
3. Enter a name (e.g. "Living room TV") and press **Create link**. The link is copied:
   `https://your-kinkit-server/tv?k=<TOKEN>`
4. On the TV, either enter the **server** (`https://your-kinkit-server`) and the
   **token** (the part after `?k=`), or paste/type the **whole link** into either
   field: the apps split it for you.

Revoking the link in the web app stops the TV within a minute. The TV then goes
back to the pairing screen with a "link was revoked" message.

Tokens are about 43 characters long. Typing one with the remote works but is slow.
Easier options:
- a USB/Bluetooth keyboard, or a remote app with a keyboard (Google TV app, Fire TV app, LG ThinQ, SmartThings);
- Android: `adb shell input text 'https://your-server/tv?k=TOKEN'` while the token field is selected;
- web build: open `index.html?server=https://your-server&k=TOKEN` once (it pairs itself and remembers).

## 2. Remote controls (both apps)

| Key | Action |
|---|---|
| Left / Right (also CH+/CH-, rewind/fast-forward) | previous / next page |
| OK / Enter (short press) | pause / resume the auto-rotation (every 15 s) |
| Play/Pause | pause / resume |
| Hold BACK or hold OK (0.7 s), MENU, INFO, RED, or `M`/`S` on a keyboard | open Settings (refresh, change server/token, unpair, exit) |
| BACK (short press) on the dashboard | exit the app |

On the pairing screen, the D-pad moves between the fields, the on-screen keyboard
and the buttons. Moving onto a field makes it the one you are typing into. A hardware
keyboard types straight into the active field. **System keyboard** opens the TV's own
keyboard (IME).

When the server can't be reached, the last data stays on screen with an
**OFFLINE since hh:mm** badge, and the app keeps retrying every minute.

### Look (both apps, kept in sync)

- Header: a flat indigo bar (#4F46E5; the web chrome is white now, the TV keeps the brand bar per DESIGN.md) with the white logo tile, a white
  "Kinkit" wordmark, and the family name, month and date in #E0E7FF. The pairing screen uses the
  same bar for "Kinkit TV".
- Kiki the mascot: idle and waving on the pairing screen; "thinking" in the no-data states
  ("Cannot reach Kinkit" with no cached data, "No spending yet", "No budget set", "No history yet").
  The PNGs (`flutter/assets/mascot/`, `web/mascot/`) are `brand/mascot.svg` and `brand/mascot-think.svg`
  rendered at 512px without the baked-in contact shadow. The apps draw that shadow themselves and
  animate it with one gentle bob (squash/stretch plus a scaling shadow, as in `react/src/mascot.css`);
  on the pairing screen Kiki waves once and breathes once, and is still within 5 seconds. A TV sits on
  screen for hours, so nothing loops. Motion is off under reduced-motion settings (`MediaQuery.disableAnimations` /
  `prefers-reduced-motion`).
- Palette: navy surfaces mirror the web TV view (`TVView.jsx`). Text and accents use the shared dark
  primary #818CF8 (on navy, 5.2:1 or better). A focused or filled control is #4F46E5 with white text
  (6.3:1) and a 5px white ring, as on web and phone. White on #818CF8 is only 2.98:1, so #818CF8 is
  never a fill behind text. Pairing placeholders are #9CA3AF.
- No text links anywhere: everything is a focusable button.

## 3. Flutter (Android TV / Google TV / Fire TV)

Needs Flutter 3.22+ (Dart 3.3+), the Android SDK and JDK 17.

```bash
cd tv/flutter
flutter create . --platforms=android --org com.kinkit --project-name kinkit_tv  # fills in missing boilerplate (gradlew, wrapper jar, local.properties); keeps existing files
flutter pub get
flutter test                      # unit tests: JSON parsing, URL/token parsing, money formatting
flutter build apk --release       # build/app/outputs/flutter-apk/app-release.apk
```

`flutter create .` doesn't overwrite files that already exist (the manifest, MainActivity,
gradle files, lib/). If it asks about the `android/` folder, keep the committed versions.

Sideload:
- **Android TV / Google TV**: turn on Developer options (Settings > System > About > tap *Build* 7 times),
  turn on USB/network debugging, then `adb connect <tv-ip>:5555 && adb install -r app-release.apk`.
- **Fire TV**: Settings > My Fire TV > Developer options > ADB debugging = on (and "Apps from unknown sources"),
  then `adb connect <firetv-ip>:5555 && adb install -r app-release.apk`. You can also use the *Downloader* app with a URL to the APK.

Notes:
- The manifest declares `LEANBACK_LAUNCHER`, `android.software.leanback` / `android.hardware.touchscreen`
  as `required="false"`, `INTERNET`, `usesCleartextTraffic="true"` (LAN servers over plain http), and
  `FLAG_KEEP_SCREEN_ON` so the screen doesn't sleep.
- `res/drawable/banner.xml` (320x180dp: white logo tile with purple mark + white "Kinkit" wordmark on purple #4F46E5) and the launcher icon
  (`res/drawable/ic_launcher.xml`, adaptive version in `drawable-anydpi-v26/`) are vector art drawn from
  `brand/kinkit-logo.svg`; `lib/src/kinkit_logo.dart` draws the same logo in the header and pairing screen.
  Set up a real release `signingConfig` before store submission (sideload builds use the debug key).
- The layout is drawn on a fixed 960x540dp canvas and scaled to the screen (`TvCanvas`), with
  48dp/27dp overscan margins, so it looks the same on 720p, 1080p and 4K boxes.

## 4. Web build (Samsung Tizen / LG webOS / any browser)

`tv/web/` is the whole app: `index.html`, `styles.css`, `app.js` (ES5, no dependencies),
`config.xml` (Tizen), `appinfo.json` (webOS), and icons rendered from `brand/kinkit-logo.svg` (the same logo is inlined as SVG in `index.html`). It's laid out
on a 1920x1080 stage that scales to the window, with a 5% overscan margin.

**Quick test in any browser:** serve the folder (`python3 -m http.server -d tv/web 8080`) and open
`http://localhost:8080/?server=https://your-kinkit-server&k=TOKEN`. Arrow keys, Enter, Esc/Backspace
act as the remote. The backend allows cross-origin reads of the two TV endpoints (see section 6).

**Same-origin hosting (no CORS needed):** if `tv/web/` is served by the Kinkit server itself
(e.g. at `/tv-app/`), opening `/tv-app/?k=TOKEN` pairs itself using the page's own origin as the server.

### Samsung Tizen (2017+ TVs, Tizen 3.0+)
1. Install Tizen Studio with the *TV Extensions* and *Samsung Certificate Extension*.
2. Create a Samsung certificate profile (Tools > Certificate Manager). For your own TV, a *Samsung* author + distributor certificate that includes the TV's DUID.
3. On the TV: Apps > type `12345` on the remote > Developer mode **On**, enter your PC's IP, reboot the TV.
4. Package and install:
   ```bash
   cd tv/web
   tizen package -t wgt -s <certificate-profile> -- .
   sdb connect <tv-ip>
   tizen install -n KinkitTV.wgt -t <device-name-from-'sdb devices'>
   ```
   (Or in Tizen Studio: File > Import > Tizen > Tizen Project from this folder, then Run As > Tizen Web Application.)
- `config.xml` grants `internet` and `tv.inputdevice` (to register Play/Pause, CH+/-, RED, INFO keys),
  `<access origin="*">` and a CSP with `connect-src *` so it can reach the Kinkit server address entered at pairing.
  Change the `tizen:application id` / `package` (10 characters) to your own.
- BACK is key code **10009**. A short press on the dashboard exits via `tizen.application.getCurrentApplication().exit()`.

### LG webOS (webOS 3.0+)
1. Install the webOS TV CLI (`npm install -g @webos-tools/cli`, or the older `ares-cli` from the webOS TV SDK).
2. On the TV: install the **Developer Mode** app from the LG Content Store, sign in with an LG developer account, turn on Dev Mode + Key Server, then reboot.
3. Package and install:
   ```bash
   cd tv
   ares-setup-device                     # add the TV (IP, port 9922, passphrase from the Developer Mode app)
   ares-package web                      # -> app.kinkit.tv_1.0.0_all.ipk
   ares-install --device <tv> app.kinkit.tv_1.0.0_all.ipk
   ares-launch --device <tv> app.kinkit.tv
   ```
- `appinfo.json` sets `"disableBackHistoryAPI": true`, so BACK arrives as key code **461** and the app handles it.
  A short press on the dashboard calls `PalmSystem.platformBack()` to leave the app.
- Dev Mode sessions expire after 50 hours unless extended in the Developer Mode app.

## 5. API contract: fields consumed from `GET /api/tv/data?k=<token>`

No cookies and no custom headers; the token goes in the query string. `401` means the token is invalid or revoked (the apps unpair and show the pairing screen). Any other failure counts as offline (the apps keep showing the last cached payload).

```jsonc
{
  "year": 2026,                    // int, current year in the household time zone
  "month": 11,                     // int 1-12, current month in the household time zone
  "currency": "IDR",               // account display currency (IDR, USD, EUR, GBP, SGD, MYR, JPY, AUD, INR)
  "fx_rate": 1,                    // number, currency per 1 IDR, pinned for the household (absent if unknown)
  "display_name": "John Smith",    // string or null. Owner's name; header fallback when household_name is ""
  "household_name": "The Smiths",  // string, family name (default "<Name>'s Family"). Shown next to the logo
  "money_off": false,              // the family switched Money off (Settings > Features): report is zeroed, trend empty,
                                   //   and with no board the TV shows a short notice instead of the month pages
  "board": null,                   // widget board this link shows, or null = the classic month summary:
                                   //   {"id": 3, "name": "Living-room TV", "layout": {"background"?: "#rrggbb", "widgets": [{"id","type","w","h","text"?,"color"?: "#rrggbb"}]}}
                                   //   w = columns of 12 (1-12), h = rows (1-4); types: clock, agenda, reminders, chores,
                                   //   lists, meals, meal_requests, budget, goals, family, note (see backend-go/widgets.go)
  "cards": {},                     // with a board: {widgetType: {title, big?, big_amount? (IDR), caption?, empty?,
                                   //   rows: [{title, detail?, done?, alert?, amount? (IDR), pct? 0-100}]}}; clock and note
                                   //   are drawn by the client (clock from the device, note from layout.text)
  "report": {
    "total_income": 25000000,      // int, IDR      -> "Income" card (the plan: budget_income)
    "income_actual": 23500000,     // int, IDR, income received this month (total_income is the plan)
    "budgeted_expenses": 15000000, // int, IDR      -> "Budget" card, % of budget
    "savings": 4000000,            // int, IDR      -> "Savings" card
    "left_for_budgeting": 6000000, // int, IDR      -> "Left to budget"
    "expenses_list": [             // one row per category
      {
        "category_name": "Groceries",  // string
        "main_category": "Needs",      // string (parsed, not displayed yet)
        "allocation": 4000000,         // int, IDR budgeted this month
        "realization": 4350000         // int, IDR spent this month
      }
    ]
  },
  "trend": [                       // 6 months, oldest first, ending at year/month
    { "year": 2026, "month": 6, "income": 22000000, "expense": 12000000 }
  ]
}
```

**Widget board mode:** when `board` is not null both TV apps show only that board (greedy lines of up to 12 columns, scaled so the whole board fits the screen: `tv/flutter/lib/src/board_page.dart`, `pageBoard` in `tv/web/app.js`) instead of the month pages. The link picks its board under Settings › Data & devices (`PATCH /api/tv-tokens/{id}` `{board_id}`). A widget's optional `color` (`#rrggbb`) is its fill and the layout's optional `background` (`#rrggbb`) is the whole-screen backdrop; both apps pick white or dark text from the fill's brightness (`widget_colors.dart`, `boardTone` in `app.js`), and no colour means the default dark look. Still read-only.

Derived on the client: **Spent** = sum of `realization` across categories; **Budget remaining** = `budgeted_expenses - Spent`; the budget pages show categories with `allocation > 0 || realization > 0`, most-used-of-budget first; the top-5 expenses are sorted by `realization`.

Money: every amount is in **IDR**. Like the web app (`react/src/api.js` `formatRupiah`), the TV apps convert to `currency` with the household's pinned `fx_rate` from `/api/tv/data`; without it (older server) they use the public, read-only `GET /api/fx-rates` (`{"base":"IDR","rates":{"USD":0.000061,...}}`, no session, no account data), cached for 6 hours. Without a rate they show IDR rather than a wrong number. The amounts the TV shows are the converted household-currency totals; the TV apps ignore the per-entry currency on each spending, income or recurring entry, and `/api/tv/data` adds only `fx_rate` for this.

## 6. Backend notes

- **CORS:** `GET /api/tv/data` and `GET /api/fx-rates` (only those) send `Access-Control-Allow-Origin: *` (`publicCORS` in `backend-go/tvshare.go`), so the web build works from any origin, including `file://` in packaged Tizen/webOS apps. No credentials are allowed; the token is in the URL and the apps send only simple GETs, so no preflight is needed.
- **Default server:** build with `--dart-define=KINKIT_SERVER=https://your-server` (Flutter) or set `<html data-default-server="https://your-server">` in `tv/web/index.html` to pre-fill the server field on first pairing.
- **Signing (Flutter):** `android/key.properties` (storeFile, storePassword, keyAlias, keyPassword) switches release builds from the debug key to your keystore. Keep the same keystore so new APKs install as updates.
- **Plain http:** both viewers only pair over `http://` with a home-network host (IP address, `localhost`, `.local`/`.lan`/`.home`, single-label name). Public hosts need `https://`.
- **Mixed content:** an https-hosted web build can't call an http-only server. Use https, or host the web build on http too.
