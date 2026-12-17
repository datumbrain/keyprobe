"""Render keyprobe terminal sessions as SVG images for the README.

Each line is a list of (text, style) segments. Every segment is placed at an
explicit x position computed from its column, so columns stay aligned even
when the viewer's monospace font is a little narrower or wider.
"""
import sys
from xml.sax.saxutils import escape

FONT_SIZE = 13
CHAR_W = FONT_SIZE * 0.602
LINE_H = 20
PAD_X = 22
PAD_TOP = 54
PAD_BOTTOM = 22

STYLES = {
    "": "fill:#c9d1d9",
    "b": "fill:#f0f6fc;font-weight:600",
    "dim": "fill:#8b949e",
    "green": "fill:#3fb950",
    "red": "fill:#f85149",
    "yellow": "fill:#d29922",
    "cyan": "fill:#56d4dd",
    "prompt": "fill:#7ee787",
}


def pad(s, n):
    return s + " " * max(0, n - len(s))


def render(lines, title, path):
    cols = max(sum(len(t) for t, _ in line) for line in lines)
    width = int(PAD_X * 2 + cols * CHAR_W) + 1
    height = PAD_TOP + LINE_H * len(lines) + PAD_BOTTOM
    out = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" role="img" aria-label="{escape(title)}">',
        f"<title>{escape(title)}</title>",
        f'<rect width="{width}" height="{height}" rx="10" fill="#0d1117"/>',
        f'<rect x="0.5" y="0.5" width="{width - 1}" height="{height - 1}" rx="10" fill="none" stroke="#30363d"/>',
        f'<line x1="0" y1="34" x2="{width}" y2="34" stroke="#21262d"/>',
    ]
    for i, cx in enumerate((20, 38, 56)):
        out.append(f'<circle cx="{cx}" cy="17" r="5.5" fill="#30363d"/>')
    out.append(
        f'<text x="{width / 2:.1f}" y="21.5" text-anchor="middle" '
        f'style="font:12px ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;fill:#8b949e">{escape(title)}</text>'
    )
    out.append(
        f'<g style="font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,\'Liberation Mono\',monospace;'
        f'font-size:{FONT_SIZE}px" xml:space="preserve">'
    )
    for n, line in enumerate(lines):
        y = PAD_TOP + n * LINE_H
        col = 0
        parts = []
        for text, style in line:
            if text.strip():
                x = PAD_X + col * CHAR_W
                parts.append(f'<tspan x="{x:.1f}" style="{STYLES[style]}">{escape(text)}</tspan>')
            col += len(text)
        if parts:
            out.append(f'<text y="{y}">{"".join(parts)}</text>')
    out.append("</g></svg>")
    with open(path, "w") as f:
        f.write("\n".join(out) + "\n")


def label(name, value, style=""):
    return [(pad(name + ":", 13) + " ", "b"), (value, style)]


# ─── Scan ──────────────────────────────────────────────────────────────────────

rows = [
    ("api/.env:3", "sk-ant-a…Q7wA", "Anthropic", "valid", "Org ID: 8c1d42e0-5b7a-4f19-9e2c-0d3b6a7f1e54"),
    ("api/.env:4", "sk-proj-…Lm2B", "OpenAI", "valid", "Scope: restricted key (cannot list models)"),
    ("api/.env.production:2", "sk-ant-a…Xc9A", "Anthropic", "no credit", "Your credit balance is too low to access the Anthropic API. Please go…"),
    ("web/.env.local:1", "AIzaSyBx…k3Qe", "Google Gemini", "valid", ""),
    ("worker/.env:2", "gsk_7Hq2…v9Rt", "Groq", "invalid", "Invalid API Key"),
    ("worker/.env:5", "sk-or-v1…a41f", "OpenRouter", "valid", "Label: worker-prod"),
    ("voice/.env:1", "sk_4f9e1…b7c2", "ElevenLabs", "valid", "Tier: creator"),
    ("search/.env:3", "tvly-dev…Wq8z", "Tavily", "no credit", "key has reached its credit limit"),
    ("legacy/.env:7", "sk-Qd81x…4TnP", "OpenAI", "invalid", "Incorrect API key provided: sk-Qd81x*********************************…"),
]
status_style = {"valid": "green", "no credit": "yellow", "invalid": "red"}
src_w = max(len("SOURCE"), max(len(r[0]) for r in rows))

scan = [
    [("$ ", "prompt"), ("keyprobe --scan .", "b")],
    [("Skipped 23 value(s) that do not look like AI API keys.", "dim")],
    [
        (pad("SOURCE", src_w) + "  ", "b"), (pad("KEY", 16) + "  ", "b"), (pad("PROVIDER", 14) + "  ", "b"),
        (pad("STATUS", 12) + "  ", "b"), ("NOTE", "b"),
    ],
]
for src, key, prov, st, note in rows:
    scan.append([
        (pad(src, src_w) + "  ", ""), (pad(key, 16) + "  ", "dim"), (pad(prov, 14) + "  ", "cyan"),
        (pad(st, 12) + "  ", status_style[st]), (note, "dim"),
    ])
scan += [[("", "")], [("9 keys: 5 valid, 2 no credit, 2 invalid", "")]]

# ─── Single key ────────────────────────────────────────────────────────────────


def cap(ok, name, desc):
    return [("  ", ""), ("✓" if ok else "✗", "green" if ok else "red"), ("  " + pad(name, 30) + " ", ""), (desc, "dim")]


single = [
    [("$ ", "prompt"), ("keyprobe --env OPENAI_API_KEY", "b")],
    [("Auto-detected: ", "dim"), ("openai", "cyan")],
    label("Provider", "OpenAI", "cyan"),
    label("Key", "sk-proj-…Lm2B", "dim"),
    label("Source", "$OPENAI_API_KEY", "dim"),
    label("Key type", "Project key"),
    label("Status", "✓ VALID", "green"),
    label("Tested", "gpt-4.1-nano (1-token completion to check quota)", "dim"),
    label("Org", "acme-inc-x7k2p9", "dim"),
    label("Project", "proj_Xw3kT9qLbV2nR8sY", "dim"),
    [("", "")],
    [("Capabilities:", "b")],
    cap(True, "Chat / reasoning", "61 models: o4-mini-2025-04-16, o4-mini, o3-pro, +58 more"),
    cap(True, "Realtime / audio", "14 models: whisper-1, tts-1-hd, tts-1, +11 more"),
    cap(True, "Image generation", "3 models: gpt-image-1, dall-e-3, dall-e-2"),
    cap(False, "Video generation", "none available to this key"),
    cap(True, "Embeddings", "3 models: text-embedding-ada-002, text-embedding-3-small, +1 more"),
    cap(True, "Moderation", "2 models: omni-moderation-latest, omni-moderation-2024-09-26"),
    cap(True, "Assistants API", "Stateful assistant threads with tools"),
    cap(False, "Fine-tuning", "Custom model training jobs"),
]

out_dir = sys.argv[1] if len(sys.argv) > 1 else "docs"
render(scan, "keyprobe --scan", f"{out_dir}/scan.svg")
render(single, "keyprobe", f"{out_dir}/single.svg")
