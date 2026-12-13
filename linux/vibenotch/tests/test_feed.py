import os

import pytest

from vibenotch.cli import parse_args
from vibenotch.feed import LineDecoder, binary_candidates, fget, locate_binary
from vibenotch.system import Store, child_env


def test_decoder_splits_lines_and_skips_junk():
    d = LineDecoder()
    out = d.push(b'{"a": 1}\n\n  \nnot json\n[1, 2]\n"str"\n{"b": 2}\n')
    assert out == [{"a": 1}, {"b": 2}]
    assert d.buf == b""


def test_decoder_waits_for_the_rest_of_a_line():
    d = LineDecoder()
    assert d.push(b'{"status": "wor') == []
    assert d.push(b'king"}\n{"x"') == [{"status": "working"}]
    assert d.buf == b'{"x"'
    d.reset()
    assert d.push(b': 1}\n') == []  # the half line was dropped on reset


def test_decoder_handles_utf8_split_across_chunks():
    data = '{"project": "café"}\n'.encode()
    d = LineDecoder()
    assert d.push(data[:15]) == []
    assert d.push(data[15:]) == [{"project": "café"}]


def test_fget():
    f = {"usage": {"claude": {"source": "statusline", "pct": 0}}}
    assert fget(f, "usage", "claude", "source") == "statusline"
    assert fget(f, "usage", "claude", "pct") == 0
    assert fget(f, "usage", "nope", "source") is None
    assert fget(f, "usage", "claude", "source", "deeper", default="d") == "d"
    assert fget(None, "usage", default=3) == 3


def test_store_round_trip(tmp_path):
    p = str(tmp_path / "state" / "vibenotch.json")
    s = Store(p)
    assert s.get("k", 1) == 1
    s.set("k", {"x": 2})
    assert Store(p).get("k") == {"x": 2}
    assert oct(os.stat(p).st_mode & 0o777) == "0o600"


def test_store_ignores_bad_file(tmp_path):
    p = tmp_path / "vibenotch.json"
    p.write_text("[1, 2]")
    assert Store(str(p)).data == {}


def test_locate_binary_prefers_explicit_then_remembers(tmp_path):
    exe = tmp_path / "vibe-rpc"
    exe.write_text("#!/bin/sh\n")
    exe.chmod(0o755)
    store = Store(str(tmp_path / "s.json"))
    got = locate_binary(store, str(exe), env={}, which=lambda n: None, home=str(tmp_path / "home"))
    assert got == str(exe) and store.get("vibeRpcBinary") == str(exe)
    # Next time, without --vibe-rpc, the remembered path is used.
    assert locate_binary(store, None, env={}, which=lambda n: None, home=str(tmp_path / "home")) == str(exe)


def test_binary_candidates_order():
    store = Store(os.devnull)
    c = binary_candidates("/x", store, env={"VIBE_RPC_BIN": "/env", "USER": "me"}, which=lambda n: "/path", home="/h")
    assert c[:4] == ["/x", "/env", None, "/path"]
    assert "/etc/profiles/per-user/me/bin/vibe-rpc" in c and "/h/.local/bin/vibe-rpc" in c


def test_child_env_undoes_the_x11_fallback(monkeypatch):
    monkeypatch.setenv("VIBENOTCH_REEXEC", "1")
    monkeypatch.setenv("GDK_BACKEND", "x11")
    monkeypatch.setenv("VIBENOTCH_ORIG_GDK_BACKEND", "")
    env = child_env()
    assert "VIBENOTCH_REEXEC" not in env and "GDK_BACKEND" not in env
    monkeypatch.setenv("VIBENOTCH_ORIG_GDK_BACKEND", "wayland")
    assert child_env()["GDK_BACKEND"] == "wayland"


def test_parse_args():
    a = parse_args(["--vibe-rpc", "/bin/v", "--edge", "left", "--offset", "1.5", "--preview", "alert"])
    assert a == {"vibe_rpc": "/bin/v", "preview": "alert", "edge": "left", "offset": 1.0}
    assert parse_args(["--edge", "middle"])["edge"] is None
    assert parse_args(["--offset", "abc"])["offset"] is None


def test_help_prints_usage(capsys):
    with pytest.raises(SystemExit):
        parse_args(["--help"])
    assert "--preview MODE" in capsys.readouterr().out
