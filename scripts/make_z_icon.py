# 生成 Zodex 桌面图标三件套：icon.png（源图）/ icon.ico（Windows）/ icon.icns（macOS）
# 沿用原紫色双色调圆角方块风格，中央白色粗体 Z
# 用法：python scripts/make_z_icon.py   （仅需 Pillow，跨平台可跑）
import io
import struct
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ICONS_DIR = Path(__file__).resolve().parent.parent / "desktop" / "src-tauri" / "icons"

SIZE = 1024  # 源图分辨率，icns 的 ic10 需要 1024x1024
RADIUS = int(SIZE * 0.22)
TOP = (99, 102, 241)     # indigo-500
BOTTOM = (124, 58, 237)  # violet-600


def find_bold_font() -> str:
    """按平台找一款粗体无衬线字体"""
    candidates = [
        r"C:\Windows\Fonts\arialbd.ttf",                    # Windows
        "/System/Library/Fonts/Supplemental/Arial Bold.ttf",  # macOS
        "/System/Library/Fonts/Helvetica.ttc",              # macOS 兜底
        "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",  # Linux
    ]
    for c in candidates:
        if Path(c).exists():
            return c
    raise SystemExit("找不到可用粗体字体，请在脚本里补充字体路径")


def render_icon() -> Image.Image:
    img = Image.new("RGBA", (SIZE, SIZE), (0, 0, 0, 0))
    mask = Image.new("L", (SIZE, SIZE), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, SIZE - 1, SIZE - 1], radius=RADIUS, fill=255)

    body = Image.new("RGBA", (SIZE, SIZE), TOP + (255,))
    ImageDraw.Draw(body).rectangle([0, SIZE // 2, SIZE, SIZE], fill=BOTTOM + (255,))
    img.paste(body, (0, 0), mask)

    d = ImageDraw.Draw(img)
    font = ImageFont.truetype(find_bold_font(), int(SIZE * 0.62))
    text = "Z"
    bbox = d.textbbox((0, 0), text, font=font)
    w, h = bbox[2] - bbox[0], bbox[3] - bbox[1]
    d.text(((SIZE - w) / 2 - bbox[0], (SIZE - h) / 2 - bbox[1]), text, font=font, fill=(255, 255, 255, 255))
    return img


def png_bytes(img: Image.Image, size: int) -> bytes:
    resized = img.resize((size, size), Image.LANCZOS)
    buf = io.BytesIO()
    resized.save(buf, format="PNG")
    return buf.getvalue()


def build_icns(img: Image.Image) -> bytes:
    """手工拼 icns：magic + 若干 (类型, 长度, PNG 数据) 条目。
    PNG 压缩条目自 macOS 10.7 起支持，Tauri/系统均认。"""
    entries = [
        (b"ic07", 128),   # 128x128
        (b"ic08", 256),   # 256x256
        (b"ic09", 512),   # 512x512
        (b"ic10", 1024),  # 512x512@2x
    ]
    body = b""
    for tag, px in entries:
        data = png_bytes(img, px)
        body += tag + struct.pack(">I", 8 + len(data)) + data
    return b"icns" + struct.pack(">I", 8 + len(body)) + body


def main() -> None:
    ICONS_DIR.mkdir(parents=True, exist_ok=True)
    img = render_icon()

    img.save(ICONS_DIR / "icon.png")
    img.save(
        ICONS_DIR / "icon.ico",
        sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)],
    )
    (ICONS_DIR / "icon.icns").write_bytes(build_icns(img))
    print(f"ok -> {ICONS_DIR} (png/ico/icns)")


if __name__ == "__main__":
    main()
