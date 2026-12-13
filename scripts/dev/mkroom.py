#!/usr/bin/env python3
"""Creates a private room and keeps it open, so a phone can join by code.

Development helper: it speaks the same protocol as the app (guest session, socket
ticket, then create) and prints the code to type into the app.
"""
import asyncio
import json
import sys

import urllib.request

try:
    import websockets
except ImportError:  # pragma: no cover
    sys.exit("install websockets: pip install websockets")


def post(url, payload=None, token=None):
    data = json.dumps(payload).encode() if payload is not None else b""
    req = urllib.request.Request(
        url,
        data=data or None,
        method="POST",
        headers={
            "Content-Type": "application/json",
            **({"Authorization": "Bearer " + token} if token else {}),
        },
    )
    with urllib.request.urlopen(req, timeout=10) as res:
        return json.loads(res.read())


async def main() -> None:
    base = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8096"
    guest = post(base + "/v1/auth/guest", {"deviceId": "scripted-host-0001"})
    ticket = post(base + "/v1/realtime/ticket", None, guest["accessToken"])

    async with websockets.connect(ticket["url"] + "?ticket=" + ticket["ticket"]) as ws:
        await ws.send(json.dumps({"t": "create", "level": 2, "password": ""}))

        while True:
            raw = await asyncio.wait_for(ws.recv(), timeout=90)
            frame = json.loads(raw)
            kind = frame.get("t")
            if kind == "room":
                print("ROOM", frame["roomCode"], flush=True)
            elif kind == "lobby":
                seats = [
                    f"{s['seat']}:{s.get('name','?')}"
                    f"{'✓' if s.get('ready') else '…'}"
                    for s in frame.get("seats", [])
                ]
                print("LOBBY", " ".join(seats), flush=True)
            elif kind == "error":
                print("ERROR", frame.get("code"), frame.get("msg"), flush=True)


asyncio.run(main())
