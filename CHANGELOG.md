# Changelog

## 2.5.1

- **Checks spread over the day**: each subscription now has its own time
  within its interval, so XDL no longer checks every account at the same
  hour. Subscriptions you have move to their own time after their next check.
- **Simpler update window**: the button that skips a version just says
  "Skip"; the version is already shown at the top.

## 2.5.0

- **Subscribe to everything you downloaded**: Subscriptions → Subscribe All
  Downloaded… (or `xdl sub add -downloaded [interval]`) subscribes to every
  account XDL has downloaded from, daily by default. Existing subscriptions,
  paused ones too, stay as they are, and authors whose posts only came from
  likes or bookmarks are left out.

## 2.4.0

- **Redesigned desktop UI**: XDL now uses a dedicated obsidian dark and light
  theme matching its app icon, with a framed sidebar carrying the app mark,
  an active job mini-card, rounded tables, media filter chips on New Download,
  readable selected rows, search filtering in Logs, and cleaner Settings tabs.
- **Built-in update experience**: checking for updates and installing new
  versions now live inside XDL instead of a separate popup window. When a new
  signed release is found, a card appears in the sidebar and Settings, the
  menu bar item updates, and the in-app update sheet displays formatted
  release notes, live download speed with background downloading, Ed25519
  verification progress, and active-job-aware restart prompts.

## 2.3.3

- **Renamed accounts are followed**: XDL now keeps an account's numeric ID,
  which stays when its handle changes. When a subscription's handle leads
  nowhere, or a fetch finds an account the library has under another
  handle, XDL moves everything to the new one: the saved timelines (merged,
  so deleted posts stay), the subscriptions, the download history and the
  files XDL downloaded. No file is overwritten.

## 2.3.2

- **A suspended account is reported once**: a subscription whose account
  is suspended, deactivated or gone no longer fails every hour with a
  notification each time. XDL notifies the first time, then checks quietly
  — at most daily, and weekly once it has been gone for a week — and
  downloads again as soon as the account is back. The Subscriptions page
  and `xdl sub list` show since when it has been unavailable.

## 2.3.1

- **A menu bar icon in XDL's colors**: the logo's X, a falling bar and a
  lightning bolt, in place of the download arrow. While a job runs, the
  ring spins or fills with its progress around the bolt; a check shows
  when it is done.

## 2.3.0

- **All of XDL is its own code now**: the downloads, the library and the
  FFmpeg / ExifTool integration are rewritten, and nothing of
  Twitter-X-Media-Batch-Downloader is left. File names and folders stay as
  they were, so downloads made before are still found and skipped.
- **No downloaded programs**: the FFmpeg that older versions installed came
  from builds afkarxyz uploaded; XDL deletes it. FFmpeg and ExifTool now
  come from your package manager (`brew install ffmpeg exiftool`, `winget
  install Gyan.FFmpeg OliverBetz.ExifTool`, `apt install ffmpeg
  libimage-exiftool-perl`); Settings → Dependencies shows the command.
- **One data folder**: the library moves from `~/.twitterxmediabatchdownloader`
  to XDL's folder (`~/Library/Application Support/XDL` on macOS), and the
  auth token to the keychain entry "XDL", by themselves.

## 2.2.0

- **Automatic updates**: XDL checks for a new version in the background
  and offers to install it, with its release notes, as Sparkle does on the
  Mac (macOS, Windows, and Linux installs from `install.sh`). Settings →
  General has "Check for Updates…" and the automatic checks; the menu bar
  icon has "Check for Updates…" too. Updates are signed: XDL installs only
  what its release key signed.

## 2.1.0

- **Profile page**: open an account from the Library to see its profile and
  its media as a grid of thumbnails, filter by type, and look through it in
  a viewer that plays videos; download one item, a selection or all of it.

## 2.0.1

- **Security fix**: XDL no longer downloads or runs xtractor, which uploaded
  users' auth tokens to its author. XDL reads X with its own open-source
  code, and deletes the xtractor older versions left. Revoke any token used
  with 2.0.0.
