#!/usr/bin/env python3
# Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.

"""Make the MSIX tiles and icons in Assets/ from build/appicon.png.

Each image gets scale-100/200/400 variants and the taskbar icon gets
targetsize variants (plated and unplated), so Windows picks a sharp file at
every display scale. The release workflow indexes them into resources.pri with
makepri. Run from apps/desktop after changing the app icon:

    python3 packaging/windows/make-assets.py
"""

from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parent
ICON = Image.open(ROOT.parent.parent / "build" / "appicon.png").convert("RGBA")
OUT = ROOT / "Assets"

# name: (width, height, share of the height the icon takes)
TILES = {
    "Square44x44Logo": (44, 44, 1.0),
    "StoreLogo": (50, 50, 1.0),
    "Square150x150Logo": (150, 150, 0.76),
    "Wide310x150Logo": (310, 150, 0.76),
    "LargeTile": (310, 310, 0.76),
    "SplashScreen": (620, 300, 0.76),
}
SCALES = (100, 200, 400)
TARGET_SIZES = (16, 24, 32, 48, 256)


def draw(width: int, height: int, share: float) -> Image.Image:
    side = round(height * share)
    canvas = Image.new("RGBA", (width, height), (0, 0, 0, 0))
    icon = ICON.resize((side, side), Image.LANCZOS)
    canvas.alpha_composite(icon, ((width - side) // 2, (height - side) // 2))
    return canvas


def main() -> None:
    OUT.mkdir(exist_ok=True)
    for name, (w, h, share) in TILES.items():
        # The unqualified file is the fallback the manifest names.
        draw(w, h, share).save(OUT / f"{name}.png")
        for scale in SCALES:
            k = scale / 100
            draw(round(w * k), round(h * k), share).save(OUT / f"{name}.scale-{scale}.png")
    for size in TARGET_SIZES:
        img = draw(size, size, 1.0)
        img.save(OUT / f"Square44x44Logo.targetsize-{size}.png")
        img.save(OUT / f"Square44x44Logo.targetsize-{size}_altform-unplated.png")


if __name__ == "__main__":
    main()
