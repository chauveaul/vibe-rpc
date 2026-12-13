"""Springs: SwiftUI's .spring(response: 0.38, dampingFraction: 0.82)."""

import math


class Spring:
    RESPONSE = 0.38
    DAMPING = 0.82

    def __init__(self, value):
        self.value = float(value)
        self.target = float(value)
        self.velocity = 0.0

    def set(self, target, animate=True):
        self.target = float(target)
        if not animate:
            self.value, self.velocity = self.target, 0.0

    def step(self, dt):
        """Advances dt seconds; returns True while still moving."""
        if self.value == self.target and self.velocity == 0:
            return False
        omega = 2 * math.pi / self.RESPONSE
        k, c = omega * omega, 2 * self.DAMPING * omega
        steps = max(1, int(dt / (1 / 240.0)))
        h = dt / steps
        for _ in range(steps):
            a = -k * (self.value - self.target) - c * self.velocity
            self.velocity += a * h
            self.value += self.velocity * h
        scale = max(1.0, abs(self.target))
        if abs(self.value - self.target) < 0.002 * scale and abs(self.velocity) < 0.05 * scale:
            self.value, self.velocity = self.target, 0.0
            return False
        return True


# --- Activity bars (ActivityBars in Views.swift) ------------------------------
#
# Four little bars beside the live timer, like a now-playing indicator: lively
# while working, slower while thinking, breathing together while waiting on
# you, still when idle or when animations are off.

BARS_REST = (0.45, 0.85, 0.6, 0.35)


def bars_style(status):
    if status in ("working", "trigger", "dual", "compacting"):
        return "busy"
    if status == "thinking":
        return "slow"
    if status == "notification":
        return "breathe"
    return "still"


def bar_level(style, i, t, animate=True):
    """Bar i's height as a fraction of the tallest, at time t (seconds)."""
    if not animate or style == "still":
        return BARS_REST[i]
    if style == "busy":
        speeds = (6.3, 8.1, 5.4, 7.2)
        return 0.3 + 0.7 * abs(math.sin(t * speeds[i] + i * 1.3))
    if style == "slow":
        speeds = (2.6, 3.4, 2.2, 3.0)
        return 0.35 + 0.55 * abs(math.sin(t * speeds[i] + i * 0.8))
    return BARS_REST[i] * (0.55 + 0.45 * (0.5 + 0.5 * math.sin(t * 2.4)))
