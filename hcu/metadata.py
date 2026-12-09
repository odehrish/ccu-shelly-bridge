#!/usr/bin/env python3
"""Metadaten-Label des HCU-Plugins (Connect API, Kapitel 4.1) als kompaktes JSON ausgeben."""
import base64, json, os, sys

here = os.path.dirname(os.path.abspath(__file__))
version = sys.argv[1]
with open(os.path.join(here, "icon.png"), "rb") as f:
    image = base64.b64encode(f.read()).decode()
with open(os.path.join(here, "changelog.txt"), encoding="utf-8") as f:
    changelog = f.read().strip()

meta = {
    "pluginId": "io.github.odehrish.shelly",
    "issuer": "odehrish",
    "version": version,
    "hcuMinVersion": "1.4.7",
    "scope": "LOCAL",
    "friendlyName": {"de": "Shelly", "en": "Shelly"},
    "description": {
        "de": "Bindet Shelly-Geräte (Gen1, Plus, Pro, Gen3, Gen4, BLU) in die Homematic IP Home Control Unit ein. "
              "Die Shellys werden im Heimnetz automatisch gefunden und erscheinen im Posteingang der Homematic IP App.",
        "en": "Integrates Shelly devices (Gen1, Plus, Pro, Gen3, Gen4, BLU) into the Homematic IP Home Control Unit. "
              "Shellys in your home network are found automatically and appear in the inbox of the Homematic IP app.",
    },
    "settings": ["M_DNS_SUPPORT"],
    "image": image,
    "changelog": changelog,
    "logsEnabled": True,
}
print(json.dumps(meta, ensure_ascii=False, separators=(",", ":")))
