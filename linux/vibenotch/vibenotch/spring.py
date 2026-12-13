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
