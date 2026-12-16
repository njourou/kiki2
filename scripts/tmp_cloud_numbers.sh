#!/bin/bash
sed -E 's/(TOKEN|SECRET|KEY|PASSWORD|APP_SECRET)=.*/\1=***/' /srv/kiki2/secrets/wacloud.env
set -a
source /srv/kiki2/secrets/wacloud.env
set +a
python3 <<'PY'
import os, re, json, urllib.request
token = os.environ.get("WA_CLOUD_TOKEN", "")
base = os.environ.get("WA_CLOUD_GRAPH_BASE", "https://graph.facebook.com/v23.0").rstrip("/")
for k in sorted(os.environ):
    if "PHONE" in k or (k.startswith("WA_CLOUD") and "TOKEN" not in k and "SECRET" not in k and "KEY" not in k):
        print(k, "=", os.environ[k])
for kid in [os.environ.get("WA_CLOUD_PHONE_NUMBER_ID"), os.environ.get("WA_CLOUD_PHONE_NUMBER_ID_2")]:
    if not kid:
        continue
    req = urllib.request.Request(
        f"{base}/{kid}?fields=display_phone_number,verified_name",
        headers={"Authorization": f"Bearer {token}"},
    )
    try:
        data = json.load(urllib.request.urlopen(req, timeout=20))
        print("id", kid, "=>", data)
        d = re.sub(r"\D", "", data.get("display_phone_number") or "")
        if d:
            print("https://wa.me/" + d)
    except Exception as e:
        print("fail", kid, e)
PY
