"""生成简单的蓝色雷达风格图标（16/32/48/128 PNG）。

用法：python extension/tools/gen_icons.py
依赖：Pillow
"""
import os
import sys
from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SIZES = (16, 32, 48, 128)


def make_icon(size: int) -> Image.Image:
    scale = size / 128.0
    # 用 4 倍超采样绘制后缩小，避免小尺寸锯齿
    ss = 4
    dim = size * ss
    img = Image.new("RGBA", (dim, dim), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)

    pad = int(4 * ss * scale)
    box = (pad, pad, dim - pad, dim - pad)

    # 蓝色圆角底
    draw.rounded_rectangle(box, radius=int(28 * ss * scale), fill=(79, 70, 229, 255))

    # 雷达同心圆
    cx = cy = dim / 2
    for r in (18, 34, 50):
        rr = r * ss * scale
        draw.ellipse((cx - rr, cy - rr, cx + rr, cy + rr), outline=(255, 255, 255, 150), width=max(1, int(2 * ss * scale)))

    # 十字准线
    arm = 52 * ss * scale
    draw.line((cx - arm, cy, cx + arm, cy), fill=(255, 255, 255, 110), width=max(1, int(2 * ss * scale)))
    draw.line((cx, cy - arm, cx, cy + arm), fill=(255, 255, 255, 110), width=max(1, int(2 * ss * scale)))

    # 扫描扇形（用多边形近似）
    points = [(cx, cy)]
    steps = 18
    for i in range(steps + 1):
        angle = -0.9 + (1.4 * i / steps)
        r = 50 * ss * scale
        points.append((cx + r * __import__("math").cos(angle), cy + r * __import__("math").sin(angle)))
    draw.polygon(points, fill=(255, 255, 255, 70))

    # 扫描线
    import math
    end = (cx + 50 * ss * scale * math.cos(-0.9), cy + 50 * ss * scale * math.sin(-0.9))
    draw.line((cx, cy, end[0], end[1]), fill=(255, 255, 255, 230), width=max(1, int(3 * ss * scale)))

    # 中心点
    cr = 5 * ss * scale
    draw.ellipse((cx - cr, cy - cr, cx + cr, cy + cr), fill=(255, 255, 255, 255))

    return img.resize((size, size), Image.LANCZOS)


def main():
    for pkg in ("chromium", "firefox"):
        icon_dir = os.path.join(ROOT, "packages", pkg, "icons")
        os.makedirs(icon_dir, exist_ok=True)
        for size in SIZES:
            path = os.path.join(icon_dir, "icon%d.png" % size)
            make_icon(size).save(path, "PNG")
            print("generated", os.path.relpath(path, ROOT))
    return 0


if __name__ == "__main__":
    sys.exit(main())
