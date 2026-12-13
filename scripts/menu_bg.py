#!/usr/bin/env python3
"""Build the title-screen backgrounds from the menu reference image.

The reference carries an Arabic menu baked into the picture. The landscape
background has it erased; the portrait one is a phone-shaped window on the
same scene with the throne on the left and room for the title on the right.

    python3 scripts/menu_bg.py <reference.png>
"""
import sys
from pathlib import Path

import numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter

W, H = 1802, 873
COLUMN = (650, 1150)
OUT = Path(__file__).resolve().parent.parent / "app/assets/images"


def erase_menu(img):
    """Replace the button column with the curtain directly above it.

    The curtain folds run vertically, so stretching a thin clean strip of
    them downward continues the pattern instead of leaving a flat patch.
    """
    x0, x1 = COLUMN
    strip = img[312:328, x0:x1].mean(axis=0)
    top, bottom = 328, 700
    fill = np.broadcast_to(strip, (bottom - top, x1 - x0, 3)).copy()

    rows = np.arange(top, bottom)[:, None, None]
    shade = np.where(rows < 430, 0.72, np.where(rows < 560, 0.72 - 0.4 * (rows - 430) / 130, 0.32))
    across = np.linspace(-1, 1, x1 - x0)[None, :, None]
    fill *= shade * (1 - 0.18 * across ** 2)
    fill += np.random.default_rng(7).normal(0, 2.5, fill.shape)

    alpha = gaussian_filter(np.ones((bottom - top, x1 - x0)), 16)[..., None]
    old = img[top:bottom, x0:x1]
    img[top:bottom, x0:x1] = old * (1 - alpha) + fill * alpha

    def patch(box, source):
        y0, x0, y1, x1 = box
        alpha = gaussian_filter(np.ones((y1 - y0, x1 - x0)), 3)[..., None]
        img[y0:y1, x0:x1] = img[y0:y1, x0:x1] * (1 - alpha) + source * alpha

    curtain = img[262:282, 990:1050].mean(axis=(0, 1))
    patch((249, 845, 287, 975), curtain)
    patch((230, 890, 252, 930), curtain)

    yy, xx = np.mgrid[0:H, 0:W]
    for cx in (34, W - 34):
        inside = ((xx - cx) ** 2 + (yy - 28) ** 2) < 30 ** 2
        img[inside] = img[70:95, cx - 14:cx + 14].mean(axis=(0, 1))
    return img


def main():
    ref = Image.open(sys.argv[1]).convert("RGB")
    if ref.size != (W, H):
        sys.exit(f"expected {W}x{H}, got {ref.size}")

    img = np.clip(erase_menu(np.asarray(ref, float)), 0, 255).astype(np.uint8)
    landscape = Image.fromarray(img)

    OUT.mkdir(parents=True, exist_ok=True)
    landscape.save(OUT / "menu_bg_landscape.jpg", quality=88)
    portrait = landscape.crop((150, 0, 641, H))
    portrait.resize((portrait.width * 3, H * 3), Image.LANCZOS).save(
        OUT / "menu_bg_portrait.jpg", quality=88, subsampling=0)


if __name__ == "__main__":
    main()
