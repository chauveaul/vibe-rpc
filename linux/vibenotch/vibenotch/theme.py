"""Colours and fonts (the palette in Views.swift). Kept apart from the
drawing code so the look can change without touching layout or behaviour."""


def gray(v, a=1.0):
    return (v, v, v, a)


def with_alpha(c, a):
    return (c[0], c[1], c[2], c[3] * a)


class Palette:
    text = gray(0.96)
    soft = gray(0.78)
    mute = gray(0.55)
    faint = gray(0.37)
    card = (1, 1, 1, 0.06)
    border = (1, 1, 1, 0.09)
    green = (0.29, 0.87, 0.50, 1)
    amber = (0.98, 0.80, 0.08, 1)
    orange = (0.98, 0.57, 0.24, 1)
    red = (0.97, 0.44, 0.44, 1)
    white = (1, 1, 1, 1)
    black = (0, 0, 0, 1)

    @staticmethod
    def limit_color(threshold):
        if threshold >= 100:
            return Palette.red
        if threshold >= 95:
            return Palette.orange
        return Palette.amber

    @staticmethod
    def status_color(s):
        if s in ("working", "thinking", "compacting", "dual", "trigger"):
            return Palette.green
        if s == "notification":
            return Palette.amber
        if s == "shipped":
            return Palette.white
        return Palette.faint


# Font fallback lists for Pango: the first one installed wins.
SANS = "Inter, Cantarell, Noto Sans, DejaVu Sans, Sans"
MONO = "JetBrains Mono, Fira Code, Noto Sans Mono, DejaVu Sans Mono, Monospace"
