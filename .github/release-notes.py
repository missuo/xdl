#!/usr/bin/env python3
"""Writes a GitHub release's notes, in Markdown, to stdout.

    release-notes.py v2.5.0 [dist]

What's new comes from the version's section of CHANGELOG.md (required: the
script fails without one), the commits from git since the version before,
and the downloads from the files in dist, if given. Run it in a clone with
the whole history and its tags.
"""
import os
import re
import subprocess
import sys

REPO = os.environ.get("GITHUB_REPOSITORY", "missuo/xdl")
URL = f"https://github.com/{REPO}"
CJK = re.compile(r"[\u3400-\u9fff]")

DOWNLOADS = [
    ("macOS 13+ (Apple silicon and Intel)", "XDL-{v}-macos-universal.dmg"),
    ("macOS, zipped app", "XDL-{v}-macos-universal.zip"),
    ("Windows installer (x64)", "XDL-{v}-windows-amd64-setup.exe"),
    ("Windows installer (ARM64)", "XDL-{v}-windows-arm64-setup.exe"),
    ("Windows portable (x64)", "XDL-{v}-windows-amd64-portable.zip"),
    ("Windows portable (ARM64)", "XDL-{v}-windows-arm64-portable.zip"),
    ("Linux .deb (x64)", "xdl_{v}_linux_amd64.deb"),
    ("Linux .deb (ARM64)", "xdl_{v}_linux_arm64.deb"),
    ("Linux tarball (x64)", "xdl-{v}-linux-amd64.tar.gz"),
    ("Linux tarball (ARM64)", "xdl-{v}-linux-arm64.tar.gz"),
    ("CLI, macOS (Apple silicon)", "xdl-cli-{v}-darwin-arm64.tar.gz"),
    ("CLI, macOS (Intel)", "xdl-cli-{v}-darwin-amd64.tar.gz"),
    ("CLI, Linux (x64)", "xdl-cli-{v}-linux-amd64.tar.gz"),
    ("CLI, Linux (ARM64)", "xdl-cli-{v}-linux-arm64.tar.gz"),
    ("CLI, Windows (x64)", "xdl-cli-{v}-windows-amd64.zip"),
    ("CLI, Windows (ARM64)", "xdl-cli-{v}-windows-arm64.zip"),
    ("Chrome extension", "xdl-chrome-extension-{v}.zip"),
]


def git(*args):
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True, encoding="utf-8").stdout.strip()


def changelog(version):
    """The version's entries, each on one line: GitHub shows a release's
    line breaks, and the changelog is wrapped."""
    text = open("CHANGELOG.md", encoding="utf-8").read()
    m = re.search(rf"^## {re.escape(version)}[ \t]*\n(.*?)(?=^## |\Z)", text, re.M | re.S)
    if not m or not m[1].strip():
        sys.exit(f'CHANGELOG.md has no "## {version}" section')
    entries = []
    for line in m[1].strip().splitlines():
        if line.startswith("- ") or not entries:
            entries.append(line.strip())
        elif line.strip():
            entries[-1] += " " + line.strip()
    return entries


def main():
    tag = sys.argv[1]
    dist = sys.argv[2] if len(sys.argv) > 2 else None
    version = tag.removeprefix("v")
    entries = changelog(version)
    out = []

    english = [e for e in entries if not CJK.search(e)]
    chinese = [e for e in entries if CJK.search(e)]
    if english:
        out += ["## What's new", "", *english, ""]
    if chinese:
        out += ["## 更新内容", "", *chinese, ""]

    # Before the tag exists (a trial run), describe HEAD.
    known = git("tag", "--list", tag) == tag
    head = tag if known else "HEAD"
    try:
        previous = git("describe", "--tags", "--abbrev=0", "--match", "v*", f"{head}^" if known else head)
    except subprocess.CalledProcessError:
        previous = ""
    if previous:
        commits = []
        for line in git("log", "--no-merges", "--format=%H%x09%s", f"{previous}..{head}").splitlines():
            sha, subject = line.split("\t", 1)
            if not subject.startswith("chore(release)"):
                commits.append(f"- {subject} ([`{sha[:7]}`]({URL}/commit/{sha}))")
        if commits:
            out += [f"## Commits since {previous}", "", *commits, ""]

    if dist:
        rows = []
        for label, pattern in DOWNLOADS:
            name = pattern.format(v=version)
            path = os.path.join(dist, name)
            if not os.path.exists(path):
                sys.exit(f"{path} is missing")
            size = os.path.getsize(path)
            size = f"{size / 1e6:.1f} MB" if size >= 1e6 else f"{size / 1e3:.0f} KB"
            rows.append(f"| {label} | [{name}]({URL}/releases/download/{tag}/{name}) | {size} |")
        out += ["## Downloads", "", "| | File | Size |", "|---|---|--:|", *rows, ""]
        out += [
            f"Docker (amd64, arm64): `docker pull ghcr.io/{REPO.lower()}:{version}`", "",
            "XDL 2.2.0 and later update themselves: the `.delta` and `update-*.json` files are for that. "
            f"[SHA256SUMS.txt]({URL}/releases/download/{tag}/SHA256SUMS.txt) has every file's checksum.", "",
        ]
    if previous:
        out.append(f"**Full changelog**: {URL}/compare/{previous}...{tag}")
    sys.stdout.reconfigure(encoding="utf-8")
    print("\n".join(out).rstrip())


main()
