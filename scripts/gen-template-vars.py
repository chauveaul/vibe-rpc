#!/usr/bin/env python3
"""Regenerate docs/template-variables.md from `vibe-rpc vars`.

    python3 scripts/gen-template-vars.py          # rewrite the page
    python3 scripts/gen-template-vars.py --check  # exit 1 if the page is out of date

The variable names come from the binary (built from this checkout and run against an empty
home directory, so no personal values are read). The descriptions live in DESCRIPTIONS below:
a variable the binary prints without a description fails the run, so new variables get
documented. Run from anywhere; needs Go.
"""

import os
import re
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PAGE = os.path.join(ROOT, "docs", "template-variables.md")

# (group, description) per variable. Groups appear in this order.
GROUPS = ["Session", "Current tool and file", "Agents", "Several agents", "Today and this week",
          "Lifetime", "Streaks and milestones", "Code", "Goals and budget", "Other"]

DESCRIPTIONS = {
    # Session
    "status": ("Session", "Status key: `working`, `thinking`, `compacting`, `notification`, `idle`, `shipped`, `dual`, `stale`, `trigger`"),
    "statusVerbose": ("Session", "The status in words, e.g. `Using Edit`, `Waiting on you`, `Idle · 5m`"),
    "statusIcon": ("Session", "The status's entry in `statusIcons` (the small badge), or the status"),
    "project": ("Session", "Project name from the working directory (after privacy rules), or `appName`"),
    "projectPretty": ("Session", "Same as `{project}`"),
    "cwd": ("Session", "The working directory, empty when it would show your user name"),
    "gitRepo": ("Session", "The repository name: from its GitHub remote, else the folder name"),
    "gitBranch": ("Session", "The current git branch"),
    "model": ("Session", "The raw model id"),
    "modelPretty": ("Session", "The model's display name, e.g. `Opus 4.5`"),
    "appName": ("Session", "The `appName` setting"),
    "source": ("Session", "The agent key: `antigravity`, `claude`, `opencode`, `codex`, `copilot`, `jcode`"),
    "sourcePretty": ("Session", "The agent's name, e.g. `Claude Code`"),
    "duration": ("Session", "Session length, e.g. `1h 12m`"),
    "durationHours": ("Session", "Session length in hours, e.g. `1.2h`"),
    "messages": ("Session", "Prompts in this session"),
    "messagesLabel": ("Session", "`12 prompts`"),
    "tools": ("Session", "Tool calls in this session"),
    "toolsLabel": ("Session", "`40 tool calls`"),
    "tokens": ("Session", "Tokens in this session, cache included"),
    "tokensFmt": ("Session", "`{tokens}` shortened, e.g. `1.2M`"),
    "tokensLabel": ("Session", "`1.2M tokens`, empty before the first count"),
    "filesOpened": ("Session", "Distinct files opened in this session"),
    "filesEdited": ("Session", "Distinct files edited in this session"),
    "filesEditedLabel": ("Session", "`3 edits`"),
    "filesRead": ("Session", "Distinct files read in this session"),
    "filesReadLabel": ("Session", "`5 file reads`"),
    "concurrent": ("Session", "Live sessions right now"),
    "compactTriggerLabel": ("Session", "Why context is being compacted: `manual compaction`, `auto-compaction` or `context squeeze`"),
    "justShippedKind": ("Session", "What was just shipped: `commit`, `push`, `pr`, `issue` or `tag`"),
    "justShippedLabel": ("Session", "e.g. `Pushed to main`, `Opened a pull request`"),
    "lastCommit": ("Session", "Subject of the commit just made"),
    # Current tool and file
    "currentTool": ("Current tool and file", "The raw tool name, e.g. `edit_file`"),
    "currentToolPretty": ("Current tool and file", "The tool's display name, e.g. `Edit`"),
    "toolMs": ("Current tool and file", "How long the current tool has run, in ms"),
    "toolElapsed": ("Current tool and file", "The same as text once it passes 5 seconds, e.g. `12s`"),
    "currentFile": ("Current tool and file", "The current file's name (vibe-rpc only keeps basenames)"),
    "currentFilePretty": ("Current tool and file", "The current file, at most three path segments"),
    "fileName": ("Current tool and file", "The current file's name"),
    "fileExt": ("Current tool and file", "Its extension, lowercase, e.g. `.go`"),
    "fileLang": ("Current tool and file", "Its language, e.g. `Go`"),
    "fileLangUpper": ("Current tool and file", "Its language in capitals"),
    # Agents
    "agyProject": ("Agents", "Antigravity's project"),
    "agyModel": ("Agents", "Antigravity's model, or `Antigravity`"),
    "agyFile": ("Agents", "Antigravity's current file"),
    "agyTool": ("Agents", "Antigravity's current tool"),
    "agySessions": ("Agents", "Antigravity sessions, all time"),
    "agyHours": ("Agents", "Antigravity active hours, all time"),
    "claudeProject": ("Agents", "Claude Code's project"),
    "claudeModel": ("Agents", "Claude Code's model, or `Claude`"),
    "claudeFile": ("Agents", "Claude Code's current file"),
    "claudeTool": ("Agents", "Claude Code's current tool"),
    "claudeSessions": ("Agents", "Claude Code sessions, all time"),
    "claudeHours": ("Agents", "Claude Code active hours, all time"),
    # Several agents
    "sourcesActiveLabel": ("Several agents", "The working agents, e.g. `Claude Code & Codex`"),
    "dualTargets": ("Several agents", "What each agent works on: files, or projects when there's no file"),
    "dualModels": ("Several agents", "Their models, e.g. `Gemini 3 Pro + Opus 4.5`"),
    "dualProjects": ("Several agents", "Their projects"),
    "dualFiles": ("Several agents", "Their current files"),
    # Today and this week
    "todayActiveMs": ("Today and this week", "Active time today, in ms"),
    "todayHours": ("Today and this week", "Active time today, e.g. `3.4h`"),
    "todayPrompts": ("Today and this week", "Prompts today"),
    "todayPromptsLabel": ("Today and this week", "`42 prompts`"),
    "todayTokens": ("Today and this week", "Tokens today"),
    "todayTokensFmt": ("Today and this week", "Tokens today, shortened"),
    "todayCost": ("Today and this week", "API-equivalent cost today, in dollars"),
    "todayCostFmt": ("Today and this week", "The same, formatted, e.g. `$4.20`"),
    "weekActiveMs": ("Today and this week", "Active time this week, in ms"),
    "weekHours": ("Today and this week", "Active time this week"),
    "weekPrompts": ("Today and this week", "Prompts this week"),
    "weekPromptsLabel": ("Today and this week", "`120 prompts`"),
    "weekTokens": ("Today and this week", "Tokens this week"),
    "weekTokensFmt": ("Today and this week", "Tokens this week, shortened"),
    "weekCost": ("Today and this week", "Cost this week, in dollars"),
    "weekCostFmt": ("Today and this week", "Cost this week, formatted"),
    "weekdayLabel": ("Today and this week", "Today's weekday, e.g. `Monday`"),
    # Lifetime
    "allHours": ("Lifetime", "Active hours, all time"),
    "allWallHours": ("Lifetime", "Wall-clock session hours, all time"),
    "allSessions": ("Lifetime", "Sessions, all time"),
    "allSessionsLabel": ("Lifetime", "`746 sessions`"),
    "allMessages": ("Lifetime", "Prompts, all time"),
    "allMessagesFmt": ("Lifetime", "Prompts, shortened"),
    "allTools": ("Lifetime", "Tool calls, all time"),
    "allToolsFmt": ("Lifetime", "Tool calls, shortened"),
    "allFiles": ("Lifetime", "Distinct files touched, all time"),
    "allFilesFmt": ("Lifetime", "The same, shortened"),
    "allTokens": ("Lifetime", "Tokens, all time, cache included"),
    "allTokensFmt": ("Lifetime", "The same, shortened"),
    "allFreshTokens": ("Lifetime", "Input and output tokens, all time, without cache"),
    "allFreshTokensFmt": ("Lifetime", "The same, shortened"),
    "allCachePct": ("Lifetime", "Share of tokens served from cache, 0-100"),
    "allCachePctLabel": ("Lifetime", "`99% from cache`"),
    "allCost": ("Lifetime", "API-equivalent cost, all time, in dollars"),
    "allCostFmt": ("Lifetime", "The same, formatted, e.g. `$2.34k`"),
    "modelSplitLabel": ("Lifetime", "Top three models by cost share, e.g. `Opus 4.5 70% · Sonnet 4.5 20%`"),
    "daysSinceFirst": ("Lifetime", "Days since your first recorded session"),
    "daysSinceFirstLabel": ("Lifetime", "`Day 335`"),
    # Streaks and milestones
    "streak": ("Streaks and milestones", "Current streak of active days"),
    "streakLabel": ("Streaks and milestones", "`12-day streak`, or `no streak`"),
    "longestStreak": ("Streaks and milestones", "Longest streak"),
    "streakIsMilestone": ("Streaks and milestones", "`1` on a milestone streak (every 7 days, 30, 60, 100, 365), else `0`"),
    "sessionMilestoneHit": ("Streaks and milestones", "`1` for five minutes after the session passes 1, 2, 3, 5, 8 or 12 hours"),
    "sessionMilestoneLabel": ("Streaks and milestones", "`2-hour session`"),
    # Code
    "linesAdded": ("Code", "Lines added by agents, all time"),
    "linesAddedFmt": ("Code", "The same, shortened"),
    "linesRemoved": ("Code", "Lines removed, all time"),
    "linesRemovedFmt": ("Code", "The same, shortened"),
    "linesNet": ("Code", "Lines added minus removed"),
    "linesNetFmt": ("Code", "The same, signed and shortened"),
    "topLanguage": ("Code", "Most edited language"),
    "topLanguageEdits": ("Code", "Edits in that language"),
    "topEditedFile": ("Code", "Most edited file name"),
    "topEditedCount": ("Code", "Its edit count"),
    "topEditedCountLabel": ("Code", "`18 edits`"),
    "topEditedAgeLabel": ("Code", "`edited today`, `edited yesterday` or `3d since last edit`"),
    # Goals and budget
    "goalLabel": ("Goals and budget", "Progress toward your goal, e.g. `2.5h / 4h · 63%`; empty with no goal"),
    "goalHit": ("Goals and budget", "`1` once the goal is reached"),
    "budgetLabel": ("Goals and budget", "Month-to-date spend against your budget, e.g. `$42 / $100 · 42%`"),
    # Other
    "empty": ("Other", "A single space, for a line you want blank"),
}


def var_names():
    """Build vibe-rpc from this checkout and list its template variables."""
    with tempfile.TemporaryDirectory() as tmp:
        exe = os.path.join(tmp, "vibe-rpc")
        subprocess.run(["go", "build", "-o", exe, "./cmd/vibe-rpc"], cwd=ROOT, check=True)
        home = os.path.join(tmp, "home")
        os.mkdir(home)
        env = {
            "PATH": os.environ.get("PATH", ""),
            "HOME": home,
            "XDG_CONFIG_HOME": os.path.join(home, ".config"),
            "VIBE_RPC_CONFIG": os.path.join(tmp, "config.json"),
            "VIBE_RPC_DATA_DIR": os.path.join(tmp, "data"),
            "VIBE_RPC_STATE_DIR": os.path.join(tmp, "state"),
            "VIBE_RPC_NO_AUTOSTART": "1",
        }
        out = subprocess.run([exe, "vars"], cwd=tmp, env=env, check=True,
                             capture_output=True, text=True).stdout
    names = re.findall(r"^\{(\w+)\s*\}", out, re.M)
    if not names:
        sys.exit("gen-template-vars: `vibe-rpc vars` printed no variables")
    return names


def render(names):
    missing = [n for n in names if n not in DESCRIPTIONS]
    if missing:
        sys.exit("gen-template-vars: add descriptions for: " + ", ".join(missing))
    gone = sorted(set(DESCRIPTIONS) - set(names))
    if gone:
        print("gen-template-vars: no longer printed, dropping: " + ", ".join(gone), file=sys.stderr)
    lines = [
        "# Template variables",
        "",
        "<!-- Generated by scripts/gen-template-vars.py from `vibe-rpc vars`. Don't edit by hand. -->",
        "",
        "Card text, button labels and `vibe-rpc statusline --template` take `{variable}`",
        "placeholders. `vibe-rpc vars` prints every variable with its live value. An unknown",
        "variable stays as written, and a `·` next to an empty one disappears.",
        "",
        "A rotation frame's `requires` hides the frame while a variable it names is empty or `0`",
        "([Configuration](configuration.md#the-card)).",
        "",
    ]
    for group in GROUPS:
        rows = [n for n in names if DESCRIPTIONS[n][0] == group]
        if not rows:
            continue
        lines += [f"## {group}", "", "| Variable | Value |", "| --- | --- |"]
        lines += [f"| `{{{n}}}` | {DESCRIPTIONS[n][1]} |" for n in sorted(rows, key=str.lower)]
        lines.append("")
    return "\n".join(lines)


def main():
    page = render(var_names())
    if "--check" in sys.argv[1:]:
        with open(PAGE, encoding="utf-8") as f:
            if f.read() != page:
                sys.exit("docs/template-variables.md is out of date: run python3 scripts/gen-template-vars.py")
        return
    with open(PAGE, "w", encoding="utf-8") as f:
        f.write(page)
    print(f"wrote {os.path.relpath(PAGE, ROOT)}")


if __name__ == "__main__":
    main()
