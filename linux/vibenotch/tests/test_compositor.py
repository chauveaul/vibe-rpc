import json

import pytest

from vibenotch.compositor import Desktop, detect_backend, sway_focused_pid


def which_of(*tools):
    return lambda name: "/usr/bin/" + name if name in tools else None


@pytest.mark.parametrize("env, tools, want", [
    ({"HYPRLAND_INSTANCE_SIGNATURE": "x", "WAYLAND_DISPLAY": "w"}, ("hyprctl",), "hyprland"),
    ({"HYPRLAND_INSTANCE_SIGNATURE": "x"}, (), None),  # no hyprctl
    ({"SWAYSOCK": "/s", "WAYLAND_DISPLAY": "w"}, ("swaymsg",), "sway"),
    ({"NIRI_SOCKET": "/n", "WAYLAND_DISPLAY": "w"}, ("niri",), "niri"),
    ({"XDG_CURRENT_DESKTOP": "KDE", "WAYLAND_DISPLAY": "w"}, ("kdotool",), "kdotool"),
    ({"XDG_CURRENT_DESKTOP": "KDE", "WAYLAND_DISPLAY": "w"}, ("xdotool",), None),
    ({"DISPLAY": ":0"}, ("xdotool", "wmctrl", "xprop"), "xdotool"),
    ({"DISPLAY": ":0"}, ("wmctrl", "xprop"), "wmctrl"),
    ({"DISPLAY": ":0"}, ("wmctrl",), None),  # wmctrl needs xprop for the front window
    ({"XDG_CURRENT_DESKTOP": "GNOME", "WAYLAND_DISPLAY": "w", "DISPLAY": ":0"}, ("xdotool",), None),
    ({}, ("hyprctl", "swaymsg", "niri", "xdotool"), None),
])
def test_detect_backend(env, tools, want):
    assert detect_backend(env, which_of(*tools)) == want


def test_hyprland_wins_over_x11():
    env = {"HYPRLAND_INSTANCE_SIGNATURE": "x", "DISPLAY": ":0"}
    assert detect_backend(env, which_of("hyprctl", "xdotool")) == "hyprland"


class FakeRun:
    """Records commands and answers them from a table (None = failed)."""

    def __init__(self, answers=None):
        self.calls = []
        self.answers = answers or {}

    def __call__(self, cmd):
        self.calls.append(cmd)
        return self.answers.get(tuple(cmd), "")


def desktop(kind_env, tools, run):
    return Desktop(env=kind_env, which=which_of(*tools), run=run, clock=lambda: 100.0)


def test_focus_hyprland_and_sway():
    run = FakeRun()
    assert desktop({"HYPRLAND_INSTANCE_SIGNATURE": "x"}, ("hyprctl",), run).focus(42)
    assert run.calls == [["hyprctl", "dispatch", "focuswindow", "pid:42"]]
    run = FakeRun()
    assert desktop({"SWAYSOCK": "/s"}, ("swaymsg",), run).focus(42)
    assert run.calls == [["swaymsg", "[pid=42] focus"]]


def test_focus_niri_finds_the_window_id():
    windows = json.dumps([{"id": 7, "pid": 1}, {"id": 9, "pid": 42}])
    run = FakeRun({("niri", "msg", "--json", "windows"): windows})
    assert desktop({"NIRI_SOCKET": "/n"}, ("niri",), run).focus(42)
    assert run.calls[-1] == ["niri", "msg", "action", "focus-window", "--id", "9"]
    run = FakeRun({("niri", "msg", "--json", "windows"): windows})
    assert not desktop({"NIRI_SOCKET": "/n"}, ("niri",), run).focus(5)


@pytest.mark.parametrize("tool, env", [("xdotool", {"DISPLAY": ":0"}),
                                       ("kdotool", {"XDG_CURRENT_DESKTOP": "KDE", "WAYLAND_DISPLAY": "w"})])
def test_focus_xdotool_style_activates_the_last_window(tool, env):
    run = FakeRun({(tool, "search", "--pid", "42"): "100\n200\n"})
    assert desktop(env, (tool,), run).focus(42)
    assert run.calls[-1] == [tool, "windowactivate", "200"]
    run = FakeRun({(tool, "search", "--pid", "42"): None})
    assert not desktop(env, (tool,), run).focus(42)


def test_focus_wmctrl_matches_the_pid_column():
    listing = "0x01 0 41 host other\n0x02 0 42 host agent\n"
    run = FakeRun({("wmctrl", "-lp"): listing})
    assert desktop({"DISPLAY": ":0"}, ("wmctrl", "xprop"), run).focus(42)
    assert run.calls[-1] == ["wmctrl", "-ia", "0x02"]


def test_focus_without_backend_or_pid():
    run = FakeRun()
    assert not desktop({}, (), run).focus(42)
    assert not desktop({"SWAYSOCK": "/s"}, ("swaymsg",), run).focus(0)
    assert run.calls == []


def test_front_pid_per_backend_and_cache():
    run = FakeRun({("hyprctl", "-j", "activewindow"): '{"pid": 314}'})
    d = desktop({"HYPRLAND_INSTANCE_SIGNATURE": "x"}, ("hyprctl",), run)
    assert d.front_pid() == 314 and d.front_pid() == 314
    assert len(run.calls) == 1  # cached for half a second

    run = FakeRun({("xprop", "-root", "_NET_ACTIVE_WINDOW"): "_NET_ACTIVE_WINDOW(WINDOW): window id # 0x3a, 0x0",
                   ("xprop", "-id", "0x3a", "_NET_WM_PID"): "_NET_WM_PID(CARDINAL) = 77"})
    assert desktop({"DISPLAY": ":0"}, ("wmctrl", "xprop"), run).front_pid() == 77

    run = FakeRun({("niri", "msg", "--json", "focused-window"): "null"})
    assert desktop({"NIRI_SOCKET": "/n"}, ("niri",), run).front_pid() is None


def test_sway_focused_pid_walks_floating_nodes():
    tree = {"nodes": [{"nodes": [{"pid": 1}]}], "floating_nodes": [{"focused": True, "pid": 9}]}
    assert sway_focused_pid(tree) == 9
    run = FakeRun({("swaymsg", "-t", "get_tree", "-r"): json.dumps(tree)})
    assert desktop({"SWAYSOCK": "/s"}, ("swaymsg",), run).front_pid() == 9


def test_is_front_app_by_pid_or_executable():
    run = FakeRun({("hyprctl", "-j", "activewindow"): '{"pid": 50}'})
    d = desktop({"HYPRLAND_INSTANCE_SIGNATURE": "x"}, ("hyprctl",), run)
    exe = {50: "/usr/bin/kitty"}.get
    assert d.is_front_app(50, None, exe_of=exe)
    assert d.is_front_app(0, "/usr/bin/kitty", exe_of=exe)
    assert not d.is_front_app(51, "/usr/bin/foot", exe_of=exe)
    assert not desktop({}, (), FakeRun()).is_front_app(50, "/usr/bin/kitty", exe_of=exe)
