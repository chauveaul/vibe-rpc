"""Sleep and screen lock (logind), so overnight limit resets wait for you."""

import os

from .gtk import Gio, GLib


class Presence:
    def __init__(self, on_change):
        self.on_change = on_change
        self.asleep = False
        self.screensaver = False
        self.locked = False
        self.session_path = None
        self.system = None
        try:
            self.system = Gio.bus_get_sync(Gio.BusType.SYSTEM, None)
        except GLib.Error:
            pass
        if self.system is not None:
            self.system.signal_subscribe("org.freedesktop.login1", "org.freedesktop.login1.Manager",
                                         "PrepareForSleep", "/org/freedesktop/login1", None,
                                         Gio.DBusSignalFlags.NONE, self._sleep, None)
            self.session_path = self._find_session()
            if self.session_path:
                for sig in ("Lock", "Unlock"):
                    self.system.signal_subscribe("org.freedesktop.login1", "org.freedesktop.login1.Session",
                                                 sig, self.session_path, None, Gio.DBusSignalFlags.NONE,
                                                 self._lock, None)
                self.system.signal_subscribe("org.freedesktop.login1", "org.freedesktop.DBus.Properties",
                                             "PropertiesChanged", self.session_path, None,
                                             Gio.DBusSignalFlags.NONE, self._props, None)
                self.locked = self._locked_hint()
        try:
            session = Gio.bus_get_sync(Gio.BusType.SESSION, None)
            for iface in ("org.freedesktop.ScreenSaver", "org.gnome.ScreenSaver"):
                session.signal_subscribe(None, iface, "ActiveChanged", None, None, Gio.DBusSignalFlags.NONE,
                                         self._screensaver, None)
        except GLib.Error:
            pass

    @property
    def away(self):
        return self.asleep or self.screensaver or self.locked

    def _call(self, path, iface, method, params, reply):
        return self.system.call_sync("org.freedesktop.login1", path, iface, method, params,
                                     GLib.VariantType.new(reply), Gio.DBusCallFlags.NONE, 1000, None)

    def _find_session(self):
        sid = os.environ.get("XDG_SESSION_ID")
        try:
            if sid:
                return self._call("/org/freedesktop/login1", "org.freedesktop.login1.Manager", "GetSession",
                                  GLib.Variant("(s)", (sid,)), "(o)").unpack()[0]
        except GLib.Error:
            pass
        try:  # started by the daemon's systemd user unit: use the user's display session
            v = self._call("/org/freedesktop/login1/user/self", "org.freedesktop.DBus.Properties", "Get",
                           GLib.Variant("(ss)", ("org.freedesktop.login1.User", "Display")), "(v)")
            path = v.unpack()[0][1]
            return path if path and path != "/" else None
        except (GLib.Error, IndexError, TypeError):
            return None

    def _locked_hint(self):
        try:
            v = self._call(self.session_path, "org.freedesktop.DBus.Properties", "Get",
                           GLib.Variant("(ss)", ("org.freedesktop.login1.Session", "LockedHint")), "(v)")
            return bool(v.unpack()[0])
        except GLib.Error:
            return False

    def _sleep(self, conn, sender, path, iface, signal_name, params, data):
        self.asleep = bool(params.unpack()[0])
        self.on_change(not self.asleep)

    def _lock(self, conn, sender, path, iface, signal_name, params, data):
        self.locked = signal_name == "Lock"
        self.on_change(not self.locked)

    def _props(self, conn, sender, path, iface, signal_name, params, data):
        changed = params.unpack()[1]
        if "LockedHint" in changed:
            self.locked = bool(changed["LockedHint"])
            self.on_change(not self.locked)

    def _screensaver(self, conn, sender, path, iface, signal_name, params, data):
        self.screensaver = bool(params.unpack()[0])
        self.on_change(not self.screensaver)
